package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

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
		click(t, shell, window, locales.RoamPreferences())
		if shell.p.State().Learning {
			t.Fatal("learning enabled before opt-in")
		}
		click(t, shell, window, locales.RoamLearn())
		shell.settle(t, func(st player.State) bool { return st.Learning })
		// A dialog rebuild before playback publishes another frame must keep the saved choice.
		shell.refreshDialogs()
		window.Frame()
		click(t, shell, window, locales.RoamLearn())
		shell.settle(t, func(st player.State) bool { return !st.Learning })
	}
}

func TestRoamPage(t *testing.T) {
	for _, path := range []string{"/roam", "/roam/styles/1000"} {
		s := newTestShell(t)
		tt := testerOf(t, s, 1280, 900)
		show(s, tt, path)
		if !tt.HasText(locales.RoamStart()) || tt.HasText("By era") || tt.HasText("Browse genres") {
			t.Fatalf("unexpected page %q", tt.Texts())
		}
	}
}

func TestRoamPreviewPlay(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 780, 820)
	show(s, tt, "/roam")
	track := testTracks[2]
	s.loads["roam-preview"] = &loaded[[]recommend.Choice]{done: true, value: []recommend.Choice{{Track: track}}}
	req := s.startRoamRequest()
	tt.Frame()
	click(t, s, tt, locales.PanelPlayTrack(track.Title))
	s.finishRoam(req, testTracks[:2], nil)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == track.ID && st.Playing && !st.Roaming && len(st.Queue) == 1
	})
	if req.Err() == nil || s.roamContext != nil {
		t.Fatal("preview left a pending batch active")
	}
}

func TestRoamLateFirstBatch(t *testing.T) {
	s := newTestShell(t)
	old := s.startRoamRequest()
	latest := s.startRoamRequest()
	if old.Err() != context.Canceled {
		t.Fatal("previous roam still running")
	}
	s.finishRoam(latest, testTracks[:1], nil)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 })
	s.finishRoam(old, testTracks[2:3], nil)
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
		s.finishRoam(old, nil, err)
		if len(s.notes) != before || latest.Err() != nil {
			t.Fatal("stale response affected the new request")
		}
		s.finishRoam(latest, nil, err)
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
	if !tt.HasText(locales.RoamModeBalanced()) {
		t.Fatalf("missing balanced mode label: %q", tt.Texts())
	}

	bar, ok := tt.Find(locales.RoamModeLabel())
	if !ok {
		t.Fatal("missing mode slider")
	}
	tt.ClickAt(ui.Point{X: bar.X + 14, Y: bar.Y + bar.H/2})
	s.drain()
	tt.Frame()
	if s.roamContext != nil || len(s.p.State().Queue) != 0 {
		t.Fatal("mode switch started playback")
	}
	if s.svc.Roam.Mode() != recommend.RoamFamiliar {
		t.Fatalf("after click Familiar, mode = %q", s.svc.Roam.Mode())
	}
	if !tt.HasText(locales.RoamModeFamiliar()) {
		t.Fatalf("missing familiar mode label: %q", tt.Texts())
	}

	bar, ok = tt.Find(locales.RoamModeLabel())
	if !ok {
		t.Fatal("missing mode slider")
	}
	tt.ClickAt(ui.Point{X: bar.X + bar.W - 32, Y: bar.Y + bar.H/2})
	s.drain()
	tt.Frame()
	click(t, s, tt, locales.RoamPreferences())
	click(t, s, tt, locales.RoamLearn())
	click(t, s, tt, locales.TrackInfoClose())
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
	if !tt2.HasText(locales.RoamModeExplore()) {
		t.Fatalf("after restart: missing explore label: %q", tt2.Texts())
	}
}

func TestRoamReasonsAndNotInterestedUndo(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/roam")

	click(t, s, tt, locales.RoamPreferences())
	click(t, s, tt, locales.RoamLearn())
	click(t, s, tt, locales.TrackInfoClose())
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
	s.finishRoam(req, tracks, nil)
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
	s.refreshChrome()
	tt.Frame()
	if !tt.HasText(locales.RoamQueueLine("Artist One", wantReason)) {
		t.Fatalf("missing queue reason in %q", tt.Texts())
	}
	s.panel = ""
	s.refreshChrome()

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

	click(t, s, tt, locales.RoamPreferences())
	click(t, s, tt, locales.RoamLearn())
	click(t, s, tt, locales.TrackInfoClose())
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

	click(t, s, tt, locales.RoamPreferences())
	click(t, s, tt, locales.RoamLearn())
	click(t, s, tt, locales.TrackInfoClose())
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
	click(t, s, tt, locales.RoamPreferences())
	click(t, s, tt, locales.RoamLearn())
	click(t, s, tt, locales.TrackInfoClose())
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
	click(t, s, tt, locales.RoamStart())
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

func TestRoamPluginRemoval(t *testing.T) {
	s := newTestShell(t)
	// Keep the empty preview independent of the OS credential store.
	customize(t, s, func(c *settings.Customize) {
		c.SourcesOff = []string{settings.SourceNAS}
	})
	remove, src := registerDesktopSource(t, s, "demo", "Demo", func(context.Context, string) ([]media.Track, error) { return nil, nil })
	defer remove()
	song := media.Track{ID: "pl:demo/demo:42", Source: src, Title: "Plugin song", Artists: []media.Ref{{Name: "Demo artist"}}}
	if err := s.svc.Collection.SetLiked(t.Context(), song, true); err != nil {
		t.Fatal(err)
	}
	preview, err := s.svc.Catalog.RoamPreview(t.Context())
	if err != nil || len(preview) != 1 || preview[0].Track.ID != song.ID {
		t.Fatalf("installed: %v %v", preview, err)
	}
	window := testerOf(t, s, 1280, 900)
	show(s, window, "/roam")
	version := s.roamPreviewVersion
	remove()
	s.refreshPageView()
	window.Frame()
	if version == s.roamPreviewVersion {
		t.Fatal("plugin removal retained the cached preview")
	}
	preview, err = s.svc.Catalog.RoamPreview(t.Context())
	if err != nil || len(preview) != 0 {
		t.Fatalf("removed: %v %v", preview, err)
	}
}

func TestPhoneRoamCardFollowsPlayback(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	tt := testerOf(t, s, 360, 800)
	show(s, tt, "/roam")
	if !tt.HasText(locales.RoamStart()) {
		t.Fatal("no start button on the preview")
	}
	s.finishRoam(s.startRoamRequest(), testTracks[:2], nil)
	until(t, s, tt, "current roam track", func() bool {
		return tt.HasText(locales.RoamRestart()) && tt.HasText(testTracks[0].Title)
	})
	s.nextTrack()
	until(t, s, tt, "the card to follow the next track", func() bool {
		return tt.HasText(testTracks[1].Title) && !tt.HasText(testTracks[0].Title)
	})
}
