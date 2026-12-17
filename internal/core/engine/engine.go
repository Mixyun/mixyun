// Package engine holds MyGo-free audio engine configuration and stream key
// helpers shared between Mixyun's desktop app and mixyun-tui.
package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/kugou"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/subsonic"
	"github.com/fzn0x/mixmusic/internal/youtube"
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
	case media.SourceBilibili:
		if !bilibili.ValidID(native) {
			return "", media.ErrBadID
		}
		return stream.BilibiliKey(native), nil
	case media.SourceYouTube:
		return native, nil
	case media.SourceNetEase:
		return stream.NetEaseKey(native), nil
	case media.SourceQQMusic:
		if !qqmusic.ValidMID(native) {
			return "", media.ErrBadID
		}
		return stream.QQMusicKey(native), nil
	case media.SourceKugou:
		if !kugou.ValidHash(native) {
			return "", media.ErrBadID
		}
		return stream.KugouKey(native), nil
	case media.SourceNavidrome:
		return stream.NavidromeKey(native), nil
	}
	return "", media.ErrBadID
}

// NetEaseLevel returns the NetEase audio quality level for q: best asks
// for Hi-Res lossless first, then lossless and exhigh; data saver stays at
// standard.
func NetEaseLevel(q stream.Quality) string {
	if q == stream.QualitySaver {
		return "standard"
	}
	return "hires"
}

// netEaseLevels is the order of levels asked through NetEase's eapi:
// best tries Hi-Res lossless, then each lower level down to standard;
// lossless starts at lossless, exhigh at exhigh, and saver and metered
// levels are asked alone.
func netEaseLevels(level string) []string {
	switch level {
	case "hires":
		return []string{"hires", "lossless", "exhigh", "higher", "standard"}
	case "lossless":
		return []string{"lossless", "exhigh", "higher", "standard"}
	case "exhigh":
		return []string{"exhigh", "higher", "standard"}
	default:
		return []string{level}
	}
}

func netEaseLevelRank(level string) int {
	switch strings.ToLower(level) {
	case "standard":
		return 1
	case "higher":
		return 2
	case "exhigh":
		return 3
	case "lossless":
		return 4
	case "hires":
		return 5
	}
	return 0
}

// ResolveNetEaseStream fetches the playable stream for a NetEase song ID
// through its desktop eapi. It only falls back to a lower requested level
// when NetEase reports the higher one unavailable or a preview; a refused
// or malformed answer is returned as is. The stream tells the level and
// format NetEase actually returned.
func ResolveNetEaseStream(ctx context.Context, client *netease.Client, songID string, level string) (stream.Stream, error) {
	levels := netEaseLevels(level)
	var (
		best     netease.Audio
		bestRank int
		lastErr  error
	)
	for i, want := range levels {
		au, err := client.SongAudio(ctx, songID, want)
		if err != nil {
			if errors.Is(err, netease.ErrUnavailable) {
				lastErr = err
				continue
			}
			// A lower level already verified stays usable through a later
			// transient network failure, never over cancellation or refusal.
			if bestRank > 0 && netEaseTransient(err) {
				return netEaseStream(best), nil
			}
			return stream.Stream{}, err
		}
		rank := netEaseLevelRank(au.Level)
		if rank == 0 {
			return stream.Stream{}, fmt.Errorf("NetEase Cloud Music answered an unknown audio level %q", au.Level)
		}
		if rank >= bestRank {
			best, bestRank = au, rank
		}
		if i+1 == len(levels) || rank > 0 && rank >= netEaseLevelRank(levels[i+1]) {
			return netEaseStream(best), nil
		}
	}
	if bestRank > 0 {
		return netEaseStream(best), nil
	}
	if lastErr != nil {
		return stream.Stream{}, lastErr
	}
	return stream.Stream{}, netease.ErrUnavailable
}

func netEaseTransient(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, netease.ErrSignedOut) || errors.Is(err, netease.ErrRefused) || errors.Is(err, netease.ErrOtherRecording) {
		return false
	}
	var ne net.Error
	return errors.As(err, &ne) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func netEaseStream(au netease.Audio) stream.Stream {
	mime := "audio/mpeg"
	switch strings.ToLower(au.Type) {
	case "flac":
		mime = "audio/flac"
	case "m4a", "mp4", "aac":
		mime = "audio/mp4"
	}
	return stream.Stream{
		URL:      au.URL,
		MimeType: mime,
		Size:     au.Size,
		Bitrate:  float64(au.Bitrate) / 1000,
		Level:    au.Level,
		Expires:  au.Expires,
	}
}

// QQMusicLevel returns the QQ Music audio quality level for q, before the
// signed-in account's entitlement caps it.
func QQMusicLevel(q stream.Quality) qqmusic.Level {
	return qqmusic.LevelForQuality(string(q))
}

// ResolveQQMusicStream fetches the playable stream of a QQ Music song ID as
// the client's account allows. The stream resolver fills its MIME type and
// expiry from the address.
func ResolveQQMusicStream(ctx context.Context, client *qqmusic.Client, mid string, level qqmusic.Level) (stream.Stream, error) {
	p, err := client.ResolveLevel(ctx, mid, level)
	if err != nil {
		return stream.Stream{}, err
	}
	return stream.Stream{URL: p.URL, Level: string(p.Level)}, nil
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

// NetEaseSearcher adapts *netease.Client to match.Searcher for matching Spotify
// tracks onto NetEase songs.
type NetEaseSearcher struct{ Client *netease.Client }

func (s NetEaseSearcher) Search(ctx context.Context, query string, filter youtube.Filter) ([]media.Item, error) {
	if filter != youtube.FilterSongs {
		return nil, nil
	}
	tracks, err := s.Client.SearchSongs(ctx, query)
	if err != nil {
		log.Printf("mixmusic: searching NetEase Cloud Music: %v", err)
		return nil, err
	}
	items := make([]media.Item, len(tracks))
	for i := range tracks {
		items[i] = media.Item{Kind: media.ItemTrack, Track: &tracks[i]}
	}
	return items, nil
}
