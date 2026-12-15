package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

const version = "1.1"

func textField(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func transport(n Node, network, path, host, service, mode string) bool {
	if path == "" {
		path = "/"
	}
	switch strings.ToLower(network) {
	case "", "tcp", "raw":
		return true
	case "ws", "httpupgrade":
		n["network"] = "ws"
		opts := Node{"path": path}
		if host != "" {
			opts["headers"] = Node{"Host": host}
		}
		if network == "httpupgrade" {
			opts["v2ray-http-upgrade"] = true
		}
		n["ws-opts"] = opts
	case "grpc":
		n["network"] = "grpc"
		n["grpc-opts"] = Node{"grpc-service-name": service}
	case "http", "h2":
		n["network"] = "h2"
		opts := Node{"path": path}
		if host != "" {
			opts["host"] = strings.Split(host, ",")
		}
		n["h2-opts"] = opts
	case "xhttp":
		if n["type"] != "vless" {
			return false
		}
		n["network"] = "xhttp"
		opts := Node{"path": path}
		if host != "" {
			opts["host"] = host
		}
		if mode != "" {
			opts["mode"] = mode
		}
		n["xhttp-opts"] = opts
	default:
		return false
	}
	return true
}
func vmess(body string) Node {
	var src Node
	if json.Unmarshal([]byte(decode(body)), &src) != nil {
		return nil
	}
	get := func(k string) string { return textField(src[k]) }
	cipher := get("scy")
	if cipher == "" {
		cipher = "auto"
	}
	aid, err := strconv.Atoi(get("aid"))
	if err != nil && get("aid") != "" {
		return nil
	}
	n := Node{"name": get("ps"), "type": "vmess", "server": get("add"), "port": get("port"), "uuid": get("id"), "udp": true, "alterId": aid, "cipher": cipher, "tls": get("tls") == "tls"}
	if v := get("sni"); v != "" {
		n["servername"] = v
	}
	if v := get("fp"); v != "" {
		n["client-fingerprint"] = v
	}
	if v := get("alpn"); v != "" {
		n["alpn"] = strings.Split(v, ",")
	}
	if !transport(n, get("net"), get("path"), get("host"), get("path"), "") {
		return nil
	}
	return n
}
func shadowsocks(body string) Node {
	part, name, _ := strings.Cut(body, "#")
	name, _ = url.PathUnescape(name)
	addr, params, _ := strings.Cut(part, "?")
	if params != "" {
		q, e := url.ParseQuery(params)
		if e != nil || q.Get("plugin") != "" {
			return nil
		}
	}
	addr = strings.TrimSuffix(addr, "/")
	if !strings.Contains(addr, "@") {
		addr = decode(addr)
	}
	idx := strings.LastIndexByte(addr, '@')
	if idx <= 0 {
		return nil
	}
	auth := addr[:idx]
	if !strings.Contains(auth, ":") {
		auth = decode(auth)
	} else {
		auth, _ = url.PathUnescape(auth)
	}
	cipher, password, ok := strings.Cut(auth, ":")
	if !ok {
		return nil
	}
	host, port, e := net.SplitHostPort(addr[idx+1:])
	if e != nil {
		return nil
	}
	return Node{"type": "ss", "server": host, "port": port, "name": name, "cipher": cipher, "password": password, "udp": true}
}
func link(s string) Node {
	scheme, body, ok := strings.Cut(s, "://")
	if !ok {
		return nil
	}
	switch strings.ToLower(scheme) {
	case "ss":
		return shadowsocks(body)
	case "vmess":
		if !strings.Contains(body, "@") {
			return vmess(body)
		}
	case "vless", "trojan", "hysteria2", "hy2", "tuic":
	default:
		return nil
	}
	u, e := url.Parse(s)
	if e != nil || u.User == nil {
		return nil
	}
	q := u.Query()
	kind := u.Scheme
	if kind == "hy2" {
		kind = "hysteria2"
	}
	port := u.Port()
	if port == "" && (kind == "hysteria2" || kind == "tuic") {
		port = "443"
	}
	n := Node{"type": kind, "name": u.Fragment, "server": u.Hostname(), "port": port, "udp": true}
	login := u.User.Username()
	pwd, hasPwd := u.User.Password()
	if v := q.Get("alpn"); v != "" {
		n["alpn"] = strings.Split(v, ",")
	}
	if v := q.Get("sni"); v != "" {
		if kind == "vless" || kind == "vmess" {
			n["servername"] = v
		} else {
			n["sni"] = v
		}
	}
	if v := q.Get("fp"); v != "" {
		n["client-fingerprint"] = v
	}
	switch kind {
	case "hysteria2", "trojan":
		if hasPwd {
			login += ":" + pwd
		}
		n["password"] = login
		if kind == "hysteria2" {
			for _, k := range []string{"obfs", "obfs-password", "mport"} {
				if v := q.Get(k); v != "" {
					if k == "mport" {
						k = "ports"
					}
					n[k] = v
				}
			}
			return n
		}
	case "tuic":
		n["uuid"] = login
		n["password"] = pwd
		if v := q.Get("congestion_control"); v != "" {
			n["congestion-controller"] = v
		}
		if v := q.Get("udp_relay_mode"); v != "" {
			n["udp-relay-mode"] = v
		}
		return n
	default:
		n["uuid"] = login
		sec := strings.ToLower(q.Get("security"))
		n["tls"] = sec == "tls" || sec == "reality"
		if kind == "vmess" {
			n["cipher"] = "auto"
			n["alterId"] = 0
		}
		if sec == "reality" {
			if q.Get("pbk") == "" {
				return nil
			}
			n["reality-opts"] = Node{"public-key": q.Get("pbk"), "short-id": q.Get("sid")}
			if q.Get("fp") == "" {
				n["client-fingerprint"] = "chrome"
			}
		}
		if v := q.Get("flow"); v != "" {
			n["flow"] = v
		}
		if v := q.Get("encryption"); v != "" && v != "none" {
			n["encryption"] = v
		}
		if v := q.Get("packetEncoding"); v == "xudp" || v == "packet" {
			n["packet-encoding"] = v
		}
	}
	if !transport(n, q.Get("type"), q.Get("path"), q.Get("host"), q.Get("serviceName"), q.Get("mode")) {
		return nil
	}
	return n
}

// Do not copy raw diagnostic lines into the UI: they may contain private profile data.
func coreError(raw string) error {
	s := strings.ToLower(raw)
	for _, pair := range [][2]string{{"uuid", "Проверьте UUID выбранного сервера."}, {"reality", "Проверьте параметры REALITY."}, {"public key", "Проверьте открытый ключ сервера."}, {"cipher", "Проверьте метод шифрования сервера."}, {"rule", "Ошибка правил. Проверьте профиль в глобальном режиме."}, {"dns", "Проверьте параметры DNS."}, {"network", "Проверьте транспорт сервера."}, {"invalid port", "Проверьте порт сервера."}} {
		if strings.Contains(s, pair[0]) {
			return fmt.Errorf("Mihomo: %s", pair[1])
		}
	}
	return fmt.Errorf("Mihomo отклонил конфигурацию. Проверьте параметры сервера.")
}
