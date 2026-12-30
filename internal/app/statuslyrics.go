package app

// Status bar lyrics: the line of the lyrics sung now, beside the tray icon
// in macOS's menu bar, or in a window of internal/taskbar in Windows'
// taskbar. They show while the setting is on, the main window is open, in
// the tray too, and a track with timed lyrics plays.

import (
	"bytes"
	"context"
	"errors"
	"image"
	"log"
	"runtime"
	"slices"
	"sort"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"

	"github.com/mixyun/mixyun/internal/artwork"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/taskbar"
	"github.com/mixyun/mixyun/lyrics"
)

// menuBarRunes is how much of a line the menu bar shows, which has little
// room beside the other apps' items, and the notch.
const menuBarRunes = 36

// statusLyrics is what the status bar shows of the lyrics.
type statusLyrics struct {
	once sync.Once
	mu   sync.Mutex
	// track is the track whose lyrics lines are, or are asked for; lines
	// are nil meanwhile, and for a track without timed lyrics.
	track string
	lines []lyrics.Line
	// ly is the track's lyrics, for their translation into transTo, the
	// language asked for, "" for none, whose lines are trans once it came.
	ly      lyrics.Lyrics
	transTo string
	trans   []lyrics.TranslatedLine
	// cover is the track's cover, for the taskbar, once it loaded; nil
	// meanwhile, and for a track without one.
	cover image.Image
	// shown is what shows: Current is "" for nothing.
	shown taskbar.LyricsView
	// The song's time as the player last told it, when, and whether it
	// moved on, for the taskbar to light the words sung between.
	pos    time.Duration
	seen   time.Time
	moving bool
	// asked is set while placeStatusLyrics waits for the main thread.
	asked bool
	// bar is the window in Windows' taskbar, while open, and failed is
	// set once it couldn't open, which is told of once. Main thread.
	bar    *taskbar.Lyrics
	failed bool
	// player is the player the bar's cover expands, while open, and
	// playerClosed when it closed. Main thread.
	player       *mygo.Window
	playerClosed time.Time
}

// followStatusLyrics shows the lyrics in the status bar as the player and
// the settings change, from the main window's opening.
func (a *App) followStatusLyrics() {
	a.status.once.Do(func() {
		if p := a.goPlayer.Load(); p != nil {
			p.Subscribe(func(player.Event) { a.placeStatusLyrics() })
		}
		a.Watch(a.placeStatusLyrics)
	})
	a.placeStatusLyrics()
}

// placeStatusLyrics has the main thread show the line sung now. It runs
// from any goroutine, the player's too, and returns at once.
func (a *App) placeStatusLyrics() {
	s := &a.status
	s.mu.Lock()
	asked := s.asked
	s.asked = true
	s.mu.Unlock()
	if !asked {
		mygo.App.WhenReady(a.applyStatusLyrics)
	}
}

// StatusLyric is the line the status bar shows, "" for none.
func (a *App) StatusLyric() string {
	a.status.mu.Lock()
	defer a.status.mu.Unlock()
	return a.status.shown.Current
}

// applyStatusLyrics shows the line sung now, on the main thread.
func (a *App) applyStatusLyrics() {
	s := &a.status
	s.mu.Lock()
	s.asked = false
	s.mu.Unlock()
	a.mu.Lock()
	main, tray := a.main != nil, a.tray
	a.mu.Unlock()
	var v taskbar.LyricsView
	if p := a.goPlayer.Load(); p != nil && main && a.settings.Get().StatusBarLyrics {
		st := p.State()
		if cur, ok := st.Current(); ok && !cur.Track.IsEpisode() {
			v = a.statusView(cur.Track, st)
		}
	}
	s.mu.Lock()
	changed := !v.Equal(s.shown)
	s.shown = v
	s.mu.Unlock()
	if !changed {
		return
	}
	if runtime.GOOS == "darwin" {
		if tray != nil {
			tray.SetTitle(clip(v.Current, menuBarRunes))
		}
		return
	}
	a.showTaskbarLyrics(v)
}

