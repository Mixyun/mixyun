// Package diagnostic checks whether QQ Music offers a song's full audio to an
// anonymous listener, without opening an output device.
package diagnostic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// CheckResult contains no temporary stream addresses or access keys.
type CheckResult struct {
	MID        string `json:"mid"`
	State      string `json:"state"`
	Code       int    `json:"code"`
	DurationMS int64  `json:"duration_ms"`
	AudioMS    int64  `json:"audio_ms"`
}

// errPlaybackURL is returned for an audio request that cannot be built; it
// names no address.
var errPlaybackURL = errors.New("qqmusic: no usable playback address")

// Check decodes the start of the offered stream without opening an output device.
func Check(ctx context.Context, mid string) (CheckResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	result := CheckResult{MID: mid, State: "unknown"}
	p, err := qqmusic.New().Playback(ctx, mid)
	if err != nil {
		return result, err
	}
	result.Code = p.Code
	result.DurationMS = p.Song.DurationMS
	if p.URL != "" && !p.Preview {
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		src, err := stream.OpenRangeReader(ctx, func(ctx context.Context, off, n int64) ([]byte, int64, error) {
			return readAudioRange(ctx, client, p.URL, off, n)
		})
		if err != nil {
			return result, err
		}
		defer src.Close()
		duration, err := audio.Probe(src)
		if err != nil {
			return result, err
		}
		result.AudioMS = duration.Milliseconds()
	}
	result.State = classify(p, result.AudioMS)
	return result, nil
}

func classify(p qqmusic.Playback, audioMS int64) string {
	switch {
	case p.URL == "" && p.Code == 104003 && p.Paid:
		return "restricted"
	case p.URL == "" && p.Code == 0:
		return "unavailable"
	case p.URL == "":
		return "unknown"
	case p.Preview:
		return "preview"
	case p.Song.DurationMS <= 0 || audioMS <= 0:
		return "unknown"
	}
	// The catalog reports whole seconds. A large mismatch alone cannot prove a preview.
	if diff := audioMS - p.Song.DurationMS; diff >= -2000 && diff <= 2000 {
		return "full"
	}
	return "unknown"
}

func readAudioRange(ctx context.Context, client *http.Client, address string, off, n int64) ([]byte, int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, 0, errPlaybackURL
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, off+n-1))
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return nil, 0, errors.New("qqmusic: audio request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusPartialContent {
		return nil, 0, fmt.Errorf("qqmusic: audio range HTTP %d", res.StatusCode)
	}
	var start, end, total int64
	_, err = fmt.Sscanf(res.Header.Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &total)
	if err != nil || start != off || end < start || end >= total || end-start >= n {
		return nil, 0, errors.New("qqmusic: invalid audio range")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, n+1))
	if err != nil || int64(len(data)) != end-start+1 {
		return nil, 0, errors.New("qqmusic: incomplete audio range")
	}
	return data, total, nil
}
