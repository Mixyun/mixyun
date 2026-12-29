//go:build darwin && !ios && (amd64 || arm64)

package output

import (
	"context"
	"unsafe"
)

// Core Audio process objects (macOS 14.2+). The running-output flag
// excludes input-only processes. No process tap or capture permission.
const kAudioProcessPropertyIsRunningOutput = 0x7069726f // 'piro'

func (m ActivityMonitor) watchActivity(ctx context.Context, report func(bool, bool)) {
	if loadAudioToolbox() != nil || !coreAudio {
		return
	}
	pollActivity(ctx, report, m.processActivity)
}

func (m ActivityMonitor) processActivity() (bool, bool) {
	addr := audioObjectPropertyAddress{kAudioHardwarePropertyProcessObjectList, kAudioObjectPropertyScopeGlobal, 0}
	var size uint32
	if audioObjectGetPropertyDataSize(kAudioObjectSystemObject, &addr, 0, nil, &size) != 0 {
		return false, false
	}
	if size == 0 {
		return false, true
	}
	ids := make([]uint32, size/4)
	if len(ids) == 0 || audioObjectGetPropertyData(kAudioObjectSystemObject, &addr, 0, nil, &size, unsafe.Pointer(&ids[0])) != 0 || int(size/4) > len(ids) {
		return false, false
	}
	known := true
	for _, id := range ids[:size/4] {
		read := func(selector uint32) (uint32, bool) {
			addr.selector = selector
			var value uint32
			n := uint32(4)
			ok := audioObjectGetPropertyData(id, &addr, 0, nil, &n, unsafe.Pointer(&value)) == 0
			return value, ok
		}
		running, ok := read(kAudioProcessPropertyIsRunningOutput)
		if !ok {
			known = false
			continue
		}
		if running == 0 {
			continue
		}
		pid, ok := read(kAudioProcessPropertyPID)
		if !ok {
			known = false
			continue
		}
		if !m.own(pid) {
			return true, true
		}
	}
	return false, known
}
