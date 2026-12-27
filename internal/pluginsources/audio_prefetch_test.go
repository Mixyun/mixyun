package pluginsources

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/stream"
)

func TestPluginAudioReadAhead(t *testing.T) {
	const first = 64 << 10
	data := bytes.Repeat([]byte("ID3fixture"), 90000)
	for _, action := range []string{"continue", "seek", "close", "retry"} {
		t.Run(action, func(t *testing.T) {
			started, stopped, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var start, end int
				if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil || end-start+1 > pluginAudioBlockLimit {
					t.Errorf("range: %s", r.Header.Get("Range"))
					w.WriteHeader(400)
					return
				}
				if start == first && requests.Add(1) == 1 {
					close(started)
					defer close(stopped)
					if action == "retry" {
						w.WriteHeader(503)
						return
					}
					select {
					case <-release:
					case <-r.Context().Done():
						return
					}
				}
				http.ServeContent(w, r, "fixture.mp3", time.Time{}, bytes.NewReader(data))
			}))
			defer srv.Close()
			req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			r := &pluginAudio{client: srv.Client(), request: req, stall: 3 * time.Second}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			r.Ranges, err = stream.OpenRangeReader(ctx, r.bufferedBlock)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			wait := func(ch chan struct{}) {
				t.Helper()
				select {
				case <-ch:
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			// The second response is blocked, but the first block must be playable.
			wait(started)
			buf := make([]byte, first)
			if _, err := io.ReadFull(r, buf); err != nil || !bytes.Equal(buf, data[:first]) {
				t.Fatalf("first block: %v", err)
			}
			pos := first
			switch action {
			case "close":
				r.Close()
				wait(stopped)
				return
			case "seek":
				pos = len(data) - 1024
				if _, err := r.Seek(int64(pos), io.SeekStart); err != nil {
					t.Fatal(err)
				}
			case "continue":
				close(release)
			}
			got, err := io.ReadAll(r)
			if err != nil || !bytes.Equal(got, data[pos:]) {
				t.Fatalf("read %d bytes: %v", len(got), err)
			}
			wait(stopped)
			want := int32(1)
			if action == "retry" {
				want++
			}
			if n := requests.Load(); n != want {
				t.Fatalf("second block fetched %d times, want %d", n, want)
			}
		})
	}
}
