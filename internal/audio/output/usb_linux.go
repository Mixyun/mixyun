//go:build linux && !android && (amd64 || arm64)

package output

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The kernel arbitrates access to a single playback substream, even
// when PipeWire owns the default sink.
type usbPCM struct {
	Device
	hw, dir string
	rates   []int
}

func readText(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

func usbPCMs(root string) []usbPCM {
	var devices []usbPCM
	cards, _ := filepath.Glob(root + "/card[0-9]*/usbid")
	for _, path := range cards {
		dir := filepath.Dir(path)
		card, usb := readText(dir+"/id"), readText(path)
		if card == "" || usb == "" {
			continue
		}
		outputs, _ := filepath.Glob(dir + "/pcm*p")
		for _, pcm := range outputs {
			single := false
			for line := range strings.SplitSeq(readText(pcm+"/info"), "\n") {
				if value, ok := strings.CutPrefix(line, "subdevices_count:"); ok {
					single = strings.TrimSpace(value) == "1"
				}
			}
			if !single {
				continue
			}
			dev := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(pcm), "pcm"), "p")
			stream := readText(dir + "/stream" + dev)
			name, _, _ := strings.Cut(stream, " at usb-")
			if name == "" || strings.Contains(name, "\n") {
				name = card
			}
			if fields := strings.Fields(name); len(fields) > 1 && fields[0] == fields[1] {
				name = strings.Join(fields[1:], " ")
			}
			if len(outputs) > 1 {
				name += " · PCM " + dev
			}
			devices = append(devices, usbPCM{
				Device: Device{ID: usbPrefix + usb + ":" + card + ":" + dev, Name: name},
				hw:     "hw:CARD=" + card + ",DEV=" + dev,
				dir:    pcm,
				rates:  usbRates(stream),
			})
		}
	}
	return devices
}

// Read playback alternate settings only. ALSA checks the exact rate and
// format combination again when opening the stream.
func usbRates(stream string) []int {
	_, playback, _ := strings.Cut(stream, "Playback:")
	playback, _, _ = strings.Cut(playback, "Capture:")
	var rates []int
	stereo, integer := false, false
	for line := range strings.SplitSeq(playback, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
		switch key {
		case "Format":
			integer = value == "S32_LE" || value == "S24_3LE" || value == "S24_LE" || value == "S16_LE"
			stereo = false
		case "Channels":
			stereo = value == "2"
		case "Rates":
			if !stereo || !integer {
				continue
			}
			for field := range strings.SplitSeq(value, ",") {
				rate, _ := strconv.Atoi(strings.TrimSpace(field))
				if slices.Contains(standardRates, rate) && !slices.Contains(rates, rate) {
					rates = append(rates, rate)
				}
			}
		}
	}
	slices.Sort(rates)
	return rates
}

func findUSB(id string) (usbPCM, error) {
	for _, d := range usbPCMs("/proc/asound") {
		if d.ID == id {
			return d, nil
		}
	}
	return usbPCM{}, ErrNoDevice
}

// DeviceRates lists the USB playback rates advertised by snd-usb-audio.
func DeviceRates(id string) ([]int, error) {
	if !IsUSBExclusive(id) {
		return nil, ErrUnsupported
	}
	d, err := findUSB(id)
	return d.rates, err
}

// DeviceRate reads the active hardware rate without opening another PCM.
func DeviceRate(id string) float64 {
	if !IsUSBExclusive(id) {
		return 0
	}
	d, err := findUSB(id)
	if err != nil {
		return 0
	}
	for line := range strings.SplitSeq(readText(d.dir+"/sub0/hw_params"), "\n") {
		if value, ok := strings.CutPrefix(line, "rate: "); ok {
			hz, _, _ := strings.Cut(value, " ")
			rate, _ := strconv.Atoi(hz)
			return float64(rate)
		}
	}
	return 0
}

type pcmFormat struct {
	code        int32
	bytes, bits int
}

// ALSA S32_LE, S24_3LE, S24_LE (low 24 bits in a word), S16_LE.
var usbFormats = []pcmFormat{{10, 4, 32}, {32, 3, 24}, {6, 4, 24}, {2, 2, 16}}

type usbDevice struct {
	alsaDevice
	format pcmFormat
	buf    []byte
}

