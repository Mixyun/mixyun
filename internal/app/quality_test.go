package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// Exercise the actual decoder and native output adapter with local fixtures.
func qualityPlayer(t *testing.T, start audio.OutputStarter) (*App, *player.Player, *audio.Engine) {
	t.Helper()
	t.Setenv("MIXMUSIC_PREVIEW", "1")
	a := newQuietApp(t, nil)
	a.loudness = nil
	st := a.settings.Get()
	st.SaverOnMetered, st.SkipAI, st.Autoplay, st.Crossfade = true, false, false, 0
	st.SkipParts.On = false
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	e := audio.NewEngine(a.openNative, start, engineEvents{a})
	a.nativeOnce.Do(func() { a.native = e })
	p := player.New(playerServices{a}, engineStream{a, e}, connectDevice{a}, player.Saved{})
	a.goPlayer.Store(p)
	t.Cleanup(func() { p.Close(); e.Close() })
	return a, p, e
}

func TestQualitySwitchOfflineCache(t *testing.T) {
	a, p, e := qualityPlayer(t, startSilent)
	testProvider(t, a, "youtube-music", "yt")
	a.online = online.New(func(context.Context) error { return errors.New("offline") })
	a.online.Check(t.Context())
	const id = "ddddddddddd"
	data, err := os.ReadFile("../../webm/testdata/stereo-cues-front.webm")
	if err != nil {
		t.Fatal(err)
	}
	cache := func(key string) {
		cp := a.cache.Begin(key, "audio/webm", int64(len(data)))
		if cp == nil {
			t.Fatal("cannot cache", key)
		}
		cp.Write(data)
		cp.Commit()
	}
	cache(id)
	p.TakeOver([]media.Track{ytTrack(id)}, 0, time.Second, false, false, player.RepeatOff)
	eventually(t, "cached best", func() bool { l, ok := e.Loaded(); return ok && l.Ready && l.CacheKey == id && p.State().Source != nil })
	before := p.State()
	src := before.Source
	a.setMetered(true)
	if swap := (engineStream{a, e}).StageQuality(t.Context(), *src, settings.QualitySaver); swap != nil {
		t.Fatal("staged the other offline copy")
	}
	a.setMetered(false)
	if err := p.WaitPending(t.Context()); err != nil {
		t.Fatal(err)
	}
	saver := stream.StereoKey(id, stream.QualitySaver)
	cache(saver)
	a.setMetered(true)
	waitPlayer(t, p, "cached saver", func(s player.State) bool {
		l, ok := e.Loaded()
		return ok && l.CacheKey == saver && s.Source != src
	})
	after := p.State()
	if after.Playing || after.Position != time.Second || after.Queue[0].UID != before.Queue[0].UID || after.Source.URL != src.URL || after.Error != "" {
		t.Fatalf("after: %+v", after)
	}
}

type manualOutput struct{}

func (manualOutput) Stop()                {}
func (manualOutput) Delay() time.Duration { return 0 }

func TestQualitySwitchPluginWhilePaused(t *testing.T) {
	data, err := os.ReadFile("../../webm/testdata/stereo-cues-front.webm")
	if err != nil {
		t.Fatal(err)
	}
	old := pluginAudioClient
	pluginAudioClient = func([]string) *http.Client {
		return &http.Client{Transport: &pluginRangeTransport{data: data, contentType: "audio/webm"}}
	}
	t.Cleanup(func() { pluginAudioClient = old })
	started := make(chan func([]float32, int), 1)
	a, p, e := qualityPlayer(t, func(_, _ int, render func([]float32, int), _ func(error)) (audio.Output, error) {
		started <- render
		return manualOutput{}, nil
	})
	resolving, release := make(chan struct{}), make(chan struct{})
	remove, err := a.PluginSources().Register("demo", "Demo", "music", "Music", []string{"audio.example.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(ctx context.Context, tr media.Track) (pluginsources.Audio, error) {
			if pluginsources.Quality(ctx) == pluginsources.QualitySaver {
				close(resolving)
				select {
				case <-release:
				case <-ctx.Done():
					return pluginsources.Audio{}, ctx.Err()
				}
			}
			return pluginsources.Audio{URL: "https://audio.example.com/music.webm", MimeType: "audio/webm", TrackID: tr.ID}, nil
		}, pluginsources.Options{SelectQuality: true})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	tr := media.Track{ID: media.PluginSourceID("demo", "music", "1"), Source: media.PluginSource("demo", "music"), Title: "Song", DurationMs: 3000}
	p.PlayTracks([]media.Track{tr}, 0)
	var render func([]float32, int)
	select {
	case render = <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("no output")
	}
	period := make([]float32, 2*audio.Rate/50)
	eventually(t, "decoded audio", func() bool { render(period, 2); return e.Position() > 0 })
	waitPlayer(t, p, "playing", func(s player.State) bool { return s.Playing && !s.Loading })
	before := p.State()
	st := a.settings.Get()
	st.Quality = settings.QualitySaver
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	a.apply(st)
	select {
	case <-resolving:
	case <-time.After(3 * time.Second):
		t.Fatal("plugin wasn't asked for saver")
	}
	render(period, 2)
	waitPlayer(t, p, "original still advancing", func(s player.State) bool { return s.Source == before.Source && s.Position > before.Position })
	p.Pause()
	waitPlayer(t, p, "paused", func(s player.State) bool { return !s.Playing })
	render(period, 2) // finish the pause fade before positioning the deck
	p.Seek(time.Second)
	waitPlayer(t, p, "paused at seek", func(s player.State) bool { return !s.Playing && s.Position == time.Second })
	close(release)
	waitPlayer(t, p, "replacement", func(s player.State) bool { return s.Source != nil && s.Source.URL != before.Source.URL })
	after := p.State()
	l, ok := e.Loaded()
	if !ok || !l.Ready || l.URL != after.Source.LoadedURL || after.Playing || after.Loading || after.Position != time.Second || after.SeekRevision != before.SeekRevision+1 || after.Queue[0].UID != before.Queue[0].UID {
		t.Fatalf("after: %+v, loaded: %+v", after, l)
	}
	if got := infoOf(t, a, tr, after.Source).PluginQuality.Requested; got != "saver" {
		t.Fatalf("reported %q", got)
	}
}
