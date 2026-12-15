package main

import (
	"bytes"
	"fmt"
	"image"
	"testing"
	"time"
)

func TestMotion(t *testing.T) {
	st := fresh()
	tm := time.Now()
	oldclock := clock
	defer func() {
		lastMotion = time.Time{}
		motionPaused = false
		clock = oldclock
		page = 0
		motions = map[int]transition{}
		sceneTime = 0
		lastView = -1
	}()
	clock = func() time.Time { return tm }
	page = 0
	motionPaused = false
	advance(&st, tm)
	for rate := 0; rate <= 4; rate++ {
		st.Speed = rate
		lastMotion = time.Time{}
		advance(&st, tm)
		before := sceneTime
		for i := 0; i < 20; i++ {
			tm = tm.Add(50 * time.Millisecond)
			advance(&st, tm)
		}
		delta := sceneTime - before - float64(rate)*.5
		if delta > 1e-6 || delta < -1e-6 {
			t.Fatalf("rate %d, delta %f", rate, delta)
		}
	}
	motionPaused = true
	if moving(&st) {
		t.Fatal("hidden")
	}
	motionPaused = false
	page = 1
	if moving(&st) {
		t.Fatal("page")
	}
	page = 0
	st.Options[5] = 1
	if moving(&st) {
		t.Fatal("static")
	}
	for _, g := range []bool{false, true} {
		st.Glass = g
		st.Still = true
		for _, i := range []int{0, 2, 3, 4, 5} {
			st.Options[5] = i
			frame(&st)
			drawMotion(&st, false, false)
			im := dc.Image().(*image.RGBA)
			prev := bytes.Clone(im.Pix)
			tm = tm.Add(75 * time.Millisecond)
			drawMotion(&st, false, false)
			if bytes.Equal(prev, im.Pix) {
				t.Fatal("no movement", i)
			}
			for y := 0; y < H; y++ {
				for x := 0; x < W; x++ {
					if x >= motionLeft && x < motionRight && y >= motionTop && y < motionBottom {
						continue
					}
					idx := im.PixOffset(x, y)
					if !bytes.Equal(prev[idx:idx+4], im.Pix[idx:idx+4]) {
						t.Fatalf("damage outside motion rectangle at %d %d", x, y)
					}
				}
			}
		}
	}
}
func BenchmarkMotion(b *testing.B) {
	page = 0
	tab = 0
	st := fresh()
	for _, g := range []bool{false, true} {
		st.Glass = g
		for _, kind := range []int{0, 2, 5} {
			st.Options[5] = kind
			b.Run(fmt.Sprintf("%s-glass-%v", scenes[kind], g), func(b *testing.B) {
				frame(&st)
				drawMotion(&st, false, false)
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					sceneTime = float64(i) / 24
					drawMotion(&st, false, false)
				}
			})
		}
	}
}

func TestChartClipping(t *testing.T) {
	var series [2][44]float64
	for j := 0; j < 44; j++ {
		series[0][j] = float64(j)
		series[1][j] = float64(44 - j)
	}
	now = time.Now()
	still = true
	fade = 1
	shift = 0
	im := dc.Image().(*image.RGBA)
	for i := range series {
		cacheChart(i, false)
	}
	prev := bytes.Clone(im.Pix)
	drawChartFrame(&series)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			if y >= 444 && y < 499 && x >= 430 && x < 896 {
				continue
			}
			q := im.PixOffset(x, y)
			if !bytes.Equal(prev[q:q+4], im.Pix[q:q+4]) {
				t.Fatal("unexpected graph paint outside partial window")
			}
		}
	}
	still = false
}
