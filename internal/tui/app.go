package tui

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// View identifies the active main screen tab.
type View int

const (
	ViewLyrics View = iota
	ViewQueue
	ViewLibrary
	ViewSearch
	ViewAccounts
)

// LibrarySection identifies the sub-tab inside the Library view.
type LibrarySection int

const (
	LibLiked LibrarySection = iota
	LibMixes
	LibServices
	LibHistory
)

// SearchTab identifies the result category inside the Search view.
type SearchTab int

const (
	SearchSongs SearchTab = iota
	SearchAlbums
	SearchArtists
	SearchPlaylists
)

// Options configures an App instance.
type Options struct {
	Screen  tcell.Screen
	SyncOut io.Writer
	Backend Backend
	Clock   Clock
	Locale  string
}

type asyncMsg struct {
	fn func(a *App)
}

type lyricsEntry struct {
	trackID  string
	identity string
	bundle   LyricsBundle
	err      error
	loading  bool
}

type drillLevel struct {
	parentCursor int
	title        string
	tracks       []media.Track
}

// App is the event-driven Mixyun terminal UI.
type App struct {
	screen  tcell.Screen
	canvas  *Canvas
	backend Backend
	clock   Clock
	msg     *Messages
	theme   Theme

	view       View
	showHelp   bool
	helpOffset int
	targets    []mouseTarget
	mouseDown  bool
	barWidth   int

	snap Snapshot

	// Lyrics cache: bounded to current + next track (at most 2 entries), for
	// the lyrics settings last seen.
	lyricsCache     map[string]*lyricsEntry
	lyricsSettings  string
	lyricsScroll    int
	lyricsMaxScroll int

	// Queue cursor.
	queueCursor int

	// Library state.
	libSection      LibrarySection
	libCursor       int
	serviceGroups   []ServicePlaylistGroup
	servicesLoaded  bool
	servicesLoading bool
	servicesErr     string
	libDrill        *drillLevel
	drillCancel     context.CancelFunc
	drillID         int

	// Search state.
	searchInput         []rune
	searchTyping        bool
	searchTab           SearchTab
	searchSource        media.Source
	availSources        []media.Source
	availSourcesLoaded  bool
	availSourcesLoading bool
	searchCursor        int
	searchCaret         int
	searchCancel        context.CancelFunc
	searchID            int
	searchPending       int
	searchContext       context.Context
	searchQuery         string
	searchRes           media.SearchResults
	searchSources       []sourceStatus
	searchTop           int
	searchRecorded      bool
	searchDrill         *drillLevel

	// Accounts / NetEase QR state.
	accounts        []AccountStatus
	accountsLoaded  bool
	accountsLoading bool
	accountCursor   int
	qrActive        bool
	qrLogin         QRLogin
	qrStatus        string
	qrLoading       bool
	qrPollCancel    context.CancelFunc

	toast string

	// Runtime loop channels.
	asyncCh chan asyncMsg
	quit    bool
	flushed bool

	// Metrics for tests & diagnostics.
	firstFrame atomic.Pointer[time.Time]
	DrawCount  int
}

// FirstFrameAt returns when the first frame finished rendering (zero if not yet rendered).
func (a *App) FirstFrameAt() time.Time {
	if p := a.firstFrame.Load(); p != nil {
		return *p
	}
	return time.Time{}
}

// New creates an initialized TUI App. First frame is drawn synchronously in
// Run before any network call.
func New(opts Options) *App {
	clk := opts.Clock
	if clk == nil {
		clk = RealClock{}
	}
	set := opts.Backend.Settings()
	a := &App{
		screen:         opts.Screen,
		canvas:         NewCanvas(opts.Screen, opts.SyncOut),
		backend:        opts.Backend,
		clock:          clk,
		msg:            NewMessages(opts.Locale),
		theme:          NewTheme(set.Appearance, opts.Screen.Colors()),
		view:           ViewLyrics,
		lyricsCache:    map[string]*lyricsEntry{},
		lyricsSettings: lyricsSettingsKey(set),
		asyncCh:        make(chan asyncMsg, 32),
	}
	a.snap = a.backend.Snapshot()
	return a
}

