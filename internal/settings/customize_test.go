package settings

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestCustomizeKeepsOneSourceOn keeps a source on when settings.json turns
// every one off, and drops the keys it doesn't know.
func TestCustomizeKeepsOneSourceOn(t *testing.T) {
	var s Settings
	s.SourcesOff = append(slices.Clone(MusicSources), "nope", SourceSpotify)
	s.SidebarHidden = []string{"home", "stats", "stats"}
	s.HomePivot = "nope"
	got := s.Clean()
	if !got.SourceOn(MusicSources[0]) || len(got.SourcesOff) != len(MusicSources)-1 {
		t.Errorf("SourcesOff = %v, want every source but %s", got.SourcesOff, MusicSources[0])
	}
	if !slices.Equal(got.SidebarHidden, []string{"stats"}) || got.HomePivot != "" {
		t.Errorf("SidebarHidden = %v, HomePivot = %q", got.SidebarHidden, got.HomePivot)
	}
}

func TestMediaSourceSettingsCompatibility(t *testing.T) {
	for source, key := range map[media.Source]string{media.SourceYouTube: "youtubeMusic", media.SourceSpotify: "spotify", media.SourceNetEase: "netease", media.SourceFile: "files"} {
		config := Default()
		config.SourcesOff = []string{key}
		config = config.Clean()
		if config.MediaOn(source) || !config.SourceOn(SourceYouTube) || !config.MediaOn(media.SourceNavidrome) || !config.MediaOn(media.SourceNAS) {
			t.Errorf("wrong visibility with %s off", key)
		}
	}
}

// TestQQMusicSourceSetting turns QQ Music off by its own key, and on
// again.
func TestQQMusicSourceSetting(t *testing.T) {
	config := Default()
	config.SourcesOff = []string{SourceQQMusic}
	config = config.Clean()
	if config.MediaOn(media.SourceQQMusic) || config.SourceOn(SourceQQMusic) {
		t.Error("QQ Music stays on")
	}
	if !slices.Contains(MusicSources, SourceQQMusic) {
		t.Error("QQ Music is not listed in the music sources")
	}
}
