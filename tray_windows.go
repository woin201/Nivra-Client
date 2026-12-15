package main

import (
	"context"
	"fmt"
	w "github.com/lxn/win"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var icon w.NOTIFYICONDATA
var inTray, restarting bool
var taskbar = w.RegisterWindowMessage(str("TaskbarCreated"))
var appendMenu = user32.NewProc("AppendMenuW")

func installTray() {
	icon = w.NOTIFYICONDATA{CbSize: uint32(unsafe.Sizeof(icon)), HWnd: hwnd, UID: 1, UFlags: w.NIF_MESSAGE | w.NIF_ICON | w.NIF_TIP, UCallbackMessage: w.WM_APP + 4, HIcon: w.LoadIcon(w.GetModuleHandle(nil), w.MAKEINTRESOURCE(2))}
	copy(icon.SzTip[:], syscall.StringToUTF16("Nivra  "+version))
	inTray = w.Shell_NotifyIcon(w.NIM_ADD, &icon)
	if !inTray {
		showMain()
	}
}
func showMain() { w.ShowWindow(hwnd, w.SW_RESTORE); w.SetForegroundWindow(hwnd); refresh(hwnd) }
func item(m w.HMENU, id uintptr, s string, flags uintptr) {
	s = strings.NewReplacer("&", "&&", "\x00", "", "\r", " ", "\n", " ", "\t", " ").Replace(s)
	r := []rune(s)
	if len(r) > 70 {
		s = string(r[:69]) + "…"
	}
	appendMenu.Call(uintptr(m), flags, id, uintptr(unsafe.Pointer(str(s))))
}
func menu(m w.HMENU, s string) w.HMENU {
	sub := w.CreatePopupMenu()
	item(m, uintptr(sub), s, 16)
	return sub
}
func checkedFlag(b bool) uintptr {
	if b {
		return 8
	}
	return 0
}
func trayMenu() {
	m := w.CreatePopupMenu()
	defer w.DestroyMenu(m)
	item(m, 1, "Показать окно", 0)
	p := current()
	toggle := "Подключиться"
	if proc != nil {
		toggle = "Отключиться"
	}
	item(m, 2, toggle, 0)
	modes := menu(m, "Режим · "+choices[0][state.Options[0]])
	for i, s := range choices[0] {
		item(modes, uintptr(10+i), s, checkedFlag(i == state.Options[0]))
	}
	if p != nil {
		ps := menu(m, "Профиль · "+p.Title)
		for i, it := range state.Profiles {
			item(ps, uintptr(2000+i), it.Title, checkedFlag(i == state.Active))
		}
		servers := menu(m, "Сервер · "+fmt.Sprint(p.Nodes[p.Pick]["name"]))
		group := servers
		for i, n := range p.Nodes {
			if len(p.Nodes) > 25 && i%25 == 0 {
				group = menu(servers, fmt.Sprintf("%d – %d", i+1, min(i+25, len(p.Nodes))))
			}
			item(group, uintptr(100+i), fmt.Sprint(n["name"])+"   "+pingLabel(n), checkedFlag(i == p.Pick))
		}
		if p.Source != "" {
			item(m, 3, "Обновить подписку", 0)
		}
		item(m, 4, pingButton(), 0)
	}
	item(m, 0, "", 0x800)
	item(m, 5, "Скрыть окно и оставить ядро", 0)
	item(m, 6, "Перезапустить Nivra", 0)
	item(m, 7, "Выйти и остановить ядро", 0)
	var pt w.POINT
	w.GetCursorPos(&pt)
	w.SetForegroundWindow(hwnd)
	id := int(w.TrackPopupMenu(m, 0x102, pt.X, pt.Y, 0, hwnd, nil))
	w.PostMessage(hwnd, 0, 0, 0)
	if id == 0 {
		return
	}
	defer refresh(hwnd)
	switch id {
	case 1:
		showMain()
		return
	case 5:
		w.ShowWindow(hwnd, w.SW_HIDE)
		return
	case 6, 7:
		restarting = id == 6
		w.DestroyWindow(hwnd)
		return
	}
	if busy {
		showMain()
		return
	}
	p = current()
	switch id {
	case 2:
		action(7)
		if p == nil {
			showMain()
		}
		return
	case 3:
		action(5)
		if proc != nil {
			showMain()
		}
		return
	case 4:
		action(35)
		return
	}
	active, mode := state.Active, state.Options[0]
	pick := -1
	switch {
	case id == 10 || id == 11:
		mode = id - 10
	case id >= 2000 && id-2000 < len(state.Profiles):
		active = id - 2000
	case id >= 100 && p != nil && id-100 < len(p.Nodes):
		pick = id - 100
	default:
		return
	}
	if active == state.Active && mode == state.Options[0] && (pick < 0 || pick == p.Pick) {
		return
	}
	reconnect := proc != nil
	if reconnect {
		stop()
	}
	state.Active = active
	state.Options[0] = mode
	if pick >= 0 {
		p.Pick = pick
	}
	offset = 0
	persist()
	if reconnect {
		checkSelected(true)
	}
}
func restartApp() {
	exe, e := os.Executable()
	if e == nil {
		e = exec.Command(exe, "--restart").Start()
	}
	if e != nil {
		w.MessageBox(0, str("Не удалось перезапустить Nivra"), str("Nivra"), w.MB_ICONERROR)
	}
}

var pingCancel context.CancelFunc
var readings chan reading

func beginPing(p *Profile) {
	if pinging {
		for k, v := range latency {
			if v == "…" {
				delete(latency, k)
			}
		}
		pingCancel()
		pinging = false
		readings = nil
		w.KillTimer(hwnd, 5)
		return
	}
	if p == nil {
		return
	}
	addresses := []string{}
	latency = map[string]string{}
	for _, n := range p.Nodes {
		a := endpoint(n)
		if !udpOnly(n) && latency[a] == "" {
			latency[a] = "…"
			addresses = append(addresses, a)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	pingCancel = cancel
	pinging = true
	readings = make(chan reading, 64)
	w.SetTimer(hwnd, 5, 150, 0)
	go probe(ctx, addresses, readings)
}
func readPing() {
	for {
		select {
		case r, ok := <-readings:
			if !ok {
				beginPing(nil)
				return
			}
			latency[r.key] = r.value
		default:
			return
		}
	}
}
func waitForRestart() {
	if len(os.Args) == 2 && os.Args[1] == "--restart" {
		time.Sleep(500 * time.Millisecond)
	}
}
