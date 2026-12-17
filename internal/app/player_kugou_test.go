package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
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
	prefs := settings.Default()
	prefs.SourcesOff = nil
	a.settings = testSettings(t, func(s *settings.Settings) { *s = prefs })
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

// TestKugouOfflineCacheReplay replays an already verified cached Kugou
// recording with zero network, checking the cached key against the
// requested track; misses and unverifiable identities return ErrOffline,
// and a disabled source refuses it.
func TestKugouOfflineCacheReplay(t *testing.T) {
	const hash = "8E83BF91E143C3574FCF3F5716F249E5"
	oldVerify, oldConfirm := kugouVerifyTrack, kugouConfirmAudio
	t.Cleanup(func() { kugouVerifyTrack, kugouConfirmAudio = oldVerify, oldConfirm })
	var network int
	kugouVerifyTrack = func(context.Context, media.Track) error { network++; return errors.New("network") }
	kugouConfirmAudio = func(context.Context, string, int64) error { network++; return errors.New("network") }
	n := newNetTest(t)
	prefs := settings.Default()
	prefs.SourcesOff = nil
	n.p.a.settings = testSettings(t, func(s *settings.Settings) { *s = prefs })
	n.net.Store(false)
	if n.p.a.online.Check(context.Background()) {
		t.Fatal("network probe should be offline")
	}
	n.p.a.resolver.Kugou = func(context.Context, string) (string, error) {
		network++
		return "", errors.New("network")
	}
	audioDir := filepath.Join(n.dir, "audio")
	if err := os.MkdirAll(audioDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cacheFile := filepath.Join(audioDir, stream.KugouKey(hash)+".mp3")
	if err := os.WriteFile(cacheFile, []byte("verified audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	track := media.Track{
		ID: media.ID(media.SourceKugou, strings.ToLower(hash)), Source: media.SourceKugou,
		Title: "春日影", Artists: []media.Ref{{Name: "MyGO!!!!!"}}, DurationMs: 256000,
	}
	if !n.p.a.playsOffline(track) {
		t.Fatal("cached Kugou recording should play offline")
	}
	src, err := n.p.PrepareStream(context.Background(), track)
	if err != nil || !src.Cached || !strings.Contains(src.URL, "/yt/"+stream.KugouKey(hash)) || src.Track.ID != track.ID {
		t.Fatalf("offline cached replay = %+v, %v", src, err)
	}
	if network != 0 || n.runs.Load() != 0 {
		t.Fatalf("offline cache replay used network: hooks=%d yt-dlp=%d", network, n.runs.Load())
	}
	// A different recording does not hit the cache; neither does a track
	// whose identity cannot be checked.
	other := track
	other.ID = media.ID(media.SourceKugou, "0123456789ABCDEF0123456789ABCDEF")
	if n.p.a.playsOffline(other) {
		t.Error("another Kugou recording matched the cache")
	}
	if _, err := n.p.PrepareStream(context.Background(), other); !errors.Is(err, player.ErrOffline) {
		t.Errorf("offline cache miss = %v, want ErrOffline", err)
	}
	noDuration := track
	noDuration.DurationMs = 0
	noTitle := track
	noTitle.Title = ""
	for name, bad := range map[string]media.Track{"no duration": noDuration, "no title": noTitle, "bad id": func() media.Track { t := track; t.ID = "kg:bad"; return t }()} {
		if n.p.a.playsOffline(bad) {
			t.Errorf("%s should not play offline", name)
		}
		if _, err := n.p.PrepareStream(context.Background(), bad); !errors.Is(err, player.ErrOffline) {
			t.Errorf("%s offline = %v, want ErrOffline", name, err)
		}
	}
	// The source turned off refuses even a cached recording.
	off := testSettings(t, func(s *settings.Settings) { s.SourcesOff = []string{settings.SourceKugou} })
	n.p.a.settings = off
	if n.p.a.playsOffline(track) {
		t.Error("cached Kugou recording is offline eligible with the source off")
	}
	if _, err := n.p.PrepareStream(context.Background(), track); err == nil || err.Error() != "source disabled" {
		t.Errorf("offline with source off = %v, want source disabled", err)
	}
	if network != 0 || n.runs.Load() != 0 {
		t.Fatalf("offline refusals used network: hooks=%d yt-dlp=%d", network, n.runs.Load())
	}
	// A paid/restricted recording has no verified cache: offline skip.
	on := testSettings(t, func(s *settings.Settings) { s.SourcesOff = nil })
	n.p.a.settings = on
	paid := media.Track{ID: media.ID(media.SourceKugou, "B3A52A7A8E1F4D3C2B1A0F9E8D7C6B5A"), Source: media.SourceKugou, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000}
	if _, err := n.p.PrepareStream(context.Background(), paid); !errors.Is(err, player.ErrOffline) {
		t.Errorf("offline uncached paid track = %v, want ErrOffline", err)
	}
	if network != 0 || n.runs.Load() != 0 {
		t.Fatalf("offline paid refusal used network: hooks=%d yt-dlp=%d", network, n.runs.Load())
	}
}
