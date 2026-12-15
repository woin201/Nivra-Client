package main

import (
	"image"
	"math"
	"time"
)

type rgb struct{ r, g, b float64 }

func col(hex int) rgb { return rgb{float64(hex >> 16), float64(hex >> 8 & 255), float64(hex & 255)} }
func (a rgb) mix(b rgb, f float64) rgb {
	return rgb{a.r + (b.r-a.r)*f, a.g + (b.g-a.g)*f, a.b + (b.b-a.b)*f}
}

type palette struct {
	name                     string
	primary, secondary, deep int
}

var palettes = []palette{
	{"Сирень", 0xc7afff, 0x83dcff, 0x6941b7},
	{"Лагуна", 0x6febcf, 0x95c1ff, 0x006854},
	{"Океан", 0x87caff, 0x94f1ff, 0x185ba1},
	{"Персик", 0xffaf8b, 0xffdb79, 0x9b421e},
	{"Роза", 0xffa5cf, 0xffb392, 0xa52b62},
	{"Моно", 0xf4f4f4, 0xbfbfbf, 0x232323},
	{"Своя", 0xa4aaff, 0x77edcc, 0x404040},
}

const accent = 300
const onAccent = 301
const second = 302
const soft = 303

var bgr, animating, still bool
var tab int
var clock = time.Now
var now time.Time
var fade, shift float64
var base, primary, secondary, contrast rgb

type transition struct {
	from, to float64
	start    time.Time
}

var motions = map[int]transition{}