// Run executes the event-driven TUI loop until the user quits or ctx is canceled.
// It flushes backend state before returning.
func (a *App) Run(ctx context.Context) error {
	defer a.flushOnce()
	a.screen.EnableMouse(tcell.MouseButtonEvents)
	defer a.screen.DisableMouse()

	// Draw the first frame immediately before any network call or subscription wait.
	a.render()
	now := a.clock.Now()
	a.firstFrame.Store(&now)

	// Lazily fetch lyrics for the current track (if one is already queued/playing).
	a.syncLyricsForSnapshot()

	stateCh := make(chan struct{}, 1)
	unsub := a.backend.Subscribe(func() {
		select {
		case stateCh <- struct{}{}:
		default:
		}
	})
	defer unsub()

	// A backend that can show the player's notices, as a refused QQ Music
	// play, tells them as toasts.
	if nb, ok := a.backend.(interface {
		Notices(func(player.Notice)) (cancel func())
	}); ok {
		defer nb.Notices(func(n player.Notice) {
			a.postAsync(func(a *App) { a.toast = n.Message })
		})()
	}

	evCh := make(chan tcell.Event, 32)
	stopPoll := make(chan struct{})
	go func() {
		for {
			ev := a.screen.PollEvent()
			if ev == nil {
				return
			}
			select {
			case evCh <- ev:
			case <-stopPoll:
				return
			}
		}
	}()
	defer close(stopPoll)

	var timer Timer
	var timerC <-chan time.Time
	resetTimer := func() {
		if timer != nil {
			timer.Stop()
			timer = nil
			timerC = nil
		}
		if a.showHelp {
			return
		}
		var curLyr *lyrics.Lyrics
		var offMs int
		if a.snap.Track != nil {
			if e, ok := a.lyricsCache[a.snap.Track.ID]; ok && !e.loading && e.err == nil {
				curLyr = &e.bundle.Lyrics
				offMs = e.bundle.OffsetMs
			}
		}
		if d, ok := NextWakeup(a.snap, curLyr, offMs, a.barWidth, a.view == ViewLyrics, a.clock.Now()); ok {
			timer = a.clock.NewTimer(d)
			timerC = timer.C()
		}
	}
	resetTimer()
	defer func() {
		if timer != nil {
			timer.Stop()
		}
		a.stopQRPoll()
	}()

	for !a.quit {
		select {
		case <-ctx.Done():
			a.quit = true
		case ev := <-evCh:
			a.HandleEvent(ctx, ev)
			if !a.quit {
				a.render()
				resetTimer()
			}
		case <-stateCh:
			a.snap = a.backend.Snapshot()
			a.syncLyricsForSnapshot()
			a.render()
			resetTimer()
		case msg := <-a.asyncCh:
			if msg.fn != nil {
				msg.fn(a)
			}
			a.render()
			resetTimer()
		case <-timerC:
			// Exact timer wakeup for progress cell / clock / lyric line or word.
			a.render()
			resetTimer()
		}
	}
	return nil
}

func (a *App) flushOnce() {
	if a.flushed {
		return
	}
	a.flushed = true
	a.stopQRPoll()
	a.cancelDrill()
	a.stopSearch()
	_ = a.backend.Flush()
}

// RenderNow renders a single frame immediately (exported for unit tests).
func (a *App) RenderNow() {
	a.snap = a.backend.Snapshot()
	a.render()
}

// HandleEvent processes a single tcell event (exported for deterministic tests).
func (a *App) HandleEvent(ctx context.Context, ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventResize:
		a.canvas.Resize()
		a.screen.Sync()
	case *tcell.EventKey:
		a.handleKey(ctx, e)
	case *tcell.EventMouse:
		a.handleMouse(ctx, e)
	}
}

func (a *App) postAsync(fn func(*App)) {
	select {
	case a.asyncCh <- asyncMsg{fn: fn}:
	default:
	}
}

