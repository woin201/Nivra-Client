package main

import (
	"math"
	"os"
	"testing"
	"time"
)

func TestGallery(t *testing.T) {
	if os.Getenv("GALLERY") == "" {
		t.Skip()
	}
	if e := initUI("/usr/share/fonts/truetype/open-sans/OpenSans-Regular.ttf", "/usr/share/fonts/truetype/open-sans/OpenSans-Semibold.ttf"); e != nil {
		t.Fatal(e)
	}
	tm := time.Now()
	clock = func() time.Time { return tm }
	defer func() {
		clock = time.Now
		tab = 0
		page = 0
		hover = 0
		lastView = -1
		sceneTime = 0
		updates = updateState{}
		motions = map[int]transition{}
	}()
	st := fresh()
	st.Glass = true
	p := Profile{Title: "Nivra Demo", Nodes: []Node{
		{"name": "Helsinki  01", "type": "vless", "server": "fi.example.org"},
		{"name": "Amsterdam  02", "type": "ss", "server": "nl.example.org"},
		{"name": "Frankfurt  03", "type": "trojan", "server": "de.example.org"},
		{"name": "Stockholm  04", "type": "vmess", "server": "se.example.org"},
		{"name": "Tallinn  05", "type": "hysteria2", "server": "ee.example.org"}}}
	st.Profiles = []Profile{p}
	var graph [2][44]float64
	for i := range graph[0] {
		k := float64(i)
		graph[0][i] = 30 + 14*math.Sin(k/5) + 5*math.Sin(k/1.6) + 4*math.Cos(k*2.7)
		graph[1][i] = 4 + 1.6*math.Cos(k/4) + .8*math.Sin(k*1.6)
	}
	save := func(name string) {
		for i := 0; i < 3; i++ {
			tm = tm.Add(time.Second)
			draw(&p, true, true, time.Minute*18+12*time.Second, 0, graph[0][43], graph[1][43], graph, "", &st)
		}
		if err := dc.SavePNG("docs/" + name + ".png"); err != nil {
			t.Fatal(err)
		}
	}
	sceneTime = 1.5
	save("connection")
	st.Palette = 0
	st.Options[5] = 2
	save("orbits")
	page = 2
	save("servers")
	st.Palette = 1
	page = 4
	tab = 0
	save("appearance")
	tab = 3
	save("updates")
	if at(804, 196) != 15 || at(584, 390) != 17 {
		t.Fatal("update controls")
	}
}
