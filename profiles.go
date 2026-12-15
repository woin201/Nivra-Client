package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"gopkg.in/yaml.v3"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Node map[string]any
type Profile struct {
	Title, Source string
	Nodes         []Node
	Pick          int
	Rules         []string
	Skipped       int
}
type State struct {
	Profiles   []Profile
	Active     int
	Options    [8]int
	Palette    int
	Still      bool
	Glass      bool
	Custom     [2]int
	Speed      int
	UpdateMode int
}

const maxBytes = 2 << 20

var unsupported = errors.New("Не найдены серверы. Нужен Clash YAML/JSON или список ссылок.")

func decode(s string) string {
	s = strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(strings.TrimRight(strings.TrimSpace(s), "="))
	for _, e := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		if b, err := e.DecodeString(s); err == nil {
			return string(b)
		}
	}
	return ""
}
func clean(m Node) Node {
	kind := strings.ToLower(textField(m["type"]))
	if kind == "hy2" {
		kind = "hysteria2"
	}
	switch kind {
	case "vless", "vmess", "ss", "trojan", "hysteria2", "tuic", "wireguard":
	default:
		return nil
	}
	host, _ := m["server"].(string)
	name, _ := m["name"].(string)
	if name == "" {
		name = host
	}
	switch kind {
	case "vless", "vmess":
		if textField(m["uuid"]) == "" {
			return nil
		}
	case "ss":
		if textField(m["cipher"]) == "" || textField(m["password"]) == "" {
			return nil
		}
	case "trojan", "hysteria2":
		if textField(m["password"]) == "" {
			return nil
		}
	case "tuic":
		if textField(m["token"]) == "" && (textField(m["uuid"]) == "" || textField(m["password"]) == "") {
			return nil
		}
	}
	port, e := strconv.Atoi(fmt.Sprint(m["port"]))
	if host == "" || name == "" || e != nil || port < 1 || port > 65535 || strings.ContainsAny(name+host, "\x00\r\n") {
		return nil
	}
	out := Node{"type": kind, "name": name, "server": host, "port": port}
	for _, k := range strings.Fields("uuid password cipher alterId udp tls flow network servername sni alpn client-fingerprint ws-opts grpc-opts reality-opts http-opts h2-opts obfs obfs-password ip ipv6 private-key public-key pre-shared-key reserved mtu congestion-controller udp-relay-mode packet-encoding encryption xudp packet-addr xhttp-opts fingerprint token ports hop-interval ws-headers remote-dns-resolve ip-version name-cert-verify") {
		if v, ok := m[k]; ok {
			if k == "private-key" && kind != "wireguard" {
				continue
			}
			if k == "password" || k == "uuid" {
				v = textField(v)
			}
			out[k] = v
		}
	}
	if _, e := json.Marshal(out); e != nil {
		return nil
	}
	return out
}
func parse(s string) ([]Node, error) { p, e := parseProfile(s); return p.Nodes, e }
func parseProfile(s string) (Profile, error) {
	var p Profile
	if len(s) > maxBytes {
		return p, errors.New("Подписка больше 2 МиБ")
	}
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "\ufeff"))
	if !strings.ContainsAny(s, ":{[") {
		if raw := decode(s); raw != "" {
			s = strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		}
	}
	if s == "" {
		return p, unsupported
	}
	if strings.HasPrefix(s, "<") {
		return p, errors.New("Вместо подписки получена страница HTML. Проверьте ссылку.")
	}
	addNode := func(n Node) {
		if len(p.Nodes) >= 1000 {
			p.Skipped++
			return
		}
		if x := clean(n); x != nil {
			p.Nodes = append(p.Nodes, x)
		} else {
			p.Skipped++
		}
	}
	first, _, _ := strings.Cut(s, "\n")
	prefix, _, uri := strings.Cut(first, "://")
	if uri && !strings.ContainsAny(prefix, " /\t:") {
		for _, l := range strings.Split(s, "\n") {
			l = strings.TrimSpace(l)
			if l != "" && !strings.HasPrefix(l, "#") {
				addNode(link(l))
			}
		}
	} else {
		var doc struct {
			Proxies   []Node         `yaml:"proxies"`
			Rules     []string       `yaml:"rules"`
			Providers map[string]any `yaml:"proxy-providers"`
		}
		var err error
		if strings.HasPrefix(s, "[") || strings.HasPrefix(s, "- ") {
			err = yaml.Unmarshal([]byte(s), &doc.Proxies)
		} else {
			err = yaml.Unmarshal([]byte(s), &doc)
		}
		if err != nil {
			return p, errors.New("Не удалось прочитать YAML/JSON. Проверьте отступы и поля.")
		}
		if len(doc.Proxies) == 0 && len(doc.Providers) > 0 {
			return p, errors.New("Здесь только proxy-providers. Нужна подписка со списком proxies.")
		}
		if len(doc.Proxies) == 0 {
			var n Node
			if yaml.Unmarshal([]byte(s), &n) == nil && n["type"] != nil {
				doc.Proxies = []Node{n}
			}
		}
		for _, n := range doc.Proxies {
			addNode(n)
		}
		p.Rules = normalize(doc.Rules)
	}
	if len(p.Nodes) == 0 {
		return p, unsupported
	}
	p.Title = textField(p.Nodes[0]["name"])
	return p, nil
}
func fetch(s string) (Profile, error) {
	var p Profile
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "\ufeff"))
	if strings.HasPrefix(s, "http://") {
		return p, errors.New("Для загрузки подписки требуется HTTPS. Можно импортировать файл.")
	}
	if strings.HasPrefix(s, "https://") && !strings.Contains(s, "\n") {
		req, e := http.NewRequest("GET", s, nil)
		if e != nil || req.URL.Hostname() == "" {
			return p, errors.New("Некорректная ссылка")
		}
		p.Title = req.URL.Hostname()
		p.Source = s
		req.Header.Set("User-Agent", "clash.meta/1.19.35 Nivra/"+version)
		client := http.Client{Timeout: 16 * time.Second, CheckRedirect: func(r *http.Request, prev []*http.Request) error {
			if r.URL.Scheme != "https" || len(prev) > 4 {
				return errors.New("redirect")
			}
			return nil
		}}
		resp, e := client.Do(req)
		if e != nil {
			return p, errors.New("Не удалось загрузить подписку по HTTPS")
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return p, fmt.Errorf("Подписка недоступна (HTTP %d)", resp.StatusCode)
		}
		data, e := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		if e != nil {
			return p, errors.New("Ошибка чтения подписки")
		}
		s = string(data)
	}
	result, err := parseProfile(s)
	if p.Source != "" {
		result.Title = p.Title
		result.Source = p.Source
	}
	return result, err
}
func normalize(src []string) []string {
	var result []string
	for _, raw := range src {
		parts := strings.Split(raw, ",")
		if len(parts) < 3 || len(parts) > 4 {
			continue
		}
		kind := strings.ToUpper(strings.TrimSpace(parts[0]))
		value := strings.TrimSpace(parts[1])
		switch kind {
		case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "IP-CIDR", "IP-CIDR6", "DST-PORT", "PROCESS-NAME":
		default:
			continue
		}
		if value == "" || strings.ContainsAny(value, "\n\r") {
			continue
		}
		if strings.HasPrefix(kind, "IP-CIDR") {
			if _, _, err := net.ParseCIDR(value); err != nil {
				continue
			}
		}
		target := "NivraNode"
		switch strings.ToUpper(strings.TrimSpace(parts[2])) {
		case "DIRECT":
			target = "DIRECT"
		case "REJECT":
			target = "REJECT"
		}
		r := kind + "," + value + "," + target
		if strings.HasPrefix(kind, "IP-CIDR") && len(parts) == 4 && strings.TrimSpace(parts[3]) == "no-resolve" {
			r += ",no-resolve"
		}
		result = append(result, r)
		if len(result) == 3000 {
			break
		}
	}
	return result
}
func config(node Node) []byte { return build(node, nil, [8]int{}) }
func build(node Node, rules []string, o [8]int) []byte {
	r := []string{}
	if o[0] == 1 {
		r = append(r, "IP-CIDR,10.0.0.0/8,DIRECT,no-resolve", "IP-CIDR,172.16.0.0/12,DIRECT,no-resolve", "IP-CIDR,192.168.0.0/16,DIRECT,no-resolve", "IP-CIDR6,fc00::/7,DIRECT,no-resolve")
		r = append(r, rules...)
	}
	r = append(r, "MATCH,NivraNode")
	dns := []string{"https://1.1.1.1/dns-query", "https://dns.google/dns-query", "https://dns.quad9.net/dns-query"}[o[2]]
	n := clean(node)
	if n == nil {
		return nil
	}
	n["name"] = "NivraNode"
	b, _ := json.Marshal(Node{"mode": "rule", "log-level": "warning", "ipv6": true, "allow-lan": false,
		"tun":     Node{"enable": true, "device": "Nivra", "stack": []string{"system", "mixed", "gvisor"}[o[1]], "mtu": []int{1500, 1400, 1280}[o[3]], "auto-route": true, "strict-route": true, "auto-detect-interface": true, "dns-hijack": []string{"any:53", "tcp://any:53"}},
		"dns":     Node{"enable": true, "ipv6": true, "enhanced-mode": "fake-ip", "nameserver": []string{dns}, "proxy-server-nameserver": []string{dns}},
		"proxies": []Node{n}, "rules": r})
	return b
}
