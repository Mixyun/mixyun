//go:build linux && !android

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// On NVIDIA-only Wayland desktops, importing DMA-BUF textures can leave
// a blank window or stale lyric rectangles after a workspace switch. Let
// MyGo keep Vulkan and have GTK composite complete frames from memory.
func init() {
	if !needsMemoryTextures(os.LookupEnv, "/sys/class/drm") {
		return
	}
	os.Setenv("GSK_RENDERER", "cairo")
	os.Setenv("GDK_DISABLE", "dmabuf")
	debug := os.Getenv("GSK_DEBUG")
	if debug != "" {
		debug += ":"
	}
	os.Setenv("GSK_DEBUG", debug+"full-redraw")
}

func needsMemoryTextures(lookup func(string) (string, bool), drm string) bool {
	if display, _ := lookup("WAYLAND_DISPLAY"); display == "" {
		return false
	}
	if backend, _ := lookup("GDK_BACKEND"); backend != "" && backend != "wayland" {
		return false
	}
	// Leave explicit renderer and device selections alone.
	for _, name := range []string{
		"MYGO_GPU", "GSK_RENDERER", "GDK_DISABLE", "GDK_DEBUG",
		"DRI_PRIME", "LIBGL_ALWAYS_SOFTWARE", "GALLIUM_DRIVER", "MESA_LOADER_DRIVER_OVERRIDE",
		"__EGL_VENDOR_LIBRARY_FILENAMES", "__EGL_VENDOR_LIBRARY_DIRS",
	} {
		if _, ok := lookup(name); ok {
			return false
		}
	}
	entries, err := os.ReadDir(drm)
	if err != nil {
		return false
	}
	found := false
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "renderD") {
			continue
		}
		driver, err := os.Readlink(filepath.Join(drm, entry.Name(), "device", "driver"))
		if err != nil || filepath.Base(driver) != "nvidia" {
			return false
		}
		found = true
	}
	return found
}
