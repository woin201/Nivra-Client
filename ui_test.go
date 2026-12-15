package main

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestUI(t *testing.T) {
	if os.Getenv("RENDER") == "" {
		t.Skip()
	}
	if e := initUI("/usr/share/fonts/truetype/open-sans/OpenSans-Regular.ttf", "/usr/share/fonts/truetype/open-sans/OpenSans-Semibold.ttf"); e != nil {
		t.Fatal(e)
	}
	st := State{}
	var graph [2][44]float64
	draw(nil, false, false, 0, 0, 0, 0, graph, "", &st)
	if at(576, 230) != 7 {
		t.Fatal("power")
	}
	dc.SavePNG("/tmp/empty.png")
	for i := range graph[0] {
		graph[0][i] = 1 + math.Sin(float64(i)/3)
		graph[1][i] = math.Abs(math.Cos(float64(i) / 4))
	}
	p := Profile{Title: "Demo", Nodes: []Node{{"name": "Helsinki", "type": "vless", "server": "example.org"}, {"name": "Frankfurt", "type": "ss", "server": "example.net"}}}
	st.Profiles = []Profile{p}
	draw(&p, true, true, time.Minute, 0, 56.2, 12.6, graph, "", &st)
	dc.SavePNG("/tmp/on.png")
	page = 2
	draw(&p, false, false, 0, 0, 0, 0, graph, "", &st)
	if at(300, 225) != 101 {
		t.Fatal("pick")
	}
	dc.SavePNG("/tmp/select.png")
	page = 4
	draw(&p, false, false, 0, 0, 0, 0, graph, "", &st)
	dc.SavePNG("/tmp/settings.png")
	page = 1
	draw(&p, false, false, 0, 0, 0, 0, graph, "", &st)
	dc.SavePNG("/tmp/profiles.png")
	page = 0
}
func TestThemes(t *testing.T) {
	if os.Getenv("RENDER") == "" {
		t.Skip()
	}
	if e := initUI("/usr/share/fonts/truetype/open-sans/OpenSans-Regular.ttf", "/usr/share/fonts/truetype/open-sans/OpenSans-Semibold.ttf"); e != nil {
		t.Fatal(e)
	}
	tm := time.Now()
	clock = func() time.Time { return tm }
	defer func() {
		clock = time.Now
		page = 0
		tab = 0
		hover = 0
		lastView = -1
		motions = map[int]transition{}
	}()
	page = 4
	st := fresh()
	st.Still = true
	render := func() { draw(nil, false, false, 0, 0, 0, 0, [2][44]float64{}, "", &st) }
	for theme := range palettes {
		for mode := 0; mode < 2; mode++ {
			st.Palette = theme
			st.Options[4] = mode
			render()
			if animating || at(294+theme*94, 228) != 60+theme || at(850, 570) != 74 {
				t.Fatal("theme buttons", theme, mode)
			}
		}
	}
	st = State{}
	render()
	tm = tm.Add(time.Second)
	render()
	if animating {
		t.Fatal("should rest")
	}
	dc.SavePNG("/tmp/look.png")
	st.Palette = 1
	render()
	if !animating {
		t.Fatal("transition missing")
	}
	tm = tm.Add(time.Second)
	render()
	st.Options[4] = 1
	render()
	tm = tm.Add(time.Second)
	render()
	dc.SavePNG("/tmp/day.png")
	for k := 1; k <= 2; k++ {
		tab = k
		render()
		tm = tm.Add(time.Second)
		render()
		dc.SavePNG(fmt.Sprintf("/tmp/tab%d.png", k))
	}
	st = fresh()
	st.Still = true
	st.Glass = true
	tab = 0
	page = 4
	render()
	dc.SavePNG("/tmp/glass-settings.png")
	for i := range scenes {
		if at(295+i*111, 457) != 90+i {
			t.Fatal("background", i)
		}
	}
	if at(511, 568) != 77 || at(584, 172) != 75 || at(753, 172) != 76 {
		t.Fatal("controls")
	}
	page = 0
	for i := range scenes {
		st.Options[5] = i
		render()
		dc.SavePNG(fmt.Sprintf("/tmp/glass%d.png", i))
	}
	st.Palette = 6
	st.Options[5] = 2
	render()
	dc.SavePNG("/tmp/custom.png")
	st.Options[4] = 1
	render()
	dc.SavePNG("/tmp/light4.png")
	if os.Getenv("VIDEO") == "" {
		return
	}
	page = 0
	tab = 0
	lastView = -1
	motions = map[int]transition{}
	st = fresh()
	st.Glass = true
	lightMode = false
	lastMotion = time.Time{}
	sceneTime = 0
	entered = time.Time{}
	motionPaused = false
	video := exec.Command("ffmpeg", "-loglevel", "error", "-y", "-f", "rawvideo", "-pix_fmt", "rgba", "-video_size", "940x640", "-framerate", "25", "-i", "pipe:0", "-c:v", "libx264", "-preset", "fast", "-crf", "15", "-pix_fmt", "yuv420p", "-movflags", "+faststart", os.Getenv("VIDEO"))
	video.Stderr = os.Stderr
	out, err := video.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = video.Start(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 395; i++ {
		full := i == 0 || animating
		switch i {
		case 83:
			page = 4
			full = true
		case 108:
			st.Speed = 3
			st.Options[5] = 2
			full = true
		case 126:
			page = 0
			full = true
		case 216:
			page = 4
			full = true
		case 233:
			st.Options[5] = 5
			st.Speed = 4
			full = true
		case 254:
			page = 0
			full = true
		case 352:
			page = 4
			full = true
		}
		tm = tm.Add(40 * time.Millisecond)
		if full {
			render()
		} else if page == 0 {
			drawMotion(&st, false, false)
		}
		if _, err := out.Write(dc.Image().(*image.RGBA).Pix); err != nil {
			t.Fatal(err)
		}
	}
	if err = out.Close(); err != nil {
		t.Fatal(err)
	}
	if err = video.Wait(); err != nil {
		t.Fatal(err)
	}
}
func TestUpgrade(t *testing.T) {
	st := fresh()
	if st.Palette != 5 || st.Glass {
		t.Fatal("default")
	}
	if err := json.Unmarshal([]byte(`{"Palette":0,"Options":[0,1,1,1,0,1,0,0],"Still":true}`), &st); err != nil || st.Palette != 0 || st.Options[5] != 1 || !st.Still || st.Custom[0] == 0 {
		t.Fatal("upgrade", err)
	}
	st.Palette = 6
	st.Speed = 0
	st.Custom = [2]int{0, 0xff5566}
	st.Glass = true
	st.Options[5] = 5
	data, _ := json.Marshal(st)
	next := fresh()
	if err := json.Unmarshal(data, &next); err != nil || next.Speed != 0 || next.Custom != st.Custom || next.Palette != 6 || !next.Glass || next.Options != st.Options {
		t.Fatal("save")
	}
}
