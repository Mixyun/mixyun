package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
		window.Wheel(ui.Point{X: 640, Y: 400}, 0, 400, false, 0)
		window.Advance(16 * time.Millisecond)
	}
	window.Advance(time.Second)
	if window.HasText(tracks[0].Title) {
		bench.Fatal("NAS list did not scroll")
	}
	checkRow := func() (int, float32) {
		bench.Helper()
		for index, track := range tracks {
			bounds, found := window.Find(track.Title)
			if found && bounds.W > 0 && bounds.Y >= 300 && bounds.Y < 500 {
				bench.Logf("center row: %s at %.1f, offset %.1f", track.Title, bounds.Y, shell.pageY())
				return index, bounds.Y
			}
		}
		bench.Fatal("no NAS song near the center of the window")
		return -1, 0
	}
	warm, warmTop := checkRow()
	startY := shell.pageY()
	var downY, upY float32
	times := make([]time.Duration, bench.N)
	bench.ResetTimer()
	for frame := range bench.N {
		distance := float32(60)
		if frame/60%2 == 1 {
			distance = -distance
		}
		started := time.Now()
		window.Wheel(ui.Point{X: 640, Y: 400}, 0, distance, false, 0)
		window.Advance(16 * time.Millisecond)
		times[frame] = time.Since(started)
		if frame == 59 {
			downY = shell.pageY()
		} else if frame == 119 {
			upY = shell.pageY()
		}
	}
	bench.StopTimer()
	window.Advance(time.Second)
	end, endTop := checkRow()
	if bench.N >= 60 && downY <= startY || bench.N >= 120 && upY >= downY {
		bench.Fatalf("NAS scroll offsets: start %.1f, down %.1f, up %.1f", startY, downY, upY)
	}
	wantTop := warmTop + float32(end-warm)*shell.lk.row - (shell.pageY() - startY)
	if endTop < wantTop-1 || endTop > wantTop+1 {
		bench.Fatalf("row %d at %.1f, want %.1f after scrolling", end, endTop, wantTop)
	}
	slices.Sort(times)
	bench.ReportMetric(float64(times[(len(times)*95-1)/100])/float64(time.Millisecond), "ms/p95")
}

func TestNASLibrarySearch(t *testing.T) {
	for _, width := range []int{360, 1280} {
		shell := newTestShell(t)
		window := testerOf(t, shell, width, 1400)
		account := app.NASAccount{Folder: "https://nas.example/music/", Username: "user"}
		track := account.Track("Albums", "Snowfall.flac")
		track.Artwork = localGIF(t, shell, "nas.gif", solidGIF(t, 64, 64, 10, gifColors...)).Artwork
		checkCover := func() {
			t.Helper()
			window.Frame()
			for key := range shell.art.m {
				if key.url == track.Artwork[0].URL {
					return
				}
			}
			t.Fatalf("%d: NAS row did not request artwork", width)
		}
		index := app.NewNASLibrary(account, []media.Track{track})
		shell.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: index}
		show(shell, window, "/library/nas")
		if !window.HasText(track.Title) {
			t.Fatalf("%d: missing NAS library song: %v", width, window.Texts())
		}
		checkCover()
		if width == 1280 {
			menu := menuOf(t, window, track.Title)
			if slices.Contains(menu, locales.PanelStartRadio()) || !slices.Contains(menu, locales.PanelAddToQueue()) {
				t.Fatalf("NAS menu: %v", menu)
			}
		}
		clear(shell.art.m)
		shell.loads["search:snow"] = &loaded[app.SearchResponse]{done: true}
		show(shell, window, searchPath("snow"))
		if !window.HasText(track.Title) {
			t.Fatalf("%d: missing search result: %v", width, window.Texts())
		}
		checkCover()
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
		s.refreshPageView()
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