func (a *App) handleKey(ctx context.Context, ev *tcell.EventKey) {
	a.toast = ""
	if a.showHelp {
		if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyCtrlC ||
			(ev.Key() == tcell.KeyRune && (ev.Rune() == '?' || ev.Rune() == 'q')) {
			if ev.Key() == tcell.KeyCtrlC {
				a.quit = true
				return
			}
			a.showHelp = false
		} else {
			_, rows, limit := a.helpLayout()
			a.helpOffset = listPosition(ev, a.helpOffset, rows, limit)
		}
		return
	}

	// Text input mode inside Search view.
	if a.view == ViewSearch && a.searchTyping {
		a.handleSearchInputKey(ctx, ev)
		return
	}

	// Esc / Backspace closes drill-downs or active QR modal.
	if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyBackspace || ev.Key() == tcell.KeyBackspace2 {
		if a.drillCancel != nil {
			a.cancelDrill()
			return
		}
		if a.view == ViewAccounts && a.qrActive {
			a.stopQRPoll()
			a.qrActive = false
			a.qrStatus = ""
			return
		}
		if a.view == ViewLibrary && a.libDrill != nil {
			a.libCursor = a.libDrill.parentCursor
			a.libDrill = nil
			return
		}
		if a.view == ViewSearch && a.searchDrill != nil {
			a.searchCursor = a.searchDrill.parentCursor
			a.searchDrill = nil
			return
		}
	}

	// Tab / Shift+Tab switch sub-sections in Library & Search.
	if ev.Key() == tcell.KeyTab || ev.Key() == tcell.KeyBacktab {
		dir := 1
		if ev.Key() == tcell.KeyBacktab {
			dir = -1
		}
		switch a.view {
		case ViewLibrary:
			a.selectCategory(ctx, (int(a.libSection)+dir+4)%4)
		case ViewSearch:
			a.selectCategory(ctx, (int(a.searchTab)+dir+4)%4)
		}
		return
	}

	if a.view == ViewSearch && ev.Key() == tcell.KeyRune && ev.Rune() == 'R' {
		a.retrySearch(ctx, a.failedSource())
		return
	}

	// Enter activates selected row.
	if ev.Key() == tcell.KeyEnter {
		a.handleEnter(ctx)
		return
	}

	if ev.Key() == tcell.KeyHome || ev.Key() == tcell.KeyEnd || ev.Key() == tcell.KeyPgUp || ev.Key() == tcell.KeyPgDn ||
		(a.view == ViewSearch && ev.Key() == tcell.KeyRune && (ev.Rune() == '[' || ev.Rune() == ']')) {
		a.navigate(ev)
		return
	}

	act, ok := MatchKey(ev)
	if !ok {
		return
	}
	previous := a.view
	switch act {
	case ActionQuit:
		a.quit = true
	case ActionHelp:
		a.showHelp = true
		a.helpOffset = 0
	case ActionPlayPause:
		a.backend.Toggle()
	case ActionNext:
		a.backend.Next()
	case ActionPrev:
		a.backend.Previous()
	case ActionSeekBack:
		pos := EffectivePosition(a.snap, a.clock.Now()) - 5*time.Second
		if pos < 0 {
			pos = 0
		}
		a.backend.Seek(pos)
	case ActionSeekFwd:
		pos := EffectivePosition(a.snap, a.clock.Now()) + 5*time.Second
		if a.snap.Duration > 0 && pos > a.snap.Duration {
			pos = a.snap.Duration
		}
		a.backend.Seek(pos)
	case ActionVolUp:
		a.backend.ChangeVolume(0.05)
	case ActionVolDown:
		a.backend.ChangeVolume(-0.05)
	case ActionMute:
		a.backend.ToggleMute()
	case ActionShuffle:
		a.backend.ToggleShuffle()
	case ActionRepeat:
		a.backend.CycleRepeat()
	case ActionLike:
		a.handleLike(ctx)
	case ActionEnqueue:
		a.handleEnqueue()
	case ActionPlayPart:
		a.handlePlayPart()
	case ActionSearch:
		a.view = ViewSearch
		if a.canSearch() {
			a.searchTyping = true
			a.searchCaret = len(a.searchInput)
			a.ensureAvailSources()
		}
	case ActionFilterSource:
		if a.view == ViewSearch && a.canSearch() {
			a.cycleSearchSource(ctx, 1)
		}
	case ActionViewLyrics:
		a.view = ViewLyrics
	case ActionViewQueue:
		if a.view != ViewQueue {
			a.queueCursor = max(0, a.snap.Index)
		}
		a.view = ViewQueue
	case ActionViewLibrary:
		a.view = ViewLibrary
		if a.libSection == LibServices && !a.servicesLoaded && !a.servicesLoading {
			a.loadServicePlaylists(ctx)
		}
	case ActionViewSearch:
		a.view = ViewSearch
		if a.canSearch() {
			a.ensureAvailSources()
		}
	case ActionViewAccounts:
		a.view = ViewAccounts
		if !a.accountsLoaded && !a.accountsLoading {
			a.loadAccounts(ctx)
		}
	case ActionMoveUp, ActionMoveDown:
		a.navigate(ev)
	case ActionReorderUp:
		a.reorderQueue(-1)
	case ActionReorderDown:
		a.reorderQueue(1)
	case ActionRemove:
		a.removeQueueItem()
	case ActionClearQueue:
		if a.view == ViewQueue {
			a.backend.ClearUpcoming()
		}
	}
	if a.view != previous {
		if previous == ViewSearch {
			a.stopSearch()
		}
		a.cancelDrill()
	}
}

