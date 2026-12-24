package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

type pluginRangeTransport struct {
	data        []byte
	contentType string
	status      int
}

func (t *pluginRangeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.status != 0 && t.status != http.StatusPartialContent {
		return &http.Response{StatusCode: t.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("no")), Request: req}, nil
	}
	value := strings.TrimPrefix(req.Header.Get("Range"), "bytes=")
	parts := strings.Split(value, "-")
	start, _ := strconv.ParseInt(parts[0], 10, 64)
	end := int64(len(t.data) - 1)
	if len(parts) > 1 {
		if asked, err := strconv.ParseInt(parts[1], 10, 64); err == nil && asked < end {
			end = asked
		}
	}
	if start > end || start < 0 || start >= int64(len(t.data)) {
		return &http.Response{StatusCode: http.StatusRequestedRangeNotSatisfiable, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	}
	body := t.data[start : end+1]
	header := http.Header{}
	header.Set("Content-Type", t.contentType)
	header.Set("Content-Range", "bytes "+strconv.FormatInt(start, 10)+"-"+strconv.FormatInt(end, 10)+"/"+strconv.Itoa(len(t.data)))
	return &http.Response{StatusCode: http.StatusPartialContent, Status: "206 Partial Content", Header: header,
		Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req}, nil
}

func registerAppSource(t *testing.T, a *App, resolve pluginsources.ResolveFunc) func() {
	t.Helper()
	remove, err := a.PluginSources().Register("kugou", "Kugou", "kugou", "Kugou", []string{"*.kugou.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil }, resolve)
	if err != nil {
		t.Fatal(err)
	}
	return remove
}

func TestLegacyNetEasePlayback(t *testing.T) {
	a := &App{}
	track := media.Track{ID: "ne:722941", Source: "netease", Title: "Song"}
	if a.trackSourceEnabled(track) {
		t.Fatal("missing plugin enabled")
	}
	remove, err := a.PluginSources().Register("netease", "NetEase", "netease", "NetEase", []string{"audio.example.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(_ context.Context, tr media.Track) (pluginsources.Audio, error) {
			return pluginsources.Audio{URL: "https://audio.example.com/song.mp3", TrackID: tr.ID, MimeType: "audio/mpeg"}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	src, err := (&Player{a}).Prepare(t.Context(), track)
	if err != nil || !a.trackSourceEnabled(track) || src.Track.ID != "pl:netease/netease:722941" {
		t.Fatalf("source: %+v, %v", src, err)
	}
	for _, bad := range []media.Track{{ID: "722941"}, {ID: "ne:abc"}, {ID: "ne:123", Source: media.SourceYouTube}} {
		if pluginRecording(bad).ID != bad.ID {
			t.Fatalf("unexpected migration: %v", bad)
		}
	}
}

func TestSkipUnrelatedYouTubeLyrics(t *testing.T) {
	c := &Catalog{a: &App{}}
	for _, id := range []string{"pl:bilibili/bilibili:BV123", "pl:netease/netease:123", "nd:123", "nas:123", "jf:123", "file:123"} {
		if _, err := c.youtubeRecording(t.Context(), media.Track{ID: id}); err != errNotAsked {
			t.Errorf("%s: %v", id, err)
		}
	}
}

func TestPreparePluginStreamHoldsValidatedAudio(t *testing.T) {
	a := &App{}
	remove := registerAppSource(t, a, func(_ context.Context, track media.Track) (pluginsources.Audio, error) {
		return pluginsources.Audio{URL: "https://audio.kugou.com/a.mp3?sign=temp", MimeType: "audio/mpeg"}, nil
	})
	defer remove()
	track := media.Track{ID: "pl:kugou/kugou:ABC", Source: media.PluginSource("kugou", "kugou"), Title: "Song"}
	src, err := (&Player{a: a}).PrepareStream(t.Context(), track)
	if err != nil {
		t.Fatal(err)
	}
	prefix := schemeURL(streamScheme) + "plugin/"
	if !strings.HasPrefix(src.URL, prefix) || src.Mode != PlaybackStream {
		t.Fatalf("source = %+v", src)
	}
	if strings.Contains(src.URL, "kugou") || strings.Contains(src.URL, "temp") {
		t.Fatalf("temporary address leaked into stream URL: %q", src.URL)
	}
	token := strings.TrimPrefix(src.URL, prefix)
	if held, ok := a.PluginSources().Held(token); !ok || held.Audio.URL != "https://audio.kugou.com/a.mp3?sign=temp" {
		t.Fatalf("held = %+v, %v", held, ok)
	}
	// Disabling the plugin drops the handle and refuses the prepared stream.
	svc := playerServices{a: a}
	if !svc.PluginPreloadValid(playerSource(src)) {
		t.Fatal("newly prepared plugin stream unavailable")
	}
	remove()
	if svc.PluginPreloadValid(playerSource(src)) {
		t.Fatal("disabled plugin retained a preload")
	}
	if _, err := a.openNative(t.Context(), src.URL, func() bool { return false }); err == nil {
		t.Fatal("disabled source's prepared stream opened")
	}
	if _, err := (&Player{a: a}).PrepareStream(t.Context(), track); err == nil || !strings.Contains(err.Error(), "source disabled") {
		t.Fatalf("prepare after disable = %v", err)
	}
}

func TestOpenPluginAudioRangesAndChecksAudio(t *testing.T) {
	audioData := append([]byte("ID3"), bytes.Repeat([]byte{0x55}, 4096)...)
	old := pluginAudioClient
	pluginAudioClient = func(hosts []string) *http.Client {
		return &http.Client{Transport: &pluginRangeTransport{data: audioData, contentType: "audio/mpeg"}}
	}
	t.Cleanup(func() { pluginAudioClient = old })
	a := &App{}
	remove := registerAppSource(t, a, func(context.Context, media.Track) (pluginsources.Audio, error) {
		return pluginsources.Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg"}, nil
	})
	defer remove()
	track := media.Track{ID: "pl:kugou/kugou:ABC", Source: media.PluginSource("kugou", "kugou"), Title: "Song"}
	src, err := (&Player{a: a}).PrepareStream(t.Context(), track)
	if err != nil {
		t.Fatal(err)
	}
	source, err := a.openNative(t.Context(), src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	got, err := io.ReadAll(source)
	if err != nil || !bytes.Equal(got, audioData) {
		t.Fatalf("read %d bytes, %v", len(got), err)
	}
	if pos, err := source.Seek(1024, io.SeekStart); err != nil || pos != 1024 {
		t.Fatalf("seek = %d, %v", pos, err)
	}
	buf := make([]byte, 8)
	if n, err := source.Read(buf); err != nil || n != 8 || !bytes.Equal(buf, audioData[1024:1032]) {
		t.Fatalf("seek read = %d %x, %v", n, buf, err)
	}
}

func TestOpenPluginAudioRefusesNonAudioAndBadRange(t *testing.T) {
	for _, tc := range []struct {
		name string
		tr   *pluginRangeTransport
	}{
		{"html content type", &pluginRangeTransport{data: []byte("<html>no</html>"), contentType: "text/html"}},
		{"html body", &pluginRangeTransport{data: []byte("<html>no</html>"), contentType: "audio/mpeg"}},
		{"bad status", &pluginRangeTransport{status: http.StatusNotFound}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := pluginAudioClient
			pluginAudioClient = func(hosts []string) *http.Client {
				return &http.Client{Transport: tc.tr}
			}
			t.Cleanup(func() { pluginAudioClient = old })
			a := &App{}
			remove := registerAppSource(t, a, func(context.Context, media.Track) (pluginsources.Audio, error) {
				return pluginsources.Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg"}, nil
			})
			defer remove()
			track := media.Track{ID: "pl:kugou/kugou:ABC", Source: media.PluginSource("kugou", "kugou"), Title: "Song"}
			src, err := (&Player{a: a}).PrepareStream(t.Context(), track)
			if err != nil {
				t.Fatal(err)
			}
			_, err = a.openNative(t.Context(), src.URL, func() bool { return false })
			if err == nil || errors.Is(err, context.Canceled) {
				t.Fatalf("unsafe audio opened: %v", err)
			}
		})
	}
}

func TestOpenPluginAudioRejectsBadToken(t *testing.T) {
	a := &App{}
	if _, err := a.openPluginAudio(t.Context(), "../bad", func() bool { return false }); err == nil {
		t.Fatal("bad token accepted")
	}
}

func TestOpenPluginAudioForwardsValidatedHeaders(t *testing.T) {
	audioData := append([]byte("ID3"), bytes.Repeat([]byte{0x55}, 4096)...)
	var gotReferer, gotUA string
	base := &pluginRangeTransport{data: audioData, contentType: "audio/mpeg"}
	old := pluginAudioClient
	pluginAudioClient = func(hosts []string) *http.Client {
		return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotReferer = req.Header.Get("Referer")
			gotUA = req.Header.Get("User-Agent")
			return base.RoundTrip(req)
		})}
	}
	t.Cleanup(func() { pluginAudioClient = old })
	a := &App{}
	remove := registerAppSource(t, a, func(context.Context, media.Track) (pluginsources.Audio, error) {
		return pluginsources.Audio{
			URL:      "https://audio.kugou.com/a.mp3",
			MimeType: "audio/mpeg",
			Headers:  map[string]string{"Referer": "https://www.kugou.com/", "User-Agent": "MixyunTest/1.0"},
		}, nil
	})
	defer remove()
	track := media.Track{ID: "pl:kugou/kugou:ABC", Source: media.PluginSource("kugou", "kugou"), Title: "Song"}
	src, err := (&Player{a: a}).PrepareStream(t.Context(), track)
	if err != nil {
		t.Fatal(err)
	}
	source, err := a.openNative(t.Context(), src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if gotReferer != "https://www.kugou.com/" || gotUA != "MixyunTest/1.0" {
		t.Fatalf("headers = Referer:%q UA:%q", gotReferer, gotUA)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