// statusView is the lines of t's lyrics sung at st's position, and the one
// after, with t's cover, and asks for its lyrics and cover once it is a new
// track. Without lyrics, it shows nothing.
func (a *App) statusView(t media.Track, st player.State) taskbar.LyricsView {
	s := &a.status
	s.mu.Lock()
	if s.track != t.ID {
		s.track, s.lines, s.cover = t.ID, nil, nil
		s.ly, s.transTo, s.trans = lyrics.Lyrics{}, "", nil
		go a.loadStatusLyrics(t)
		if runtime.GOOS == "windows" {
			go a.loadStatusCover(t)
		}
	}
	moving := st.Playing && !st.Buffering && !st.Loading && !st.Waiting
	if s.seen.IsZero() || st.Position != s.pos || moving != s.moving {
		s.pos, s.seen, s.moving = st.Position, time.Now(), moving
	}
	// The taskbar shows the line's translation under it, as the lyrics
	// do, for lyrics of a language the user translates.
	if runtime.GOOS == "windows" && s.lines != nil {
		if to := a.statusTranslateTo(s.ly); to != s.transTo {
			s.transTo, s.trans = to, nil
			if to != "" {
				go a.loadStatusTranslation(t, s.ly, to)
			}
		}
	}
	lines, cover, seen, trans, ly := s.lines, s.cover, s.seen, s.trans, s.ly
	s.mu.Unlock()
	// The lyrics show moved as far as the user moved them, as in the
	// windows (lyricsShift).
	shift := a.lyricsShift(t, ly, st.Speed)
	pos := st.Position + statusLead(st.Speed) + shift
	cur, next, words := linesAt(lines, pos)
	if cur == "" {
		return taskbar.LyricsView{}
	}
	if i := lineIndex(lines, pos); i >= 0 && i < len(trans) && trans[i].Text != "" {
		next = trans[i].Text
	}
	v := taskbar.LyricsView{Current: cur, Next: next, Cover: cover}
	if runtime.GOOS == "windows" && len(words) > 0 {
		// The taskbar lights the words as they are sung, as the lyrics do.
		for _, w := range words {
			v.Words = append(v.Words, taskbar.Word{Text: w.Text, Start: msTime(w.StartMs), End: msTime(w.EndMs)})
		}
		v.Song, v.Seen, v.Speed = st.Position+shift, seen, st.Speed
		if v.Speed <= 0 {
			v.Speed = 1
		}
		if !moving {
			v.Speed = 0
		}
	}
	return v
}

func msTime(n int) time.Duration { return time.Duration(n) * time.Millisecond }

// statusCoverSize is how big, in pixels, the taskbar's cover is kept: the
// taskbar scales it down to its 34 DIPs, which is 68 pixels at 200 %.
const statusCoverSize = 96

// loadStatusCover loads the cover of t for the taskbar, square.
func (a *App) loadStatusCover(t media.Track) {
	u := controlsArtwork(t.Artwork)
	if u == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	data, err := a.coverBytes(ctx, u)
	if err != nil || len(data) == 0 {
		return // the store logs why
	}
	square, err := artwork.Square(data, statusCoverSize)
	if err != nil {
		return
	}
	img, _, err := image.Decode(bytes.NewReader(square))
	if err != nil {
		return
	}
	s := &a.status
	s.mu.Lock()
	if s.track == t.ID {
		s.cover = img
	}
	s.mu.Unlock()
	a.placeStatusLyrics()
}

// loadStatusLyrics asks for the lyrics of t, which Catalog.Lyrics keeps.
// shortcut: a lookup that fails isn't tried again until t plays again.
func (a *App) loadStatusLyrics(t media.Track) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	l, err := (&Catalog{a}).Lyrics(ctx, t)
	if err != nil || !l.Synced || l.Instrumental || len(l.Lines) == 0 {
		return
	}
	s := &a.status
	s.mu.Lock()
	if s.track == t.ID {
		s.lines, s.ly = l.Lines, l
	}
	s.mu.Unlock()
	a.placeStatusLyrics()
}

// statusTranslateTo is the language ly translate to in the taskbar, as
// the lyrics translate them, or "" for none.
func (a *App) statusTranslateTo(ly lyrics.Lyrics) string {
	set := a.settings.Get()
	if !slices.Contains(set.LyricsTranslate, ly.Language) {
		return ""
	}
	to := set.LyricsTranslateTo
	if to == "" {
		to = (&System{a}).Language()
	}
	if to == ly.Language {
		return ""
	}
	return to
}

