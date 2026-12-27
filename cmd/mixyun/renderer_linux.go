//go:build linux && !android

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// Redraw the whole window to guard against stale lyrics after a workspace
// switch. Leave renderer and DMA-BUF selection to MyGo so GTK can composite
// GPU frames without reading them back into system memory.
func init() {
	if !needsFullRedraw(os.LookupEnv, "/sys/class/drm") {
		return
	}
	debug := os.Getenv("GSK_DEBUG")
	if debug != "" {
		debug += ":"
	}
	os.Setenv("GSK_DEBUG", debug+"full-redraw")
}

func needsFullRedraw(lookup func(string) (string, bool), drm string) bool {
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
