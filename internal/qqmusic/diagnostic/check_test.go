package diagnostic

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fzn0x/mixmusic/internal/qqmusic"
)

func TestClassify(t *testing.T) {
	const ms = int64(269000)
	play := func(dur int64, code int, paid bool, url string, preview bool) qqmusic.Playback {
		p := qqmusic.Playback{URL: url, Code: code, Paid: paid, Preview: preview}
		p.Song.DurationMS = dur
		return p
	}
	cases := []struct {
		want  string
		p     qqmusic.Playback
		audio int64
	}{
		{"restricted", play(ms, 104003, true, "", false), 0},
		{"unavailable", play(ms, 0, false, "", false), 0},
		{"unknown", play(ms, 2001, false, "", false), 0},
		{"unknown", play(0, 0, false, "http://a", false), 0},
		{"unknown", play(ms, 0, false, "http://a", false), 0},
		{"unknown", play(ms, 0, false, "http://a", false), 30000},
		{"preview", play(ms, 0, false, "http://a", true), ms},
		{"preview", play(ms, 0, false, "http://a", true), 30000},
		{"full", play(ms, 0, false, "http://a", false), ms},
		{"full", play(ms, 0, false, "http://a", false), ms - 2000},
		{"full", play(ms, 0, false, "http://a", false), ms + 2000},
	}
	for _, c := range cases {
		if got := classify(c.p, c.audio); got != c.want {
			t.Errorf("classify(%+v, %d) = %q, want %q", c.p, c.audio, got, c.want)
		}
	}
}

func TestReadAudioRange(t *testing.T) {
	serve := func(t *testing.T, status int, contentRange, body string) (*http.Client, string) {
		t.Helper()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "bytes=2-4" {
				t.Errorf("Range = %q, want bytes=2-4", r.Header.Get("Range"))
			}
			if contentRange != "" {
				w.Header().Set("Content-Range", contentRange)
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)
		return srv.Client(), srv.URL
	}

	client, url := serve(t, http.StatusPartialContent, "bytes 2-4/10", "abc")
	data, total, err := readAudioRange(context.Background(), client, url, 2, 3)
	if err != nil || string(data) != "abc" || total != 10 {
		t.Fatalf("readAudioRange = %q, %d, %v; want abc, 10, nil", data, total, err)
	}

	bad := []struct {
		name         string
		status       int
		contentRange string
		body         string
	}{
		{"wrong start", http.StatusPartialContent, "bytes 5-7/10", "abc"},
		{"truncated", http.StatusPartialContent, "bytes 2-4/10", "ab"},
		{"no partial", http.StatusOK, "", "abcdefghij"},
	}
	for _, c := range bad {
		client, url := serve(t, c.status, c.contentRange, c.body)
		if _, _, err := readAudioRange(context.Background(), client, url, 2, 3); err == nil {
			t.Errorf("%s: readAudioRange accepted it", c.name)
		}
	}
}
