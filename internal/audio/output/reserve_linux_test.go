//go:build linux && !android && (amd64 || arm64)

package output

import (
	"bufio"
	"errors"
	"os/exec"
	"syscall"
	"testing"

	"github.com/godbus/dbus/v5"
)

type testReservation struct {
	conn   *dbus.Conn
	name   string
	refuse bool
}

// Model a session manager that tries to reclaim the name immediately,
// even before its RequestRelease reply reaches the player.
func (r testReservation) RequestRelease(int32) (bool, *dbus.Error) {
	if r.refuse {
		return false, nil
	}
	if _, err := r.conn.ReleaseName(r.name); err != nil {
		return false, dbus.MakeFailedError(err)
	}
	if _, err := r.conn.RequestName(r.name, dbus.NameFlagDoNotQueue); err != nil {
		return false, dbus.MakeFailedError(err)
	}
	return true, nil
}

func TestUSBReservationHandoff(t *testing.T) {
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("requires dbus-daemon")
	}
	cmd := exec.Command(daemon, "--session", "--nofork", "--print-address=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatalf("missing private bus address: %v", scanner.Err())
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", scanner.Text())
	owner, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	const name = reserveInterface + ".Audio2"
	const path = dbus.ObjectPath("/org/freedesktop/ReserveDevice1/Audio2")
	if _, err := owner.RequestName(name, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	device := usbPCM{dir: "/proc/asound/card2/pcm0p"}
	for _, refuse := range []bool{true, false} {
		if err := owner.Export(testReservation{owner, name, refuse}, path, reserveInterface); err != nil {
			t.Fatal(err)
		}
		held, err := device.reserve()
		if refuse {
			if !errors.Is(err, syscall.EBUSY) || held != nil {
				t.Fatalf("refusal: %v, %v", held, err)
			}
			continue
		}
		if err != nil || held == nil {
			t.Fatalf("handoff: %v, %v", held, err)
		}
		defer held.conn.Close()
		var actual string
		if err := owner.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, name).Store(&actual); err != nil {
			t.Fatal(err)
		}
		if actual != held.conn.Names()[0] {
			t.Fatalf("unexpected card owner %s", actual)
		}
	}
}
