//go:build linux && !android && (amd64 || arm64)

package output

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestUSBPlayback(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{
		"card4/id":         "DAC\n",
		"card4/usbid":      "1234:abcd\n",
		"card4/usbbus":     "001/005\n",
		"card4/pcm0p/info": "subdevices_count: 1\nsubdevices_avail: 0\n",
		"card4/pcm1p/info": "subdevices_count: 2\n",
		"card4/pcm2c/info": "subdevices_count: 1\n",
		"card0/pcm0p/info": "subdevices_count: 1\n",
		"card4/stream0":    "External DAC at usb-1\nPlayback:\n Format: S32_LE\n Channels: 2\n Rates: 48000, 44100\n Format: SPECIAL\n Channels: 2\n Rates: 192000\nCapture:\n Format: S16_LE\n Channels: 2\n Rates: 96000\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	got := usbPCMs(root)
	if len(got) != 1 || got[0].hw != "hw:CARD=DAC,DEV=0" || got[0].ID != usbPrefix+"1234:abcd:DAC:0" || !slices.Equal(got[0].rates, []int{44100, 48000}) {
		t.Fatalf("USB playback: %+v", got)
	}
	if !got[0].present() {
		t.Fatal("device missing before unplug")
	}
	if err := os.WriteFile(filepath.Join(root, "card4/usbbus"), []byte("001/006"), 0644); err != nil {
		t.Fatal(err)
	}
	if got[0].present() {
		t.Fatal("stale open accepted a replacement DAC")
	}
	if err := os.Rename(filepath.Join(root, "card4"), filepath.Join(root, "card9")); err != nil {
		t.Fatal(err)
	}
	reconnected := usbPCMs(root)
	if len(reconnected) != 1 || reconnected[0].ID != got[0].ID || !reconnected[0].present() {
		t.Fatalf("reconnected device: %+v", reconnected)
	}
	if s, err := Open(Options{Device: usbPrefix + "missing"}); s != nil || !errors.Is(err, ErrNoDevice) {
		t.Fatalf("missing USB output: %v, %v", s, err)
	}
}

func TestUSBIntegerPCM(t *testing.T) {
	for _, f := range usbFormats {
		buf := make([]byte, 4*f.bytes)
		f.pack(buf, []float32{-1.1, 0, 0.5, 1})
		want := map[int32]string{10: "000000800000000000000040ffffff7f", 32: "000080000000000040ffff7f", 6: "000080ff0000000000004000ffff7f00", 2: "008000000040ff7f"}
		if fmt.Sprintf("%x", buf) != want[f.code] {
			t.Errorf("%v: %x", f, buf)
		}
	}
}

// Opt in with the exact endpoint ID. Render only silence and check that
// a competing open fails, then the next stream can reclaim the PCM.
func TestUSBHardware(t *testing.T) {
	id := os.Getenv("MIXYUN_TEST_USB")
	if !IsUSBExclusive(id) {
		t.Skip("set MIXYUN_TEST_USB to a free USB exclusive endpoint")
	}
	rates, err := DeviceRates(id)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(id, rates)
	if len(rates) == 0 {
		rates = []int{Rate}
	}
	var held *cardReservation
	for _, rate := range rates {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			opts := Options{Device: id, Rate: rate, Render: func(out []float32, _ int) { clear(out) }}
			s, err := Open(opts)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			dev := s.dev.(*usbDevice)
			if held != nil && (dev.reservation == nil || dev.reservation.conn != held.conn) {
				t.Fatal("rate change released the USB card")
			}
			held = dev.reservation
			time.Sleep(100 * time.Millisecond)
			select {
			case <-s.done:
				t.Fatal("stream stopped during playback")
			default:
			}
			if got := DeviceRate(id); got != float64(rate) {
				t.Fatalf("hardware rate %v", got)
			}
			if other, err := Open(opts); err == nil {
				other.Stop()
				t.Fatal("second open succeeded")
			}
		})
	}
	if held != nil {
		select {
		case <-held.conn.Context().Done():
		case <-time.After(2 * time.Second):
			t.Fatal("USB reservation held after stop")
		}
	}
}

// Model a packed 24-bit partial write followed by an ALSA wait. Recovery
// must continue at the first unwritten frame, even after an underrun.
func TestUSBWriteRecovery(t *testing.T) {
	oldWrite, oldWait, oldPrepare := sndPcmWritei, sndPcmWait, sndPcmPrepare
	t.Cleanup(func() { sndPcmWritei, sndPcmWait, sndPcmPrepare = oldWrite, oldWait, oldPrepare })
	for _, tc := range []struct {
		name    string
		wait    int32
		want    error
		prepare bool
	}{
		{"ready", 1, nil, false},
		{"timeout", 0, syscall.ETIMEDOUT, false},
		{"unplug", -int32(syscall.ENODEV), ErrNoDevice, false},
		{"underrun", -int32(syscall.EPIPE), nil, true},
		{"suspend", -int32(syscall.ESTRPIPE), nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := usbDevice{format: pcmFormat{32, 3, 24}}
			buf := make([]byte, 18)
			calls, prepared := 0, false
			sndPcmWritei = func(_ uintptr, p unsafe.Pointer, frames uintptr) int {
				calls++
				if calls == 1 {
					return 1
				}
				if frames != 2 || p != unsafe.Pointer(&buf[6]) {
					t.Fatal("wrong partial write offset")
				}
				if calls == 2 {
					return -int(syscall.EAGAIN)
				}
				return int(frames)
			}
			sndPcmWait = func(_ uintptr, ms int32) int32 {
				if ms <= 0 || ms > 251 {
					t.Fatalf("wait %d ms", ms)
				}
				return tc.wait
			}
			sndPcmPrepare = func(uintptr) int32 { prepared = true; return 0 }
			if err := d.writePCM(buf); !errors.Is(err, tc.want) || prepared != tc.prepare {
				t.Fatalf("write error %v, prepared %v", err, prepared)
			}
		})
	}
}
