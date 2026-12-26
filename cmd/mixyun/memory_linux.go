//go:build linux && !android && (amd64 || arm64)

package main

import "github.com/ebitengine/purego"

// GTK and the graphics driver use native allocations beyond the Go heap.
// Ask glibc to return unused pages when hiding or after a burst. Other allocators
// may have no such operation; keep the default no-op there.
func init() {
	trimNativeHeap = func() {
		addr, err := purego.Dlsym(purego.RTLD_DEFAULT, "malloc_trim")
		if err != nil {
			return
		}
		var trim func(uintptr) int32
		purego.RegisterFunc(&trim, addr)
		trim(0)
	}
}
