//go:build (ios || android) && (amd64 || arm64)

package nowplaying

import "github.com/mixyun/mixyun/internal/phoneaudio"

// On phones and tablets the controls are the phone's media session, of
// MixYun's own native module (phone.go): Now Playing on iOS and iPadOS,
// a MediaSession with its notification on Android.
func open(ask func(Request), _ func(func())) (platform, error) {
	s, err := phoneaudio.NewSession()
	if err != nil {
		return nil, err
	}
	return openPhone(s, ask), nil
}
