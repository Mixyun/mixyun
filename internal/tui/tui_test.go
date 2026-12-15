package tui

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// --- Fake Clock ---

type fakeTimer struct {
	ch      chan time.Time
	stopped bool
	d       time.Duration
}

func (ft *fakeTimer) C() <-chan time.Time { return ft.ch }
func (ft *fakeTimer) Stop() bool {
	if ft.stopped {
		return false
	}
	ft.stopped = true
	return true
}

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

func newFakeClock(t time.Time) *fakeClock { return &fakeClock{now: t} }

func (fc *fakeClock) Now() time.Time {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return fc.now
}

func (fc *fakeClock) NewTimer(d time.Duration) Timer {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	ft := &fakeTimer{ch: make(chan time.Time, 1), d: d}
	fc.timers = append(fc.timers, ft)
	return ft
}

func (fc *fakeClock) activeTimers() []*fakeTimer {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	var out []*fakeTimer
	for _, ft := range fc.timers {
		if !ft.stopped {
			out = append(out, ft)
		}
	}
	return out
}

func (fc *fakeClock) advance(d time.Duration) {
	fc.mu.Lock()
	fc.now = fc.now.Add(d)
	now := fc.now
	var fire []*fakeTimer
	for _, ft := range fc.timers {
		if !ft.stopped {
			ft.stopped = true
			fire = append(fire, ft)
		}
	}
	fc.mu.Unlock()
	for _, ft := range fire {
		select {
		case ft.ch <- now:
		default:
		}
	}
}

// --- Fake Backend ---

type fakeBackend struct {
	mu         sync.Mutex
	set        settings.Settings
	snap       Snapshot
	liked      map[string]bool
	history    []media.Track
	playlists  []media.Playlist
	lyricsByID map[string]LyricsBundle
	searchRes  catalog.SearchResponse
	queries    []string
	accounts   []AccountStatus
	qrMatrix   [][]bool
	qrStatus   netease.QRStatus

	subs       []func()
	flushed    int
	lastSeek   time.Duration
	lastPlayed string
	partsFrom  []media.Track
	enqueued   []media.Track
	lyricsAsks map[string]int
}

func newFakeBackend(now time.Time) *fakeBackend {
	t1 := media.Track{
		ID:         "ne:100",
		Source:     media.SourceNetEase,
		Title:      "晴天",
		Artists:    []media.Ref{{Name: "周杰伦"}},
		Album:      &media.Ref{Name: "叶惠美"},
		DurationMs: 269000,
	}
	t2 := media.Track{
		ID:         "yt:200",
		Source:     media.SourceYouTube,
		Title:      "Midnight City",
		Artists:    []media.Ref{{Name: "M83"}},
		DurationMs: 243000,
	}
	set := settings.Default()
	set.Appearance.Accent = "#ff5a36"
	return &fakeBackend{
		set:   set,
		liked: map[string]bool{t1.ID: true},
		snap: Snapshot{
			Track:      &t1,
			Playing:    false,
			Position:   10 * time.Second,
			CapturedAt: now,
			Duration:   269 * time.Second,
			Speed:      1,
			Volume:     0.8,
			Repeat:     player.RepeatOff,
			Index:      0,
			Queue: []QueueItem{
				{UID: "q1", Track: t1},
				{UID: "q2", Track: t2},
			},
		},
		history:   []media.Track{t2, t1},
		playlists: []media.Playlist{{ID: "mix:1", Source: media.SourceLocal, Title: "Night Drive", TrackCount: 2, Tracks: []media.Track{t1, t2}}},
		lyricsByID: map[string]LyricsBundle{
			t1.ID: {
				Lyrics: lyrics.Lyrics{
					Synced: true,
					Source: "NetEase Cloud Music",
					Lines: []lyrics.Line{
						{
							TimeMs: 9000,
							Text:   "故事的小黄花",
							Words: []lyrics.Word{
								{Text: "故事", StartMs: 9000, EndMs: 10000},
								{Text: "的小黄花", StartMs: 11000, EndMs: 13000},
							},
						},
						{TimeMs: 15000, Text: "从出生那年就飘着"},
					},
				},
				Translations: []string{"Little yellow flower of the story", "Floating since the year I was born"},
				Romanized:    []string{"gùshì de xiǎo huánghuā", "cóng chūshēng nà nián jiù piāozhe"},
			},
		},
		searchRes: catalog.SearchResponse{
			NetEase: media.SearchResults{
				Tracks: []media.Track{t1},
			},
			YouTube: media.SearchResults{
				Tracks: []media.Track{t2},
			},
		},
		accounts: []AccountStatus{
			{ID: "netease", Name: "NetEase Cloud Music", SignedIn: false, SupportsQR: true},
			{ID: "spotify", Name: "Spotify", SignedIn: true, DesktopOnly: true},
		},
		qrMatrix: [][]bool{
			{true, false, true, true, false},
			{false, true, false, true, true},
			{true, true, false, false, true},
			{false, false, true, false, true},
			{true, false, true, true, false},
		},
		qrStatus: netease.QRWaiting,
	}
}

