package main

import (
	"fmt"
	"github.com/fogleman/gg"
	"image"
	"image/color"
	"math"
)

var glass bool
var scenes = []string{"Волны", "Тишина", "Орбиты", "Пульс", "Дюны", "Звёзды"}

func fresh() State { return State{Speed: 2, Palette: 5, Custom: [2]int{0xa4aaff, 0x77edcc}} }
func readable(c rgb, light bool) rgb {
	l := c.r*.299 + c.g*.587 + c.b*.114
	if light && l > 100 {
		return c.mix(col(0), 1-100/l)
	}
	if !light && l < 151 {
		return c.mix(col(0xffffff), (151-l)/(255-l))
	}
	return c
}
func scene(kind int, mini bool) {
	phase := 0.
	if !mini {
		phase = tween(38, yes(hover == 7), 530)
	}
	switch kind {
	case 0:
		waves()
	case 2:
		for i := 0; i < 8; i++ {
			dc.Push()
			dc.Translate(576, 230)
			a := float64(i) / 7
			dc.Rotate(-.32 + .55*a + .06*phase)
			paint(base.mix(primary.mix(secondary, a), .23+.46*a))
			dc.SetLineWidth(1.2)
			dc.DrawEllipse(0, 0, 320-44*a, 53+29*a)
			dc.Stroke()
			if i%2 == 0 {
				v := .2 + float64(i)*.45 + .32*phase
				dc.DrawCircle((320-44*a)*math.Cos(v), (53+29*a)*math.Sin(v), 4)
				dc.Fill()
			}
			dc.Pop()
		}
	case 3:
		for j := 0; j < 93; j++ {
			x := float64(j)
			amp := 4 + 78*math.Pow(math.Abs(math.Sin(x*.077+phase*.6)), 3)*(.35+.65*math.Abs(math.Sin(x*.42)))
			paint(base.mix(primary.mix(secondary, x/92), .36+amp/139))
			dc.DrawRoundedRectangle(252+x*7, 230-amp, 4, 2*amp, 2)
			dc.Fill()
		}
	case 4:
		for j := 0; j < 19; j++ {
			a := float64(j) / 18
			paint(base.mix(secondary.mix(primary, a), .16+.56*a))
			dc.SetLineWidth(1.25)
			for k := 0; k <= 130; k++ {
				x := float64(k) / 130
				y := 175 + 111*a + (27*math.Sin(x*14+3*a+phase)+16*math.Cos(x*7-4*a)+6*math.Sin(x*22+phase))*math.Sin(x*math.Pi)
				if k == 0 {
					dc.MoveTo(246, y)
				} else {
					dc.LineTo(246+660*x, y)
				}
			}
			dc.Stroke()
		}
	case 5:
		for k := 1; k <= 175; k++ {
			x := float64(k*373%653) + 250
			y := float64((k*k*181+13*k)%211) + 125
			a := float64(k%17) / 17
			x += (x - 576) * phase * .012
			paint(base.mix(primary.mix(secondary, a), .17+.77*a))
			if k%16 == 0 {
				dc.SetLineWidth(1.6)
				dc.MoveTo(x-5, y)
				dc.LineTo(x+5, y)
				dc.MoveTo(x, y-5)
				dc.LineTo(x, y+5)
				dc.Stroke()
			}
			dc.DrawCircle(x, y, .6+a*1.35)
			dc.Fill()
		}
	}
}
func deviceColor(c rgb) color.RGBA {
	c = base.mix(c, fade)
	if bgr {
		c.r, c.b = c.b, c.r
	}
	return color.RGBA{uint8(c.r), uint8(c.g), uint8(c.b), 255}
}
func pane(x, y, w, h, r, c int) {
	a := gray(c)
	g := gg.NewLinearGradient(float64(x), float64(y)+shift, float64(x+w), float64(y+h)+shift)
	g.AddColorStop(0, deviceColor(a.mix(primary, .145)))
	g.AddColorStop(.4, deviceColor(a.mix(primary, .032)))
	g.AddColorStop(.88, deviceColor(a.mix(base, .46)))
	g.AddColorStop(1, deviceColor(a.mix(secondary, .075)))
	dc.DrawRoundedRectangle(float64(x), float64(y), float64(w), float64(h), float64(r))
	dc.SetFillStyle(g)
	dc.FillPreserve()
	edge := gg.NewLinearGradient(float64(x), 0, float64(x+w), 0)
	for i, f := range []float64{.63, .18, .04, .14, .42} {
		edge.AddColorStop(float64(i)/4, deviceColor(a.mix(primary, f)))
	}
	dc.SetStrokeStyle(edge)
	dc.SetLineWidth(1)
	dc.Stroke()
}

var backdrop [224 * 224 * 4]byte

