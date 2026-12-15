package main

import (
	"fmt"
	w "github.com/lxn/win"
	"golang.org/x/sys/windows"
	"image"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var hwnd w.HWND
var fast bool
var sample time.Time

var dib = windows.NewLazySystemDLL("gdi32.dll").NewProc("SetDIBitsToDevice")
var globalSize = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalSize")

func str(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func clipboard() string {
	if !w.OpenClipboard(hwnd) {
		return ""
	}
	defer w.CloseClipboard()
	h := w.GetClipboardData(13)
	if h == 0 {
		return ""
	}
	n, _, _ := globalSize.Call(uintptr(h))
	if n < 2 || n > maxBytes*2+32 {
		return ""
	}
	ptr := w.GlobalLock(w.HGLOBAL(h))
	if ptr == nil {
		return ""
	}
	defer w.GlobalUnlock(w.HGLOBAL(h))
	return windows.UTF16ToString(unsafe.Slice((*uint16)(ptr), n/2))
}
func current() *Profile {
	if len(state.Profiles) == 0 {
		return nil
	}
	return &state.Profiles[state.Active]
}
func persist() {
	if save() != nil {
		notice = "Не удалось сохранить профили на диск"
	}
}

type result struct {
	p Profile
	e error
}

var results = make(chan result, 1)

func add(s string) {
	if s == "" {
		notice = "Сначала скопируйте ссылку или Clash YAML"
		return
	}
	busy = true
	go func() { p, e := fetch(s); results <- result{p, e}; w.PostMessage(hwnd, w.WM_APP+1, 0, 0) }()
}
func receive() {
	var r result
	select {
	case r = <-results:
	default:
		return
	}
	busy = false
	if r.e != nil {
		notice = r.e.Error()
		record(notice)
		return
	}
	p := r.p
	idx := len(state.Profiles)
	for i, old := range state.Profiles {
		if p.Source != "" && old.Source == p.Source {
			idx = i
			for j, n := range p.Nodes {
				if n["name"] == old.Nodes[old.Pick]["name"] {
					p.Pick = j
					break
				}
			}
			break
		}
	}
	if idx == len(state.Profiles) {
		state.Profiles = append(state.Profiles, p)
	} else {
		state.Profiles[idx] = p
	}
	state.Active = idx
	page = 2
	offset = p.Pick / 6 * 6
	notice = "Выберите сервер"
	if p.Skipped > 0 {
		notice = fmt.Sprintf("Добавлено серверов: %d. Пропущено: %d. Проверьте формат.", len(p.Nodes), p.Skipped)
		record(notice)
	}
	record("Профиль загружен")
	persist()
}

var user32 = windows.NewLazySystemDLL("user32.dll")

func bind(k int) bool {
	user32.NewProc("UnregisterHotKey").Call(uintptr(hwnd), uintptr(k))
	i := state.Options[k]
	if i == 0 {
		return true
	}
	mods := uintptr(0x4003)
	if i > 26 {
		mods = 0x4006
	}
	key := shortcut(i)
	ok, _, _ := user32.NewProc("RegisterHotKey").Call(uintptr(hwnd), uintptr(k), mods, uintptr(key[len(key)-1]))
	if ok == 0 {
		state.Options[k] = 0
		notice = "Сочетание занято. Выберите другое."
		record(notice)
		return false
	}
	return true
}
func choose() {
	buf := make([]uint16, 32768)
	filter := utf16.Encode([]rune("Clash YAML / JSON / TXT\x00*.yaml;*.yml;*.txt;*.json\x00Все файлы\x00*.*\x00\x00"))
	of := w.OPENFILENAME{HwndOwner: hwnd, LpstrFilter: &filter[0], LpstrFile: &buf[0], NMaxFile: uint32(len(buf)), Flags: 0x1000 | 0x800 | 8 | 4}
	of.LStructSize = uint32(unsafe.Sizeof(of))
	if !w.GetOpenFileName(&of) {
		return
	}
	f, e := os.Open(windows.UTF16ToString(buf))
	if e != nil {
		notice = "Не удалось открыть файл"
		return
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if e != nil || len(data) > maxBytes {
		notice = "Ошибка чтения или файл больше 2 МиБ"
		return
	}
	add(string(data))
}

var swatches [16]w.COLORREF

func swapRB(v int) int { return (v&255)<<16 | v&0xff00 | (v>>16)&255 }
func chooseAccent(k int) {
	for i, p := range palettes {
		swatches[2*i] = w.COLORREF(swapRB(p.primary))
		swatches[2*i+1] = w.COLORREF(swapRB(p.secondary))
	}
	dlg := w.CHOOSECOLOR{HwndOwner: hwnd, RgbResult: w.COLORREF(swapRB(state.Custom[k])), LpCustColors: &swatches, Flags: w.CC_RGBINIT | w.CC_FULLOPEN | w.CC_ANYCOLOR}
	dlg.LStructSize = uint32(unsafe.Sizeof(dlg))
	if w.ChooseColor(&dlg) {
		state.Custom[k] = swapRB(int(dlg.RgbResult))
		state.Palette = 6
		persist()
	}
}
func action(id int) {
	if busy || id == 0 {
		return
	}
	capture = 0
	p := current()
	notice = ""
	hover = 0
	switch {
	case id >= 15 && id <= 19 || id == 33 || id == 34:
		updateAction(id)
		return
	case id == 1 || id >= 10 && id <= 14:
		page = max(0, id-10)
		offset = 0
		if page == 1 {
			offset = state.Active / 6 * 6
		}
		if page == 2 && p != nil {
			offset = p.Pick / 6 * 6
		}
		return
	case id == 35:
		beginPing(p)
		return
	case id == 2:
		offset = max(0, offset-6)
		return
	case id == 3:
		count := len(state.Profiles)
		if page == 2 && p != nil {
			count = len(p.Nodes)
		}
		if page == 3 {
			count = len(logs)
		}
		if offset+6 < count {
			offset += 6
		}
		return
	case id == 30:
		logs = nil
		offset = 0
		return
	case id == 7:
		if proc != nil {
			stop()
			return
		}
		if p == nil {
			page = 1
			offset = 0
			return
		}
		checkSelected(true)
		return
	case id == 20 || id == 21:
		mode := 21 - id
		if mode == state.Options[0] {
			return
		}
		if proc != nil {
			notice = "Отключите туннель перед сменой режима"
			return
		}
		state.Options[0] = mode
		record("Режим · " + choices[0][mode])
		if mode == 1 {
			notice = "Локальные сети напрямую, затем правила профиля, остальное через сервер"
		}
		persist()
		return
	case id >= 50 && id <= 53:
		tab = id - 50
		return
	case id >= 55 && id <= 59:
		state.Speed = id - 55
		persist()
		return
	case id >= 60 && id < 60+len(palettes):
		state.Palette = id - 60
		persist()
		return
	case id == 75 || id == 76:
		chooseAccent(id - 75)
		return
	case id == 77:
		state.Glass = !state.Glass
		persist()
		return
	case id >= 90 && id < 90+len(scenes):
		state.Options[5] = id - 90
		persist()
		return
	case id >= 70 && id <= 71:
		state.Options[4+(id-70)/2] = id % 2
		persist()
		return
	case id == 74:
		state.Still = !state.Still
		persist()
		return
	case id >= 80 && id <= 88:
		if proc != nil {
			notice = "Сначала отключите туннель"
			return
		}
		state.Options[1+(id-80)/3] = (id - 80) % 3
		persist()
		return
	case id >= 41 && id <= 47:
		k := id - 40
		if k < 4 && proc != nil {
			notice = "Сначала отключите туннель"
			return
		}
		if k >= 6 {
			capture = k
			notice = "Ctrl + Alt или Ctrl + Shift и буква A–Z. Delete — отключить, Esc — отменить"
			return
		}
		state.Options[k] = (state.Options[k] + 1) % len(choices[k])
		persist()
		return
	}
	if proc != nil {
		notice = "Чтобы изменить профиль или сервер, отключите туннель"
		return
	}
	switch id {
	case 32:
		checkSelected(false)
	case 31:
		choose()
	case 4:
		add(clipboard())
	case 5:
		if p != nil && p.Source != "" {
			add(p.Source)
		}
	case 6:
		if p != nil && w.MessageBox(hwnd, str("Удалить выбранный профиль и его серверы?"), str("Nivra"), w.MB_YESNO|w.MB_ICONQUESTION) == w.IDYES {
			i := state.Active
			state.Profiles = append(state.Profiles[:i], state.Profiles[i+1:]...)
			state.Active = 0
			offset = 0
			persist()
			record("Профиль удалён")
		}
	default:
		idx := id - 100
		if idx < 0 {
			return
		}
		if page == 1 && idx < len(state.Profiles) {
			state.Active = idx
			page = 2
			offset = current().Pick / 6 * 6
			persist()
			record("Выбран профиль")
		} else if page == 2 && p != nil && idx < len(p.Nodes) {
			p.Pick = idx
			page = 0
			offset = 0
			persist()
			record("Выбран сервер")
		}
	}
}

var sceneRect = w.RECT{Left: motionLeft, Top: motionTop, Right: motionRight, Bottom: motionBottom}
var chartRect = w.RECT{Left: 430, Top: 444, Right: 896, Bottom: 499}
var bothRect = w.RECT{Left: motionLeft, Top: motionTop, Right: motionRight, Bottom: 499}
var cadence uint32

func ambientTimer(h w.HWND) {
	var ms uint32
	if !fast && !motionPaused && page == 0 {
		if charting || moving(&state) {
			ms = 40
		}
	}
	if cadence == ms {
		return
	}
	if ms == 0 {
		w.KillTimer(h, 3)
	} else {
		w.SetTimer(h, 3, ms, 0)
	}
	cadence = ms
}
func refresh(h w.HWND) { w.InvalidateRect(h, nil, false) }
func wnd(h w.HWND, msg uint32, a, b uintptr) uintptr {
	switch msg {
	case taskbar:
		installTray()
	case w.WM_CLOSE:
		if inTray {
			w.ShowWindow(h, w.SW_HIDE)
		} else {
			w.DestroyWindow(h)
		}
	case w.WM_APP + 4:
		switch uint32(b) {
		case w.WM_LBUTTONUP:
			showMain()
		case w.WM_RBUTTONUP:
			trayMenu()
		}
	case w.WM_PAINT:
		var ps w.PAINTSTRUCT
		out := w.BeginPaint(h, &ps)
		motionPaused = w.IsIconic(h) || !w.IsWindowVisible(h) || w.GetForegroundWindow() != h
		r := ps.RcPaint
		partial := !fast && !motionPaused && page == 0 && (r == sceneRect || r == chartRect || r == bothRect)
		if partial {
			if r != chartRect {
				drawMotion(&state, proc != nil, online)
			}
			if r != sceneRect {
				drawChartFrame(&history)
			}
		} else {
			draw(current(), proc != nil, online, time.Since(started), memory, down, up, history, notice, &state)
		}
		if motionPaused {
			animating = false
			charting = false
		}
		if animating && !fast {
			w.SetTimer(h, 2, 16, 0)
			fast = true
		} else if !animating && fast {
			w.KillTimer(h, 2)
			fast = false
		}
		ambientTimer(h)
		im := dc.Image().(*image.RGBA)
		bi := w.BITMAPINFOHEADER{BiSize: 40, BiWidth: W, BiHeight: -H, BiPlanes: 1, BiBitCount: 32}
		// A top-down DIB can start directly at the first changed row. The paint DC
		// also clips the copy horizontally to the dirty rectangle.
		y, rows := 0, H
		if partial {
			y = int(r.Top)
			rows = int(r.Bottom - r.Top)
			bi.BiHeight = -int32(rows)
		}
		dib.Call(uintptr(out), 0, uintptr(y), W, uintptr(rows), 0, 0, 0, uintptr(rows), uintptr(unsafe.Pointer(&im.Pix[y*im.Stride])), uintptr(unsafe.Pointer(&bi)), 0)
		w.EndPaint(h, &ps)
	case w.WM_ERASEBKGND:
		return 1
	case w.WM_ACTIVATE, w.WM_SHOWWINDOW, w.WM_SIZE:
		lastMotion = time.Time{}
		refresh(h)
		return w.DefWindowProc(h, msg, a, b)
	case w.WM_TIMER:
		if a == 5 {
			readPing()
			if w.IsWindowVisible(h) {
				refresh(h)
			}
			return 0
		}
		if a == 4 {
			if state.UpdateMode != 2 {
				requestUpdate(false)
				refresh(h)
			}
			return 0
		}
		if a == 3 {
			if fast || cadence == 0 {
				return 0
			}
			if w.IsIconic(h) || w.GetForegroundWindow() != h || !w.IsWindowVisible(h) {
				motionPaused = true
				lastMotion = time.Time{}
				ambientTimer(h)
				return 0
			}
			if moving(&state) && charting {
				w.InvalidateRect(h, &bothRect, false)
			} else if moving(&state) {
				w.InvalidateRect(h, &sceneRect, false)
			} else if charting {
				w.InvalidateRect(h, &chartRect, false)
			} else {
				ambientTimer(h)
			}
			return 0
		}
		if a == 1 {
			if proc == nil && (time.Since(sample) < 5*time.Second || w.IsIconic(h)) {
				return 0
			}
			before := int(memory*10 + .5)
			running := proc != nil
			sample = time.Now()
			tick()
			if !running && before == int(memory*10+.5) {
				return 0
			}
		} else if w.IsIconic(h) {
			w.KillTimer(h, 2)
			fast = false
			return 0
		}
		if !w.IsIconic(h) && w.IsWindowVisible(h) {
			refresh(h)
		}
	case w.WM_APP + 3:
		finishUpdate()
		refresh(h)
	case w.WM_APP + 2:
		finishCheck()
		refresh(h)
	case w.WM_APP + 1:
		receive()
		refresh(h)
	case w.WM_MOUSEMOVE:
		id := at(int(int16(b)), int(int16(b>>16)))
		if hover != id {
			hover = id
			refresh(h)
		}
		if id != 0 {
			w.SetCursor(w.LoadCursor(0, w.MAKEINTRESOURCE(32649)))
		}
	case w.WM_LBUTTONUP:
		action(at(int(int16(b)), int(int16(b>>16))))
		refresh(h)
	case w.WM_MOUSEWHEEL:
		if page != 0 {
			if int16(a>>16) > 0 {
				action(2)
			} else {
				action(3)
			}
			refresh(h)
		}
	case w.WM_KILLFOCUS:
		if capture != 0 {
			capture = 0
			notice = ""
			refresh(h)
		}
	case 0x0312:
		if capture != 0 {
			return 0
		}
		if a == 6 {
			action(7)
		} else if a == 7 {
			action(20 + state.Options[0])
		}
		refresh(h)
	case w.WM_KEYDOWN, w.WM_SYSKEYDOWN:
		if capture != 0 {
			k := capture
			v := 0
			if a == 27 {
				capture = 0
				notice = ""
				refresh(h)
				return 0
			}
			if a != w.VK_DELETE {
				if a < 'A' || a > 'Z' || w.GetKeyState(w.VK_CONTROL) >= 0 {
					return w.DefWindowProc(h, msg, a, b)
				}
				shift, alt := w.GetKeyState(w.VK_SHIFT) < 0, w.GetKeyState(w.VK_MENU) < 0
				if shift == alt {
					return 0
				}
				v = int(a-'A') + 1
				if shift {
					v += 26
				}
			}
			capture = 0
			notice = ""
			old := state.Options[k]
			state.Options[k] = v
			if !bind(k) {
				state.Options[k] = old
				bind(k)
			}
			persist()
			refresh(h)
			return 0
		}
		if msg == w.WM_SYSKEYDOWN {
			return w.DefWindowProc(h, msg, a, b)
		}
		if b&(1<<30) != 0 {
			return 0
		}
		if a == 27 {
			action(1)
		} else if a == 13 && page == 0 {
			action(7)
		} else if a == 'V' && w.GetKeyState(w.VK_CONTROL) < 0 {
			action(4)
		}
		refresh(h)
	case w.WM_DESTROY:
		if inTray {
			w.Shell_NotifyIcon(w.NIM_DELETE, &icon)
		}
		stop()
		w.PostQuitMessage(0)
	default:
		return w.DefWindowProc(h, msg, a, b)
	}
	return 0
}
func fail(s string) { w.MessageBox(0, str(s), str("Nivra"), w.MB_ICONERROR); os.Exit(1) }
func main() {
	runtime.LockOSThread()
	waitForRestart()
	bgr = true
	runtime.GOMAXPROCS(2)
	debug.SetMemoryLimit(12 << 20)
	debug.SetGCPercent(50)
	m, e := windows.CreateMutex(nil, false, str("Local\\NivraClient01"))
	if e != nil {
		fail("Nivra уже запущена или недоступна.")
	}
	defer func() {
		windows.CloseHandle(m)
		if restarting {
			restartApp()
		}
	}()
	if guard() != nil {
		fail("Не удалось создать группу процессов Windows. Запустите Nivra из Проводника.")
	}
	if load() != nil {
		fail("Не удалось открыть хранилище профилей в %LOCALAPPDATA%\\Nivra.")
	}
	fontdir := filepath.Join(os.Getenv("WINDIR"), "Fonts")
	if initUI(filepath.Join(fontdir, "segoeui.ttf"), filepath.Join(fontdir, "seguisb.ttf")) != nil {
		fail("Не найден шрифт Segoe UI.")
	}
	inst := w.GetModuleHandle(nil)
	class := str("NivraDesktop")
	wc := w.WNDCLASSEX{LpfnWndProc: syscall.NewCallback(wnd), HInstance: inst, LpszClassName: class, HIcon: w.LoadIcon(inst, w.MAKEINTRESOURCE(2)), HCursor: w.LoadCursor(0, w.MAKEINTRESOURCE(32512))}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	if w.RegisterClassEx(&wc) == 0 {
		fail("Ошибка регистрации окна")
	}
	style := uint32(w.WS_CAPTION | w.WS_SYSMENU | w.WS_MINIMIZEBOX)
	r := w.RECT{Right: W, Bottom: H}
	w.AdjustWindowRect(&r, style, false)
	width, height := r.Right-r.Left, r.Bottom-r.Top
	hwnd = w.CreateWindowEx(0, class, str("Nivra  "+version), style, (w.GetSystemMetrics(0)-width)/2, max(0, (w.GetSystemMetrics(1)-height)/2), width, height, 0, 0, inst, nil)
	if hwnd == 0 {
		fail("Ошибка создания окна")
	}
	dark := int32(1)
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(hwnd), 20, uintptr(unsafe.Pointer(&dark)), 4)
	record("Запуск Nivra " + version)
	bind(6)
	bind(7)
	tick()
	w.SetTimer(hwnd, 1, 1000, 0)
	installTray()
	w.ShowWindow(hwnd, w.SW_SHOW)
	w.SetTimer(hwnd, 4, 21600000, 0)
	if state.UpdateMode != 2 {
		requestUpdate(false)
	}
	var msg w.MSG
	for w.GetMessage(&msg, 0, 0, 0) > 0 {
		w.TranslateMessage(&msg)
		w.DispatchMessage(&msg)
	}
}