func (f *fakeBackend) notify() {
	f.mu.Lock()
	subs := append([]func(){}, f.subs...)
	f.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

func (f *fakeBackend) Settings() settings.Settings { return f.set }
func (f *fakeBackend) Snapshot() Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap
}
func (f *fakeBackend) Subscribe(fn func()) func() {
	f.mu.Lock()
	f.subs = append(f.subs, fn)
	f.mu.Unlock()
	return func() {}
}
func (f *fakeBackend) Toggle() {
	f.mu.Lock()
	f.snap.Playing = !f.snap.Playing
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) Next() {
	f.mu.Lock()
	if f.snap.Index+1 < len(f.snap.Queue) {
		f.snap.Index++
		t := f.snap.Queue[f.snap.Index].Track
		f.snap.Track = &t
	}
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) Previous() {
	f.mu.Lock()
	if f.snap.Index > 0 {
		f.snap.Index--
		t := f.snap.Queue[f.snap.Index].Track
		f.snap.Track = &t
	}
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) Seek(pos time.Duration) {
	f.mu.Lock()
	f.lastSeek = pos
	f.snap.Position = pos
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) ChangeVolume(delta float64) {
	f.mu.Lock()
	f.snap.Volume = min(max(f.snap.Volume+delta, 0), 1)
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) ToggleMute() {
	f.mu.Lock()
	f.snap.Muted = !f.snap.Muted
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) ToggleShuffle() {
	f.mu.Lock()
	f.snap.Shuffle = !f.snap.Shuffle
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) CycleRepeat() {
	f.mu.Lock()
	switch f.snap.Repeat {
	case player.RepeatOff:
		f.snap.Repeat = player.RepeatAll
	case player.RepeatAll:
		f.snap.Repeat = player.RepeatOne
	default:
		f.snap.Repeat = player.RepeatOff
	}
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) PlayEntry(uid string) {
	f.mu.Lock()
	f.lastPlayed = uid
	for i, it := range f.snap.Queue {
		if it.UID == uid {
			f.snap.Index = i
			t := it.Track
			f.snap.Track = &t
			f.snap.Playing = true
		}
	}
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) MoveEntry(uid, toUID string) {
	f.mu.Lock()
	from, to := -1, -1
	for i, it := range f.snap.Queue {
		if it.UID == uid {
			from = i
		}
		if it.UID == toUID {
			to = i
		}
	}
	if from >= 0 && to >= 0 && from != to {
		item := f.snap.Queue[from]
		f.snap.Queue = append(f.snap.Queue[:from], f.snap.Queue[from+1:]...)
		f.snap.Queue = append(f.snap.Queue[:to], append([]QueueItem{item}, f.snap.Queue[to:]...)...)
	}
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) RemoveEntry(uid string) {
	f.mu.Lock()
	for i, it := range f.snap.Queue {
		if it.UID == uid {
			f.snap.Queue = append(f.snap.Queue[:i], f.snap.Queue[i+1:]...)
			break
		}
	}
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) ClearUpcoming() {
	f.mu.Lock()
	if f.snap.Index >= 0 && f.snap.Index+1 < len(f.snap.Queue) {
		f.snap.Queue = f.snap.Queue[:f.snap.Index+1]
	}
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) PlayTracks(ts []media.Track, idx int) {
	f.mu.Lock()
	f.snap.Queue = nil
	for i, t := range ts {
		f.snap.Queue = append(f.snap.Queue, QueueItem{UID: t.ID, Track: t})
		if i == idx {
			tc := t
			f.snap.Track = &tc
			f.snap.Index = i
			f.snap.Playing = true
		}
	}
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) PlayPartsFrom(t media.Track) {
	f.mu.Lock()
	f.partsFrom = append(f.partsFrom, t)
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) Enqueue(t media.Track) {
	f.mu.Lock()
	f.enqueued = append(f.enqueued, t)
	f.snap.Queue = append(f.snap.Queue, QueueItem{UID: "enq:" + t.ID, Track: t})
	f.mu.Unlock()
	f.notify()
}
func (f *fakeBackend) IsLiked(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.liked[id]
}
func (f *fakeBackend) ToggleLike(_ context.Context, t media.Track) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.liked[t.ID] = !f.liked[t.ID]
	return f.liked[t.ID], nil
}
func (f *fakeBackend) LikedTracks() []media.Track        { return f.history }
func (f *fakeBackend) MixyunPlaylists() []media.Playlist { return f.playlists }
func (f *fakeBackend) ServicePlaylists(context.Context) ([]ServicePlaylistGroup, error) {
	return []ServicePlaylistGroup{{Service: "NetEase", Playlists: f.playlists}}, nil
}
func (f *fakeBackend) History() []media.Track { return f.history }
func (f *fakeBackend) PlaylistTracks(_ context.Context, _ string) ([]media.Track, error) {
	return f.playlists[0].Tracks, nil
}
func (f *fakeBackend) AlbumTracks(context.Context, string) ([]media.Track, error) {
	return f.history, nil
}
func (f *fakeBackend) ArtistTracks(context.Context, string) ([]media.Track, error) {
	return f.history, nil
}
func (f *fakeBackend) SearchFuncs(only media.Source) catalog.SearchFuncs {
	fn := catalog.SearchFuncs{Settings: f.set}
	fn.Register(media.SourceNetEase, func(context.Context, string) (media.SearchResults, error) { return f.searchRes.NetEase, nil })
	fn.Register(media.SourceYouTube, func(context.Context, string) (media.SearchResults, error) { return f.searchRes.YouTube, nil })
	return fn
}
func (f *fakeBackend) RecordSearch(q string) { f.queries = append(f.queries, q) }

