//go:build linux && !android && (amd64 || arm64)

package output

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ebitengine/purego"
)

type pcmFormat struct {
	name        string
	code        int32
	bytes, bits int
}

// In preference order. S24_LE occupies the low 24 bits of a 32-bit word.
var usbFormats = []pcmFormat{
	{"S32_LE", 10, 4, 32},
	{"S24_3LE", 32, 3, 24},
	{"S24_LE", 6, 4, 24},
	{"S16_LE", 2, 2, 16},
}

func (f pcmFormat) describe(rate, channels int) PCMFormat {
	p := PCMFormat{SampleRate: rate, Channels: channels, Encoding: "signed", ByteOrder: "little", ValidBits: f.bits, ContainerBits: f.bytes * 8}
	if channels == 2 {
		p.Layout = "FL FR"
	}
	if f.bits < p.ContainerBits {
		p.Alignment = "lsb"
	}
	return p
}

// A 24-bit signal can occupy a packed sample, the low bits of S24_LE,
// or the high bits of S32_LE. Preserve the transport when matching.
func (f pcmFormat) matches(p PCMFormat) bool {
	if p.Encoding != "signed" || p.ByteOrder != "little" || p.ContainerBits != 8*f.bytes {
		return false
	}
	return (p.Alignment == "lsb") == (f.bits < 8*f.bytes)
}

func alsaFormat(name string) pcmFormat {
	for _, f := range usbFormats {
		if f.name == name {
			return f
		}
	}
	return pcmFormat{}
}

// Parse each playback alternate setting independently. Bits and channel map
// can follow Rates. DSD may share the PCM rates under a SPECIAL descriptor.
func usbCapabilities(id, stream string) OutputCapabilities {
	c := OutputCapabilities{Endpoint: id, Exclusive: Supported}
	_, playback, _ := strings.Cut(stream, "Playback:")
	playback, _, _ = strings.Cut(playback, "Capture:")
	for _, alt := range strings.Split(playback, "Format:")[1:] {
		name, body, _ := strings.Cut(alt, "\n")
		f := alsaFormat(strings.TrimSpace(name))
		var channels, bits int
		var layout, rates string
		for line := range strings.SplitSeq(body, "\n") {
			key, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
			switch key {
			case "Channels":
				channels, _ = strconv.Atoi(value)
			case "Bits":
				bits, _ = strconv.Atoi(value)
			case "Channel map":
				layout = value
			case "Rates":
				rates = value
			case "DSD raw":
				switch strings.TrimSpace(strings.SplitN(value, ",", 2)[0]) {
				case "DOP=0":
					c.NativeDSD = Supported
				case "DOP=1":
					c.DoP = Supported
				}
			}
		}
		if f.bytes == 0 || channels <= 0 {
			continue
		}
		c.IntegerPCM = Supported
		for field := range strings.SplitSeq(rates, ",") {
			rate, err := strconv.Atoi(strings.TrimSpace(field))
			if err != nil || rate <= 0 {
				continue
			}
			p := f.describe(rate, channels)
			if bits > 0 && bits < f.bits {
				p.ValidBits = bits
				p.Alignment = "msb"
			}
			if layout != "" {
				p.Layout = layout
			}
			if !slices.Contains(c.Formats, p) {
				c.Formats = append(c.Formats, p)
			}
			if channels == 2 && slices.Contains(standardRates, rate) && !slices.Contains(c.NativeRates, rate) {
				c.NativeRates = append(c.NativeRates, rate)
			}
		}
	}
	slices.Sort(c.NativeRates)
	return c
}

// Prefer declared stereo combinations at this rate. ALSA still checks each
// candidate and remains authoritative with incomplete USB descriptors.
func (d usbPCM) candidates(rate int) []pcmFormat {
	var preferred, remaining []pcmFormat
	for _, f := range usbFormats {
		found := slices.ContainsFunc(d.caps.Formats, func(p PCMFormat) bool {
			return p.SampleRate == rate && p.Channels == 2 && f.matches(p)
		})
		if found {
			preferred = append(preferred, f)
		} else {
			remaining = append(remaining, f)
		}
	}
	return append(preferred, remaining...)
}

func (d usbPCM) hardwareFormat() PCMFormat {
	return parseHWParams(readText(d.dir + "/sub0/hw_params"))
}

func parseHWParams(params string) PCMFormat {
	var f pcmFormat
	var rate, channels int
	for line := range strings.SplitSeq(params, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
		switch key {
		case "format":
			f = alsaFormat(value)
		case "channels":
			channels, _ = strconv.Atoi(value)
		case "rate":
			hz, _, _ := strings.Cut(value, " ")
			rate, _ = strconv.Atoi(hz)
		}
	}
	if f.bytes == 0 {
		return PCMFormat{SampleRate: rate, Channels: channels}
	}
	return f.describe(rate, channels)
}

// Refine a single parameter set so ALSA tests the entire combination.
// No hardware configuration is committed by these calls.
var (
	paramsMalloc                     func(*uintptr) int32
	paramsFree                       func(uintptr)
	paramsAny                        func(uintptr, uintptr) int32
	paramsAccess, paramsFormat       func(uintptr, uintptr, int32) int32
	paramsChannels                   func(uintptr, uintptr, uint32) int32
	paramsRate                       func(uintptr, uintptr, uint32, int32) int32
	paramsMinBuffer, paramsMaxBuffer func(uintptr, *uintptr) int32
)

func registerPCMParams(lib uintptr) {
	purego.RegisterLibFunc(&paramsMalloc, lib, "snd_pcm_hw_params_malloc")
	purego.RegisterLibFunc(&paramsFree, lib, "snd_pcm_hw_params_free")
	purego.RegisterLibFunc(&paramsAny, lib, "snd_pcm_hw_params_any")
	purego.RegisterLibFunc(&paramsAccess, lib, "snd_pcm_hw_params_set_access")
	purego.RegisterLibFunc(&paramsFormat, lib, "snd_pcm_hw_params_set_format")
	purego.RegisterLibFunc(&paramsChannels, lib, "snd_pcm_hw_params_set_channels")
	purego.RegisterLibFunc(&paramsRate, lib, "snd_pcm_hw_params_set_rate")
	purego.RegisterLibFunc(&paramsMinBuffer, lib, "snd_pcm_hw_params_get_buffer_size_min")
	purego.RegisterLibFunc(&paramsMaxBuffer, lib, "snd_pcm_hw_params_get_buffer_size_max")
}

func checkPCM(pcm uintptr, f pcmFormat, rate, channels int) (minFrames, maxFrames int, result int32) {
	var params uintptr
	if rc := paramsMalloc(&params); rc < 0 {
		return 0, 0, rc
	}
	defer paramsFree(params)
	if rc := paramsAny(pcm, params); rc < 0 {
		return 0, 0, rc
	}
	if rc := paramsAccess(pcm, params, sndPcmAccessRWInterleaved); rc < 0 {
		return 0, 0, rc
	}
	if rc := paramsFormat(pcm, params, f.code); rc < 0 {
		return 0, 0, rc
	}
	if rc := paramsChannels(pcm, params, uint32(channels)); rc < 0 {
		return 0, 0, rc
	}
	if rc := paramsRate(pcm, params, uint32(rate), 0); rc < 0 {
		return 0, 0, rc
	}
	var low, high uintptr
	if paramsMinBuffer(params, &low) < 0 || paramsMaxBuffer(params, &high) < 0 {
		return 0, 0, 0
	}
	return int(low), int(high), 0
}
