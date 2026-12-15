package main

import (
	"fmt"
	w "github.com/lxn/win"
	"os/exec"
)

var updateResults = make(chan updateState, 1)

func requestUpdate(download bool) {
	if updates.pending {
		return
	}
	u := updates.available
	if download && u.Tag == "" {
		return
	}
	updates.pending = true
	updates.message = "Проверка GitHub Releases…"
	if download {
		updates.message = "Загружается " + u.Tag + " с GitHub…"
	}
	go func() {
		r := updateState{available: u}
		var e error
		if download {
			r.path, e = saveRelease(updateClient(true), dir, u)
			r.message = "Файл " + u.Tag + " загружен. SHA-256 совпадает."
		} else {
			r.available, e = checkLatest(updateClient(false))
			if r.available.Tag != "" {
				r.message = fmt.Sprintf("Доступна Nivra %s  ·  %.1f МБ", r.available.Tag, float64(r.available.File.Size)/1e6)
			} else {
				r.message = "Установлена последняя стабильная версия."
			}
		}
		if e != nil {
			r.message = e.Error()
		}
		updateResults <- r
		w.PostMessage(hwnd, w.WM_APP+3, 0, 0)
	}()
}
func finishUpdate() {
	select {
	case r := <-updateResults:
		prev := updates
		updates = r
		if r.available.Tag == "" {
			return
		}
		if prev.path != "" && r.available == prev.available && r.path == "" {
			updates.path = prev.path
			updates.message = "Обновление уже загружено."
			return
		}
		record(r.message)
		if r.available != prev.available && state.UpdateMode == 1 {
			requestUpdate(true)
		}
	default:
	}
}
func updateAction(id int) {
	switch id {
	case 15:
		requestUpdate(false)
	case 16, 17, 18:
		state.UpdateMode = id - 16
		persist()
		if id == 17 && updates.available.Tag != "" && updates.path == "" {
			requestUpdate(true)
		} else if id != 18 && updates.available.Tag == "" {
			requestUpdate(false)
		}
	case 19:
		w.ShellExecute(hwnd, str("open"), str(releasesURL), nil, nil, w.SW_SHOW)
	case 33:
		if updates.path == "" {
			requestUpdate(true)
		} else {
			if !sameFile(updates.path, updates.available.File) {
				updates.path = ""
				updates.message = "Файл изменён. Скачайте его снова."
				return
			}
			if w.MessageBox(hwnd, str("Отключить VPN, закрыть Nivra и запустить установщик?"), str("Обновление"), w.MB_YESNO|w.MB_ICONQUESTION) == w.IDYES {
				if exec.Command(updates.path).Start() == nil {
					w.DestroyWindow(hwnd)
				} else {
					updates.message = "Ошибка запуска установщика"
				}
			}
		}
	case 34:
		page = 4
		tab = 3
		offset = 0
	}
}