func (a *App) selectCategory(ctx context.Context, index int) {
	a.cancelDrill()
	switch a.view {
	case ViewLibrary:
		a.libDrill = nil
		a.libSection = LibrarySection(index)
		a.libCursor = 0
		if a.libSection == LibServices && !a.servicesLoaded && !a.servicesLoading {
			a.loadServicePlaylists(ctx)
		}
	case ViewSearch:
		a.searchDrill = nil
		a.searchTab = SearchTab(index)
		a.searchCursor, a.searchTop = 0, 0
	}
}

func (a *App) handleSearchInputKey(ctx context.Context, ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyCtrlC:
		a.quit = true
	case tcell.KeyEscape:
		a.searchTyping = false
		a.searchInput = []rune(a.searchQuery)
	case tcell.KeyEnter:
		a.searchTyping = false
		q := strings.TrimSpace(string(a.searchInput))
		a.searchInput = []rune(q)
		a.startSearch(ctx, q)
	case tcell.KeyLeft:
		a.searchCaret = max(0, a.searchCaret-1)
	case tcell.KeyRight:
		a.searchCaret = min(len(a.searchInput), a.searchCaret+1)
	case tcell.KeyHome, tcell.KeyCtrlA:
		a.searchCaret = 0
	case tcell.KeyEnd, tcell.KeyCtrlE:
		a.searchCaret = len(a.searchInput)
	case tcell.KeyDelete:
		if a.searchCaret < len(a.searchInput) {
			a.searchInput = slices.Delete(a.searchInput, a.searchCaret, a.searchCaret+1)
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.searchCaret > 0 {
			a.searchCaret--
			a.searchInput = slices.Delete(a.searchInput, a.searchCaret, a.searchCaret+1)
		}
	case tcell.KeyCtrlU:
		a.searchInput = nil
		a.searchCaret = 0
	case tcell.KeyRune:
		a.searchInput = slices.Insert(a.searchInput, a.searchCaret, ev.Rune())
		a.searchCaret++
	}
}

func listPosition(ev *tcell.EventKey, pos, page, last int) int {
	switch ev.Key() {
	case tcell.KeyHome:
		pos = 0
	case tcell.KeyEnd:
		pos = last
	case tcell.KeyPgUp:
		pos -= page
	case tcell.KeyPgDn:
		pos += page
	case tcell.KeyUp:
		pos--
	case tcell.KeyDown:
		pos++
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'k':
			pos--
		case 'j':
			pos++
		case '[':
			pos -= page
		case ']':
			pos += page
		}
	}
	return clamp(pos, 0, max(0, last))
}

func (a *App) navigate(ev *tcell.EventKey) {
	if a.drillCancel != nil {
		return
	}
	_, h := a.canvas.Size()
	body := h - 6
	switch a.view {
	case ViewLyrics:
		a.lyricsScroll = listPosition(ev, a.lyricsScroll, max(1, body-1), a.lyricsMaxScroll)
	case ViewQueue:
		a.queueCursor = listPosition(ev, a.queueCursor, max(1, body-1), len(a.snap.Queue)-1)
	case ViewLibrary:
		a.libCursor = listPosition(ev, a.libCursor, max(1, body-3), a.libraryItemCount()-1)
	case ViewSearch:
		a.searchCursor = listPosition(ev, a.searchCursor, max(1, body-4), a.searchTotalCount()-1)
	case ViewAccounts:
		if !a.qrActive {
			a.accountCursor = listPosition(ev, a.accountCursor, max(1, (body-2)/2), len(a.accounts)-1)
		}
	}
}

