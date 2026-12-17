package tui

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestSourceBadge(t *testing.T) {
	for source, want := range map[media.Source]string{
		media.SourceQQMusic:  "QQ Music",
		media.SourceKugou:    "Kugou Music",
		media.SourceBilibili: "Bilibili",
	} {
		if got := sourceBadge(source); got != want {
			t.Errorf("sourceBadge(%q) = %q, want %q", source, got, want)
		}
	}
}
