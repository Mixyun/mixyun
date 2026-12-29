// Package engine holds MyGo-free audio engine configuration and stream key
// helpers shared between Mixyun's desktop app and mixyun-tui.
package engine

import (
	"context"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/subsonic"
)

// ApplySettings configures volume curve, 10-band EQ, headphone PEQ,
// normalization, loudness, ReplayGain, and 5.1 surround on e.
func ApplySettings(e *audio.Engine, s settings.Settings) {
	if e == nil {
		return
	}
	e.SetVolumeCurve(s.VolumeCurve)
	var gains [len(audio.Bands)]float64
	copy(gains[:], s.Equalizer.Gains)
	e.SetEqualizer(s.Equalizer.Enabled, gains, s.Equalizer.Preamp)
	e.SetPEQ(HeadphoneEQ(s.HeadphoneEQ), s.HeadphoneEQ.Attenuation)
	e.SetNormalize(s.Normalize)
	e.SetLoudness(s.Loudness)
	e.SetReplayGain(audio.ReplayGainMode(s.ReplayGain))
	e.SetSurround(s.Surround)
}

// HeadphoneEQ parses the active headphone EQ profile, or returns nil when off
// or invalid.
func HeadphoneEQ(h settings.HeadphoneEQ) *audio.PEQ {
	if !h.Enabled {
		return nil
	}
	p, err := audio.ParsePEQ(h.Profile)
	if err != nil {
		return nil
	}
	return &p
}

// StreamKey returns the stream proxy/resolver key for track t.
func StreamKey(t media.Track) (string, error) {
	source, native, err := media.ParseID(t.ID)
	if err != nil {
		return "", err
	}
	if t.Source != "" && t.Source != source {
		return "", media.ErrBadID
	}
	switch source {
	case media.SourceYouTube:
		return native, nil
	case media.SourceNavidrome:
		return stream.NavidromeKey(native), nil
	}
	return "", media.ErrBadID
}

// StageQuality verifies the actual stereo representation. A download has
// no cache key and always plays as kept. Offline playback may normally use
// the other cached quality, but a switch needs exactly the requested one.
func StageQuality(ctx context.Context, e *audio.Engine, proxy *stream.Proxy, track media.Track, url string, q settings.Quality) audio.Replacement {
	var key string
	if track.RecordingSource() == media.SourceYouTube {
		id, err := StreamKey(track)
		if err != nil {
			return nil
		}
		key = stream.StereoKey(id, stream.Quality(q))
		loaded, ok := e.Loaded()
		if !ok || loaded.CacheKey == key || (loaded.Ready && loaded.CacheKey == "") {
			return nil
		}
		if proxy.Offline != nil && proxy.Offline() && !proxy.Cache.HasAny(key) {
			return nil
		}
	}
	return e.Stage(ctx, url, key)
}

// ResolveNavidromeStream builds a stream.Stream for a Navidrome song ID.
func ResolveNavidromeStream(ctx context.Context, client *subsonic.Client, songID string) (stream.Stream, error) {
	song, err := client.Song(ctx, songID)
	if err != nil {
		return stream.Stream{}, err
	}
	u, err := client.StreamURL(songID)
	if err != nil {
		return stream.Stream{}, err
	}
	return stream.Stream{
		URL:      u,
		MimeType: song.ContentType,
		Size:     song.Size,
		Duration: time.Duration(song.Duration) * time.Second,
		Bitrate:  float64(song.BitRate),
		Expires:  time.Now().Add(6 * time.Hour),
	}, nil
}
