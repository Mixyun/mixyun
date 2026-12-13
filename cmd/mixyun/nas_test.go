package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

func BenchmarkNASScroll10000(bench *testing.B) {
	shell := newTestShell(bench)
	account := app.NASAccount{Folder: "https://nas.example/music/", Username: "demo"}
	tracks := make([]media.Track, 10000)
	for position := range tracks {
		tracks[position] = account.Track("Albums", fmt.Sprintf("Song %05d.flac", position))
	}
	shell.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: app.NewNASLibrary(account, tracks)}
	window := testerOf(bench, shell, 1280, 820)
	show(shell, window, "/library/nas")
	if !window.HasText(tracks[0].Title) {
		bench.Fatal("missing first row")
	}
	for range 40 {
		window.Wheel(640, 400, 0, 400)
		window.Advance(16 * time.Millisecond)
	}
	window.Advance(time.Second)
	if window.HasText(tracks[0].Title) {
		bench.Fatal("NAS list did not scroll")
	}
	visible := false
	for _, track := range tracks[1:] {
		if bounds, ok := window.Find(track.Title); ok && bounds.Y > 0 && bounds.Y < 820 {
			bench.Logf("visible after scroll: %s", track.Title)
			visible = true
			break
		}
	}
	if !visible {
		bench.Fatal("no NAS row in view")
	}
	times := make([]time.Duration, bench.N)
	bench.ResetTimer()
	for frame := range bench.N {
		distance := float32(60)
		if frame/60%2 == 1 {
			distance = -distance
		}
		started := time.Now()
		window.Wheel(640, 400, 0, distance)
		window.Advance(16 * time.Millisecond)
		times[frame] = time.Since(started)
	}
	bench.StopTimer()
	slices.Sort(times)
	bench.ReportMetric(float64(times[(len(times)*95-1)/100])/float64(time.Millisecond), "ms/p95")
}

func TestNASLibrarySearch(t *testing.T) {
	for _, width := range []int{360, 1280} {
		shell := newTestShell(t)
		window := testerOf(t, shell, width, 1400)
		account := app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}
		track := account.Track("Albums", "Snowfall.flac")
		index := app.NewNASLibrary(account, []media.Track{track})
		shell.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: index}
		show(shell, window, "/library/nas")
		if !window.HasText(track.Title) {
			t.Fatalf("%d: missing NAS library song: %v", width, window.Texts())
		}
		shell.loads["search:snow"] = &loaded[app.SearchResponse]{done: true}
		show(shell, window, searchPath("snow"))
		if !window.HasText(track.Title) {
			t.Fatalf("%d: missing search result: %v", width, window.Texts())
		}
	}
}

func TestNASSettings(t *testing.T) {
	for _, width := range []int{360, 1280} {
		s := newTestShell(t)
		w := testerOf(t, s, width, 3000)
		s.nas.expanded = true
		s.loads["nas-account"] = &loaded[app.NASAccount]{done: true}
		show(s, w, "/settings/accounts")
		if !w.HasText(locales.SyncDavFolder()) || !w.HasText(locales.SyncDavPassword()) {
			t.Fatalf("missing NAS form %d: %v", width, w.Texts())
		}
		account := app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}
		s.loads["nas-account"] = &loaded[app.NASAccount]{done: true, value: account}
		s.nas.account = account
		for i := range nasPageSize + 1 {
			s.nas.entries = append(s.nas.entries, app.NASEntry{Name: "曲目" + count(i) + ".flac"})
		}
		w.Frame()
		click(t, s, w, locales.AccountSettingsNasNext())
		if !w.HasText("曲目20.flac") || w.HasText("曲目0.flac") {
			t.Fatal("second page did not replace first")
		}
		click(t, s, w, locales.PanelAddToQueue())
		queued := account.Track("", "曲目20.flac")
		s.settle(t, func(state player.State) bool {
			return len(state.Queue) > 0 && state.Queue[len(state.Queue)-1].Track.ID == queued.ID
		})
		click(t, s, w, locales.AccountSettingsNasPrevious())
		if !w.HasText("曲目0.flac") {
			t.Fatal("missing first page")
		}
	}
}