func lens(h, press float64) {
	im := dc.Image().(*image.RGBA)
	cx, cy := 576, 230+int(math.Round(shift))
	for j := 0; j < 224; j++ {
		p := im.PixOffset(cx-112, cy-112+j)
		copy(backdrop[j*896:(j+1)*896], im.Pix[p:p+896])
	}
	rad := 95 + 5*h - 3*math.Sin(math.Pi*press)
	tint := deviceColor(primary.mix(secondary, .25))
	bgc := deviceColor(base)
	for y := -101; y <= 101; y++ {
		for x := -101; x <= 101; x++ {
			u, v := float64(x)/rad, float64(y)/rad
			d := u*u + v*v
			if d >= 1 {
				continue
			}
			z := math.Sqrt(1 - d)
			scale := .69 + .38*(1-z)
			q := ((112+int(float64(y)*scale))*224 + 112 + int(float64(x)*scale)) * 4
			pos := im.PixOffset(cx+x, cy+y)
			highlight := max(0., -.48*u-.82*v+.36*z)
			h2 := highlight * highlight
			h4 := h2 * h2
			b := max(0., .55*u+.83*v)
			b2 := b * b
			b4 := b2 * b2
			glint := .78*h4*h4*h4*h2*highlight + .48*b4*b4*b2
			d4 := d * d * d * d
			d8 := d4 * d4
			d16 := d8 * d8
			edge := d8 * d
			glint += .22*edge + .41*(d16*d16*d16*d4)
			f := .065 + .24*edge + .15*press + .04*h
			refract := .14 + .52*d
			if buttonCache.building && d > .119 && d < .94 {
				buttonCache.ray[(y+112)*224+x+112] = optics{uint16(q / 4), uint8(256 * refract * (1 - f) * (1 - min(1., glint)))}
			}
			for k, value := range [3]uint8{tint.R, tint.G, tint.B} {
				bg := float64([3]uint8{bgc.R, bgc.G, bgc.B}[k])
				a := bg + (float64(backdrop[q+k])-bg)*refract
				a += (float64(value) - a) * f
				im.Pix[pos+k] = uint8(a + (255-a)*min(1., glint*fade))
			}
		}
	}
	ring(576, 230, int(rad), soft, 1)
	ink(accent)
	dc.SetLineWidth(1.35)
	dc.DrawArc(576, 230, rad-2, 3.55, 4.81)
	dc.Stroke()
	ink(second)
	dc.DrawArc(576, 230, rad-2, .42, 1.21)
	dc.Stroke()
}
func appearance(st *State) {
	box(246, 149, 660, 148, 23, 29)
	label("Палитра", 266, 180, -17, bright, 170, 0)
	for k, v := range st.Custom {
		x := 576 + k*157
		surface(x, 159, 148, 32, 16, 45, 75+k)
		paint(col(v))
		dc.DrawCircle(float64(x+18), 175, 9)
		dc.Fill()
		label(fmt.Sprintf("#%06X", v), x+35, 180, -13, bright, 91, 0)
		chevron(x+130, 175, 1)
	}
	label("Свои цвета", 560, 180, 13, dim, 120, 1)
	for i, p := range palettes {
		x := 294 + 94*i
		r := 20 + int(3*hot(60+i))
		if i == st.Palette {
			ring(x, 228, 27, accent, 2)
		}
		paint(col(p.primary))
		dc.DrawCircle(float64(x), 228, float64(r))
		dc.Fill()
		paint(col(p.secondary))
		dc.DrawArc(float64(x), 228, float64(r), -.83, math.Pi-.83)
		dc.ClosePath()
		dc.Fill()
		if i == st.Palette {
			check := col(0x171717)
			if i == 6 {
				check = col(0xffffff)
				if col(p.primary).g > 140 {
					check = col(0x141414)
				}
			}
			lineRaw(check, 2.6, x-8, 228, x-2, 234, x+9, 222)
		}
		label(p.name, x, 279, 13, 213, 88, .5)
		hit(x-44, 198, 88, 92, 60+i)
	}
	box(246, 310, 660, 62, 20, 28)
	label("Режим", 266, 348, -16, bright, 180, 0)
	segment(581, 319, 309, 44, 23, 70, st.Options[4], choices[4])
	label("Фон", 248, 405, -17, bright, 100, 0)
	label("Скорость", 455, 405, 14, dim, 115, 1)
	segment(466, 379, 440, 40, 44, 55, st.Speed, rates)
	for i, name := range scenes {
		x := 246 + 111*i
		c := 42 + int(18*hot(90+i))
		if i == st.Options[5] {
			c = accent
		}
		box(x, 425, 105, 95, 16, c)
		box(x+2, 427, 101, 91, 14, 20)
		dc.Push()
		dc.Translate(float64(x+6)-246*.14, 459-230*.18)
		dc.Scale(.14, .18)
		scene(i, true)
		dc.Pop()
		dot(x+52, 459, 10, accent)
		label(name, x+52, 505, -13, 224, 98, .5)
		hit(x, 425, 105, 95, 90+i)
	}
	for i, title := range []string{"Liquid Glass", "Плавные переходы"} {
		x := 246 + i*337
		id := 77 - 3*i
		enabled := []bool{st.Glass, !st.Still}[i]
		surface(x, 538, 323, 66, 21, 28, id)
		label(title, x+19, 577, -16, bright, 209, 0)
		c := 70
		if enabled {
			c = accent
		}
		box(x+247, 555, 58, 32, 16, c)
		dot(x+263+int(tween(34+i, yes(enabled), 225)*26), 571, 11, onAccent)
	}
}
