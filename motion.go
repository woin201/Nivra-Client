package main

import (
	"image"
	"image/color"
	"math"
	"time"
)

// A small region of the backing bitmap changes during ambient animation.
// All geometry uses elapsed time so a delayed timer never causes a speedup.
const (
	motionLeft   = 238
	motionTop    = 89
	motionRight  = 914
	motionBottom = 345
)

var rates = []string{"Выкл.", "0,5×", "1×", "1,5×", "2×"}
var sceneTime float64
var lastMotion time.Time
var motionPaused bool

func moving(st *State) bool { return !motionPaused && page == 0 && st.Options[5] != 1 && st.Speed > 0 }
func advance(st *State, tm time.Time) {
	if !moving(st) {
		lastMotion = time.Time{}
		return
	}
	dt := tm.Sub(lastMotion)
	if !lastMotion.IsZero() && dt > 0 && dt < 350*time.Millisecond {
		sceneTime += dt.Seconds() * float64(st.Speed) * .5
	}
	lastMotion = tm
}

type canvas struct {
	pix    []byte
	stride int
	offset int
}

func buffer() canvas {
	im := dc.Image().(*image.RGBA)
	return canvas{im.Pix, im.Stride, int(math.Round(shift))}
}

func (c canvas) erase() {
	bg := deviceColor(base)
	start := motionTop*c.stride + motionLeft*4
	row := c.pix[start : start+(motionRight-motionLeft)*4]
	row[0], row[1], row[2], row[3] = bg.R, bg.G, bg.B, 255
	for n := 4; n < len(row); n *= 2 {
		copy(row[n:], row[:n])
	}
	for y := motionTop + 1; y < motionBottom; y++ {
		start += c.stride
		copy(c.pix[start:], row)
	}
}

