package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"github.com/fogleman/gg"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"image"
	"image/png"
	"math"
	"os"
	"strings"
	"time"
)

const W = 940
const H = 640
const bg = 12
const card = 30
const bright = 246
const dim = 167

//go:embed mark.png
var logo []byte
var mark image.Image
var dc = gg.NewContext(W, H)
var fonts [2]*opentype.Font
var faces = map[int]font.Face{}
var page, offset, hover int
var busy bool
var busyLabel string

type area struct{ x, y, w, h, id int }

var hits []area

func initUI(normal, bold string) error {
	for i, path := range []string{normal, bold} {
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		fonts[i], e = opentype.Parse(b)
		if e != nil {
			return e
		}
	}
	var err error
	mark, err = png.Decode(bytes.NewReader(logo))
	return err
}
func box(x, y, w, h, r, c int) {
	if glass && w >= 300 && h >= 55 && r >= 15 && c < 70 {
		pane(x, y, w, h, r, c)
		return
	}
	ink(c)
	dc.DrawRoundedRectangle(float64(x), float64(y), float64(w), float64(h), float64(r))
	dc.Fill()
}
func dot(x, y, r, c int) { ink(c); dc.DrawCircle(float64(x), float64(y), float64(r)); dc.Fill() }
func line(c int, width float64, points ...int) {
	ink(c)
	dc.SetLineWidth(width)
	dc.MoveTo(float64(points[0]), float64(points[1]))
	for i := 2; i < len(points); i += 2 {
		dc.LineTo(float64(points[i]), float64(points[i+1]))
	}
	dc.Stroke()
}
func label(s string, x, y, size, c, max int, align float64) {
	k := size
	weight := 0
	if size < 0 {
		weight = 1
		size = -size
	}
	f := faces[k]
	if f == nil {
		f, _ = opentype.NewFace(fonts[weight], &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
		faces[k] = f
	}
	dc.SetFontFace(f)
	ink(c)
	rr := []rune(s)
	if len(rr) > 100 {
		s = string(rr[:100]) + "…"
		rr = rr[:100]
	}
	for len(rr) > 0 {
		w, _ := dc.MeasureString(s)
		if int(w) <= max {
			break
		}
		rr = rr[:len(rr)-1]
		s = string(rr) + "…"
	}
	dc.DrawStringAnchored(s, float64(x), float64(y), align, 0)
}
func hit(x, y, w, h, id int) {
	if !busy {
		hits = append(hits, area{x, y + int(shift), w, h, id})
	}
}
func at(x, y int) int {
	for _, a := range hits {
		if x >= a.x && x < a.x+a.w && y >= a.y && y < a.y+a.h {
			return a.id
		}
	}
	return 0
}
func button(s string, x, y, w, h, id int, light bool) {
	c, t := 42+int(21*hot(id)), bright
	if light {
		c, t = accent, onAccent
		y -= int(hot(id) * 2)
	}
	box(x, y, w, h, h/2, c)
	label(s, x+w/2, y+h/2+5, -14, t, w-12, .5)
	hit(x, y, w, h, id)
}
func chevron(x, y, d int) { line(190, 2, x-3*d, y-5, x+2*d, y, x-3*d, y+5) }

var lightMode bool
var capture int

func shortcut(value int) string {
	if value == 0 {
		return "Выкл."
	}
	prefix := "Ctrl + Alt + "
	if value > 26 {
		prefix = "Ctrl + Shift + "
	}
	return prefix + string(rune('A'+(value-1)%26))
}

var pages = []string{"Подключение", "Профили", "Серверы", "Логи", "Настройки"}
var choices = [][]string{{"Глобальный", "По правилам"}, {"System", "Mixed", "gVisor"}, {"Cloudflare", "Google", "Quad9"}, {"1500", "1400", "1280"}, {"Тёмная", "Светлая"}, {"Волны", "Минимализм"}}
var logs []string

func record(s string) {
	logs = append([]string{time.Now().Format("15:04:05") + "       " + s}, logs...)
	if len(logs) > 120 {
		logs = logs[:120]
	}
}
func ring(x, y, r, c int, width float64) {
	ink(c)
	dc.SetLineWidth(width)
	dc.DrawCircle(float64(x), float64(y), float64(r))
	dc.Stroke()
}
func glyph(k, x, y, c int) {
	dc.Push()
	defer dc.Pop()
	dc.Translate(float64(x), float64(y))
	dc.SetLineWidth(1.7)
	ink(c)
	switch k {
	case 0:
		dc.DrawArc(0, 1, 8, -.93, math.Pi+.93)
		dc.Stroke()
		line(c, 1.8, 0, -10, 0, 0)
	case 1:
		line(c, 1.6, -10, -4, 0, -9, 10, -4, 0, 1, -10, -4)
		for _, v := range []int{1, 6} {
			line(c, 1.6, -10, v, 0, v+5, 10, v)
		}
	case 2:
		for _, v := range []int{-9, 2} {
			dc.DrawRectangle(-10, float64(v), 20, 7)
			dc.Stroke()
			dot(-6, v+3, 1, c)
		}
	case 3:
		dc.DrawRoundedRectangle(-10, -8, 20, 16, 3)
		dc.Stroke()
		line(c, 1.5, -6, -3, -3, 0, -6, 3)
		line(c, 1.5, 0, 3, 5, 3)
	case 4:
		for i, v := range []int{-6, 0, 6} {
			u := 4
			if i == 1 {
				u = -4
			}
			line(c, 1.5, -9, v, u-2, v)
			line(c, 1.5, u+2, v, 9, v)
			ring(u, v, 2, c, 1.5)
		}
	case 5, 6:
		d := 1
		if k == 6 {
			d = -1
		}
		line(c, 2, 0, -8*d, 0, 8*d)
		line(c, 2, -6, 2*d, 0, 8*d, 6, 2*d)
	}
}
func surface(x, y, w, h, r, c, id int) {
	c += int(hot(id) * 14)
	box(x, y, w, h, r, c)
	if id != 0 {
		hit(x, y, w, h, id)
	}
}
func draw(p *Profile, running, active bool, elapsed time.Duration, mem, down, up float64, history [2][44]float64, notice string, st *State) {
	hits = hits[:0]
	charting = false
	frame(st)
	advance(st, now)
	defer reveal()
	ink(14)
	dc.Clear()
	box(0, 0, 212, H, 0, 21)
	line(42, 1, 212, 0, 212, H)
	dc.Push()
	dc.Translate(22, 25)
	dc.Scale(.46, .46)
	dc.DrawImage(mark, 0, 0)
	dc.Pop()
	label("Nivra", 77, 56, -27, bright, 116, 0)
	nav := tween(12, float64(page), 285)
	for i := range pages {
		box(14, 107+i*54, 184, 46, 16, 21+int(17*hot(10+i)))
	}
	box(14, 107+int(math.Round(nav*54)), 184, 46, 18, accent)
	for i, s := range pages {
		y := 107 + i*54
		c := 192
		if math.Abs(nav-float64(i)) < .46 {
			c = onAccent
		}
		glyph(i, 39, y+23, c)
		label(s, 61, y+28, -15, c, 132, 0)
		hit(14, y, 184, 46, 10+i)
	}
	if updates.available.Tag != "" {
		s := "Доступна " + updates.available.Tag
		if updates.pending {
			s = "Загрузка…"
		} else if updates.path != "" {
			s = "EXE загружен"
		}
		button(s, 14, 421, 184, 45, 34, true)
	}
	label("Nivra    "+version, 24, 517, -14, accent, 175, 0)
	line(49, 1, 24, 538, 187, 538)
	label("Mihomo   ·   1.19.35", 24, 572, -14, 205, 170, 0)
	ram := "ОЗУ     —"
	if mem > 0 {
		ram = fmt.Sprintf("ОЗУ     %.1f МиБ", mem)
	}
	label(ram, 24, 600, 13, dim, 172, 0)
	intro()
	label(pages[page], 246, 56, -27, bright, 300, 0)
	if page == 0 {
		segment(609, 23, 297, 46, 13, 20, 1-st.Options[0], []string{"По правилам", "Глобальный"})
		hero(st, running, active)
		hit(489, 143, 174, 174, 7)
		status, desc := "Отключено", "Нажмите для подключения"
		if p == nil {
			desc = "Добавьте профиль, чтобы выбрать сервер"
		}
		if running {
			status = "Подключение…"
			desc = "Запуск туннеля"
			if active {
				status = "Туннель активен"
				sec := int(elapsed.Seconds())
				desc = fmt.Sprintf("%02d:%02d:%02d", sec/3600, sec/60%60, sec%60)
			}
		}
		label(status, 576, 368, -25, bright, 540, .5)
		label(desc, 576, 395, 14, dim, 560, .5)
		for i, v := range []float64{down, up} {
			x := 246 + 337*i
			box(x, 426, 323, 94, 23, 28)
			chart := accent
			if i == 1 {
				chart = second
			}
			glyph(5+i, x+27, 453, chart)
			label([]string{"Загрузка", "Отдача"}[i], x+46, 458, 14, 190, 166, 0)
			label(fmt.Sprintf("%.2f", v), x+19, 499, -27, bright, 101, 0)
			label("Мбит/с", x+123, 497, 13, dim, 58, 0)
			cacheChart(i, false)
			drawChart(i, &history[i])
		}
		for i, title := range []string{"Профиль", "Сервер"} {
			x := 246 + i*337
			surface(x, 533, 323, 77, 22, 32, 11+i)
			glyph(i+1, x+31, 571, accent)
			label(title, x+58, 561, 13, dim, 216, 0)
			s := []string{"Добавить профиль", "Выбрать сервер"}[i]
			if p != nil {
				s = p.Title
				if i == 1 {
					s = fmt.Sprint(p.Nodes[p.Pick]["name"])
				}
			}
			label(s, x+58, 588, -17, bright, 220, 0)
			chevron(x+296, 571, 1)
		}
	} else if page == 4 {
		settings(st)
	} else {
		list(p, st)
	}
	dc.Pop()
	fade = 1
	shift = 0
	if busy {
		notice = "Загрузка профиля…"
		if busyLabel != "" {
			notice = busyLabel
		}
	}
	if notice != "" {
		label(notice, 576, 632, 13, 209, 692, .5)
	}
}
func waves() {
	phase := 0.
	if page == 0 {
		phase = tween(19, yes(hover == 7)*.54, 590)
	}
	for k := 0; k < 23; k++ {
		paint(base.mix(primary.mix(secondary, float64(k)/22), .15+.023*float64(k)))
		dc.SetLineWidth(.9)
		for j := 0; j <= 154; j++ {
			x := float64(j) / 154
			y := 230 + math.Sin(x*math.Pi*3.1+float64(k)*.056+phase)*53 + float64(k-11)*(3.6+2.7*math.Cos(x*math.Pi*4))
			if j == 0 {
				dc.MoveTo(246, y)
			} else {
				dc.LineTo(246+660*x, y)
			}
		}
		dc.Stroke()
	}
}
func list(p *Profile, st *State) {
	count := len(st.Profiles)
	if page == 3 {
		count = len(logs)
		button("Очистить", 771, 24, 135, 42, 30, false)
		label("События текущего сеанса", 246, 103, 15, dim, 600, 0)
	} else if page == 1 || p == nil {
		button("Из файла", 568, 24, 118, 42, 31, false)
		button("+   Из буфера обмена", 696, 24, 210, 42, 4, true)
		label("Подписки и конфигурации", 246, 105, 15, dim, 220, 0)
		if p != nil {
			button(pingButton(), 468, 80, 156, 36, 35, false)
		}
		if p != nil {
			if p.Source != "" {
				button("Обновить", 636, 80, 130, 36, 5, false)
			}
			button("Удалить", 778, 80, 128, 36, 6, false)
		}
	} else {
		count = len(p.Nodes)
		button(pingButton(), 418, 24, 166, 42, 35, false)
		if p.Source != "" {
			button("Обновить", 770, 80, 136, 36, 5, false)
		}
		button("Конфиг", 596, 24, 139, 42, 32, true)
		button("Все профили", 747, 24, 159, 42, 11, false)
		label(fmt.Sprintf("%s     /     Серверов: %d", p.Title, count), 246, 105, 15, dim, 510, 0)
	}
	if count == 0 {
		if page != 3 {
			glyph(1, 576, 254, 214)
			label("Добавьте первый профиль", 576, 312, -23, bright, 570, .5)
			label("Ссылка HTTPS, Clash YAML / JSON или список серверов", 576, 349, 15, dim, 595, .5)
			button("Из буфера обмена", 463, 384, 226, 48, 4, true)
		} else {
			label("Журнал пуст", 576, 320, 18, dim, 600, .5)
		}
		return
	}
	for i := offset; i < min(offset+6, count); i++ {
		y := 133 + (i-offset)*71
		if page == 3 {
			box(246, y, 660, 64, 16, 28)
			label(logs[i], 264, y+38, 15, 215, 624, 0)
			continue
		}
		var name, detail string
		var sel bool
		if page == 1 {
			it := st.Profiles[i]
			name = it.Title
			kind := "Конфигурация"
			if it.Source != "" {
				kind = "Подписка"
			}
			detail = fmt.Sprintf("%s     ·     Серверов: %d     ·     Правил: %d", kind, len(it.Nodes), len(it.Rules))
			sel = st.Active == i
		} else {
			n := p.Nodes[i]
			name = fmt.Sprint(n["name"])
			detail = strings.ToUpper(fmt.Sprint(n["type"])) + "     ·     " + fmt.Sprint(n["server"])
			sel = i == p.Pick
		}
		c := 29
		if sel {
			c = 48
		}
		surface(246, y, 660, 64, 17, c, 100+i)
		glyph(page, 278, y+32, 207)
		width := 535
		if page == 2 {
			width = 418
			label(pingLabel(p.Nodes[i]), 797, y+38, 14, accent, 108, .5)
		}
		label(name, 307, y+27, -16, bright, width, 0)
		label(detail, 307, y+49, 13, dim, width, 0)
		ring(871, y+32, 9, 175, 1.5)
		if sel {
			dot(871, y+32, 5, accent)
		}
	}
	if count > 6 {
		if offset > 0 {
			button("Назад", 246, 567, 110, 38, 2, false)
		}
		label(fmt.Sprintf("%d – %d  /  %d", offset+1, min(offset+6, count), count), 576, 592, 14, dim, 250, .5)
		if offset+6 < count {
			button("Далее", 796, 567, 110, 38, 3, false)
		}
	}
}

func power(h, press float64, running, active bool) {
	t := onAccent
	if running {
		t = accent
	}
	if glass {
		lens(h, press)
		t = accent
		if active {
			ring(576, 230, 106, accent, 2)
		}
	} else {
		dot(576, 230, 107, 14)
		ring(576, 230, 106, soft, 1.4)
		ring(576, 230, 95+int(5*h), soft, 2)
		if active {
			ring(576, 230, 95, accent, 2)
		}
		paint(primary.mix(base, .89*press))
		dc.DrawCircle(576, 230, 82+5*h-4*math.Sin(math.Pi*press))
		dc.Fill()
	}
	dc.Push()
	dc.Translate(576, 230)
	ink(t)
	dc.SetLineWidth(4.5)
	dc.DrawArc(0, 3, 25, -.94, math.Pi+.94)
	dc.Stroke()
	line(t, 4.5, 0, -29, 0, 1)
	dc.Pop()
}
