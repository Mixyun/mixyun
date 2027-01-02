//go:build (ios || android) && (amd64 || arm64)

package output

import (
	"runtime"
	"sync"

	"github.com/mixyun/mixyun/internal/phoneaudio"
)

// On phones and tablets a Stream plays through MixYun's own native
// module, internal/phoneaudio: an AVAudioEngine on iOS and iPadOS, an
// AudioTrack on Android (phone.go). The simulators and emulators of
// computers are amd64 too.

// Stream plays audio on the phone.
type Stream = phoneStream

func (*phoneStream) Backend() string {
	if runtime.GOOS == "android" {
		return "AudioTrack"
	}
	return "AVAudioEngine"
}

// available is why the phone has no output, or nil: the module's
// constructor fails where it has no implementation.
var available = sync.OnceValue(func() error {
	out, err := phoneaudio.NewOutput()
	if err != nil {
		return err
	}
	return out.Close()
})

// Available reports why the phone can't play, or nil.
func Available() error { return available() }

// Open starts a stream as o tells, in stereo, on the phone's output. It
// returns once the output is open.
func Open(o Options) (*Stream, error) {
	out, err := phoneaudio.NewOutput()
	if err != nil {
		return nil, err
	}
	return openPhone(out, o, phoneaudio.ErrInterrupted)
}

// Devices returns the phone itself: the system routes its audio to the
// speaker, headphones, Bluetooth or AirPlay, as its user chooses there.
func Devices() ([]Device, error) {
	return []Device{{ID: "phone", Name: "This device", Default: true}}, nil
}