func (a *App) handleEnter(ctx context.Context) {
	if a.drillCancel != nil {
		return
	}
	switch a.view {
	case ViewQueue:
		if a.queueCursor >= 0 && a.queueCursor < len(a.snap.Queue) {
			a.backend.PlayEntry(a.snap.Queue[a.queueCursor].UID)
		}
	case ViewLibrary:
		if a.snap.RemoteMode {
			return
		}
		if a.libDrill != nil {
			if a.libCursor >= 0 && a.libCursor < len(a.libDrill.tracks) {
				a.backend.PlayTracks(a.libDrill.tracks, a.libCursor)
			}
			return
		}
		switch a.libSection {
		case LibLiked:
			tracks := a.backend.LikedTracks()
			if a.libCursor >= 0 && a.libCursor < len(tracks) {
				a.backend.PlayTracks(tracks, a.libCursor)
			}
		case LibHistory:
			tracks := a.backend.History()
			if a.libCursor >= 0 && a.libCursor < len(tracks) {
				a.backend.PlayTracks(tracks, a.libCursor)
			}
		case LibMixes:
			pls := a.backend.MixyunPlaylists()
			if a.libCursor >= 0 && a.libCursor < len(pls) {
				pl := pls[a.libCursor]
				a.openDrill(ctx, pl.Title, pl.ID, a.backend.PlaylistTracks)
			}
		case LibServices:
			pls := a.flatServicePlaylists()
			if a.libCursor >= 0 && a.libCursor < len(pls) {
				pl := pls[a.libCursor]
				a.openDrill(ctx, pl.Title, pl.ID, a.backend.PlaylistTracks)
			}
		}
	case ViewSearch:
		if !a.canSearch() {
			return
		}
		if a.searchDrill != nil {
			if a.searchCursor >= 0 && a.searchCursor < len(a.searchDrill.tracks) {
				a.backend.PlayTracks(a.searchDrill.tracks, a.searchCursor)
			}
			return
		}
		idx := a.searchCursor
		switch a.searchTab {
		case SearchSongs:
			tracks := a.searchRes.Tracks
			if idx >= 0 && idx < len(tracks) {
				// A Bilibili page plays alone: P plays the video on from
				// this part, through the rest of its pages.
				if tracks[idx].RecordingSource() == media.SourceBilibili {
					a.backend.PlayTracks([]media.Track{tracks[idx]}, 0)
				} else {
					a.backend.PlayTracks(tracks, idx)
				}
			}
		case SearchAlbums:
			albums := a.searchRes.Albums
			if idx >= 0 && idx < len(albums) {
				al := albums[idx]
				a.openDrill(ctx, al.Title, al.ID, a.backend.AlbumTracks)
			}
		case SearchArtists:
			artists := a.searchRes.Artists
			if idx >= 0 && idx < len(artists) {
				ar := artists[idx]
				a.openDrill(ctx, ar.Name, ar.ID, a.backend.ArtistTracks)
			}
		case SearchPlaylists:
			pls := a.searchRes.Playlists
			if idx >= 0 && idx < len(pls) {
				pl := pls[idx]
				a.openDrill(ctx, pl.Title, pl.ID, a.backend.PlaylistTracks)
			}
		}
	case ViewAccounts:
		if a.snap.RemoteMode {
			return
		}
		if a.accountCursor >= 0 && a.accountCursor < len(a.accounts) {
			acc := a.accounts[a.accountCursor]
			if acc.SupportsQR {
				a.startNetEaseQR(ctx)
			} else {
				a.toast = a.msg.T("accounts.desktop")
			}
		}
	}
}

