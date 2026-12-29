package app

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

func TestAutomixLocalQueue(t *testing.T) {
	t.Setenv("MIXMUSIC_SILENT", "1")
	// The test has no UI event loop to service macOS media controls.
	t.Setenv("MIXMUSIC_PREVIEW", "1")
	a, music := localApp(t)
	set := a.settings.Get()
	set.Automix = true
	set.Notifications, set.DiscordPresence = false, false
	if err := a.settings.Set(set); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"PulseA", "PulseB"} {
		data := nasTestWAV(60)
		for at := 48000; at < 59*48000; at += 24000 - i*1500 {
			for f := range 240 {
				binary.LittleEndian.PutUint16(data[44+2*(at+f):], 24000)
			}
		}
		if err := os.WriteFile(filepath.Join(music, name+".wav"), data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(music, name+".lrc"), []byte("[00:10.00]one\n[00:15.00]two\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	scanned(t, a)
	var tracks []media.Track
	for _, track := range (&LocalFiles{a}).Tracks() {
		if strings.HasPrefix(track.Title, "Pulse") {
			tracks = append(tracks, track)
		}
	}
	if len(tracks) != 2 {
		t.Fatalf("found %d pulses", len(tracks))
	}
	p, err := a.startGoPlayer()
	if err != nil {
		t.Fatal(err)
	}
	p.PlayTracks(tracks, 0)
	waitPlayer(t, p, "audio", func(s player.State) bool { return s.Playing && !s.Loading })
	p.Seek(15 * time.Second)
	waitPlayer(t, p, "planned transition", func(s player.State) bool { return s.Mix.At > 0 })
	plan := p.State().Mix
	if plan.Mode != audio.Matched || plan.Start < time.Second || plan.At >= 59*time.Second {
		t.Fatal(plan)
	}
	p.RemoveAt(1)
	waitPlayer(t, p, "stale plan discarded", func(s player.State) bool { return s.Mix.At == 0 && len(s.Queue) == 1 })
	p.PlayNext(tracks[1:])
	waitPlayer(t, p, "replacement queued", func(s player.State) bool { return s.Mix.At > 0 })
	p.Seek(plan.At - 2*time.Second)
	waitPlayer(t, p, "second track", func(s player.State) bool { return s.Index == 1 && s.Playing })
	if st := p.State(); st.Position < time.Second || st.Mix.At != 0 || !a.nativeEngine().Fading() {
		t.Fatalf("handoff %+v", st)
	}
	p.Seek(12 * time.Second)
	waitPlayer(t, p, "seek cancels overlap", func(s player.State) bool { return !a.nativeEngine().Fading() && s.Position >= 12*time.Second })
}
