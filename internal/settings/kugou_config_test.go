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

// TestKugouUpgradeCompatibility keeps old settings files usable: files
// before any schema and Kuwo's schema-2 files keep their choices (including
// Kuwo's) and start Kugou off; schema 1 keeps its Kugou choice; schema 3
// keeps an opt-in across restarts; a later schema keeps its own schema and
// choices.
func TestKugouUpgradeCompatibility(t *testing.T) {
	for name, tc := range map[string]struct {
		file string
		off  bool
		keep []string
	}{
		"empty":              {`{}`, true, nil},
		"youtube off":        {`{"sourcesOff":["youtube"]}`, true, []string{"youtube"}},
		"nas off":            {`{"sourcesOff":["nas"]}`, true, []string{"nas"}},
		"qqmusic off":        {`{"sourcesOff":["qqmusic"]}`, true, []string{"qqmusic"}},
		"all but one":        {`{"sourcesOff":["netease","spotify","youtubeMusic","youtube","files","nas","podcasts","bilibili","qqmusic"]}`, true, []string{"nas", "youtube"}},
		"kuwo schema 2 off":  {`{"schema":2,"sourcesOff":["kuwo","youtube","nas"]}`, true, []string{"kuwo", "youtube", "nas"}},
		"kuwo schema 2 on":   {`{"schema":2,"sourcesOff":[]}`, true, nil},
		"kugou schema 1 on":  {`{"schema":1,"sourcesOff":[]}`, false, nil},
		"kugou schema 1 off": {`{"schema":1,"sourcesOff":["kugou","youtube"]}`, true, []string{"kugou", "youtube"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Decode([]byte(tc.file))
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			if tc.off && (got.MediaOn(media.SourceKugou) || got.SourceOn(SourceKugou)) {
				t.Fatalf("file turned Kugou on: %v", got.SourcesOff)
			}
			if !tc.off && (!got.MediaOn(media.SourceKugou) || !got.SourceOn(SourceKugou)) {
				t.Fatalf("file turned Kugou off: %v", got.SourcesOff)
			}
			if got.Schema != settingsSchema {
				t.Errorf("schema = %d, want %d", got.Schema, settingsSchema)
			}
			for _, key := range tc.keep {
				if !slices.Contains(got.SourcesOff, key) {
					t.Errorf("sourcesOff lost %q: %v", key, got.SourcesOff)
				}
			}
		})
	}

	// A user opts in under this schema, and a restart keeps it and the
	// other source choices.
	s := Default()
	s.SourcesOff = []string{SourceYouTube}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !got.MediaOn(media.SourceKugou) || got.Schema != settingsSchema || got.SourceOn(SourceYouTube) || !got.MediaOn(media.SourceNAS) {
		t.Fatalf("opt-in restart: schema %d, off %v", got.Schema, got.SourcesOff)
	}

	// A file of a later schema keeps its schema and choices, whether
	// Kugou was on or off there.
	for _, file := range []string{`{"schema":4,"sourcesOff":[]}`, `{"schema":4,"sourcesOff":["kugou","youtube"]}`} {
		got, err = Decode([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		if got.Schema != 4 {
			t.Errorf("later schema = %d, want 4 (%s)", got.Schema, file)
		}
		wantOn := file == `{"schema":4,"sourcesOff":[]}`
		if got.MediaOn(media.SourceKugou) != wantOn {
			t.Errorf("later schema Kugou on = %v, want %v (%s)", got.MediaOn(media.SourceKugou), wantOn, file)
		}
	}
}

// TestSourcesOffCountIgnoresKuwoKey counts only visible music sources: a
// hidden Kuwo key kept from schema 2 must not make the last visible switch
// look like the last source on.
func TestSourcesOffCountIgnoresKuwoKey(t *testing.T) {
	s := Default()
	s.SourcesOff = append([]string{"kuwo"}, MusicSources[:len(MusicSources)-2]...)
	if got, want := s.SourcesOffCount(), len(MusicSources)-2; got != want {
		t.Errorf("SourcesOffCount = %d, want %d", got, want)
	}
}
