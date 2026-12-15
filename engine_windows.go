package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	w "github.com/lxn/win"
	"golang.org/x/sys/windows"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var dir = filepath.Join(os.Getenv("LOCALAPPDATA"), "Nivra")
var db = filepath.Join(dir, "profiles.dat")
var state = fresh()

func protect(b []byte, seal bool) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("empty")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var e error
	if seal {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if e != nil {
		return nil, e
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return bytes.Clone(unsafe.Slice(out.Data, out.Size)), nil
}
func save() error {
	b, e := json.Marshal(state)
	if e != nil {
		return e
	}
	b, e = protect(b, true)
	if e != nil {
		return e
	}
	if e = os.WriteFile(db+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(db+".tmp", db)
}
func load() error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	b, e := os.ReadFile(db)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	b, e = protect(b, false)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, &state)
}

var job windows.Handle

func guard() error {
	j, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return e
	}
	job = j
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, e = windows.SetInformationJobObject(j, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if e != nil {
		return e
	}
	return windows.AssignProcessToJobObject(j, windows.CurrentProcess())
}

var proc *exec.Cmd
var done chan error
var started, previous time.Time
var lastIn, lastOut uint64
var down, up float64
var online bool
var history [2][44]float64
var memory float64
var notice string

type validation struct {
	connect bool
	err     error
}

var checked = make(chan validation, 1)

func command(ctx context.Context, b []byte, check bool) (*exec.Cmd, error) {
	exe, e := os.Executable()
	if e != nil {
		return nil, errors.New("Не удалось определить путь к Nivra")
	}
	core := filepath.Join(filepath.Dir(exe), "mihomo.exe")
	f, e := os.Open(core)
	if e != nil {
		return nil, errors.New("Нет mihomo.exe рядом с Nivra.exe")
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil || fmt.Sprintf("%x", h.Sum(nil)) != "c9fd94ddd922bbf0151d046f3b3db4f4be02da9f8bfc32cf288acde0cd507f27" {
		return nil, errors.New("Не совпала контрольная сумма mihomo.exe")
	}
	args := []string{"-d", dir, "-f", "-"}
	if check {
		args = append(args, "-t")
	}
	cmd := exec.CommandContext(ctx, core, args...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(b)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if !strings.HasPrefix(strings.ToUpper(key), "CLASH_") {
			cmd.Env = append(cmd.Env, item)
		}
	}
	cmd.Env = append(cmd.Env, "GOMEMLIMIT=19MiB", "GOGC=45", "GOMAXPROCS=2")

	return cmd, nil
}
func validateConfig(b []byte) error {
	if len(b) == 0 {
		return unsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd, e := command(ctx, b, true)
	if e != nil {
		return e
	}
	out, e := cmd.CombinedOutput()
	if e == nil {
		return nil
	}
	if ctx.Err() != nil {
		return errors.New("Mihomo не завершил проверку за 8 секунд")
	}
	if _, ok := e.(*exec.ExitError); !ok {
		return errors.New("Не удалось запустить mihomo.exe для проверки")
	}
	return coreError(string(out))
}
func checkSelected(connect bool) {
	p := current()
	if p == nil || busy || proc != nil {
		return
	}
	data := build(p.Nodes[p.Pick], p.Rules, state.Options)
	busy = true
	busyLabel = "Mihomo проверяет конфигурацию…"
	go func() { checked <- validation{connect, validateConfig(data)}; w.PostMessage(hwnd, w.WM_APP+2, 0, 0) }()
}
func finishCheck() {
	var r validation
	select {
	case r = <-checked:
	default:
		return
	}
	busy = false
	busyLabel = ""
	if r.err != nil {
		notice = r.err.Error()
		record(notice)
		return
	}
	notice = "Конфигурация принята Mihomo. Доступность сервера не проверялась."
	record("Конфигурация принята Mihomo")
	if r.connect {
		notice = ""
		if e := start(current().Nodes[current().Pick]); e != nil {
			notice = e.Error()
			record(notice)
		}
	}
}
func start(n Node) error {
	if _, e := net.InterfaceByName("Nivra"); e == nil {
		return errors.New("Адаптер Nivra уже используется")
	}
	b := build(n, current().Rules, state.Options)
	if len(b) == 0 {
		return unsupported
	}
	cmd, e := command(context.Background(), b, false)
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return errors.New("Ошибка запуска mihomo.exe")
	}
	record("Запуск Mihomo · " + choices[0][state.Options[0]])
	proc = cmd
	started = time.Now()
	done = make(chan error, 1)
	go func(ch chan error) { ch <- cmd.Wait() }(done)
	return nil
}
func stop() {
	if proc != nil {
		record("Туннель отключён")
		_ = proc.Process.Kill()
		<-done
	}
	proc = nil
	online = false
	previous = time.Time{}
	down = 0
	up = 0
	history = [2][44]float64{}
}

var pm = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

func ram(h windows.Handle) float64 {
	var buf [10]uint64
	ok, _, _ := pm.Call(uintptr(h), uintptr(unsafe.Pointer(&buf)), unsafe.Sizeof(buf))
	if ok == 0 {
		return 0
	}
	return float64(buf[2]) / 1048576
}
func tick() {
	memory = ram(windows.CurrentProcess())
	if proc == nil {
		return
	}
	select {
	case <-done:
		proc = nil
		stop()
		notice = "Ядро остановилось. Проверьте сервер и TUN."
		record(notice)
		return
	default:
	}
	h, e := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(proc.Process.Pid))
	if e == nil {
		memory += ram(h)
		windows.CloseHandle(h)
	} else {
		memory = 0
	}
	i, e := net.InterfaceByName("Nivra")
	var row windows.MibIfRow2
	if e == nil {
		row.InterfaceIndex = uint32(i.Index)
		e = windows.GetIfEntry2Ex(0, &row)
	}
	if time.Since(started) < 400*time.Millisecond {
		return
	}
	if e != nil || row.OperStatus != 1 {
		if online || time.Since(started) > 18*time.Second {
			stop()
			notice = "Нет адаптера TUN. Проверьте права и драйвер."
			record(notice)
		}
		return
	}
	now := time.Now()
	if !online {
		record("Адаптер Nivra активен")
	}
	online = true
	if !previous.IsZero() && row.InOctets >= lastIn && row.OutOctets >= lastOut {
		dt := now.Sub(previous).Seconds()
		down = float64(row.InOctets-lastIn) * 8e-6 / dt
		up = float64(row.OutOctets-lastOut) * 8e-6 / dt
		for k, v := range []float64{down, up} {
			a := &history[k]
			copy(a[:], a[1:])
			a[len(a)-1] = v
		}
	}
	previous = now
	lastIn = row.InOctets
	lastOut = row.OutOctets
}
