//go:build linux && !android

package main

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
)

// Prefer the desktop portal, including in a sandbox. Older desktops can
// expose the selected profile directly through power-profiles-daemon.
func systemPowerSaver() bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	const get = "org.freedesktop.DBus.Properties.Get"
	if c, err := dbus.SessionBus(); err == nil {
		o := c.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
		var v dbus.Variant
		if o.CallWithContext(ctx, get, dbus.FlagNoAutoStart, "org.freedesktop.portal.PowerProfileMonitor", "power-saver-enabled").Store(&v) == nil {
			return v.Value() == true
		}
	}
	if c, err := dbus.SystemBus(); err == nil {
		for _, p := range []struct {
			name string
			path dbus.ObjectPath
		}{
			{"org.freedesktop.UPower.PowerProfiles", "/org/freedesktop/UPower/PowerProfiles"},
			{"net.hadess.PowerProfiles", "/net/hadess/PowerProfiles"},
		} {
			var v dbus.Variant
			if c.Object(p.name, p.path).CallWithContext(ctx, get, dbus.FlagNoAutoStart, p.name, "ActiveProfile").Store(&v) == nil {
				return v.Value() == "power-saver"
			}
		}
	}
	return false
}