func finishSearch(t *testing.T, app *App) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for app.searchPending > 0 {
		select {
		case msg := <-app.asyncCh:
			msg.fn(app)
		case <-timeout:
			t.Fatal("search did not finish")
		}
	}
}
func (f *fakeBackend) Lyrics(_ context.Context, t media.Track) (LyricsBundle, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.lyricsAsks == nil {
		f.lyricsAsks = map[string]int{}
	}
	f.lyricsAsks[t.ID]++
	if b, ok := f.lyricsByID[t.ID]; ok {
		return b, nil
	}
	return LyricsBundle{}, lyrics.ErrNotFound
}
func (f *fakeBackend) AccountStatuses(context.Context) []AccountStatus { return f.accounts }
func (f *fakeBackend) StartNetEaseQR(context.Context) (QRLogin, error) {
	return QRLogin{Key: "k1", URL: "https://music.163.com/login?codekey=k1", Matrix: f.qrMatrix}, nil
}
func (f *fakeBackend) CheckNetEaseQR(context.Context, string) (netease.QRStatus, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.qrStatus, "Pixe1", nil
}
func (f *fakeBackend) Flush() error {
	f.mu.Lock()
	f.flushed++
	f.mu.Unlock()
	return nil
}

func screenText(s tcell.SimulationScreen) string {
	cells, w, h := s.GetContents()
	var b strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			if len(c.Runes) > 0 && c.Runes[0] != 0 {
				r := c.Runes[0]
				b.WriteRune(r)
				if runewidth.RuneWidth(r) == 2 {
					x++ // skip trailing cell of double-width rune
				}
			} else {
				b.WriteByte(' ')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func newSimScreen(t *testing.T, w, h int) tcell.SimulationScreen {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(w, h)
	t.Cleanup(func() { s.Fini() })
	return s
}

func TestViewsKeysInCellsOut80x24(t *testing.T) {
	base := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	clk := newFakeClock(base)
	fb := newFakeBackend(base)
	sim := newSimScreen(t, 80, 24)
	var syncBuf bytes.Buffer

	app := New(Options{
		Screen:  sim,
		SyncOut: &syncBuf,
		Backend: fb,
		Clock:   clk,
		Locale:  "zh-Hans",
	})
	app.lyricsCache["ne:100"] = &lyricsEntry{trackID: "ne:100", bundle: fb.lyricsByID["ne:100"]}
	app.RenderNow()

	// Verify synchronized output DEC mode 2026 sequences wrap Show().
	if !strings.Contains(syncBuf.String(), syncBegin) || !strings.Contains(syncBuf.String(), syncEnd) {
		t.Fatalf("expected DEC mode 2026 sync sequences around flush")
	}

	txt := screenText(sim)
	// Verify zh-Hans UI, CJK song title/artist, active lyric line, translation, and source badge.
	for _, want := range []string{"歌词", "晴天", "周杰伦", "NetEase", "故事的小黄花", "Little yellow flower"} {
		if !strings.Contains(txt, want) {
			t.Errorf("80x24 lyrics view missing %q:\n%s", want, txt)
		}
	}

	ctx := context.Background()
	// Playback controls: Space plays, s toggles shuffle, r cycles repeat, + raises volume, -> seeks +5s.
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, ' ', tcell.ModNone))
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 's', tcell.ModNone))
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'r', tcell.ModNone))
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, '+', tcell.ModNone))
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModNone))
	app.RenderNow()

	st := fb.Snapshot()
	if !st.Playing || !st.Shuffle || st.Repeat != player.RepeatAll || st.Volume < 0.84 {
		t.Fatalf("playback keys not applied: %+v", st)
	}
	if fb.lastSeek != 15*time.Second {
		t.Fatalf("seek right = %v, want 15s", fb.lastSeek)
	}

	// Only upcoming entries may be moved or removed, as in player.MoveEntry.
	fb.snap.Queue = append(fb.snap.Queue, QueueItem{UID: "q3", Track: fb.history[1]})
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, '2', tcell.ModNone))
	app.RenderNow()
	if qtxt := screenText(sim); !strings.Contains(qtxt, "Midnight City") {
		t.Fatalf("queue view missing track:\n%s", qtxt)
	}
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModNone))
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'K', tcell.ModNone))
	app.RenderNow()
	if app.queueCursor != 1 || fb.Snapshot().Queue[0].UID != "q1" {
		t.Fatal("reordering into the current track changed the selection or queue")
	}
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'J', tcell.ModNone))
	app.RenderNow()
	if fb.Snapshot().Queue[2].UID != "q2" {
		t.Fatalf("expected q2 moved to index 2, got %+v", fb.Snapshot().Queue)
	}

	// Switch to Search ('/'), type query, press Enter, check results & enqueue ('a').
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, '/', tcell.ModNone))
	for _, r := range "jay" {
		app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	finishSearch(t, app)
	app.RenderNow()
	if stxt := screenText(sim); !strings.Contains(stxt, "晴天") || !strings.Contains(stxt, "Midnight City") {
		t.Fatalf("search view missing results:\n%s", stxt)
	}
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone))
	if len(fb.enqueued) != 1 {
		t.Fatalf("expected 1 enqueued track, got %d", len(fb.enqueued))
	}

	// Help overlay ('?') displays key bindings from DefaultBindings.
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyRune, '?', tcell.ModNone))
	app.RenderNow()
	if htxt := screenText(sim); !strings.Contains(htxt, "Space") || !strings.Contains(htxt, "q / Ctrl+C") {
		t.Fatalf("help overlay missing keys:\n%s", htxt)
	}
	app.HandleEvent(ctx, tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
}

