package settings

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestJellyfinSourceSetting turns Jellyfin off by its own key and on again.
func TestJellyfinSourceSetting(t *testing.T) {
	if !slices.Contains(MusicSources, SourceJellyfin) {
		t.Fatal("Jellyfin is not listed in the music sources")
	}
	config := Default()
	if !config.MediaOn(media.SourceJellyfin) || !config.SourceOn(SourceJellyfin) {
		t.Fatal("Jellyfin is off by default")
	}
	config.SourcesOff = []string{SourceJellyfin}
	config = config.Clean()
	if config.MediaOn(media.SourceJellyfin) || config.SourceOn(SourceJellyfin) {
		t.Fatal("Jellyfin stays on when turned off")
	}
}
