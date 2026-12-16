package stream

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCacheKeysSeparateNetEaseQuality(t *testing.T) {
	const key = "ne186016"
	best := CacheKeys(key, QualityBest)
	if len(best) != 5 {
		t.Fatalf("best keys = %v", best)
	}
	for i, level := range []string{"hires", "lossless", "exhigh", "higher", "standard"} {
		if best[i] != key+".best."+level {
			t.Errorf("best key %d = %q, want %s.best.%s", i, best[i], key, level)
		}
	}
	if slices.Contains(best, key) {
		t.Error("best reads the old bare NetEase key")
	}
	saver := CacheKeys(key, QualitySaver)
	if saver[len(saver)-1] != key {
		t.Errorf("saver keys = %v, want the old bare key last", saver)
	}
	for _, k := range saver[:len(saver)-1] {
		if !strings.HasPrefix(k, key+".saver.") {
			t.Errorf("saver key = %q", k)
		}
	}
	if got := CacheKeys("dQw4w9WgXcQ", QualityBest); !slices.Equal(got, []string{"dQw4w9WgXcQ"}) {
		t.Errorf("non-NetEase keys = %v", got)
	}
	if got := netEaseCacheKey("186016", QualityBest, "unknown"); got != "" {
		t.Errorf("unknown level key = %q", got)
	}
}

func TestOfflineCacheKeysIncludeBothPolicies(t *testing.T) {
	keys := OfflineCacheKeys("ne186016", QualityBest)
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[k] {
			t.Errorf("duplicate offline key %q", k)
		}
		seen[k] = true
	}
	for _, want := range []string{
		"ne186016.best.hires", "ne186016.best.standard",
		"ne186016.saver.standard", "ne186016",
	} {
		if !seen[want] {
			t.Errorf("offline keys lack %q: %v", want, keys)
		}
	}
	if got := OfflineCacheKeys("dQw4w9WgXcQ", QualityBest); !slices.Equal(got, []string{"dQw4w9WgXcQ"}) {
		t.Errorf("non-NetEase offline keys = %v", got)
	}
}

func TestProxyCachesNetEaseByQuality(t *testing.T) {
	data := bytes.Repeat([]byte("a"), 64)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	defer upstream.Close()

	r := NewResolver(nil, "")
	level := "lossless"
	r.NetEase = func(_ context.Context, _ string, _ Quality) (Stream, error) {
		return Stream{URL: upstream.URL, MimeType: "audio/flac", Size: int64(len(data)), Level: level}, nil
	}
	p := NewProxy(r)
	p.Cache = NewCache(t.TempDir(), 1<<20)
	song := NetEaseKey("186016")
	play := func() {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", Path(song), nil)
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), data) {
			t.Fatalf("play: %d, %d bytes", rec.Code, rec.Body.Len())
		}
	}
	play()
	if !p.Cache.Has("ne186016.best.lossless") {
		t.Error("best play wasn't cached under its quality-aware key")
	}
	// Data saver must not read the best cache entry, and caches its own.
	r.SetQuality(QualitySaver)
	level = "standard"
	play()
	if !p.Cache.Has("ne186016.saver.standard") {
		t.Error("saver play wasn't cached under its quality-aware key")
	}
}