func TestNetEaseQRHalfBlocksRender(t *testing.T) {
	matrix, err := netease.QRMatrix("https://music.163.com/login?codekey=test123")
	if err != nil {
		t.Fatal(err)
	}
	lines := RenderQRHalfBlocks(matrix, true)
	if len(lines) == 0 || len(lines) > 18 {
		t.Fatalf("QR half-block height = %d lines, must fit 80x24 comfortably", len(lines))
	}
	hasBlocks := false
	for _, ln := range lines {
		if strings.ContainsAny(ln, "▀▄█") {
			hasBlocks = true
			break
		}
	}
	if !hasBlocks {
		t.Fatal("expected Unicode half-block characters in rendered QR")
	}
}

func TestZeroWakeupsWhenPausedAndExactLyricTimers(t *testing.T) {
	base := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	fb := newFakeBackend(base)
	lyr := fb.lyricsByID["ne:100"].Lyrics

	// Paused: NextWakeup must return ok=false (zero wakeups).
	if d, ok := NextWakeup(fb.Snapshot(), &lyr, 0, 50, true, base); ok {
		t.Fatalf("expected zero wakeups when paused, got %v", d)
	}

	// Playing at 9.2s: next word boundary is 10.0s (800ms), before next lyric line (15.0s).
	st := fb.Snapshot()
	st.Playing = true
	st.Position = 9200 * time.Millisecond
	st.CapturedAt = base
	d, ok := NextWakeup(st, &lyr, 0, 50, true, base)
	if !ok {
		t.Fatal("expected timer wakeup when playing")
	}
	if d != 800*time.Millisecond {
		t.Fatalf("NextWakeup = %v, want 800ms (exact word boundary at 10.0s)", d)
	}

	// Drive full App.Run with fake clock: paused sleeps with 0 active timers;
	// pressing Space arms exact timer; pressing q flushes cleanly.
	clk := newFakeClock(base)
	sim := newSimScreen(t, 80, 24)
	app := New(Options{Screen: sim, Backend: fb, Clock: clk, Locale: "en"})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()

	// Wait for first frame.
	deadline := time.Now().Add(2 * time.Second)
	for app.FirstFrameAt().IsZero() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if active := clk.activeTimers(); len(active) != 0 {
		t.Fatalf("paused app must arm 0 timers, got %d", len(active))
	}

	// Press 'q' to quit -> must flush backend!
	sim.InjectKey(tcell.KeyRune, 'q', tcell.ModNone)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("App.Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("App.Run did not exit on 'q'")
	}
	if fb.flushed != 1 {
		t.Fatalf("expected Flush called once on quit, got %d", fb.flushed)
	}
}

