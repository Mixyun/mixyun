package app

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestKugouPrepareStreamRejectsFreshPreviewAfterFailure keeps a rejected
// audio probe from being bypassed by the resolver's fresh cache: the next
// PrepareStream probes again and re-resolves instead of playing the cached
// address.
func TestKugouPrepareStreamRejectsFreshPreviewAfterFailure(t *testing.T) {
	oldVerify, oldConfirm := kugouVerifyTrack, kugouConfirmAudio
	t.Cleanup(func() {
		kugouVerifyTrack, kugouConfirmAudio = oldVerify, oldConfirm
	})
	kugouVerifyTrack = func(context.Context, media.Track) error { return nil }
	probeErr := errors.New("short preview")
	var confirms []string
	kugouConfirmAudio = func(_ context.Context, url string, _ int64) error {
		confirms = append(confirms, url)
		if len(confirms) == 1 {
			return probeErr
		}
		return nil
	}
	a := newQuietApp(t, nil)
	var resolves int
	a.resolver.Kugou = func(context.Context, string) (string, error) {
		resolves++
		return fmt.Sprintf("https://sharefs.kugou.com/audio-%d.mp3", resolves), nil
	}
	p := &Player{a: a}
	track := media.Track{
		ID: media.ID(media.SourceKugou, "0123456789ABCDEF0123456789ABCDEF"), Source: media.SourceKugou,
		Title: "春日影", Artists: []media.Ref{{Name: "MyGO!!!!!"}}, DurationMs: 256000,
	}
	if _, err := p.PrepareStream(context.Background(), track); !errors.Is(err, probeErr) {
		t.Fatalf("first PrepareStream = %v, want probe error", err)
	}
	if len(confirms) != 1 || resolves != 1 {
		t.Fatalf("first call confirms=%d resolves=%d", len(confirms), resolves)
	}
	if _, err := p.PrepareStream(context.Background(), track); err != nil {
		t.Fatalf("retry PrepareStream = %v", err)
	}
	if len(confirms) != 2 {
		t.Fatalf("retry confirmed %d times, want 2", len(confirms))
	}
	if confirms[0] == confirms[1] {
		t.Errorf("retry reused rejected URL %q", confirms[0])
	}
	if resolves != 2 {
		t.Errorf("retry resolves = %d, want 2 after Forget", resolves)
	}
}
