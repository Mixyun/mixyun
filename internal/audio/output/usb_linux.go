//go:build linux && !android && (amd64 || arm64)

package output

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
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
	hw, dir      string
	bus          string
	serial, port string
	modelPCM     string
	rates        []int
}

func readText(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

func usbPCMs(root string) []usbPCM {
	return scanUSB(root, "/sys/class/sound")
}

func scanUSB(root, sys string) []usbPCM {
	var devices []usbPCM
	cards, _ := filepath.Glob(root + "/card[0-9]*/usbid")
	for _, path := range cards {
		dir := filepath.Dir(path)
		card, usb := readText(dir+"/id"), readText(path)
		if card == "" || usb == "" {
			continue
		}
		// Resolve the interface symlink before taking its USB device parent.
		var serial, port string
		if iface, err := filepath.EvalSymlinks(filepath.Join(sys, filepath.Base(dir), "device")); err == nil {
			parent := filepath.Dir(iface)
			if readText(parent+"/idVendor")+":"+readText(parent+"/idProduct") == usb {
				serial, port = readText(parent+"/serial"), parent
			}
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
				Device:   Device{ID: usbPrefix + usb + ":" + card + ":" + dev, Name: name},
				hw:       "hw:CARD=" + card + ",DEV=" + dev,
				dir:      pcm,
				bus:      readText(dir + "/usbbus"),
				modelPCM: usb + ":" + dev,
				serial:   serial,
				port:     port,
				rates:    usbRates(stream),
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
	return selectUSB(usbPCMs("/proc/asound"), id, nil)
}

// ALSA can reuse a card name for another DAC, or rename the same DAC
// after a reconnect. Match the model and PCM number, then the serial.
// For missing or duplicate serials require the original physical port.
func selectUSB(devices []usbPCM, id string, bound *USBSelection) (usbPCM, error) {
	if bound == nil || bound.id != id || (bound.serial == "" && bound.port == "") {
		for _, d := range devices {
			if d.ID == id {
				return d, nil
			}
		}
		return usbPCM{}, ErrNoDevice
	}
	var match usbPCM
	count := 0
	for _, d := range devices {
		if d.modelPCM != bound.modelPCM || d.serial != bound.serial {
			continue
		}
		count++
		if count == 1 || d.port == bound.port {
			match = d
		}
	}
	if count > 1 {
		bound.requirePort = true
	}
	if count == 0 || (bound.requirePort || bound.serial == "") && match.port != bound.port {
		return usbPCM{}, ErrNoDevice
	}
	return match, nil
}

// Remember duplicate serials even if only the other DAC remains on retry.
func (u *USBSelection) bind(id string, selected usbPCM, devices []usbPCM) {
	if u.id != id {
		u.requirePort = false
	}
	u.id, u.modelPCM = id, selected.modelPCM
	u.serial, u.port = selected.serial, selected.port
	for _, d := range devices {
		if d.ID != selected.ID && d.modelPCM == selected.modelPCM && d.serial == selected.serial {
			u.requirePort = true
		}
	}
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
	format      pcmFormat
	buf         []byte
	reservation *cardReservation
	selection   *USBSelection
	session     *usbSession
}

// Close the PCM before releasing the reservation. WirePlumber probes the
// hardware as soon as the bus name disappears to rebuild its profiles.
func (d *usbDevice) close() {
	if d.selection != nil {
		d.selection.current.CompareAndSwap(d.session, nil)
	}
	d.alsaDevice.close()
	if d.reservation != nil {
		d.reservation.release()
	}
}

// Card numbers can be reused while WirePlumber releases the device. Check
// the USB bus address as well as the ALSA name before writing any frames.
func (d usbPCM) present() bool {
	dir := filepath.Dir(d.dir)
	card := readText(dir + "/id")
	usb := readText(dir + "/usbid")
	dev := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(d.dir), "pcm"), "p")
	return usbPrefix+usb+":"+card+":"+dev == d.ID && readText(dir+"/usbbus") == d.bus
}

func openUSB(id string, rate int, bound *USBSelection) (device, error) {
	devices := usbPCMs("/proc/asound")
	d, err := selectUSB(devices, id, bound)
	if err != nil {
		return nil, err
	}
	if err := loadALSA(); err != nil {
		return nil, err
	}
	reservation, err := d.reserve()
	if err != nil {
		return nil, err
	}
	defer func() {
		if reservation != nil {
			reservation.release()
		}
	}()
	// The session manager can acknowledge release just before ALSA closes.
	var pcm uintptr
	const nonblock = 1
	deadline := time.Now().Add(250 * time.Millisecond)
	for {
		e := sndPcmOpen(&pcm, cstr(d.hw), sndPcmStreamPlayback, nonblock)
		if e >= 0 {
			break
		}
		if reservation == nil || e != -int32(syscall.EBUSY) || time.Now().After(deadline) {
			return nil, fmt.Errorf("USB %s: %s", d.Name, sndStrerror(e))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !d.present() {
		sndPcmClose(pcm)
		return nil, ErrNoDevice
	}
	for _, f := range usbFormats {
		result := sndPcmSetParams(pcm, f.code, sndPcmAccessRWInterleaved, 2, uint32(rate), 0, uint32(bufferDuration/time.Microsecond))
		if result == 0 {
			dev := &usbDevice{alsaDevice: alsaDevice{pcm}, format: f, reservation: reservation}
			if bound != nil {
				bound.bind(id, d, devices)
				dev.selection = bound
				dev.session = &usbSession{endpoint: d.ID}
				var buffer, period uintptr
				if sndPcmGetParams(pcm, &buffer, &period) == 0 {
					dev.session.buffer, dev.session.period = int(buffer), int(period)
				}
				bound.current.Store(dev.session)
			}
			reservation = nil
			return dev, nil
		}
		if result != -int32(syscall.EINVAL) {
			sndPcmClose(pcm)
			return nil, fmt.Errorf("USB %s: %w", d.Name, syscall.Errno(-result))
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

func (d *usbDevice) delay() int64 {
	frames := d.alsaDevice.delay()
	if d.session != nil {
		d.session.delay.Store(frames)
	}
	return frames
}

func (d *usbDevice) write(samples []float32) error {
	size := len(samples) * d.format.bytes
	if len(d.buf) != size {
		d.buf = make([]byte, size)
	}
	d.format.pack(d.buf, samples)
	return d.writePCM(d.buf)
}

// Keep the USB PCM nonblocking so a stalled clock or unplug cannot strand
// Stop behind a blocking write. ALSA can report an XRUN from either call.
func (d *usbDevice) writePCM(buf []byte) error {
	const timeout = 250 * time.Millisecond
	stride := 2 * d.format.bytes
	deadline := time.Now().Add(timeout)
	for len(buf) > 0 {
		if time.Now().After(deadline) {
			return syscall.ETIMEDOUT
		}
		n := sndPcmWritei(d.pcm, unsafe.Pointer(&buf[0]), uintptr(len(buf)/stride))
		if n > 0 {
			buf = buf[n*stride:]
			continue
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return syscall.ETIMEDOUT
		}
		if n == 0 || n == -int(syscall.EAGAIN) {
			n = int(sndPcmWait(d.pcm, int32(remaining.Milliseconds()+1)))
			if n > 0 {
				continue
			}
			if n == 0 {
				return syscall.ETIMEDOUT
			}
		}
		switch syscall.Errno(-n) {
		case syscall.EINTR, syscall.EAGAIN:
			continue
		case syscall.EPIPE, syscall.ESTRPIPE:
			if n == -int(syscall.EPIPE) && d.session != nil {
				d.session.xruns.Add(1)
			}
			// snd_pcm_recover can retry resume indefinitely after system sleep.
			// Prepare a fresh buffer instead, retaining the pending audio frames.
			if e := sndPcmPrepare(d.pcm); e < 0 {
				return syscall.Errno(-e)
			}
		case syscall.ENODEV, syscall.ENXIO:
			return ErrNoDevice
		default:
			return syscall.Errno(-n)
		}
	}
	return nil
}
