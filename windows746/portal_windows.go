//go:build portal

package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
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

// OPENFILENAMEW, Windows x64.
type openFile struct {
	size                           uint32
	owner, instance                uintptr
	filter, custom                 *uint16
	maxCustom, index               uint32
	file                           *uint16
	maxFile                        uint32
	fileTitle                      *uint16
	maxTitle                       uint32
	initial, title                 *uint16
	flags                          uint32
	offset, extension              uint16
	defExt                         *uint16
	data, hook, template, reserved uintptr
	reserved2, flagsEx             uint32
}

func clientNames() []string {
	if edition == "HighFive" {
		return []string{"L2.exe", "L2.bin"}
	}
	return []string{"L2.exe"}
}
func clientHint() string { return "system\\" + strings.Join(clientNames(), " или system\\") }

func hasClient(dir string) bool {
	for _, name := range clientNames() {
		if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func selectClient() (string, error) {
	file := make([]uint16, 32768)
	pattern := strings.Join(clientNames(), ";")
	filter := utf16.Encode([]rune("Lineage II (" + pattern + ")\x00" + pattern + "\x00\x00"))
	title, _ := syscall.UTF16PtrFromString("L2Solo · " + edition + " — выберите " + clientHint())
	dlg := openFile{file: &file[0], maxFile: uint32(len(file)), filter: &filter[0], title: title, flags: 0x1000 | 0x800 | 0x8 | 0x80000 | 0x4}
	dlg.size = uint32(unsafe.Sizeof(dlg))
	dll := syscall.NewLazyDLL("comdlg32.dll")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ok, _, _ := dll.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&dlg)))
	runtime.KeepAlive(dlg)
	if ok == 0 {
		code, _, _ := dll.NewProc("CommDlgExtendedError").Call()
		if code != 0 {
			return "", fmt.Errorf("ошибка выбора клиента Windows: %x", code)
		}
		return "", nil
	}
	path := syscall.UTF16ToString(file)
	dir := filepath.Dir(path)
	if strings.EqualFold(filepath.Base(dir), "system") {
		for _, name := range clientNames() {
			if strings.EqualFold(filepath.Base(path), name) {
				return filepath.Dir(dir), nil
			}
		}
	}
	return "", fmt.Errorf("выберите %s", clientHint())
}

func clientRoot(base string) (string, error) {
	dest := filepath.Join(base, "L2Solo-"+edition)
	for _, dir := range []string{base, dest} {
		if hasClient(filepath.Join(dir, "system")) {
			return dir, nil
		}
	}
	if strings.EqualFold(filepath.Base(base), "system") {
		if hasClient(base) {
			return filepath.Dir(base), nil
		}
	}
	switch message("У вас уже установлен клиент "+edition+"?\n\nДа — выбрать "+clientHint()+".\nНет — скачать клиент в новую папку:\n"+dest+"\nОтмена — выйти.", 0x23) {
	case 6:
		return selectClient()
	case 7:
		archive := map[string]string{"Interlude": "Interlude-C6.zip", "HighFive": "HighFive-5.zip"}[edition]
		return dest, bootstrap.Install(archive, dest)
	}
	return "", nil
}
func runPortalLauncher() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	dest, err := clientRoot(filepath.Dir(path))
	if err != nil || dest == "" {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:2106")
	if err != nil {
		return fmt.Errorf("порт 2106 занят. Закройте второй лаунчер: %w", err)
	}
	defer listener.Close()
	fmt.Println("L2Solo ·", edition, "— проверка клиента", dest)
	plan, err := bootstrap.Check(dest, edition)
	if err == nil && plan.Count() > 0 {
		if message(fmt.Sprintf("Обновить файлы (%d) в папке %s?\n\nЗакройте игру. Оригиналы будут сохранены в L2Solo-backup рядом с папкой system.", plan.Count(), dest), 0x124) != 6 {
			return nil
		}
		var backup string
		backup, err = plan.Apply()
		if err == nil {
			fmt.Println("Резервная копия:", backup)
		}
	}
	prompt := "Запустить игру?\n"
	if errors.Is(err, bootstrap.ErrUnavailable) {
		fmt.Println(err)
		prompt = "Сайт обновлений недоступен. Запускать игру стоит только из доверенной папки.\n\nЗапустить игру без проверки файлов и обновления?\n"
	} else if err != nil {
		return err
	}
	dir := filepath.Join(dest, "system")
	exe := filepath.Join(dir, "L2.exe")
	info, err := os.Lstat(exe)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("неверный файл L2.exe")
	}
	if message(prompt+exe+"\nИгровой сервер L2Solo · "+gameIP+":2106\nНе вводите в игре пароль от сайта.", 0x124) != 6 {
		return nil
	}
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