func (a *App) selectedTrack() (media.Track, bool) {
	if a.drillCancel != nil {
		return media.Track{}, false
	}
	switch a.view {
	case ViewQueue:
		if a.queueCursor >= 0 && a.queueCursor < len(a.snap.Queue) {
			return a.snap.Queue[a.queueCursor].Track, true
		}
	case ViewLibrary:
		if a.libDrill != nil {
			if a.libCursor >= 0 && a.libCursor < len(a.libDrill.tracks) {
				return a.libDrill.tracks[a.libCursor], true
			}
			return media.Track{}, false
		}
		switch a.libSection {
		case LibLiked:
			tracks := a.backend.LikedTracks()
			if a.libCursor >= 0 && a.libCursor < len(tracks) {
				return tracks[a.libCursor], true
			}
		case LibHistory:
			tracks := a.backend.History()
			if a.libCursor >= 0 && a.libCursor < len(tracks) {
				return tracks[a.libCursor], true
			}
		}
	case ViewSearch:
		if a.searchDrill != nil {
			if a.searchCursor >= 0 && a.searchCursor < len(a.searchDrill.tracks) {
				return a.searchDrill.tracks[a.searchCursor], true
			}
			return media.Track{}, false
		}
		if a.searchTab == SearchSongs {
			tracks := a.searchRes.Tracks
			idx := a.searchCursor
			if idx >= 0 && idx < len(tracks) {
				return tracks[idx], true
			}
		}
	case ViewLyrics, ViewAccounts:
		if a.snap.Track != nil {
			return *a.snap.Track, true
		}
	}
	return media.Track{}, false
}

func (a *App) handleLike(ctx context.Context) {
	if a.snap.RemoteMode {
		return
	}
	t, ok := a.selectedTrack()
	if !ok {
		return
	}
	go func() {
		liked, err := a.backend.ToggleLike(ctx, t)
		a.postAsync(func(a *App) {
			if err != nil {
				a.toast = err.Error()
				return
			}
			if liked {
				a.toast = a.msg.T("toast.liked") + ": " + t.Title
			} else {
				a.toast = a.msg.T("toast.unliked") + ": " + t.Title
			}
		})
	}()
}

func (a *App) handleEnqueue() {
	if a.snap.RemoteMode && (a.view != ViewSearch || !a.canSearch()) {
		return
	}
	t, ok := a.selectedTrack()
	if !ok {
		return
	}
	a.backend.Enqueue(t)
	a.toast = a.msg.T("toast.enqueued") + ": " + t.Title
}

// handlePlayPart plays a Bilibili video from the selected part on through
// the rest of its pages, while Enter still plays that part alone.
func (a *App) handlePlayPart() {
	if a.snap.RemoteMode {
		a.toast = a.msg.T("part.remote")
		return
	}
	t, ok := a.selectedTrack()
	if !ok || t.RecordingSource() != media.SourceBilibili {
		a.toast = a.msg.T("part.select")
		return
	}
	a.backend.PlayPartsFrom(t)
	a.toast = a.msg.T("toast.parts")
}

func (a *App) reorderQueue(delta int) {
	if a.view != ViewQueue || len(a.snap.Queue) < 2 {
		return
	}
	from := a.queueCursor
	to := from + delta
	if from < 0 || from >= len(a.snap.Queue) || to < 0 || to >= len(a.snap.Queue) {
		return
	}
	if from <= a.snap.Index || to <= a.snap.Index {
		a.toast = a.msg.T("queue.upcoming")
		return
	}
	a.backend.MoveEntry(a.snap.Queue[from].UID, a.snap.Queue[to].UID)
	a.queueCursor = to
}

func (a *App) removeQueueItem() {
	if a.view != ViewQueue || a.queueCursor < 0 || a.queueCursor >= len(a.snap.Queue) {
		return
	}
	if a.queueCursor <= a.snap.Index {
		a.toast = a.msg.T("queue.upcoming")
		return
	}
	a.backend.RemoveEntry(a.snap.Queue[a.queueCursor].UID)
	if a.queueCursor > 0 && a.queueCursor >= len(a.snap.Queue)-1 {
		a.queueCursor--
	}
}

