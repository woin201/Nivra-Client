package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestProfiles(t *testing.T) {
	raw := "vless://11111111-2222-4333-8444-555555555555@example.org:443?security=tls&type=ws&path=%2Fa#Berlin\ntrojan://pass@example.org:443#Paris"
	for _, s := range []string{raw, base64.StdEncoding.EncodeToString([]byte(raw)), "external-controller: 0.0.0.0:9090\nproxies:\n - {name: Berlin, type: ss, server: example.org, port: 443, cipher: aes-128-gcm, password: test}\n - {name: Paris, type: trojan, server: example.org, port: 443, password: test}"} {
		nodes, e := parse(s)
		if e != nil || len(nodes) != 2 || nodes[0]["name"] != "Berlin" {
			t.Fatal(e, nodes)
		}
		for _, n := range nodes {
			b := config(n)
			if len(b) == 0 || bytes.Contains(b, []byte("external-controller")) {
				t.Fatal(string(b))
			}
			if path := os.Getenv("TEST_CORE"); path != "" {
				cmd := exec.Command(path, "-t", "-d", t.TempDir(), "-f", "-")
				cmd.Stdin = bytes.NewReader(b)
				out, e := cmd.CombinedOutput()
				if e != nil {
					t.Fatal(e, string(out))
				}
			}
		}
	}
}
func TestInvalid(t *testing.T) {
	for _, s := range []string{"", "wrong", "vless://test@host:99999", "proxies: [{type: direct, name: bypass}]", strings.Repeat("x", maxBytes+1)} {
		if _, e := parse(s); e == nil {
			t.Fatal("accepted invalid")
		}
	}
}
func TestRoundtrip(t *testing.T) {
	raw := "proxies:\n - name: Finland\n   type: vless\n   server: example.org\n   port: 443\n   uuid: 11111111-2222-4333-8444-555555555555\n   network: ws\n   tls: true\n   ws-opts:\n     path: /test\n     headers:\n       Host: example.org\n"
	p, e := fetch(raw)
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	var q Profile
	if e = json.Unmarshal(b, &q); e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(config(q.Nodes[0]), []byte("/test")) {
		t.Fatal("lost options")
	}
}
func TestModes(t *testing.T) {
	p, e := fetch("proxies: [{name: demo, type: trojan, server: example.org, port: 443, password: test}]\nrules:\n - DOMAIN-SUFFIX,example.org,DIRECT\n - DOMAIN,example.net,REJECT\n - RULE-SET,test,DIRECT\n - MATCH,DIRECT")
	if e != nil || len(p.Rules) != 2 {
		t.Fatal(e, p.Rules)
	}
	for i := 0; i < 3; i++ {
		for j := 0; j < 2; j++ {
			b := build(p.Nodes[0], p.Rules, [8]int{j, i, i, i})
			if bytes.Contains(b, []byte("example.org,DIRECT")) != (j == 1) || bytes.Contains(b, []byte("MATCH,DIRECT")) {
				t.Fatal(string(b))
			}
			if path := os.Getenv("TEST_CORE"); path != "" {
				cmd := exec.Command(path, "-t", "-d", t.TempDir(), "-f", "-")
				cmd.Stdin = bytes.NewReader(b)
				out, e := cmd.CombinedOutput()
				if e != nil {
					t.Fatal(e, string(out))
				}
			}
		}
	}
}
