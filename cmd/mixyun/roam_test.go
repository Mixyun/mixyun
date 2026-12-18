package main

import (
	"context"
	"encoding/json"
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/browser"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

func TestRoamLearningControls(t *testing.T) {
	for _, width := range []int{360, 1280} {
		shell := newTestShell(t)
		window := testerOf(t, shell, width, 900)
		show(shell, window, "/roam")
		if window.HasText(locales.RoamClear()) || shell.p.State().Learning {
			t.Fatalf("%d: learning enabled before opt-in", width)
		}
		click(t, shell, window, locales.RoamLearn())
		shell.settle(t, func(state player.State) bool { return state.Learning })
		window.Frame()
		click(t, shell, window, locales.RoamClear())
		click(t, shell, window, locales.RoamLearn())
		shell.settle(t, func(state player.State) bool { return !state.Learning && state.LearnedPlays == 0 })
	}
}

// TestRoamPage shows the Roam page of the rail: a tile for each built-in
// tag by era, language and genre, and one for the user's likes, all without
// any plugin installed.
func TestRoamPage(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/roam")
	for _, label := range []string{"Roaming 90后…", "Roaming 粤语…", "Roaming 摇滚…", "Roaming Your likes…"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("no tile labelled %q", label)
		}
	}
}

func TestRoamArtCoverage(t *testing.T) {
	tags := []string{app.RoamLiked}
	for _, group := range app.RoamTags {
		tags = append(tags, group...)
	}
	for _, tag := range tags {
		accent := roamAccent(tag, false)
		if accent.A != 255 {
			t.Errorf("%q: representative image has no accent", tag)
		}
		if phosphor := roamAccent(tag, true); phosphor.A != 255 || phosphor.G <= phosphor.R || phosphor.G <= phosphor.B {
			t.Errorf("%q: expected opaque green phosphor accent, got %v", tag, phosphor)
		}
	}
}

func TestRoamCardRenderedColors(t *testing.T) {
	for _, tc := range []struct {
		theme  string
		layout settings.Layout
	}{
		{"material-dark", settings.LayoutExpressive},
		{"daylight", settings.LayoutTiles},
	} {
		t.Run(tc.theme, func(t *testing.T) {
			s := newTestShell(t)
			st := s.svc.Preferences.Get()
			st.FollowSystem, st.Theme, st.Layout, st.Panel = false, tc.theme, tc.layout, "none"
			if _, err := s.svc.Preferences.Set(st); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			// Include the genre row below the learning and directory controls.
			tt := testerOf(t, s, 1280, 1440)
			show(s, tt, "/roam")
			img := tt.Image()

			fills := map[color.RGBA]struct{}{}
			for _, tag := range []string{app.RoamLiked, "70后", "90后", "粤语", "摇滚"} {
				name := tag
				if tag == app.RoamLiked {
					name = locales.RoamLiked()
				}
				label := locales.RoamStarting(name)
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("no tile labelled %q", label)
				}
				if r.W <= 24 || r.H <= 24 || r.Y < 0 || r.Y+r.H > float32(img.Bounds().Dy()) {
					t.Fatalf("%q outside the sampled viewport: %v in %v", label, r, img.Bounds())
				}
				bg, ink := s.lk.roamTileColors(tag, false)
				want := color.RGBA{R: bg.R, G: bg.G, B: bg.B, A: bg.A}
				// Check both corners on the right, clear of the rounded edges and title.
				x := int(r.X + r.W - 12)
				for _, y := range []int{int(r.Y + 12), int(r.Y + r.H - 12)} {
					if got := img.RGBAAt(x, y); got != want {
						t.Errorf("%q at (%d, %d): got %v, want flat fill %v", label, x, y, got, want)
					}
				}
				fills[want] = struct{}{}
				if ratio := contrast(nrgba(ink), nrgba(bg)); ratio < 4.5 {
					t.Errorf("%q: title contrast %.2f:1, want at least 4.5:1", label, ratio)
				}
			}
			if len(fills) < 3 {
				t.Errorf("got %d distinct card fills, want at least 3", len(fills))
			}
		})
	}
}

func TestRoamLateFirstBatch(t *testing.T) {
	s := newTestShell(t)
	old := s.startRoamRequest()
	latest := s.startRoamRequest()
	if old.Err() != context.Canceled {
		t.Fatal("previous roam still running")
	}
	s.finishRoam(latest, "摇滚", "摇滚", testTracks[:1], nil)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 })
	s.finishRoam(old, "民谣", "民谣", testTracks[2:3], nil)
	// Use a subsequent player command as a barrier for both results.
	s.p.SetLearning(true)
	s.settle(t, func(st player.State) bool { return st.Learning })
	if cur, ok := s.p.State().Current(); !ok || cur.Track.ID != testTracks[0].ID {
		t.Fatalf("late result replaced the selected track with %q", cur.Track.ID)
	}
}

