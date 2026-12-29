package pluginsources

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func TestProvidersReplaceLegacySettingsAndDiscardRemovedCalls(t *testing.T) {
	r := New()
	r.StartProviders(nil)
	var saved settings.Settings
	saved.SourcesOff = []string{settings.SourceFiles}
	if len(r.WithProviders(saved).SourcesOff) != len(settings.MusicSources) {
		t.Fatal("a saved setting enabled a missing provider")
	}
	var remove func()
	var err error
	remove, err = r.RegisterProvider("files", func(context.Context, string, any) (json.RawMessage, error) {
		remove()
		return json.Marshal("file")
	})
	if err != nil {
		t.Fatal(err)
	}
	st := r.WithProviders(saved)
	if !st.MediaOn(media.SourceFile) || saved.MediaOn(media.SourceFile) {
		t.Fatal("registration should override the legacy preference only at runtime")
	}
	if _, err := r.Playback(t.Context(), media.Track{ID: "file:one"}, st, true); !errors.Is(err, ErrProviderMissing) {
		t.Fatalf("result survived removal: %v", err)
	}
	if r.WithProviders(saved).MediaOn(media.SourceFile) {
		t.Fatal("file provider still active")
	}
}

func TestProviderCannotChangeRecordingSource(t *testing.T) {
	r := New()
	r.StartProviders(nil)
	var completed, failed int
	observe := func(name string) func(*error) {
		return func(err *error) {
			completed++
			if *err != nil {
				failed++
			}
		}
	}
	remove, err := r.RegisterProvider("youtube-music", func(context.Context, string, any) (json.RawMessage, error) {
		return json.Marshal("file")
	}, observe)
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	st := r.WithProviders(settings.Settings{})
	if _, err := r.Playback(t.Context(), media.Track{ID: "yt:song"}, st, true); err == nil || errors.Is(err, ErrProviderMissing) {
		t.Fatalf("expected rejection of a cross-source route, got %v", err)
	}
	if completed != 1 || failed != 1 {
		t.Fatalf("completed=%d failed=%d", completed, failed)
	}
}
