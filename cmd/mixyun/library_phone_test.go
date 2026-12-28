package main

import (
	"context"
	"os"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestPhoneLibraryOpensSections(t *testing.T) {
	asDevice(t, "android", 320, 640)
	s := newTestShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.Layout = settings.LayoutBlend }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	track := media.Track{ID: "yt:moon", Source: media.SourceYouTube, Title: "Moon in the Water"}
	if err := s.svc.Collection.SetLiked(context.Background(), track, true); err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 320, 640)
	tapOn(t, s, tt, locales.RailLibrary())
	if !tt.HasText(track.Title) || !tt.HasText(locales.SourcesFiles()) || tt.HasText("Spotify") {
		t.Fatalf("library index shows %q", tt.Texts())
	}
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-library-320")
	}
	tapOn(t, s, tt, locales.LibraryLiked())
	if s.router.Path() != "/library/liked" || s.router.Title() != locales.LibraryLiked() || !tt.HasText(track.Title) || tt.HasText(locales.SourcesFiles()) {
		t.Fatalf("liked library page %q (%q) shows %q", s.router.Path(), s.router.Title(), tt.Texts())
	}
	tapOn(t, s, tt, locales.TopbarBack())
	if s.router.Path() != "/library" || !tt.HasText(locales.SourcesFiles()) {
		t.Fatalf("Back did not return to the library index: %q, %q", s.router.Path(), tt.Texts())
	}
}
