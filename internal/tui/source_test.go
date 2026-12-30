package tui

import (
	"testing"

	"github.com/mixyun/mixyun/internal/media"
)

func TestSourceBadge(t *testing.T) {
	for source, want := range map[media.Source]string{} {
		if got := sourceBadge(source); got != want {
			t.Errorf("sourceBadge(%q) = %q, want %q", source, got, want)
		}
	}
}