func TestRoamFirstBatchNotices(t *testing.T) {
	for _, err := range []error{nil, context.DeadlineExceeded} {
		s := newTestShell(t)
		old := s.startRoamRequest()
		latest := s.startRoamRequest()
		before := len(s.notes)
		s.finishRoam(old, "摇滚", "摇滚", nil, err)
		if len(s.notes) != before || latest.Err() != nil {
			t.Fatal("stale response affected the new request")
		}
		s.finishRoam(latest, "摇滚", "摇滚", nil, err)
		if len(s.notes) != before+1 || s.roamContext != nil {
			t.Fatal("missing retry feedback or unfinished request")
		}
	}
}

func openRoamTestShellAt(t *testing.T, dir string) *shell {
	t.Helper()
	for _, d := range []string{"data", "cache", "logs"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	settingsPath := filepath.Join(dir, "data", "settings.json")
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		if err := os.WriteFile(settingsPath, []byte(`{"layout": "tiles"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	opts := app.Options{
		DataDir:       filepath.Join(dir, "data"),
		CacheDir:      filepath.Join(dir, "cache"),
		LogsDir:       filepath.Join(dir, "logs"),
		Builtin:       builtin.FS,
		Version:       "0.4.0",
		ProblemWait:   -1,
		OutputDevices: func() ([]app.OutputDevice, error) { return nil, nil },
		Browsers:      &app.BrowserSignIn{Find: func() []browser.Browser { return nil }},
		Firewall:      &app.Firewall{},
	}
	a, err := app.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	stream := &testStream{}
	p := player.New(testPlayer{a: a}, stream, playertest.Device{}, player.Saved{})
	stream.mu.Lock()
	stream.p = p
	stream.mu.Unlock()
	t.Cleanup(p.Close)
	registerFonts()
	s := newShell(a, p)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true}
	s.loads["tools"] = &loaded[tools.Status]{done: true}
	return s
}

func TestRoamModeSwitcherAndRestartPersistence(t *testing.T) {
	dir := t.TempDir()
	s := openRoamTestShellAt(t, dir)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/roam")

	if s.svc.Roam.Mode() != recommend.RoamBalanced {
		t.Fatalf("default mode = %q, want balanced", s.svc.Roam.Mode())
	}
	if !tt.HasText(locales.RoamModeBalancedDesc()) {
		t.Fatalf("missing balanced mode description: %q", tt.Texts())
	}

	click(t, s, tt, s.lk.words(locales.RoamModeFamiliar()))
	if s.svc.Roam.Mode() != recommend.RoamFamiliar {
		t.Fatalf("after click Familiar, mode = %q", s.svc.Roam.Mode())
	}
	if !tt.HasText(locales.RoamModeFamiliarDesc()) {
		t.Fatalf("missing familiar mode description: %q", tt.Texts())
	}

	balRect, ok := tt.Find(s.lk.words(locales.RoamModeBalanced()))
	if !ok {
		t.Fatal("missing balanced mode segment")
	}
	tt.ClickAt(balRect.X+balRect.W+12, balRect.Y+balRect.H/2)
	s.drain()
	tt.Frame()
	click(t, s, tt, locales.RoamLearn())
	s.settle(t, func(st player.State) bool { return st.Learning })
	if s.svc.Roam.Mode() != recommend.RoamExplore || !s.svc.Roam.Learning() {
		t.Fatalf("before restart: mode=%q learning=%v", s.svc.Roam.Mode(), s.svc.Roam.Learning())
	}

	// Simulate restart with a fresh App + Player + shell on the same DataDir.
	s.p.Close()
	s.a.Close()
	restarted := openRoamTestShellAt(t, dir)
	tt2 := testerOf(t, restarted, 1280, 900)
	show(restarted, tt2, "/roam")
	if restarted.svc.Roam.Mode() != recommend.RoamExplore {
		t.Fatalf("after restart: mode = %q, want explore", restarted.svc.Roam.Mode())
	}
	if !restarted.svc.Roam.Learning() || !restarted.p.State().Learning {
		t.Fatalf("after restart: learning not persisted (svc=%v player=%v)", restarted.svc.Roam.Learning(), restarted.p.State().Learning)
	}
	if !tt2.HasText(locales.RoamModeExploreDesc()) {
		t.Fatalf("after restart: missing explore description: %q", tt2.Texts())
	}
}

func TestRoamReasonsAndNotInterestedUndo(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/roam")

	click(t, s, tt, locales.RoamLearn())
	s.settle(t, func(st player.State) bool { return st.Learning })

	first := media.Track{ID: "file:101", Source: media.SourceFile, Title: "Midnight Roam", Artists: []media.Ref{{Name: "Artist One"}}, Genre: "pop", DurationMs: 200000}
	second := media.Track{ID: "file:102", Source: media.SourceFile, Title: "Sunrise Drift", Artists: []media.Ref{{Name: "Artist Two"}}, Genre: "jazz", DurationMs: 200000}

	if err := s.svc.Collection.SetLiked(context.Background(), first, true); err != nil {
		t.Fatal(err)
	}
	if err := s.svc.Roam.SetMode(recommend.RoamFamiliar); err != nil {
		t.Fatal(err)
	}
	choices, err := s.svc.Roam.RankChoices(context.Background(), "pop", []media.Track{second, first})
	if err != nil {
		t.Fatal(err)
	}
	if len(choices) != 2 || choices[0].Track.ID != first.ID {
		t.Fatalf("unexpected ranked choices: %+v", choices)
	}
	tracks := []media.Track{choices[0].Track, choices[1].Track}
	req := s.startRoamRequest()
	s.finishRoam(req, "pop", "pop", tracks, nil)
	s.settle(t, func(st player.State) bool { return st.Roaming && st.Playing && len(st.Queue) == 2 })

	tt.Frame()
	if !tt.HasText(s.lk.words(locales.RoamNowTitle())) {
		t.Fatalf("missing Now roaming card: %q", tt.Texts())
	}
	wantReason := locales.RoamReasonLiked()
	if !tt.HasText(locales.RoamReasonLabel(wantReason)) {
		t.Fatalf("missing recommendation reason %q in %q", locales.RoamReasonLabel(wantReason), tt.Texts())
	}

	// Queue panel also displays the recommendation reason.
	s.panel = "queue"
	tt.Frame()
	if !tt.HasText(locales.RoamQueueLine("Artist One", wantReason)) {
		t.Fatalf("missing queue reason in %q", tt.Texts())
	}
	s.panel = ""

	// Now Playing page also displays the recommendation reason.
	show(s, tt, "/now-playing")
	if !tt.HasText(locales.RoamReasonLine(wantReason)) {
		t.Fatalf("missing now-playing reason in %q", tt.Texts())
	}

	// Negative feedback ("Not interested") on /roam dislikes, skips, and supports Undo.
	show(s, tt, "/roam")
	click(t, s, tt, locales.RoamNotInterested())
	s.settle(t, func(st player.State) bool { return st.Index == 1 && st.Playing })
	eventually(t, s, "first track disliked", func() bool { return s.a.IsDisliked(first.ID) })
	tt.Frame()
	if !tt.HasText(locales.PlayerDisliked(first.Title)) {
		t.Fatalf("missing dislike undo toast: %q", tt.Texts())
	}

	// Undo restores the track and removes dislike from both library and taste profile.
	click(t, s, tt, locales.PlayerUndo())
	s.settle(t, func(st player.State) bool { return st.Index == 0 && st.Playing })
	eventually(t, s, "dislike undone", func() bool { return !s.a.IsDisliked(first.ID) })
	for _, item := range s.svc.Roam.Summary() {
		if item.Kind == "track" && item.Key == first.ID && (item.Disliked || !item.Liked) {
			t.Fatalf("taste profile after undo = %+v, want liked restored and not disliked", item)
		}
	}
}

func TestRoamPreferencesDialogSummaryExportAndClear(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/roam")

	click(t, s, tt, locales.RoamLearn())
	s.settle(t, func(st player.State) bool { return st.Learning })

	song := media.Track{ID: "file:201", Source: media.SourceFile, Title: "Neon Echo", Artists: []media.Ref{{Name: "Echoes"}}, Genre: "synthwave"}
	if err := s.svc.Collection.SetLiked(context.Background(), song, true); err != nil {
		t.Fatal(err)
	}

	click(t, s, tt, locales.RoamPreferences())
	if !tt.HasText(locales.RoamPrefsTitle()) || !tt.HasText(locales.RoamLocalPrivacy()) {
		t.Fatalf("preferences dialog did not open: %q", tt.Texts())
	}
	if !tt.HasText("Neon Echo - Echoes") {
		t.Fatalf("preferences summary missing track label: %q", tt.Texts())
	}

	exportPath := filepath.Join(t.TempDir(), "taste-export.json")
	wasSave := saveFileDialog
	saveFileDialog = func(mygo.SaveDialogOptions) (string, error) { return exportPath, nil }
	t.Cleanup(func() { saveFileDialog = wasSave })

	click(t, s, tt, locales.RoamExport())
	eventually(t, s, "exported file written", func() bool {
		_, err := os.Stat(exportPath)
		return err == nil
	})
	tt.Frame()
	if !tt.HasText(locales.RoamExported("taste-export.json")) {
		t.Fatalf("missing export toast: %q", tt.Texts())
	}
	data, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	var exported app.RoamExport
	if err := json.Unmarshal(data, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported.Preferences) == 0 {
		t.Fatalf("exported preferences empty: %s", data)
	}

	// Clear records from inside the preferences dialog.
	click(t, s, tt, locales.RoamClear())
	if got := s.svc.Roam.Summary(); len(got) != 0 {
		t.Fatalf("summary after clear = %+v, want empty", got)
	}
	if !tt.HasText(locales.RoamPrefsEmpty()) {
		t.Fatalf("missing empty state after clear: %q", tt.Texts())
	}
}

type failingRoamPlayer struct{ testPlayer }

func (p failingRoamPlayer) Prepare(ctx context.Context, t media.Track) (player.Source, error) {
	if t.ID == "file:301" {
		return player.Source{}, errors.New("network timeout")
	}
	return p.testPlayer.Prepare(ctx, t)
}

func TestRoamUIPlaybackFailureDoesNotRecordSkip(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return failingRoamPlayer{testPlayer{a: a}} }, player.Saved{})
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/roam")

	click(t, s, tt, locales.RoamLearn())
	s.settle(t, func(st player.State) bool { return st.Learning })

	bad := media.Track{ID: "file:301", Source: media.SourceFile, Title: "Broken Stream", Artists: []media.Ref{{Name: "BadNet"}}, Genre: "pop", DurationMs: 200000}
	good := media.Track{ID: "file:302", Source: media.SourceFile, Title: "Good Stream", Artists: []media.Ref{{Name: "GoodNet"}}, Genre: "pop", DurationMs: 200000}
	third := media.Track{ID: "file:303", Source: media.SourceFile, Title: "Third Stream", Artists: []media.Ref{{Name: "ThirdNet"}}, Genre: "pop", DurationMs: 200000}
	s.p.PlayTracks([]media.Track{bad, good, third}, 0)

	// Wait for network timeout failure on file:301 to advance to file:302.
	s.settle(t, func(st player.State) bool { return st.Index == 1 && st.Playing && !st.Loading })

	// Also ensure advancing while stalled/buffering does NOT record a user skip.
	s.p.Time(5*time.Second, 200*time.Second)
	s.p.Buffering(true)
	s.settle(t, func(st player.State) bool { return st.Buffering })
	s.p.Next()
	s.settle(t, func(st player.State) bool { return st.Index == 2 && st.Playing })

	time.Sleep(25 * time.Millisecond)
	s.drain()
	if got := s.svc.Roam.Summary(); len(got) != 0 {
		t.Fatalf("playback error or stalled skip recorded preference: %+v", got)
	}
}

// TestRoamWithoutPluginsPlaysLocalLibrary checks the built-in roam page
// works with no plugin installed: the user's local likes play, show the
// recommendation reason, and stay manageable in the local profile.
func TestRoamWithoutPluginsPlaysLocalLibrary(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/roam")
	click(t, s, tt, locales.RoamLearn())
	s.settle(t, func(st player.State) bool { return st.Learning })
	tt.Frame()

	tracks := []media.Track{
		{ID: "file:roam-ui-1", Source: media.SourceFile, Title: "Local Night", Artists: []media.Ref{{Name: "Local Artist"}}, Genre: "pop", DurationMs: 200000},
		{ID: "file:roam-ui-2", Source: media.SourceFile, Title: "Local Morning", Artists: []media.Ref{{Name: "Another Local"}}, Genre: "jazz", DurationMs: 200000},
	}
	for _, track := range tracks {
		if err := s.svc.Collection.SetLiked(context.Background(), track, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(s.a.PluginSources().List()); got != 0 {
		t.Fatalf("plugin sources = %d, want none", got)
	}
	s.drain()
	tt.Frame()
	click(t, s, tt, locales.RoamStarting(locales.RoamLiked()))
	s.settle(t, func(st player.State) bool { return st.Roaming && st.Playing && len(st.Queue) == len(tracks) })
	tt.Frame()
	if !tt.HasText(s.lk.words(locales.RoamNowTitle())) {
		t.Fatalf("missing Now roaming card: %q", tt.Texts())
	}
	if !tt.HasText(locales.RoamReasonLabel(locales.RoamReasonLiked())) {
		t.Fatalf("missing local recommendation reason: %q", tt.Texts())
	}
	if items := s.svc.Roam.Summary(); len(items) == 0 {
		t.Fatal("local taste profile recorded no preferences")
	}
}