func TestNarrowSearchEditorAndHelp(t *testing.T) {
	sim := newSimScreen(t, 32, 12)
	app := New(Options{Screen: sim, Backend: newFakeBackend(time.Now()), Locale: "zh-Hans"})
	key := func(k tcell.Key, r rune) {
		app.HandleEvent(t.Context(), tcell.NewEventKey(k, r, 0))
		app.RenderNow()
	}
	app.searchQuery = "晴天"
	app.searchInput = []rune(app.searchQuery)
	key(tcell.KeyRune, '/')
	x, _, _ := sim.GetCursor()
	key(tcell.KeyLeft, 0)
	if cx, _, visible := sim.GetCursor(); !visible || cx != x-2 {
		t.Fatalf("cursor moved from %d to %d, visible=%t", x, cx, visible)
	}
	key(tcell.KeyRune, 'q')
	key(tcell.KeyDelete, 0)
	if app.quit || string(app.searchInput) != "晴q" {
		t.Fatal("key interpreted as a shortcut or wrong character deleted")
	}
	key(tcell.KeyCtrlU, 0)
	for _, r := range "这是很长很长的一首歌的名字123" {
		key(tcell.KeyRune, r)
	}
	if text := screenText(sim); !strings.Contains(text, "名字123") || !strings.Contains(text, "4 搜索") || !strings.Contains(text, "Esc 取消") {
		t.Fatal(text)
	}
	key(tcell.KeyEscape, 0)
	if string(app.searchInput) != "晴天" {
		t.Fatal("canceled query replaced the active query")
	}
	key(tcell.KeyRune, '?')
	key(tcell.KeyEnd, 0)
	if text := screenText(sim); !strings.Contains(text, "q / Ctrl+C") || !strings.Contains(text, "Esc 关闭") {
		t.Fatal(text)
	}
	key(tcell.KeyHome, 0)
	if text := screenText(sim); !strings.Contains(text, "Space") {
		t.Fatal(text)
	}
}

