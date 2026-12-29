//go:build windows && (amd64 || arm64)

package output

import (
	"context"
	"syscall"
	"unsafe"
)

// WASAPI render sessions only. Do not open an audio client or loopback.
var (
	iidSessionManager2 = guid{0x77aa99a0, 0x1bd6, 0x484f, [8]byte{0x8b, 0xc7, 0x2c, 0x65, 0x4c, 0x9a, 0x9b, 0x6f}}
	iidSessionControl2 = guid{0xbfb7ff88, 0x7239, 0x4fc9, [8]byte{0x8f, 0xa2, 0x07, 0xc9, 0x50, 0xbe, 0x9c, 0x6d}}
	iidSimpleVolume    = guid{0x87ce5498, 0x68d6, 0x44e5, [8]byte{0x92, 0x15, 0x6d, 0xa4, 0x7e, 0xf8, 0x83, 0xd8}}
)

type sessionManager struct {
	vtbl *struct {
		iUnknownVtbl
		getControl, getVolume, getEnumerator uintptr
	}
}
type sessionEnumerator struct {
	vtbl *struct {
		iUnknownVtbl
		getCount, getSession uintptr
	}
}
type sessionControl struct {
	vtbl *struct {
		iUnknownVtbl
		getState, getName, setName, getIcon, setIcon, getGroup, setGroup, register, unregister uintptr
		getID, getInstanceID, getPID                                                           uintptr // IAudioSessionControl2
	}
}
type simpleVolume struct {
	vtbl *struct {
		iUnknownVtbl
		setVolume, getVolume, setMute, getMute uintptr
	}
}

func (monitor ActivityMonitor) watchActivity(ctx context.Context, report func(bool, bool)) {
	pollActivity(ctx, report, monitor.sessionActivity)
}

func (monitor ActivityMonitor) sessionActivity() (bool, bool) {
	active, known := false, true
	err := withCOM(func(e *iMMDeviceEnumerator) error {
		devices, err := e.renderDevices()
		if err != nil {
			return err
		}
		defer devices.release()
		n, err := devices.count()
		if err != nil {
			return err
		}
		for i := range n {
			d, err := devices.item(i)
			if err != nil {
				known = false
				continue
			}
			busy, ok := d.sessionsActive(monitor)
			d.release()
			if busy {
				active = true
				return nil
			}
			known = known && ok
		}
		return nil
	})
	return active, err == nil && (active || known)
}

func (d *iMMDevice) sessionsActive(monitor ActivityMonitor) (bool, bool) {
	var m *sessionManager
	r, _, _ := syscall.SyscallN(d.vtbl.activate, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&iidSessionManager2)), clsctxAll, 0, uintptr(unsafe.Pointer(&m)))
	if check(r) != nil {
		return false, false
	}
	defer release(unsafe.Pointer(m), &m.vtbl.iUnknownVtbl)
	var e *sessionEnumerator
	r, _, _ = syscall.SyscallN(m.vtbl.getEnumerator, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&e)))
	if check(r) != nil {
		return false, false
	}
	defer release(unsafe.Pointer(e), &e.vtbl.iUnknownVtbl)
	var n uint32
	r, _, _ = syscall.SyscallN(e.vtbl.getCount, uintptr(unsafe.Pointer(e)), uintptr(unsafe.Pointer(&n)))
	if check(r) != nil {
		return false, false
	}
	known := true
	for i := range n {
		var s *sessionControl
		r, _, _ = syscall.SyscallN(e.vtbl.getSession, uintptr(unsafe.Pointer(e)), uintptr(i), uintptr(unsafe.Pointer(&s)))
		if check(r) != nil {
			known = false
			continue
		}
		busy, ok := s.otherOutput(monitor)
		release(unsafe.Pointer(s), &s.vtbl.iUnknownVtbl)
		if busy {
			return true, true
		}
		known = known && ok
	}
	return false, known
}

func (s *sessionControl) otherOutput(monitor ActivityMonitor) (bool, bool) {
	var state uint32
	r, _, _ := syscall.SyscallN(s.vtbl.getState, uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&state)))
	if check(r) != nil || state != 1 { // AudioSessionStateActive
		return false, check(r) == nil
	}
	var control *sessionControl
	r, _, _ = syscall.SyscallN(s.vtbl.queryInterface, uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&iidSessionControl2)), uintptr(unsafe.Pointer(&control)))
	if check(r) != nil {
		return false, false
	}
	defer release(unsafe.Pointer(control), &control.vtbl.iUnknownVtbl)
	var pid uint32
	r, _, _ = syscall.SyscallN(control.vtbl.getPID, uintptr(unsafe.Pointer(control)), uintptr(unsafe.Pointer(&pid)))
	if check(r) != nil {
		return false, false
	}
	if monitor.own(pid) {
		return false, true
	}
	var volume *simpleVolume
	r, _, _ = syscall.SyscallN(s.vtbl.queryInterface, uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&iidSimpleVolume)), uintptr(unsafe.Pointer(&volume)))
	if check(r) == nil {
		defer release(unsafe.Pointer(volume), &volume.vtbl.iUnknownVtbl)
		var mute int32
		var level float32
		r, _, _ = syscall.SyscallN(volume.vtbl.getMute, uintptr(unsafe.Pointer(volume)), uintptr(unsafe.Pointer(&mute)))
		if check(r) == nil && mute != 0 {
			return false, true
		}
		r, _, _ = syscall.SyscallN(volume.vtbl.getVolume, uintptr(unsafe.Pointer(volume)), uintptr(unsafe.Pointer(&level)))
		if check(r) == nil && level == 0 {
			return false, true
		}
	}
	return true, true
}
