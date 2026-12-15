// Package engine holds MyGo-free audio engine configuration and stream key
// helpers shared between Mixyun's desktop app and mixyun-tui.
package engine

import (
	"context"
	"errors"
	"log"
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

// NetEaseLevel returns the NetEase audio quality level for q.
func NetEaseLevel(q stream.Quality) string {
	if q == stream.QualitySaver {
		return "standard"
	}
	return "lossless"
}

// ResolveNetEaseStream fetches the playable stream for a NetEase song ID.
func ResolveNetEaseStream(ctx context.Context, client *netease.Client, songID string, level string) (stream.Stream, error) {
	au, err := client.SongAudio(ctx, songID, level)
	if errors.Is(err, netease.ErrUnavailable) && level == "lossless" {
		au, err = client.SongAudio(ctx, songID, "exhigh")
	}
	if err != nil {
		return stream.Stream{}, err
	}
	mime := "audio/mpeg"
	if au.Type == "flac" {
		mime = "audio/flac"
	}
	return stream.Stream{
		URL:      au.URL,
		MimeType: mime,
		Size:     au.Size,
		Bitrate:  float64(au.Bitrate) / 1000,
		Expires:  au.Expires,
	}, nil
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
