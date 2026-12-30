// Package output plays the native engine's audio on the system's default
// output device, as float32 stereo at 48 kHz, or 5.1 where the device has
// it, which the system converts to the device's own format, following the
// default device when the user changes it, or on a device Devices lists,
// falling back to the default while that one isn't there: through WASAPI
// on Windows, an Audio Queue on macOS, and PulseAudio, which PipeWire
// serves as well, or else ALSA on Linux. It needs no cgo: it calls the
// system's libraries at run time. On iPhones, iPads and Android it plays
// in stereo through internal/phoneaudio, MixYun's native module
// (output_phone.go). Elsewhere, and on 32-bit systems, Open and Devices
// return ErrUnsupported.
package output

import (
	"errors"
	"time"
)

var (
	// ErrNoDevice is returned when the system has no audio output device.
	ErrNoDevice = errors.New("output: no audio output device")
	// ErrUnsupported is returned where there is no output.
	ErrUnsupported = errors.New("output: no audio output on this system")
	// ErrRate is returned when a stream can't play at the rate its Options
	// ask for.
	ErrRate = errors.New("output: the device can't play at this sample rate")
	// ErrInterrupted is why a stream stopped when the system took the
	// audio for a while, as for a phone call on an iPhone: Options.Failed
	// gets an error that wraps it. A stream opened after plays again.
	ErrInterrupted = errors.New("output: the system interrupted the audio")
)

// Rate is the sample rate of a Stream, in Hz, unless its Options ask for
// another.
const Rate = 48000

// bufferDuration is how much a Stream renders ahead of the device: the most
// the audio waits before it plays.
const bufferDuration = 40 * time.Millisecond

// periodFrames is how many frames a Stream renders at a time where the
// output itself doesn't say: 10 ms.
const periodFrames = Rate / 100
