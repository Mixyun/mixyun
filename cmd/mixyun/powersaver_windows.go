package main

import (
	"syscall"
	"unsafe"
)

var getSystemPowerStatus = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

func systemPowerSaver() bool {
	var status struct {
		ac, battery, percent, flags uint8
		remaining, lifetime         uint32
	}
	ok, _, _ := getSystemPowerStatus.Call(uintptr(unsafe.Pointer(&status)))
	return ok != 0 && status.flags&1 != 0
}
