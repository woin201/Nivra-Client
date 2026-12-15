package main

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

var latency = map[string]string{}
var pinging bool

func endpoint(n Node) string {
	return net.JoinHostPort(strings.Trim(fmt.Sprint(n["server"]), "[]"), fmt.Sprint(n["port"]))
}
func udpOnly(n Node) bool {
	switch n["type"] {
	case "wireguard", "tuic", "hysteria2":
		return true
	}
	return n["network"] == "quic"
}
func pingLabel(n Node) string {
	if udpOnly(n) {
		return "UDP"
	}
	if s := latency[endpoint(n)]; s != "" {
		return s
	}
	return "—"
}
func measure(ctx context.Context, address string) string {
	start := time.Now()
	d := net.Dialer{Timeout: 2500 * time.Millisecond}
	c, e := d.DialContext(ctx, "tcp", address)
	if e != nil {
		return "Нет ответа"
	}
	c.Close()
	return fmt.Sprintf("%d мс", max(1, time.Since(start).Milliseconds()))
}

type reading struct{ key, value string }

func probe(ctx context.Context, addresses []string, out chan<- reading) {
	defer close(out)
	work := make(chan string)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for a := range work {
				v := measure(ctx, a)
				select {
				case out <- reading{a, v}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
loop:
	for _, a := range addresses {
		select {
		case work <- a:
		case <-ctx.Done():
			break loop
		}
	}
	close(work)
	wg.Wait()
}
func pingButton() string {
	if pinging {
		return "Остановить"
	}
	return "Проверить пинг"
}
