package settings

import "strings"

// OutputDevice is the audio output device of this computer that MixYun's
// own player plays on, as Settings › Playback chooses it.
type OutputDevice struct {
	// ID is the endpoint ID on Windows, UID on macOS or, on Linux, a
	// PulseAudio sink, an ALSA name prefixed with "alsa:" or a USB
	// exclusive endpoint. Empty follows the system default.
	ID string `json:"id"`
	// Name is the device's name as the system told it when it was chosen,
	// which shows while the device isn't there.
	Name string `json:"name"`
	// NativeRate follows supported FLAC rates on macOS and Linux USB
	// exclusive outputs.
	NativeRate bool `json:"nativeRate,omitempty"`
}

// clean is d with its name trimmed, and none for the system's default.
func (d OutputDevice) clean() OutputDevice {
	d.ID = strings.TrimSpace(d.ID)
	if d.ID == "" {
		return OutputDevice{}
	}
	d.Name = strings.TrimSpace(d.Name)
	return d
}
