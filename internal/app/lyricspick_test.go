package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func preferenceCatalog(t *testing.T, dir string) *Catalog {
	t.Helper()
	a := &App{
		lyricsPicks:  newLyricsPicks(dir),
		lyricsMemo:   newMemo[lyrics.Lyrics](4),
		lyricsOffset: newLyricsOffsets(filepath.Join(t.TempDir(), "lyrics-offsets")),
		settings:     testSettings(t),
	}
	return &Catalog{a: a}
}

// TestLyricsPreferenceKeptRoundTrip stores a track's choice of candidate,
// translation source, timing and version confirmation, reads it back in
// the next run, and clears it.
func TestLyricsPreferenceKeptRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lyrics-picks")
	c := preferenceCatalog(t, dir)
	pref := LyricsPreference{
		SourceKey:         settings.SourceNetEase,
		SourceName:        "NetEase Cloud Music",
		TranslationSource: TranslationNetEase,
		OffsetMs:          350,
		VersionConfirmed:  true,
		RecordingVersion:  "live",
	}
	if err := c.SetLyricsPreference(aSong, pref); err != nil {
		t.Fatal(err)
	}
	got := c.LyricsPreference(aSong)
	if got.Version != lyricsPickVersion || got.Track != aSong.ID || got.SourceKey != settings.SourceNetEase ||
		got.TranslationSource != TranslationNetEase || got.OffsetMs != 350 || !got.VersionConfirmed ||
		got.RecordingVersion != "live" || got.UpdatedAt == 0 {
		t.Fatalf("preference = %+v", got)
	}
	path := c.a.lyricsPicks.path(aSong.ID)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"version":1`) || !strings.Contains(string(data), `"sourceKey":"netease"`) {
		t.Errorf("file = %s", data)
	}
	// The next run reads the same preference.
	next := preferenceCatalog(t, dir)
	if again := next.LyricsPreference(aSong); again != got {
		t.Errorf("next run reads %+v, want %+v", again, got)
	}
	// A timing kept with the preference applies to the picked source's lyrics alone.
	ne := lyrics.Lyrics{Synced: true, Source: "NetEase Cloud Music"}
	other := lyrics.Lyrics{Synced: true, Source: "Unison"}
	if d := next.LyricsOffset(aSong, ne); d != 350*time.Millisecond {
		t.Errorf("picked source's timing = %v", d)
	}
	if d := next.LyricsOffset(aSong, other); d != 0 {
		t.Errorf("other source's timing = %v", d)
	}
	// Moving the lyrics through the timing controls keeps the preference in step.
	next.SetLyricsOffset(aSong, ne, -1250*time.Millisecond)
	if p := next.LyricsPreference(aSong); p.OffsetMs != -1250 {
		t.Errorf("preference timing = %d", p.OffsetMs)
	}
	if err := next.ClearLyricsPreference(aSong); err != nil {
		t.Fatal(err)
	}
	if p := next.LyricsPreference(aSong); !p.Empty() {
		t.Errorf("after clear: %+v", p)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("preference file still there: %v", err)
	}
}

// TestLyricsPreferenceMigratesVersionZero reads a file written before
// preferences had a schema version, whose "source" was a display name.
func TestLyricsPreferenceMigratesVersionZero(t *testing.T) {
	dir := t.TempDir()
	store := newLyricsPicks(dir)
	legacy := map[string]any{"track": aSong.ID, "source": "Unison", "offsetMs": 250, "versionConfirmed": true}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.path(aSong.ID), data, 0o644); err != nil {
		t.Fatal(err)
	}
	p := store.get(aSong.ID)
	if p.Version != lyricsPickVersion || p.SourceKey != settings.LyricsUnison || p.SourceName != "Unison" ||
		p.OffsetMs != 250 || !p.VersionConfirmed {
		t.Fatalf("migrated preference = %+v", p)
	}
	// A file naming another track is ignored.
	other := aSong
	other.ID = "yt:zzzzzzzzzzz"
	if p := store.get(other.ID); !p.Empty() {
		t.Errorf("another track's file read as %+v", p)
	}
}

// TestLyricsPreferenceCleansFields bounds what is stored.
func TestLyricsPreferenceCleansFields(t *testing.T) {
	c := preferenceCatalog(t, t.TempDir())
	if err := c.SetLyricsPreference(aSong, LyricsPreference{
		SourceKey: strings.Repeat("k", 200), TranslationSource: "bogus", OffsetMs: -999999,
		RecordingVersion: strings.Repeat("v", 100),
	}); err != nil {
		t.Fatal(err)
	}
	p := c.LyricsPreference(aSong)
	if p.SourceKey != "" || p.TranslationSource != "" || p.OffsetMs != -settings.MaxLyricsOffset || p.RecordingVersion != "" {
		t.Errorf("cleaned preference = %+v", p)
	}
	// Choosing nothing removes the file instead of writing an empty one.
	if err := c.SetLyricsPreference(aSong, LyricsPreference{TranslationSource: TranslationAuto}); err != nil {
		t.Fatal(err)
	}
	if p := c.LyricsPreference(aSong); !p.Empty() {
		t.Errorf("empty preference = %+v", p)
	}
}
