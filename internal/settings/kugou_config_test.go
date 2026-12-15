package settings

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestKugouDefaultOff keeps the experimental source off in a new install
// while every existing source stays on.
func TestKugouDefaultOff(t *testing.T) {
	s := Default()
	if s.MediaOn(media.SourceKugou) || s.SourceOn(SourceKugou) {
		t.Fatal("Kugou is on in a new install")
	}
	if s.Schema != settingsSchema || !slices.Contains(s.SourcesOff, SourceKugou) {
		t.Errorf("new install schema/sourcesOff = %d/%v", s.Schema, s.SourcesOff)
	}
	for _, source := range []media.Source{media.SourceNetEase, media.SourceSpotify, media.SourceYouTube, media.SourceFile, media.SourceNAS, media.SourceQQMusic, media.SourceBilibili} {
		if !s.MediaOn(source) {
			t.Errorf("%s is off in a new install", source)
		}
	}
}

// TestKugouUpgradeCompatibility keeps old settings files usable: their
// source choices stand and Kugou is added off; a file of this schema keeps
// the user's choice to turn it on, and a later schema keeps its choices.
func TestKugouUpgradeCompatibility(t *testing.T) {
	for name, file := range map[string]string{
		"empty":       `{}`,
		"youtube off": `{"sourcesOff":["youtube"]}`,
		"nas off":     `{"sourcesOff":["nas"]}`,
		"qqmusic off": `{"sourcesOff":["qqmusic"]}`,
		"all but one": `{"sourcesOff":["netease","spotify","youtubeMusic","youtube","files","nas","podcasts","bilibili","qqmusic"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Decode([]byte(file))
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			if got.MediaOn(media.SourceKugou) || got.SourceOn(SourceKugou) {
				t.Fatalf("old settings turned Kugou on: %v", got.SourcesOff)
			}
			if got.Schema != settingsSchema {
				t.Errorf("schema = %d, want %d", got.Schema, settingsSchema)
			}
			if name == "youtube off" && (got.SourceOn(SourceYouTube) || !got.MediaOn(media.SourceNetEase)) {
				t.Errorf("other choices changed: %v", got.SourcesOff)
			}
			if name == "nas off" && (got.MediaOn(media.SourceNAS) || got.SourceOn(SourceNAS)) {
				t.Errorf("NAS choice changed: %v", got.SourcesOff)
			}
		})
	}

	// This schema's file may turn Kugou on; Decode keeps that choice.
	s := Default()
	s.SourcesOff = []string{}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !got.MediaOn(media.SourceKugou) || got.Schema != settingsSchema {
		t.Fatalf("schema file turned Kugou off: schema %d, off %v", got.Schema, got.SourcesOff)
	}

	// A file of a later schema keeps its schema and choices.
	got, err = Decode([]byte(`{"schema":2,"sourcesOff":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Schema != 2 || !got.MediaOn(media.SourceKugou) {
		t.Errorf("later schema = %d, off %v", got.Schema, got.SourcesOff)
	}
}
