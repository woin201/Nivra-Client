package main

import (
	"context"
	"net"
	"strings"
	"testing"
)

func TestLatency(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	out := make(chan reading)
	go probe(context.Background(), []string{l.Addr().String()}, out)
	r := <-out
	if !strings.HasSuffix(r.value, " мс") {
		t.Fatal(r)
	}
	if _, ok := <-out; ok {
		t.Fatal("extra sample")
	}
	if pingLabel(Node{"type": "tuic"}) != "UDP" {
		t.Fatal("UDP")
	}
	if endpoint(Node{"server": "::1", "port": 443}) != "[::1]:443" {
		t.Fatal("IPv6")
	}
}