func TestSearchSelectionSurvivesResizeAndDrill(t *testing.T) {
	sim := newSimScreen(t, 44, 14)
	fb := newFakeBackend(time.Now())
	app := New(Options{Screen: sim, Backend: fb})
	app.view = ViewSearch
	app.searchQuery = "test"
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		app.searchRes.Tracks = append(app.searchRes.Tracks, media.Track{ID: id, Title: id})
		app.searchRes.Albums = append(app.searchRes.Albums, media.Album{ID: id, Title: id})
	}
	key := func(k tcell.Key) { app.HandleEvent(t.Context(), tcell.NewEventKey(k, 0, 0)) }
	key(tcell.KeyPgDn)
	sim.SetSize(80, 24)
	app.RenderNow()
	key(tcell.KeyEnter)
	if got := fb.Snapshot().Track.ID; got != "e" {
		t.Fatalf("played %s after resize, want e", got)
	}
	key(tcell.KeyTab)
	key(tcell.KeyEnd)
	key(tcell.KeyEnter)
	(<-app.asyncCh).fn(app)
	if app.searchDrill == nil || app.searchDrill.title != "g" {
		t.Fatal("wrong album")
	}
	key(tcell.KeyEscape)
	if app.searchCursor != 6 || app.searchDrill != nil {
		t.Fatal("lost parent selection")
	}
	key(tcell.KeyEnter)
	key(tcell.KeyTab)
	(<-app.asyncCh).fn(app)
	if app.searchDrill != nil || app.searchTab != SearchArtists {
		t.Fatal("late album replaced artists")
	}
}

func TestNewSearchDiscardsOldActionsAndSameQueryReplies(t *testing.T) {
	fb := newFakeBackend(time.Now())
	app := New(Options{Screen: newSimScreen(t, 80, 24), Backend: fb})
	app.view = ViewSearch
	app.searchRes = fb.searchRes.NetEase
	app.startSearch(t.Context(), "jay")
	(<-app.asyncCh).fn(app) // enabled sources
	first := <-app.asyncCh
	app.startSearch(t.Context(), "jay")
	first.fn(app)
	app.HandleEvent(t.Context(), tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	app.HandleEvent(t.Context(), tcell.NewEventKey(tcell.KeyRune, 'a', 0))
	if app.searchPending == 0 || len(fb.enqueued) > 0 || fb.Snapshot().Playing {
		t.Fatal("acted on a stale result")
	}
	finishSearch(t, app)
	if app.searchPending > 0 || app.searchTotalCount() != 2 {
		t.Fatal("missing current results")
	}
}
