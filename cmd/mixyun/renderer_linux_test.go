//go:build linux && !android

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWaylandMemoryTextures(t *testing.T) {
	drm := t.TempDir()
	env := map[string]string{"WAYLAND_DISPLAY": "wayland-1"}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	check := func(want bool) {
		t.Helper()
		if got := needsMemoryTextures(lookup, drm); got != want {
			t.Fatalf("%v: got %t, want %t", env, got, want)
		}
	}
	add := func(node, driver string) {
		t.Helper()
		dir := filepath.Join(drm, node, "device")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/sys/bus/pci/drivers/"+driver, filepath.Join(dir, "driver")); err != nil {
			t.Fatal(err)
		}
	}
	check(false)
	add("renderD128", "nvidia")
	check(true)
	for _, key := range []string{"GSK_RENDERER", "GDK_DISABLE", "GDK_DEBUG", "MYGO_GPU", "DRI_PRIME"} {
		env[key] = "override"
		check(false)
		delete(env, key)
	}
	env["GDK_BACKEND"] = "x11"
	check(false)
	env["GDK_BACKEND"] = "wayland"
	check(true)
	delete(env, "WAYLAND_DISPLAY")
	check(false)
	env["WAYLAND_DISPLAY"] = "wayland-1"
	add("renderD129", "amdgpu")
	check(false)
}
