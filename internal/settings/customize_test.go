package settings

import (
	"slices"
	"testing"

	"github.com/mixyun/mixyun/internal/media"
)

func TestCustomizeAllowsNoSources(t *testing.T) {
	var s Settings
	s.SourcesOff = append(slices.Clone(MusicSources), "nope", SourceSpotify)
	s.SidebarHidden = []string{"home", "stats", "stats", "explore"}
	s.HomePivot = "nope"
	got := s.Clean()
	if got.SourceOn(MusicSources[0]) || len(got.SourcesOff) != len(MusicSources) {
		t.Errorf("SourcesOff = %v, want every source", got.SourcesOff)
	}
	if !slices.Equal(got.SidebarHidden, []string{"stats"}) || got.HomePivot != "" {
		t.Errorf("SidebarHidden = %v, HomePivot = %q", got.SidebarHidden, got.HomePivot)
	}
}

func TestMediaSourceSettingsCompatibility(t *testing.T) {
	for source, key := range map[media.Source]string{media.SourceYouTube: "youtubeMusic", media.SourceSpotify: "spotify", media.SourceFile: "files"} {
		config := Default()
		config.SourcesOff = []string{key}
		config = config.Clean()
		if config.MediaOn(source) || !config.SourceOn(SourceYouTube) || !config.MediaOn(media.SourceNavidrome) || !config.MediaOn(media.SourceNAS) {
			t.Errorf("wrong visibility with %s off", key)
		}
	}
}