// Subpixel coverage on the minor axis, without a new path or mask per line.
func (c canvas) pixel(x, y int, co color.RGBA, alpha int) {
	if x < motionLeft || x >= motionRight || y < motionTop || y >= motionBottom || alpha <= 0 {
		return
	}
	p := (y+c.offset)*c.stride + x*4
	b := c.pix[p : p+3]
	b[0] = uint8(int(b[0]) + ((int(co.R) - int(b[0])) * alpha >> 8))
	b[1] = uint8(int(b[1]) + ((int(co.G) - int(b[1])) * alpha >> 8))
	b[2] = uint8(int(b[2]) + ((int(co.B) - int(b[2])) * alpha >> 8))
}
func (c canvas) vertical(x int, y float64, co color.RGBA) {
	iy := int(y)
	v := int(256 * (y - float64(iy)))
	c.pixel(x, iy, co, 256-v)
	c.pixel(x, iy+1, co, v)
}
func (c canvas) stroke(x, y, u, v float64, co color.RGBA) {
	flip := math.Abs(v-y) > math.Abs(u-x)
	if flip {
		x, y, u, v = y, x, v, u
	}
	if u < x {
		x, y, u, v = u, v, x, y
	}
	if u-x < .001 {
		return
	}
	slope := (v - y) / (u - x)
	for j := int(math.Ceil(x)); float64(j) < u; j++ {
		f := y + (float64(j)-x)*slope
		if flip {
			k := int(f)
			a := int(256 * (f - float64(k)))
			c.pixel(k, j, co, 256-a)
			c.pixel(k+1, j, co, a)
		} else {
			c.vertical(j, f, co)
		}
	}
}
func (c canvas) particle(x, y, r float64, co color.RGBA) {
	for yy := int(y - r); yy <= int(y+r+1); yy++ {
		for xx := int(x - r); xx <= int(x+r+1); xx++ {
			dx, dy := float64(xx)-x, float64(yy)-y
			d := r + .5 - math.Sqrt(dx*dx+dy*dy)
			if d > 0 {
				c.pixel(xx, yy, co, min(256, int(256*d)))
			}
		}
	}
}
func (c canvas) sky(kind int, t, h float64) {
	switch kind {
	case 0, 4:
		// Sample each curve at 4 px intervals, then interpolate the line at each pixel.
		var width [166]float64
		for j := range width {
			width[j] = 3.15 + 2.32*math.Cos(float64(j)*4*math.Pi/165+t*.26)
		}
		for i := 0; i < 21; i++ {
			a := float64(i) / 20
			co := deviceColor(base.mix(primary.mix(secondary, a), .19+.57*a))
			var prev float64
			for j := 0; j <= 165; j++ {
				x := float64(j) / 165
				var y float64
				if kind == 0 {
					y = 230 + math.Sin(x*math.Pi*3.1+a*1.25+t*.86+h*.54)*52 + float64(i-10)*width[j]
				} else {
					y = 175 + 111*a + (27*math.Sin(x*14+3*a+t*.61+h)+16*math.Cos(x*7-4*a-t*.51)+6*math.Sin(x*22+t*.88))*math.Sin(x*math.Pi)
				}
				if j > 0 {
					for k := 0; k < 4; k++ {
						c.vertical(246+(j-1)*4+k, prev+(y-prev)*float64(k)*.25, co)
					}
				}
				prev = y
			}
		}
	case 2:
		for i := 0; i < 8; i++ {
			a := float64(i) / 7
			tilt := -.26 + .48*a + .054*math.Sin(t*.43+a*3.5) + .02*h
			si, cs := math.Sincos(tilt)
			rx, ry := 318-44*a, 48+26*a
			pt := func(v float64) (float64, float64) {
				sy, sx := math.Sincos(v)
				return 576 + cs*rx*sx - si*ry*sy, 230 + si*rx*sx + cs*ry*sy
			}
			co := deviceColor(base.mix(primary.mix(secondary, a), .29+.53*a))
			x, y := pt(0)
			for k := 1; k <= 168; k++ {
				u, v := pt(2 * math.Pi * float64(k) / 168)
				c.stroke(x, y, u, v, co)
				x, y = u, v
			}
			if i%2 == 0 || i == 7 {
				x, y = pt(.2 + float64(i)*.78 + .18*h + t*(.29+.16*a))
				c.particle(x, y, 5.6, deviceColor(base.mix(primary, .22)))
				c.particle(x, y, 3.3, deviceColor(primary.mix(secondary, a)))
			}
		}
	case 3:
		for j := 0; j < 93; j++ {
			x := float64(j)
			v := math.Abs(math.Sin(x*.077 + t*.79 + h*.6))
			amp := 4 + 78*v*v*v*(.35+.65*math.Abs(math.Sin(x*.42-t*1.08)))
			co := deviceColor(base.mix(primary.mix(secondary, x/92), .36+amp/139))
			m := int(amp)
			opacity := int((amp - float64(m)) * 256)
			for i := 0; i < 4; i++ {
				xx := 252 + j*7 + i
				for y := -m; y <= m; y++ {
					c.pixel(xx, 230+y, co, 256)
				}
				c.pixel(xx, 230+m+1, co, opacity)
				c.pixel(xx, 229-m, co, opacity)
			}
		}
	case 5:
		for k := 1; k <= 156; k++ {
			a := float64((k*89)%157) / 157
			f := float64(k)
			x := math.Mod(float64(k*373%662)+t*(6+15*a), 662)
			y := 230 + float64(((k*k*53+313*k+37)%997)*187/997-93) + 10*math.Sin(f+t*.48)
			blink := .64 + .36*math.Sin(f*17+t*(1+a))
			intensity := min(1., min(x, 662-x)/25) * blink * (.31 + .69*a)
			x += 245 + 4*h
			co := deviceColor(base.mix(primary.mix(secondary, a), intensity))
			if k%13 == 0 {
				size := 2.5 + 3.2*blink
				c.stroke(x-size, y, x+size, y, co)
				c.stroke(x, y-size, x, y+size, co)
			}
			c.particle(x, y, .6+a*1.12*blink, co)
		}
	}
}

// No new window, layout pass or font rendering is needed for an animation tick.
func drawMotion(st *State, running, active bool) {
	now = clock()
	advance(st, now)
	buffer().erase()
	hero(st, running, active)
}

// Cache the stationary controls separately from the animated backdrop. For
// glass, the lens is an affine transform of one sample per pixel. Save the
// sample positions and weights when the button or theme changes.
type powerKey struct {
	base, primary, secondary, contrast rgb
	glass, bgr, running, active        bool
	h, press                           float64
}
type optics struct {
	src    uint16
	weight uint8
}

