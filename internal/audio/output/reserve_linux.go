//go:build linux && !android && (amd64 || arm64)

package output

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	id       string
	conn     *dbus.Conn
	timer    *time.Timer
	released time.Time
}

var reservationMu sync.Mutex
var pendingReservations = map[string]*cardReservation{}

// WirePlumber needs to finish probing the card before another release
// request. Only a reopen immediately after returning the card waits.
const cardSettle = 500 * time.Millisecond

func takeReservation(id string) *cardReservation {
	reservationMu.Lock()
	r := pendingReservations[id]
	if r == nil {
		reservationMu.Unlock()
		return nil
	}
	if r.released.IsZero() {
		delete(pendingReservations, id)
		r.timer.Stop()
		reservationMu.Unlock()
		if r.conn.Connected() {
			// A timer already waiting on reservationMu must only see its old lease.
			return &cardReservation{id: id, conn: r.conn}
		}
		return nil
	}
	ready := r.released.Add(cardSettle)
	reservationMu.Unlock()
	time.Sleep(time.Until(ready))
	return nil
}

func (r *cardReservation) release() {
	reservationMu.Lock()
	defer reservationMu.Unlock()
	pendingReservations[r.id] = r
	r.timer = time.AfterFunc(350*time.Millisecond, func() {
		reservationMu.Lock()
		defer reservationMu.Unlock()
		if pendingReservations[r.id] != r {
			return
		}
		r.conn.Close()
		r.released = time.Now()
		time.AfterFunc(cardSettle, func() {
			reservationMu.Lock()
			defer reservationMu.Unlock()
			if pendingReservations[r.id] == r {
				delete(pendingReservations, r.id)
			}
		})
	})
}

// Reserve the card before opening it, including when the sound server is
// idle. Otherwise a monitor or a notification can keep trying to reopen it.
// On ALSA-only systems the kernel itself arbitrates PCM access.
func (d usbPCM) reserve() (*cardReservation, error) {
	key := filepath.Dir(d.dir) + ":" + d.bus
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
	// Queue before asking the session manager to release the card. Otherwise
	// it can reacquire the unowned name and start probing the PCM again
	// between RequestRelease and a second RequestName. On failure reserve
	// closes this private connection, withdrawing its queued request.
	signals := make(chan *dbus.Signal, 4)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)
	var reply uint32
	if err := bus.CallWithContext(ctx, "org.freedesktop.DBus.RequestName", 0, name, uint32(0)).Store(&reply); err != nil {
		return err
	}
	switch dbus.RequestNameReply(reply) {
	case dbus.RequestNameReplyPrimaryOwner:
		return nil
	case dbus.RequestNameReplyInQueue:
	default:
		return syscall.EBUSY
	}

	// Address the current owner directly so a concurrent release cannot
	// redirect RequestRelease to our own exported object.
	var owner string
	if err := bus.CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, name).Store(&owner); err != nil {
		return err
	}
	if owner == conn.Names()[0] {
		return nil
	}
	var released bool
	err := conn.Object(owner, path).CallWithContext(ctx, reserveInterface+".RequestRelease", dbus.FlagNoAutoStart, int32(0)).Store(&released)
	// A positive reply may precede ReleaseName. Only the bus can confirm
	// ownership, including when the old owner exited without replying.
	for !slices.Contains(conn.Names(), name) {
		if err != nil || !released {
			return syscall.EBUSY
		}
		select {
		case _, ok := <-signals:
			if !ok {
				return dbus.ErrClosed
			}
		case <-ctx.Done():
			return syscall.EBUSY
		}
	}
	return nil
}