// pipeWireSink matches the playback PCM, never the system default or a
// second endpoint on the same card. A missing property must not match 0.
func (d usbPCM) pipeWireSink(data []byte) int {
	var nodes []pipeObject
	if json.Unmarshal(data, &nodes) != nil {
		return 0
	}
	card := strings.TrimPrefix(filepath.Base(filepath.Dir(d.dir)), "card")
	for _, node := range nodes {
		if node.Type != "PipeWire:Interface:Node" || node.Info == nil {
			continue
		}
		props := node.Info.Props
		if props.Class != "Audio/Sink" || props.Card.String() != card || props.Device == "" || props.CardID == "" {
			continue
		}
		if d.hw == "hw:CARD="+props.CardID+",DEV="+props.Device.String() {
			return node.ID
		}
	}
	return 0
}

func (d usbPCM) heldByPipeWire() bool {
	for line := range strings.SplitSeq(readText(d.dir+"/sub0/status"), "\n") {
		key, pid, _ := strings.Cut(line, ":")
		if strings.TrimSpace(key) == "owner_pid" {
			n, err := strconv.Atoi(strings.TrimSpace(pid))
			return err == nil && readText(fmt.Sprintf("/proc/%d/comm", n)) == "pipewire"
		}
	}
	return false
}

// A live PipeWire link can reactivate a suspended node within a millisecond.
// Start the command asynchronously and claim the hardware as it closes.
// Leave the node and its links in place so the server can resume on close.
func (d usbPCM) acquire(pcm *uintptr) int32 {
	const nonblock = 1
	name := cstr(d.hw)
	open := func() int32 { return sndPcmOpen(pcm, name, sndPcmStreamPlayback, nonblock) }
	const busy = -int32(syscall.EBUSY)
	result := open()
	if result != busy || !d.heldByPipeWire() {
		return result
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	data, err := exec.CommandContext(ctx, "pw-dump", "-N").Output()
	if err != nil {
		return open()
	}
	node := d.pipeWireSink(data)
	if node == 0 {
		return open()
	}
	for range 2 {
		if !d.heldByPipeWire() {
			return open()
		}
		cmd := exec.CommandContext(ctx, "pw-cli", "send-command", strconv.Itoa(node), "Suspend", "{}")
		if cmd.Start() != nil {
			return open()
		}
		deadline := time.Now().Add(20 * time.Millisecond)
		for time.Now().Before(deadline) {
			result = open()
			if result != busy {
				break
			}
			runtime.Gosched()
		}
		_ = cmd.Wait()
		if result != busy {
			return result
		}
	}
	return result
}

func openUSB(id string, rate int) (device, error) {
	d, err := findUSB(id)
	if err != nil {
		return nil, err
	}
	if err := loadALSA(); err != nil {
		return nil, err
	}
	// Fail promptly on a busy PCM, then restore paced blocking writes.
	var pcm uintptr
	if e := d.acquire(&pcm); e < 0 {
		return nil, fmt.Errorf("USB %s: %s", d.Name, sndStrerror(e))
	}
	if e := sndPcmNonblock(pcm, 0); e < 0 {
		sndPcmClose(pcm)
		return nil, fmt.Errorf("USB %s: %s", d.Name, sndStrerror(e))
	}
	for _, f := range usbFormats {
		if sndPcmSetParams(pcm, f.code, sndPcmAccessRWInterleaved, 2, uint32(rate), 0, uint32(bufferDuration/time.Microsecond)) == 0 {
			return &usbDevice{alsaDevice: alsaDevice{pcm}, format: f}, nil
		}
	}
	sndPcmClose(pcm)
	return nil, fmt.Errorf("USB %s (%d Hz): %w", d.Name, rate, ErrRate)
}

func (f pcmFormat) pack(dst []byte, samples []float32) {
	limit := int64(1) << (f.bits - 1)
	for _, sample := range samples {
		v := int64(float64(sample) * float64(limit))
		word := uint32(max(-limit, min(limit-1, v)))
		switch f.bytes {
		case 2:
			binary.LittleEndian.PutUint16(dst, uint16(word))
		case 3:
			dst[0], dst[1], dst[2] = byte(word), byte(word>>8), byte(word>>16)
		case 4:
			binary.LittleEndian.PutUint32(dst, word)
		}
		dst = dst[f.bytes:]
	}
}

func (d *usbDevice) write(samples []float32) error {
	size := len(samples) * d.format.bytes
	if len(d.buf) != size {
		d.buf = make([]byte, size)
	}
	d.format.pack(d.buf, samples)
	return d.writeFrames(unsafe.Pointer(&d.buf[0]), len(samples)/2, 2*d.format.bytes)
}