// loadStatusTranslation asks for the translation of t's lyrics ly into to,
// which TranslateLyrics keeps, and logs when it fails.
func (a *App) loadStatusTranslation(t media.Track, ly lyrics.Lyrics, to string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tr, err := (&Catalog{a}).TranslateLyrics(ctx, t, ly, to)
	if err != nil || len(tr.Lines) != len(ly.Lines) {
		return
	}
	s := &a.status
	s.mu.Lock()
	if s.track == t.ID && s.transTo == to {
		s.trans = tr.Lines
	}
	s.mu.Unlock()
	a.placeStatusLyrics()
}

// TaskbarLyricsBounds is where the taskbar's lyrics show on the screen, in
// pixels, or empty. Main thread.
func (a *App) TaskbarLyricsBounds() image.Rectangle {
	if a.status.bar == nil {
		return image.Rectangle{}
	}
	return a.status.bar.Bounds()
}

// taskbarLyricsWidth is how wide the lyrics are in Windows' taskbar, in
// DIPs.
const taskbarLyricsWidth = 360

// showTaskbarLyrics shows v in Windows' taskbar, opening its window, or
// closes the window without v.Current. Main thread.
func (a *App) showTaskbarLyrics(v taskbar.LyricsView) {
	if onPhone {
		return // a phone has no taskbar
	}
	s := &a.status
	if s.bar != nil && (v.Current == "" || s.bar.Closed()) {
		// Gone with Explorer as it restarts, it opens again for this line.
		s.bar.Close()
		s.bar = nil
	}
	if v.Current == "" {
		return
	}
	if s.bar == nil {
		bar, err := taskbar.OpenLyrics(taskbarLyricsWidth, func() { mygo.App.WhenReady(a.toggleTaskbarPlayer) })
		if err != nil {
			if !errors.Is(err, taskbar.ErrUnsupported) && !s.failed {
				log.Printf("mixyun: the taskbar's lyrics: %v", err)
			}
			s.failed = true
			return
		}
		s.bar, s.failed = bar, false
	}
	s.bar.Show(v)
}

// toggleTaskbarPlayer opens the player above the taskbar's lyrics, as
// their cover is clicked, or closes it. Main thread.
func (a *App) toggleTaskbarPlayer() {
	if onPhone {
		return
	}
	s := &a.status
	if s.player != nil {
		s.player.Close()
		return
	}
	// The press on the cover took the keyboard from it and closed it: the
	// click closes it, rather than open it again.
	if time.Since(s.playerClosed) < 300*time.Millisecond || a.opts.TaskbarPlayer == nil || a.goPlayer.Load() == nil {
		return
	}
	w := a.opts.TaskbarPlayer(a)
	if w == nil {
		return
	}
	s.player = w
	w.OnClosed(func() {
		if s.player == w {
			s.player, s.playerClosed = nil, time.Now()
		}
	})
}

// linesAt is the line of timed lyrics sung at pos, with its words timed
// word by word, and the next line with words: "♪" for the line before the
// first, and between lines; "" for both without lyrics, and for the next
// one after the last.
func linesAt(lines []lyrics.Line, pos time.Duration) (cur, next string, words []lyrics.Word) {
	if len(lines) == 0 {
		return "", "", nil
	}
	at := lineIndex(lines, pos)
	cur = "♪"
	if at >= 0 && lines[at].Text != "" {
		cur, words = lines[at].Text, lines[at].Words
	}
	for _, l := range lines[at+1:] {
		if l.Text != "" {
			return cur, l.Text, words
		}
	}
	return cur, "", words
}

// lineIndex is the index of the line of timed lyrics sung at pos, -1
// before the first.
func lineIndex(lines []lyrics.Line, pos time.Duration) int {
	return sort.Search(len(lines), func(i int) bool { return time.Duration(lines[i].TimeMs)*time.Millisecond > pos }) - 1
}

// statusLead is how far ahead of the position a line shows, as the
// lyrics panel's lyricsLead: the position comes every 250 ms.
func statusLead(speed float64) time.Duration {
	if speed <= 0 {
		speed = 1
	}
	return time.Duration(float64(250*time.Millisecond) * speed)
}

// clip is text cut to n runes, with an ellipsis where it was cut.
func clip(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n-1]) + "…"
}
