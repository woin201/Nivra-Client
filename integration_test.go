package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const demoID = "11111111-2222-4333-8444-555555555555"

func b64(v string) string { return base64.StdEncoding.EncodeToString([]byte(v)) }
func TestExpandedFormats(t *testing.T) {
	for name, s := range map[string]string{
		"ss":           "ss://" + b64("aes-128-gcm:sample") + "@example.org:443#example",
		"legacySS":     "ss://" + b64("aes-128-gcm:sample@example.org:443"),
		"vmess":        "vmess://" + b64(`{"add":"example.org","id":"`+demoID+`","port":443,"tls":"tls","net":"ws","path":"/echo","host":"example.org"}`),
		"hy2":          "hy2://sample@example.org:443?sni=example.org",
		"tuic":         "tuic://" + demoID + ":sample@example.org:443?alpn=h3",
		"vlessGRPC":    "vless://" + demoID + "@example.org:443?type=grpc&security=tls&serviceName=test&alpn=h2",
		"vlessXHTTP":   "vless://" + demoID + "@example.org:443?type=xhttp&security=tls&path=%2Fstream&mode=auto",
		"vlessReality": "vless://" + demoID + "@example.org:443?security=reality&sni=example.org&pbk=" + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{25}, 32)) + "&sid=abcdef12&flow=xtls-rprx-vision",
		"yamlBOM":      "\ufeffproxies: [{type: trojan, server: example.org, port: 443, password: sample}]",
		"jsonList":     `[{"name":"demo","type":"trojan","server":"example.org","port":443,"password":"sample"}]`,
		"yamlBase64":   b64("proxies: [{type: trojan, server: example.org, port: 443, password: sample}]"),
	} {
		t.Run(name, func(t *testing.T) {
			p, e := fetch(s)
			if e != nil {
				t.Fatal(e)
			}
			if path := os.Getenv("TEST_CORE"); path != "" {
				c := exec.Command(path, "-t", "-d", t.TempDir(), "-f", "-")
				c.Stdin = bytes.NewReader(config(p.Nodes[0]))
				if out, e := c.CombinedOutput(); e != nil {
					t.Fatal(e, string(out))
				}
			}
		})
	}
}
func TestLocalSubscription(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.UserAgent(), version) {
			t.Error("wrong version")
		}
		fmt.Fprint(w, b64("trojan://demo@example.org:443#A\r\nunsupported://demo\r\nvless://"+demoID+"@example.org:443#B"))
	}))
	defer srv.Close()
	prev := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = prev }()
	p, e := fetch(srv.URL)
	if e != nil || len(p.Nodes) != 2 || p.Skipped != 1 || p.Source != srv.URL {
		t.Fatal(p, e)
	}
}
func loopPort(t *testing.T) int {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}
func localCore(t *testing.T, path string, cfg Node, port int) {
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(path, "-d", t.TempDir(), "-f", "-")
	c.Stdin = bytes.NewReader(b)
	var log bytes.Buffer
	c.Stdout = &log
	c.Stderr = &log
	if err = c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Process.Kill()
		_ = c.Wait()
		if t.Failed() {
			t.Log(log.String())
		}
	})
	for i := 0; i < 80; i++ {
		conn, e := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 40*time.Millisecond)
		if e == nil {
			conn.Close()
			// The core binds the listener before it finishes loading providers and enables routing.
			time.Sleep(150 * time.Millisecond)
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("listener did not start")
}

func fixtureTLS(t *testing.T) (string, string) {
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, IsCA: true, BasicConstraintsValid: true}
	der, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	data, e := x509.MarshalECPrivateKey(key)
	if e != nil {
		t.Fatal(e)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: data}))
}

// Loopback-only test, using two local cores and a local HTTP endpoint. No OS routes are changed.
func TestLocalTransfer(t *testing.T) {
	path := os.Getenv("TEST_CORE")
	if path == "" {
		t.Skip("set TEST_CORE")
	}
	dst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "Nivra-local-ok") }))
	defer dst.Close()
	for _, kind := range []string{"vless", "ss"} {
		t.Run(kind, func(t *testing.T) {
			server := loopPort(t)
			cert, key := fixtureTLS(t)
			listener := Node{"name": "fixture", "type": "vless", "certificate": cert, "private-key": key, "listen": "127.0.0.1", "port": server, "users": []Node{{"uuid": demoID, "username": "unit"}}}
			raw := fmt.Sprintf("vless://%s@127.0.0.1:%d?security=tls#Test", demoID, server)
			if kind == "ss" {
				listener = Node{"name": "fixture", "type": "shadowsocks", "listen": "127.0.0.1", "port": server, "cipher": "aes-128-gcm", "password": "local-fixture"}
				raw = fmt.Sprintf("ss://%s@127.0.0.1:%d#Test", b64("aes-128-gcm:local-fixture"), server)
			}
			localCore(t, path, Node{"listeners": []Node{listener}, "rules": []string{"MATCH,DIRECT"}}, server)
			p, e := fetch(b64(raw))
			if e != nil {
				t.Fatal(e)
			}
			saved, _ := json.Marshal(p)
			var loaded Profile
			if e = json.Unmarshal(saved, &loaded); e != nil {
				t.Fatal(e)
			}
			cfg := Node{}
			if e = json.Unmarshal(config(loaded.Nodes[0]), &cfg); e != nil {
				t.Fatal(e)
			}
			if kind == "vless" {
				cfg["tls"] = Node{"custom-certifactes": []string{cert}}
			}
			delete(cfg, "tun")
			cfg["log-level"] = "debug"
			delete(cfg, "dns")
			port := loopPort(t)
			cfg["mixed-port"] = port
			cfg["bind-address"] = "127.0.0.1"
			localCore(t, path, cfg, port)
			u, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
			c := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}}
			r, e := c.Get(dst.URL)
			if e != nil {
				t.Fatal(e)
			}
			defer r.Body.Close()
			body, e := io.ReadAll(r.Body)
			if e != nil || string(body) != "Nivra-local-ok" {
				t.Fatal(e, r.Status, string(body))
			}
		})
	}
}

func TestRejectedProfile(t *testing.T) {
	for _, s := range []string{"<html>login</html>", "proxies: [", "proxy-providers: {sample: {type: http}}", "vless://notvalid", "ss://nonsense", "proxies: [{type: trojan, server: example.org, port: 443}]"} {
		if _, e := fetch(s); e == nil {
			t.Error("expected import error")
		}
	}
	path := os.Getenv("TEST_CORE")
	if path == "" {
		return
	}
	invalid := Node{"type": "ss", "server": "example.org", "name": "test", "port": 443, "cipher": "invalid-cipher", "password": "redaction-test"}
	c := exec.Command(path, "-d", t.TempDir(), "-f", "-", "-t")
	c.Stdin = bytes.NewReader(config(invalid))
	out, e := c.CombinedOutput()
	if e == nil {
		t.Fatal("expected Mihomo rejection")
	}
	if strings.Contains(coreError(string(out)).Error(), "redaction-test") {
		t.Fatal("error disclosed profile data")
	}
}
