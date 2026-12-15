package engine

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
)

func TestRecordingRoutes(t *testing.T) {
	matcher := match.New(nil, nil)
	for _, tc := range []struct {
		id     string
		source media.Source
		key    string
	}{
		{"yt:w3XzgjlKFjc", media.SourceYouTube, "w3XzgjlKFjc"},
		{"ne:123", media.SourceNetEase, "ne123"},
		{"nd:abc", media.SourceNavidrome, "nd.abc"},
	} {
		track := media.Track{ID: tc.id, Title: "Live", DurationMs: 123456}
		recording, err := matcher.Match(t.Context(), track)
		if err != nil || recording.Source != tc.source || recording.ID != tc.id || recording.Title != track.Title || recording.DurationMs != track.DurationMs {
			t.Fatalf("match %s: %+v %v", tc.id, recording, err)
		}
		known, ok := matcher.Matched(track)
		if !ok || known.ID != tc.id || known.Source != tc.source {
			t.Fatalf("offline %s: %+v", tc.id, known)
		}
		key, err := StreamKey(recording)
		if err != nil || key != tc.key {
			t.Fatalf("stream key %s: %q %v", tc.id, key, err)
		}
	}
	for _, id := range []string{"sp:1", "file:1", "nas:1", "mx:1", "unknown:1"} {
		track := media.Track{ID: id}
		if _, err := StreamKey(track); !errors.Is(err, media.ErrBadID) {
			t.Errorf("unexpected proxy key for %s", id)
		}
		if id == "sp:1" {
			continue
		}
		if _, err := matcher.Match(t.Context(), track); err == nil {
			t.Errorf("unexpected match for %s", id)
		}
		if _, ok := matcher.Matched(track); ok {
			t.Errorf("unexpected cached match for %s", id)
		}
	}
	conflict := media.Track{ID: "nas:1", Source: media.SourceSpotify}
	if _, err := matcher.Match(t.Context(), conflict); !errors.Is(err, media.ErrBadID) {
		t.Fatal(err)
	}
}

func TestQQMusicStreamKey(t *testing.T) {
	const mid = "0123456789abcd"
	track := media.Track{ID: "qq:" + mid, Source: media.SourceQQMusic}
	key, err := StreamKey(track)
	if err != nil || key != stream.QQMusicKey(mid) {
		t.Fatalf("stream key %s: %q %v", track.ID, key, err)
	}
	for _, id := range []string{"qq:", "qq:short", "qq:" + mid + "-"} {
		if _, err := StreamKey(media.Track{ID: id}); !errors.Is(err, media.ErrBadID) {
			t.Errorf("unexpected proxy key for %s", id)
		}
	}
	if _, err := StreamKey(media.Track{ID: track.ID, Source: media.SourceNetEase}); !errors.Is(err, media.ErrBadID) {
		t.Errorf("unexpected proxy key for a conflicting source")
	}
}

func TestNativeResolverIsolation(t *testing.T) {
	resolver := stream.NewResolver(nil, "")
	var external atomic.Int32
	resolver.Run = func(context.Context, ...string) ([]byte, error) {
		external.Add(1)
		return nil, errors.New("unexpected fallback")
	}
	for _, key := range []string{"ne123", "nd.abc"} {
		if _, err := resolver.Resolve(t.Context(), key); err == nil {
			t.Errorf("missing resolver accepted %s", key)
		}
	}
	if external.Load() != 0 {
		t.Fatal("native request escaped to YouTube")
	}
	resolver.NetEase = func(_ context.Context, id string, q stream.Quality) (stream.Stream, error) {
		return stream.Stream{URL: id + "/" + string(q)}, nil
	}
	resolver.Navidrome = func(_ context.Context, id string) (stream.Stream, error) { return stream.Stream{URL: id}, nil }
	for _, q := range []stream.Quality{stream.QualityBest, stream.QualitySaver} {
		resolver.SetQuality(q)
		for key, want := range map[string]string{"ne123": "123/" + string(q), "nd.abc": "abc"} {
			got, err := resolver.Resolve(t.Context(), key)
			if err != nil || got.URL != want {
				t.Fatalf("%s: %q %v", key, got.URL, err)
			}
		}
	}
}

func TestKugouStreamKey(t *testing.T) {
	hash := "0123456789abcdef0123456789abcdef"
	track := media.Track{ID: "kg:" + hash, Source: media.SourceKugou}
	key, err := StreamKey(track)
	if err != nil || key != "kg."+strings.ToUpper(hash) {
		t.Fatalf("Kugou StreamKey = %q, %v", key, err)
	}
	if _, err := StreamKey(media.Track{ID: "kg:short", Source: media.SourceKugou}); !errors.Is(err, media.ErrBadID) {
		t.Errorf("bad Kugou hash error = %v", err)
	}
}