func (a *App) syncLyricsForSnapshot() {
	// A lyrics setting changed: every kept bundle was built under the old
	// one, so fetch again under the new one, dropping late old answers.
	if key := lyricsSettingsKey(a.backend.Settings()); key != a.lyricsSettings {
		a.lyricsSettings = key
		clear(a.lyricsCache)
	}
	// Keep lyrics ONLY for current and next track (at most 2 entries).
	keep := map[string]bool{}
	var curTrack, nextTrack *media.Track
	if a.snap.Track != nil && a.snap.Track.ID != "" {
		curTrack = a.snap.Track
		keep[curTrack.ID] = true
	}
	if a.snap.Index >= 0 && a.snap.Index+1 < len(a.snap.Queue) {
		t := a.snap.Queue[a.snap.Index+1].Track
		if t.ID != "" {
			nextTrack = &t
			keep[t.ID] = true
		}
	}
	for id := range a.lyricsCache {
		if !keep[id] {
			delete(a.lyricsCache, id)
		}
	}
	if curTrack != nil {
		a.ensureLyrics(*curTrack)
	}
	if nextTrack != nil {
		a.ensureLyrics(*nextTrack)
	}
}

func (a *App) lyricsIdentity(t media.Track) string {
	if b, ok := a.backend.(interface{ LyricsIdentity(media.Track) string }); ok {
		return b.LyricsIdentity(t)
	}
	return ""
}

func (a *App) ensureLyrics(t media.Track) {
	if t.ID == "" {
		return
	}
	identity := a.lyricsIdentity(t)
	if e, ok := a.lyricsCache[t.ID]; ok && e.identity == identity {
		return
	}
	entry := &lyricsEntry{trackID: t.ID, identity: identity, loading: true}
	a.lyricsCache[t.ID] = entry
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		bundle, err := a.backend.Lyrics(ctx, t)
		a.postAsync(func(a *App) {
			if a.lyricsCache[t.ID] != entry {
				return
			}
			a.lyricsCache[t.ID] = &lyricsEntry{
				trackID:  t.ID,
				identity: identity,
				bundle:   bundle,
				err:      err,
			}
		})
	}()
}

func (a *App) loadServicePlaylists(ctx context.Context) {
	a.servicesLoading = true
	a.servicesErr = ""
	go func() {
		lctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		groups, err := a.backend.ServicePlaylists(lctx)
		a.postAsync(func(a *App) {
			a.servicesLoading = false
			a.servicesLoaded = true
			a.serviceGroups = groups
			if err != nil {
				a.servicesErr = err.Error()
			}
		})
	}()
}

func (a *App) cancelDrill() {
	if a.drillCancel != nil {
		a.drillCancel()
		a.drillCancel = nil
		a.drillID++
	}
}

func (a *App) openDrill(ctx context.Context, title, id string, load func(context.Context, string) ([]media.Track, error)) {
	request := a.drillID
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	a.drillCancel = cancel
	cursor, dst := &a.searchCursor, &a.searchDrill
	if a.view == ViewLibrary {
		cursor, dst = &a.libCursor, &a.libDrill
	}
	parent := *cursor
	go func() {
		defer cancel()
		tracks, err := load(dctx, id)
		a.postAsync(func(a *App) {
			if request != a.drillID {
				return
			}
			a.drillCancel = nil
			if err != nil {
				a.toast = err.Error()
				return
			}
			*dst = &drillLevel{title: title, tracks: tracks, parentCursor: parent}
			*cursor = 0
		})
	}()
}

func (a *App) loadAccounts(ctx context.Context) {
	a.accountsLoading = true
	go func() {
		actx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		list := a.backend.AccountStatuses(actx)
		a.postAsync(func(a *App) {
			a.accountsLoading = false
			a.accountsLoaded = true
			a.accounts = list
		})
	}()
}

