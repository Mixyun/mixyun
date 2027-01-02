//go:build linux && !android && (amd64 || arm64)

package output

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestUSBPlayback(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{
		"card4/id": "DAC\n", "card4/usbid": "1234:abcd\n",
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
	for _, rate := range rates {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			opts := Options{Device: id, Rate: rate, Render: func(out []float32, _ int) { clear(out) }}
			s, err := Open(opts)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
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
}

func TestUSBPipeWireSink(t *testing.T) {
	d := usbPCM{dir: "/proc/asound/card2/pcm0p", hw: "hw:CARD=Pro,DEV=0"}
	data := []byte(`[
 {"id":1,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Audio/Source","alsa.card":2,"alsa.device":0,"alsa.id":"Pro"}}},
 {"id":2,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Audio/Sink","alsa.card":2,"alsa.id":"Pro"}}},
 {"id":3,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Audio/Sink","alsa.card":2,"alsa.device":1,"alsa.id":"Pro"}}},
 {"id":4,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Audio/Sink","alsa.card":2,"alsa.device":0,"alsa.id":"Pro"}}}
 ]`)
	if got := d.pipeWireSink(data); got != 4 {
		t.Errorf("sink %d", got)
	}
	d.dir = "/proc/asound/card3/pcm0p"
	if got := d.pipeWireSink(data); got != 0 {
		t.Errorf("matched different card %d", got)
	}
}
