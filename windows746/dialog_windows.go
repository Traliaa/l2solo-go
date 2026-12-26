package main

import (
	"syscall"
	"unsafe"
)

func message(s string, flags uintptr) uintptr {
	t, _ := syscall.UTF16PtrFromString("Solo · Interlude 746 — l2.etk3.xyz")
	b, _ := syscall.UTF16PtrFromString(s)
	r, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(t)), flags)
	return r
}
func showError(s string) { message(s, 0x10) }
func ask(s string) bool  { return message(s, 0x124) == 6 }