var buttonCache struct {
	valid, building bool
	key             powerKey
	paint           [224 * 224 * 4]byte
	ray             [224 * 224]optics
	spans           [224]int
}

func hero(st *State, running, active bool) {
	press := tween(14, yes(running), 350)
	h := hot(7)
	c := buffer()
	if shift != 0 || fade != 1 || press != yes(running) || h != yes(hover == 7) {
		c.sky(st.Options[5], sceneTime, h)
		power(h, press, running, active)
		return
	}
	key := powerKey{base, primary, secondary, contrast, glass, bgr, running, active, h, press}
	b := &buttonCache
	if !b.valid || b.key != key {
		b.valid = true
		b.key = key
		b.building = true
		clear(b.ray[:])
		power(h, press, running, active)
		b.building = false
		radius := 107
		if glass {
			radius = 96 + int(h*5)
		}
		for j := 0; j < 224; j++ {
			off := (118+j)*c.stride + 464*4
			copy(b.paint[j*896:(j+1)*896], c.pix[off:off+896])
			y := j - 112
			b.spans[j] = int(math.Sqrt(float64(max(0, radius*radius-y*y))))
		}
		c.erase()
	}
	c.sky(st.Options[5], sceneTime, h)
	if glass {
		for j := 0; j < 224; j++ {
			off := (118+j)*c.stride + 464*4
			copy(backdrop[j*896:(j+1)*896], c.pix[off:off+896])
		}
	}
	bg := deviceColor(base)
	for j, half := range b.spans {
		if half == 0 {
			continue
		}
		left := 112 - half
		width := (2*half + 1) * 4
		p := (118+j)*c.stride + (464+left)*4
		first := j*224 + left
		dst := c.pix[p : p+width]
		copy(dst, b.paint[first*4:first*4+width])
		if !glass {
			continue
		}
		for k, ray := range b.ray[first : first+2*half+1] {
			w := int(ray.weight)
			if w == 0 {
				continue
			}
			q := int(ray.src) * 4
			d := k * 4
			dst[d] = shade(dst[d], backdrop[q], bg.R, w)
			dst[d+1] = shade(dst[d+1], backdrop[q+1], bg.G, w)
			dst[d+2] = shade(dst[d+2], backdrop[q+2], bg.B, w)
		}
	}
	if active && glass {
		for y := -107; y <= 107; y++ {
			outer := int(math.Sqrt(float64(107*107 - y*y)))
			inner := int(math.Sqrt(float64(max(0, 104*104-y*y))))
			for _, x := range []int{-outer, inner} {
				p := (230+y)*c.stride + (576+x)*4
				q := ((y+112)*224 + x + 112) * 4
				copy(c.pix[p:p+(outer-inner+1)*4], b.paint[q:q+(outer-inner+1)*4])
			}
		}
	}
}

var charting bool
var chartBase [2][122 * 55 * 4]byte

func cacheChart(i int, restore bool) {
	im := dc.Image().(*image.RGBA)
	for j := 0; j < 55; j++ {
		off := (444+j)*im.Stride + (430+i*337)*4
		p := im.Pix[off : off+488]
		row := chartBase[i][j*488 : (j+1)*488]
		if restore {
			copy(p, row)
		} else {
			copy(row, p)
		}
	}
}
func drawChart(i int, data *[44]float64) {
	peak := .1
	for _, a := range data {
		peak = math.Max(peak, a)
	}
	prev := animating
	animating = false
	if i == 0 {
		ink(accent)
	} else {
		ink(second)
	}
	dc.SetLineWidth(1.8)
	for j, a := range data {
		x := float64(435+i*337) + float64(j)*2.65
		y := 492 - 38*tween(100+i*44+j, a/peak, 360)
		if j == 0 {
			dc.MoveTo(x, y)
		} else {
			dc.LineTo(x, y)
		}
	}
	dc.Stroke()
	charting = charting || animating
	animating = prev
}
func drawChartFrame(data *[2][44]float64) {
	now = clock()
	charting = false
	for i := range data {
		cacheChart(i, true)
		drawChart(i, &data[i])
	}
}

func shade(a, b, c uint8, w int) uint8 { return uint8(min(255, max(0, int(a)+((int(b)-int(c))*w>>8)))) }
