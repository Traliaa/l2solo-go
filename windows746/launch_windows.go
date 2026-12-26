package main

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

func needsElevation(err error) bool { return errors.Is(err, syscall.Errno(740)) }

// SHELLEXECUTEINFOW uses natural pointer alignment on Windows x64.
type shellInfo struct {
	Size, Mask                        uint32
	Owner                             uintptr
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance, IDList, Class, ClassKey uintptr
	HotKey                            uint32
	Icon                              uintptr
	Process                           syscall.Handle
}

func shellStart(path, dir string) error {
	return shellExecute(path, dir, "runas")
}

func shellExecute(path, dir, verb string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := syscall.NewLazyDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 6)
	if int32(hr) < 0 {
		return fmt.Errorf("ошибка инициализации COM (0x%08x)", uint32(hr))
	}
	defer func() { _, _, _ = ole.NewProc("CoUninitialize").Call() }()
	// Keep the process handle, wait for launch and report errors in the launcher.
	info := shellInfo{Mask: 0x40 | 0x100 | 0x400, Show: 1}
	info.Size = uint32(unsafe.Sizeof(info))

	info.Parameters, _ = syscall.UTF16PtrFromString("-windowed")
	var err error
	if info.Verb, err = syscall.UTF16PtrFromString(verb); err != nil {
		return err
	}
	if info.File, err = syscall.UTF16PtrFromString(path); err != nil {
		return err
	}
	if info.Directory, err = syscall.UTF16PtrFromString(dir); err != nil {
		return err
	}
	ok, _, e := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(info)
	if ok == 0 {
		if errors.Is(e, syscall.Errno(1223)) {
			return errors.New("запуск игры отменён в окне Windows. Файлы сохранены")
		}
		return fmt.Errorf("не удалось запустить L2.exe в Windows: %w", e)
	}
	if info.Process == 0 {
		return errors.New("не получен дескриптор процесса игры")
	}
	defer func() { _ = syscall.CloseHandle(info.Process) }()
	// Keep the login relay running until the game exits.
	_, err = syscall.WaitForSingleObject(info.Process, syscall.INFINITE)
	if err != nil {
		return err
	}
	var exit uint32
	if err = syscall.GetExitCodeProcess(info.Process, &exit); err != nil {
		return err
	}
	if exit != 0 {
		return fmt.Errorf("игра завершилась с кодом %d", exit)
	}
	return nil
}
