package tui

import (
	"encoding/json"
	"slices"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// lyricsSettingsKey names the settings that change a track's lyrics bundle,
// so a settings change makes the cache fetch again.
func lyricsSettingsKey(set settings.Settings) string {
	sourcesOff := slices.Clone(set.Customize.SourcesOff)
	slices.Sort(sourcesOff)
	key := struct {
		SourcesOff  []string          `json:"sourcesOff"`
		Sources     string            `json:"sources"`
		Offset      int               `json:"offset"`
		Translate   []string          `json:"translate"`
		Romanize    map[string]string `json:"romanize"`
		TranslateTo string            `json:"translateTo"`
	}{
		SourcesOff:  sourcesOff,
		Sources:     lyricssources.SetupKey(set.Lyrics),
		Offset:      set.Lyrics.LyricsOffset,
		Translate:   set.Lyrics.LyricsTranslate,
		Romanize:    set.Lyrics.LyricsRomanize,
		TranslateTo: set.Translation.LyricsTranslateTo,
	}
	b, _ := json.Marshal(key)
	return string(b)
}