func ease(t float64) float64 { t = min(1., max(0., t)); return 1 - (1-t)*(1-t)*(1-t) }
func tween(key int, to float64, ms int) float64 {
	v, ok := motions[key]
	if !ok || still {
		motions[key] = transition{to, to, now}
		return to
	}
	progress := ease(float64(now.Sub(v.start)) / float64(time.Millisecond*time.Duration(ms)))
	value := v.from + (v.to-v.from)*progress
	if v.to != to {
		v = transition{value, to, now}
		motions[key] = v
	}
	if math.Abs(value-to) > .0005 {
		animating = true
		return value
	}
	return to
}
func yes(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
func hot(id int) float64 { return tween(2000+id, yes(id != 0 && hover == id), 175) }
func tone(key int, c rgb) rgb {
	return rgb{tween(key, c.r, 300), tween(key+1, c.g, 300), tween(key+2, c.b, 300)}
}

var lastView = -1
var entered time.Time
var lum, black float64
var prior []byte
var revealAt time.Time

func reveal() {
	if prior == nil {
		return
	}
	t := ease(now.Sub(revealAt).Seconds() / .48)
	if t >= 1 || still {
		prior = nil
		return
	}
	animating = true
	pixels := dc.Image().(*image.RGBA).Pix
	for y := 0; y < H; y++ {
		x := min(W, max(0, int(t*(W+120))-y*120/H))
		copy(pixels[(y*W+x)*4:(y+1)*W*4], prior[(y*W+x)*4:(y+1)*W*4])
	}
}

func frame(st *State) {
	now = clock()
	animating = false
	still = st.Still
	fade = 1
	shift = 0
	view := page*1000000 + offset
	if page == 4 {
		view += tab
	}
	if view != lastView {
		if lastView >= 0 {
			entered = now
		}
		lastView = view
	}
	glass = st.Glass
	palettes[6] = palette{"Своя", st.Custom[0], st.Custom[1], st.Custom[0]}
	p := palettes[st.Palette]
	if lightMode != (st.Options[4] == 1) {
		if !still && len(motions) > 0 {
			prior = append(prior[:0], dc.Image().(*image.RGBA).Pix...)
			revealAt = now
		}
		for j := 1; j <= 9; j++ {
			delete(motions, j)
		}
	}
	lightMode = st.Options[4] == 1
	a, s := col(p.primary), col(p.secondary)
	fg := col(0x101010)
	if lightMode {
		a = col(p.deep)
		s = col(p.secondary).mix(a, .74)
		fg = col(0xffffff)
	}
	if st.Palette == 6 {
		a = readable(col(st.Custom[0]), lightMode)
		s = readable(col(st.Custom[1]), lightMode)
	}
	primary = tone(1, a)
	secondary = tone(4, s)
	contrast = tone(7, fg)
	lum = yes(lightMode)
	black = tween(39, yes(st.Palette == 5 && !lightMode), 300)
	base = gray(14)
}
func intro() {
	if !still {
		f := ease(now.Sub(entered).Seconds() / .29)
		fade = .28 + .72*f
		shift = (1 - f) * 19
		if f < 1 {
			animating = true
		}
	}
	dc.Push()
	dc.Translate(0, shift)
}
func gray(c int) rgb {
	n := float64(c)*(1-lum) + (255-float64(c))*lum
	tint := .024
	if c >= 20 && c < 60 {
		tint = .048
	}
	if c >= 60 && c < 150 {
		tint = .19
	}
	if c <= 59 {
		n = max(0., n-black*14)
		tint *= 1 - black
	}
	return rgb{n, n, n}.mix(primary, tint)
}
func paint(c rgb) {
	if fade < 1 {
		c = base.mix(c, fade)
	}
	if bgr {
		c.r, c.b = c.b, c.r
	}
	dc.SetRGB255(int(c.r+.5), int(c.g+.5), int(c.b+.5))
}
func ink(c int) {
	switch c {
	case accent:
		paint(primary)
	case second:
		paint(secondary)
	case onAccent:
		paint(contrast)
	case soft:
		paint(base.mix(primary, .19))
	default:
		paint(gray(c))
	}
}
func segment(x, y, width, height, key, id, selected int, items []string) {
	n := len(items)
	w := (width - 8) / n
	box(x, y, width, height, height/2, 36)
	pos := tween(key, float64(selected), 270)
	box(x+4+int(math.Round(float64(w)*pos)), y+4, w, height-8, (height-8)/2, accent)
	for i, s := range items {
		c := 170 + int(60*hot(id+i))
		if math.Abs(float64(i)-pos) < .5 {
			c = onAccent
		}
		label(s, x+4+w*i+w/2, y+height/2+5, -14, c, w-6, .5)
		hit(x+4+w*i, y, w, height, id+i)
	}
}
func settings(st *State) {
	segment(246, 83, 660, 49, 22, 50, tab, []string{"Оформление", "Подключение", "Клавиши", "Обновления"})
	if tab == 3 {
		renderUpdates(st)
	} else if tab == 0 {
		appearance(st)
	} else if tab == 1 {
		label("Mihomo   /   1.19.35", 248, 178, -18, accent, 440, 0)
		for i, s := range []string{"Стек TUN", "DNS через HTTPS", "MTU"} {
			y := 202 + i*111
			box(246, y, 660, 96, 23, 29)
			label(s, 267, y+43, -17, bright, 230, 0)
			label([]string{"Обработка трафика", "Служба разрешения имён", "Размер пакета в байтах"}[i], 267, y+67, 13, dim, 230, 0)
			segment(494, y+26, 396, 45, 25+i, 80+3*i, st.Options[i+1], choices[i+1])
		}
		label("Для изменения параметров отключите туннель.", 248, 560, 14, dim, 630, 0)
	} else {
		label("Сочетания Windows", 248, 178, -18, accent, 400, 0)
		for i, s := range []string{"Включить или отключить VPN", "Сменить режим маршрутизации"} {
			k := 6 + i
			y := 204 + i*114
			surface(246, y, 660, 98, 22, 29, 40+k)
			label(s, 267, y+56, -17, bright, 356, 0)
			v := shortcut(st.Options[k])
			if capture == k {
				v = "Нажмите клавиши…"
			}
			box(651, y+24, 233, 50, 16, soft)
			label(v, 767, y+55, -15, accent, 220, .5)
		}
		label("Нажмите на действие, затем Ctrl + Alt или Ctrl + Shift и букву A–Z.", 249, 482, 15, 210, 650, 0)
		label("Delete снимает назначение. Esc отменяет ввод.", 249, 512, 15, dim, 650, 0)
	}
}
func lineRaw(c rgb, width float64, points ...int) {
	paint(c)
	dc.SetLineWidth(width)
	dc.MoveTo(float64(points[0]), float64(points[1]))
	for i := 2; i < len(points); i += 2 {
		dc.LineTo(float64(points[i]), float64(points[i+1]))
	}
	dc.Stroke()
}