func (a *App) startNetEaseQR(ctx context.Context) {
	a.stopQRPoll()
	a.qrActive = true
	a.qrLoading = true
	a.qrStatus = a.msg.T("np.loading")
	pollCtx, cancel := context.WithCancel(ctx)
	a.qrPollCancel = cancel
	go func() {
		qr, err := a.backend.StartNetEaseQR(pollCtx)
		if err != nil {
			a.postAsync(func(a *App) {
				a.qrLoading = false
				a.qrStatus = err.Error()
			})
			return
		}
		a.postAsync(func(a *App) {
			a.qrLoading = false
			a.qrLogin = qr
			a.qrStatus = a.msg.T("accounts.qrScan")
		})
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-pollCtx.Done():
				return
			case <-ticker.C:
				st, profile, err := a.backend.CheckNetEaseQR(pollCtx, qr.Key)
				if err != nil {
					continue
				}
				switch st {
				case netease.QRConfirm:
					a.postAsync(func(a *App) { a.qrStatus = a.msg.T("accounts.qrConfirm") })
				case netease.QRExpired:
					a.postAsync(func(a *App) { a.qrStatus = a.msg.T("accounts.qrExpired") })
					return
				case netease.QRSigned:
					a.postAsync(func(a *App) {
						a.qrActive = false
						a.qrStatus = ""
						msg := a.msg.T("accounts.qrSuccess")
						if profile != "" {
							msg += ": " + profile
						}
						a.toast = msg
						a.accountsLoaded = false
						a.loadAccounts(ctx)
					})
					return
				}
			}
		}
	}()
}

func (a *App) stopQRPoll() {
	if a.qrPollCancel != nil {
		a.qrPollCancel()
		a.qrPollCancel = nil
	}
}

func (a *App) flatServicePlaylists() []media.Playlist {
	var out []media.Playlist
	for _, g := range a.serviceGroups {
		out = append(out, g.Playlists...)
	}
	return out
}

func (a *App) libraryItemCount() int {
	if a.libDrill != nil {
		return len(a.libDrill.tracks)
	}
	switch a.libSection {
	case LibLiked:
		return len(a.backend.LikedTracks())
	case LibMixes:
		return len(a.backend.MixyunPlaylists())
	case LibServices:
		return len(a.flatServicePlaylists())
	case LibHistory:
		return len(a.backend.History())
	}
	return 0
}

func (a *App) searchTotalCount() int {
	if a.searchDrill != nil {
		return len(a.searchDrill.tracks)
	}
	switch a.searchTab {
	case SearchSongs:
		return len(a.searchRes.Tracks)
	case SearchAlbums:
		return len(a.searchRes.Albums)
	case SearchArtists:
		return len(a.searchRes.Artists)
	case SearchPlaylists:
		return len(a.searchRes.Playlists)
	}
	return 0
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func formatArtists(artists []media.Ref) string {
	names := make([]string, 0, len(artists))
	for _, ar := range artists {
		if ar.Name != "" {
			names = append(names, ar.Name)
		}
	}
	return strings.Join(names, ", ")
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int(d / time.Second)
	m := sec / 60
	s := sec % 60
	if m >= 60 {
		return fmt.Sprintf("%d:%02d:%02d", m/60, m%60, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func (a *App) canSearch() bool {
	if !a.snap.RemoteMode {
		return true
	}
	if rs, ok := a.backend.(interface{ CanSearch() bool }); ok {
		return rs.CanSearch()
	}
	return false
}

func (a *App) sourceLabel(src media.Source) string {
	if namer, ok := a.backend.(interface{ SourceName(media.Source) string }); ok {
		if name := namer.SourceName(src); name != "" {
			return name
		}
	}
	return sourceBadge(src)
}

func sourceBadge(src media.Source) string {
	switch src {
	case media.SourceBilibili:
		return "Bilibili"
	case media.SourceQQMusic:
		return "QQ Music"
	case media.SourceKugou:
		return "Kugou Music"
	case media.SourceNetEase:
		return "NetEase"
	case media.SourceYouTube:
		return "YouTube"
	case media.SourceSpotify:
		return "Spotify"
	case media.SourceNavidrome:
		return "Navidrome"
	case media.SourceJellyfin:
		return "Jellyfin"
	case media.SourceFile:
		return "Local"
	case media.SourceLocal:
		return "Mixyun"
	default:
		if src == "" {
			return ""
		}
		if plugin, id, ok := media.ParsePluginSource(src); ok {
			if name := src.Info().Name; name != "" {
				return name
			}
			if plugin == id {
				return id
			}
			return plugin + "/" + id
		}
		return string(src)
	}
}

func repeatLabel(r player.Repeat, m *Messages) string {
	switch r {
	case player.RepeatAll:
		return m.T("np.repeat.all")
	case player.RepeatOne:
		return m.T("np.repeat.one")
	default:
		return ""
	}
}
