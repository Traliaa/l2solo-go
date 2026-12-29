//go:build portal

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"local/solo746/bootstrap"
)

var edition string

func message(text string, flags uintptr) uintptr {
	title, _ := syscall.UTF16PtrFromString("L2Solo · " + edition)
	body, _ := syscall.UTF16PtrFromString(text)
	result, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), flags)
	return result
}

func runPortalLauncher() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	dest := filepath.Join(filepath.Dir(path), "L2Solo-"+edition)
	archive := map[string]string{"Interlude": "Interlude-C6.zip", "HighFive": "HighFive-5.zip"}[edition]
	if _, e := os.Lstat(dest); os.IsNotExist(e) {
		if message("Скачать клиент с l2.etk3.xyz и установить в новую папку?\n"+dest+"\n\nПотребуется место для архива и распакованного клиента.", 0x124) != 6 {
			return nil
		}
		if err = bootstrap.Install(archive, dest); err != nil {
			return err
		}
	}
	dir := filepath.Join(dest, "system")
	exe := filepath.Join(dir, "L2.exe")
	if message("Запустить "+exe+"?\nИгровой сервер L2Solo · "+gameIP+":2106\nНе вводите в игре пароль от сайта.", 0x124) != 6 {
		return nil
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:2106")
	if err != nil {
		return fmt.Errorf("порт 2106 занят. Закройте второй лаунчер: %w", err)
	}
	defer listener.Close()
	go serve(listener)
	err = shellExecute(exe, dir, "open")
	if needsElevation(err) && message("Клиент запросил права администратора. Продолжить только если доверяете файлу "+exe+"?", 0x124) == 6 {
		return shellStart(exe, dir)
	}
	return err
}
func main() {
	if err := runPortalLauncher(); err != nil {
		message(err.Error(), 0x10)
	}
}
