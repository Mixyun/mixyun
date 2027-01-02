//go:build linux && !android && (amd64 || arm64)

package output

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

const reserveInterface = "org.freedesktop.ReserveDevice1"

// The reservation lives on a private bus connection owned by the PCM.
// A competing player must wait for playback to stop.
type usbReservation struct{}

func (usbReservation) RequestRelease(int32) (bool, *dbus.Error) { return false, nil }

// A rate change closes and immediately reopens the PCM. Keep the bus name
// briefly across that gap so the session manager need not rebuild the card.
type cardReservation struct {
	id    string
	conn  *dbus.Conn
	timer *time.Timer
}

var reservationMu sync.Mutex
var pendingReservations = map[string]*cardReservation{}

func takeReservation(id string) *cardReservation {
	reservationMu.Lock()
	defer reservationMu.Unlock()
	r := pendingReservations[id]
	if r == nil {
		return nil
	}
	delete(pendingReservations, id)
	if !r.timer.Stop() || !r.conn.Connected() {
		return nil
	}
	return r
}

func (r *cardReservation) release() {
	reservationMu.Lock()
	defer reservationMu.Unlock()
	pendingReservations[r.id] = r
	r.timer = time.AfterFunc(350*time.Millisecond, func() {
		reservationMu.Lock()
		defer reservationMu.Unlock()
		if pendingReservations[r.id] == r {
			delete(pendingReservations, r.id)
		}
		r.conn.Close()
	})
}

// Reserve the card before opening it, including when the sound server is
// idle. Otherwise a monitor or a notification can keep trying to reopen it.
// On ALSA-only systems the kernel itself arbitrates PCM access.
func (d usbPCM) reserve() (*cardReservation, error) {
	key := d.dir + ":" + d.ID
	if held := takeReservation(key); held != nil {
		return held, nil
	}
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return nil, nil
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, nil
	}
	card := strings.TrimPrefix(filepath.Base(filepath.Dir(d.dir)), "card")
	name := reserveInterface + ".Audio" + card
	path := dbus.ObjectPath("/org/freedesktop/ReserveDevice1/Audio" + card)
	if err := conn.Export(usbReservation{}, path, reserveInterface); err != nil {
		conn.Close()
		return nil, err
	}
	_, err = prop.Export(conn, path, prop.Map{reserveInterface: {
		"ApplicationName":       {Value: "MixYun"},
		"ApplicationDeviceName": {Value: d.Name},
		"Priority":              {Value: int32(0)},
	}})
	if err != nil {
		conn.Close()
		return nil, err
	}
	if err := claimUSB(conn, name, path); err != nil {
		conn.Close()
		return nil, fmt.Errorf("USB %s: %w", d.Name, err)
	}
	return &cardReservation{id: key, conn: conn}, nil
}

func claimUSB(conn *dbus.Conn, name string, path dbus.ObjectPath) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	bus := conn.BusObject()
	const flags = uint32(dbus.NameFlagDoNotQueue)
	for attempt := 0; attempt < 2; attempt++ {
		var reply uint32
		if err := bus.CallWithContext(ctx, "org.freedesktop.DBus.RequestName", 0, name, flags).Store(&reply); err != nil {
			return err
		}
		if dbus.RequestNameReply(reply) == dbus.RequestNameReplyPrimaryOwner {
			return nil
		}
		if attempt != 0 {
			break
		}
		var released bool
		owner := conn.Object(name, path)
		if err := owner.CallWithContext(ctx, reserveInterface+".RequestRelease", dbus.FlagNoAutoStart, int32(0)).Store(&released); err != nil || !released {
			break
		}
	}
	return syscall.EBUSY
}
