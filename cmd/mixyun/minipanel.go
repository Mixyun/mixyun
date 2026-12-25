package main

import (
	"cmp"
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The mini player's panel (#371): buttons beside the artists open a panel
// with the queue, the lyrics, the output device or, after a track failed,
// why, one at a time, which the window grows for (miniwindow.go). The
// settings keep the panel open, but the error's, for the next time the
// mini player opens. Escape closes it.

// miniError is the panel of a track that couldn't play, which the settings
// don't keep.
const miniError = "error"

// miniState is what the mini player keeps from frame to frame. The plain
// fields mirror the signals below for the window code that still reads
// them (miniwindow.go); the views read the signals.
type miniState struct {
	// panel is the panel chosen, "" for none; shown is the one the window
	// shows, which stays as it closes, until the window shrank back.
	panel, shown string
	// win is the window the panel grows, nil in tests that give none.
	win miniWindow
	// begun is set once the mini player's first frame took in the panel
	// the settings keep, and the tracks that failed before it opened.
	begun bool
	// below is set while the panel shows below the player, else above.
	below bool
	// part is the player's height beside the panel, at 100%: its height as
	// the panel opened.
	part float32
	// move is the window's move as the panel opens or closes, nil once
	// it's done; moveLoop advances it on the frame clock and rests between
	// moves.
	move     *miniMove
	moveLoop *ui.FrameLoop
	// failed is the failure, of the player's, the Error button tells of
	// since: one that came before the mini player opened, or that the
	// user saw and closed.
	failed int
	// hidden are the buttons the transport row had no room for in the
	// frame before, which the menu holds.
	hidden miniOptional
	// refocus is the button of the panel Escape closed, which takes the
	// focus back.
	refocus string

	// Signals for the retained views.
	panelSig   ui.Signal[string]
	shownSig   ui.Signal[string]
	belowSig   ui.Signal[bool]
	failedSig  ui.Signal[int]
	hiddenSig  ui.Signal[miniOptional]
	refocusSig ui.Signal[string]
	failureRev ui.Signal[uint64]
	outputRev  ui.Signal[uint64]
}

// Shared playback helpers derived from the playbackui model: these read
// the model's signals so bindings and memos follow playback.

// playbackDuration is the length of the track playing: the engine's, or
// the catalog's until the engine knows.
func playbackDuration(m *playbackui.Model) time.Duration {
	if d := m.Duration.Get(); d > 0 {
		return d
	}
	if t := m.Track.Get(); t.Present {
		return ms(t.Track.DurationMs)
	}
	return 0
}

// lyricsTimingShift is the timing shift for a known playback speed.
func lyricsTimingShift(s *shell, speed float64, t media.Track, ly lyrics.Lyrics) time.Duration {
	if speed <= 0 {
		speed = 1
	}
	every := time.Duration(float64(ms(s.set.LyricsOffset)) * speed)
	return s.svc.Catalog.LyricsOffset(t, ly) + every
}

// playbackLyricsShift reads the current playback speed reactively.
func playbackLyricsShift(s *shell, m *playbackui.Model, t media.Track, ly lyrics.Lyrics) time.Duration {
	return lyricsTimingShift(s, m.Source.Get().Speed, t, ly)
}

// playbackLyricsAt reads the current position and speed reactively.
func playbackLyricsAt(s *shell, m *playbackui.Model, t media.Track, ly lyrics.Lyrics) time.Duration {
	speed := m.Source.Get().Speed
	return m.Position.Get() + lyricsLead(speed) + lyricsTimingShift(s, speed, t, ly)
}

// miniLyricsTitle names what shows where the lyrics do: an episode's
// details, or the lyrics of a song, from the playback model.
func miniLyricsTitle(m *playbackui.Model) string {
	if t := m.Track.Get(); t.Present && t.Track.IsEpisode() {
		return locales.EpisodeDetails()
	}
	return locales.EpisodeLyrics()
}

// miniLyricsIcon is the icon of the lyrics button from the playback model.
func miniLyricsIcon(m *playbackui.Model) string {
	if t := m.Track.Get(); t.Present && t.Track.IsEpisode() {
		return "details"
	}
	return "lyrics"
}

// playbackMute is the icon and label of a mute button from the model.
func playbackMute(m *playbackui.Model) (name, label string) {
	v := m.Volume.Get()
	name, label = "volume", locales.VolumeMute()
	if v.Muted {
		label = locales.VolumeUnmute()
	}
	if v.Muted || v.Volume == 0 {
		name = "volumeMute"
	}
	return name, label
}

// playbackPulses reports whether a play button pulses.
func playbackPulses(m *playbackui.Model) bool {
	return m.Buffering.Get() || m.Waiting.Get() && m.Source.Get().WillPlay
}

// playbackToggleDisabled reports whether the play/pause button has
// nothing to play.
func playbackToggleDisabled(m *playbackui.Model) bool {
	return m.Loading.Get() || !m.Current.Get().Present && len(m.Queue.Get().Items) == 0
}

// playbackPulse animates an opacity pulsing while pulses reports true and
// rests at 1 otherwise.
func playbackPulse(pulses func() bool) *ui.Animated {
	x := ui.NewAnimated(1, ui.Animation{})
	frames := []ui.Keyframe{
		{Value: 0.55},
		{At: 450 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
		{At: 900 * time.Millisecond, Value: 0.55, Ease: ui.EaseInOut},
	}
	ui.Watch(pulses, func(on, _ bool) {
		if on {
			x.Play(frames, ui.KeyframeOptions{Repeat: ui.RepeatForever})
		} else {
			x.Stop()
			x.Jump(1)
		}
	})
	return x
}

// beginMini takes in, in the mini player's first frame with its window,
// the tracks that failed before it opened, which its Error button doesn't
// tell of, and opens the panel the settings keep.
func (s *shell) beginMini() {
	c := ui.Current()
	m := &s.mini
	if m.begun || m.win == nil {
		return
	}
	m.begun = true
	s.sawFailure()
	if p := s.set.MiniPanel; p != "" {
		h := c.Size().Peek().Height
		s.openMini(p, min(max(h, miniMinHeight), miniArt))
	}
}

// openMini shows the panel p, from the player part high, at 100%,
// growing the window for it unless another shows, whose place it takes.
func (s *shell) openMini(p string, part float32) {
	m := &s.mini
	switch p {
	case settings.MiniOutput:
		// The devices are asked for again as the panel opens, as the
		// player bar's buttons do as they're clicked.
		s.refetch(outputDevicesKey)
		s.svc.Player.FindCastDevices()
		s.forget("devices")
	}
	was := m.panel
	if was == miniError {
		s.sawFailure()
	}
	s.setMiniPanel(p, p)
	if was == "" {
		s.growMini(part)
	}
}

func (s *shell) setMiniPanel(panel, shown string) {
	m := &s.mini
	if m.panel != panel {
		m.panel = panel
		m.panelSig.Set(panel)
	}
	if m.shown != shown {
		m.shown = shown
		m.shownSig.Set(shown)
	}
}

func (s *shell) setMiniShown(shown string) {
	m := &s.mini
	if m.shown != shown {
		m.shown = shown
		m.shownSig.Set(shown)
	}
}

func (s *shell) setMiniBelow(below bool) {
	m := &s.mini
	if m.below != below {
		m.below = below
		m.belowSig.Set(below)
	}
}

// sawFailure has the Error button tell only of the tracks that fail after
// the latest, which the user saw, or which failed before the mini player
// opened.
func (s *shell) sawFailure() {
	failed := 0
	if f := s.p.Failures(); len(f) > 0 {
		failed = f[0].ID
	}
	s.mini.failed = failed
	s.mini.failedSig.Set(failed)
}

// closeMini closes the panel, and the window shrinks back to the player.
// The panel of a failure, closed, leaves the Error button until another
// track fails.
func (s *shell) closeMini() {
	m := &s.mini
	if m.panel == "" {
		return
	}
	if m.panel == miniError {
		s.sawFailure()
	}
	m.panel = ""
	m.panelSig.Set("")
	s.shrinkMini()
}

// toggleMini opens the panel p, or closes it while it shows, and keeps the
// choice for the next time the mini player opens, the error's but.
func (s *shell) toggleMini(p string) {
	c := ui.Current()
	if s.mini.panel == p {
		s.closeMini()
	} else {
		h := c.Size().Get().Height
		part, _ := s.miniHeights(h)
		s.openMini(p, part)
	}
	if p != miniError || s.mini.panel == "" {
		s.keepMini()
	}
}

// keepMini keeps the panel shown in the settings, for the next time the
// mini player opens: none for the error's.
func (s *shell) keepMini() {
	keep := s.mini.panel
	if keep == miniError {
		keep = ""
	}
	if s.set.MiniPanel != keep {
		s.set.MiniPanel = keep
		s.save()
	}
}

// miniFailure is the latest track that couldn't play, while the Error
// button tells of it: since the mini player opened, and until the user
// closed its panel.
func (s *shell) miniFailure() (player.Failure, bool) {
	// Read the signals so bindings calling this follow failures and the
	// panel closing.
	_ = s.mini.failureRev.Get()
	_ = s.mini.failedSig.Get()
	panel := s.mini.panelSig.Get()
	f := s.p.Failures()
	if len(f) == 0 || (panel != miniError && f[0].ID <= s.mini.failed) {
		return player.Failure{}, false
	}
	return f[0], true
}

// miniPanelButtons are the buttons of the panels, beside the artists: the
// queue, the lyrics, the output device and, after a track failed, the
// error, in the accent while their panel shows. The button whose panel
// Escape closed takes the focus back.
func (s *shell) miniPanelButtons(m *playbackui.Model) {
	buttons := map[string]ui.Element{}
	button := func(key string, iconName, label func() string) {
		var b ui.Element
		if key == miniError {
			b = s.miniAlert(locales.MiniPanelWhy())
		} else {
			b = s.miniButtonOf("mini-"+key, iconName, label, func() bool { return s.mini.panelSig.Peek() == key }, 24, 15)
		}
		b.Expanded(func() bool { return s.mini.panelSig.Get() == key })
		b.OnClick(func() {
			s.toggleMini(key)
		})
		buttons[key] = b
	}
	ui.Row().Style(style.NoShrink(true)).Children(func() {
		button(settings.MiniQueue, func() string { return "queue" }, func() string { return locales.PlayerQueue() })
		button(settings.MiniLyrics, func() string { return miniLyricsIcon(m) }, func() string { return miniLyricsTitle(m) })
		button(settings.MiniOutput, func() string { return "speaker" }, func() string { return locales.OutputDevice() })
		ui.Show(func() bool {
			_, failed := s.miniFailure()
			return failed
		}, func() {
			button(miniError, nil, nil)
		})
		ui.Watch(func() string { return s.mini.refocusSig.Get() }, func(key, _ string) {
			if key == "" {
				return
			}
			b, ok := buttons[key]
			if ok && b.Valid() {
				s.mini.refocus = ""
				s.mini.refocusSig.Set("")
				b.Focus()
			}
		})
	})
}

// miniAlert is the button of the panel of a track that couldn't play: its
// icon in the colour of errors.
func (s *shell) miniAlert(label string) ui.Element {
	k := &s.lk
	attrs := []style.Attr{
		style.Width(24), style.Height(24), style.Radius(k.round(24)), style.Cursor(style.CursorPointer),
		style.When(func() bool { return s.mini.panelSig.Get() == miniError }, style.Background(k.hover)),
		style.Hover(style.Background(k.hover)),
		style.Pressed(style.Background(k.press)),
	}
	if k.moves() {
		attrs = append(attrs,
			style.Pressed(style.Scale(0.9)),
			ui.Animate(&ui.Transition{Animation: k.spring(true), Pose: true}),
		)
	}
	b := s.buttonBase().Key("mini-" + miniError).Style(attrs...).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(icon("alert")).Style(style.FontSize(15), style.TextColor(k.danger))
	})
	return b
}

// miniEscape closes the panel on Escape, and gives the focus to its
// button.
func (s *shell) miniEscape() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		panel := s.mini.panelSig.Peek()
		if panel == "" {
			return
		}
		s.mini.refocus = panel
		s.mini.refocusSig.Set(panel)
		s.closeMini()
		s.keepMini()
	})
}

// miniPages opens, in the main window, the page a menu of the mini player
// went to, as Go to album: the mini player shows no pages.
func (s *shell) miniPages() {
	ui.Watch(func() string { return s.router.Location() }, func(at, _ string) {
		if s.mini.win == nil {
			// A test's shell, which the main window shares.
			return
		}
		if at != "/" {
			s.router.Replace("/")
			s.svc.System.OpenMainWindow(at)
		}
	})
}

// followMiniPanel redraws the mini player as the cast devices found
// change, and has it list the output devices again as one comes or goes.
// Neither tells of it in a toast, which would cover the player.
func (s *shell) followMiniPanel() []func() {
	return []func(){
		s.a.OnCast(func(string) { s.update(func() { s.mini.outputRev.Update(func(n uint64) uint64 { return n + 1 }) }) }),
		s.a.OnOutputDevice(func(string) {
			s.update(func() {
				s.refetch(outputDevicesKey)
				s.mini.outputRev.Update(func(n uint64) uint64 { return n + 1 })
			})
		}),
	}
}

// miniPanel is the panel shown, room high in a window w wide, against the
// player: the panel's head, with its title and a button that closes it,
// and its body. While the window grows, the panel slides out from the
// player.
func (s *shell) miniPanel(m *playbackui.Model, w, room func() float32, below func() bool) {
	k := &s.lk
	ui.Box().Key("mini-panel").Style(style.Width(w), style.Height(room), style.NoShrink(true), style.Overflow(style.Clip)).Children(func() {
		ui.DynamicOn(func() string { return s.mini.shownSig.Get() }, func(shown string) {
			high := func() float32 { return max(room(), miniPanelHeight) }
			top := func() float32 {
				if below() {
					return 0
				}
				return room() - high()
			}
			panel := ui.Column().Key("mini-panel-"+shown).Style(
				style.Position(style.Absolute), style.Left(0), style.Top(top), style.Width(w), style.Height(high),
				style.Background(k.surface), style.BorderColor(k.border),
				style.Dynamic(func() style.Attr {
					if below() {
						return style.BorderWidth(1, 0, 0, 0)
					}
					return style.BorderWidth(0, 0, 1, 0)
				}),
			).Role(ui.RoleRegion).Label(func() string { return s.miniTitleOf(m, shown) })
			panel.Children(func() {
				s.miniHead(m, shown)
				switch shown {
				case settings.MiniQueue:
					s.miniQueue(m)
				case settings.MiniLyrics:
					s.miniLyrics(m)
				case settings.MiniOutput:
					s.miniOutput(m)
				case miniError:
					s.miniErrorPanel()
				}
			})
		})
	})
}

// miniTitle is the title of the panel p.
func (s *shell) miniTitle(p string) string {
	m := s.playback
	if p == settings.MiniLyrics && m != nil {
		return miniLyricsTitle(m)
	}
	switch p {
	case settings.MiniQueue:
		return locales.RailUpNext()
	case settings.MiniLyrics:
		return locales.EpisodeLyrics()
	case settings.MiniOutput:
		return locales.OutputDevice()
	}
	return locales.MiniPanelWhy()
}

func (s *shell) miniTitleOf(m *playbackui.Model, p string) string {
	switch p {
	case settings.MiniQueue:
		return locales.RailUpNext()
	case settings.MiniLyrics:
		return miniLyricsTitle(m)
	case settings.MiniOutput:
		return locales.OutputDevice()
	}
	return locales.MiniPanelWhy()
}

// miniHead is the head of the panel: its title, the queue's place in it,
// and a button that closes it.
func (s *shell) miniHead(m *playbackui.Model, shown string) {
	k := &s.lk
	ui.Row().Style(style.NoShrink(true), style.Padding(6, 6, 2, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text(func() string { return k.words(s.miniTitleOf(m, shown)) }).Style(
			style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.titleWeight())),
			style.SingleLine(true), style.MinWidth(0), style.Shrink(1),
		)
		if shown == settings.MiniQueue {
			ui.Show(func() bool {
				q := m.Queue.Get()
				return q.Index >= 0 && len(q.Items) > 0
			}, func() {
				ui.Text(func() string {
					q := m.Queue.Get()
					if q.Index < 0 || len(q.Items) == 0 {
						return ""
					}
					return queuePlace(q.Index, len(q.Items))
				}).Style(
					style.FontSize(k.smallSize()), style.TextColor(k.muted),
					style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true),
				)
			})
		}
		ui.Box().Style(style.Grow(1))
		s.miniButton("mini-panel-close", "close", miniCloseLabel(shown), false, 24, 14).OnClick(func() {
			s.closeMini()
			s.keepMini()
		})
	})
}

// miniCloseLabel is the label of the button that closes the panel p.
func miniCloseLabel(p string) string {
	switch p {
	case settings.MiniQueue:
		return locales.MiniPanelCloseQueue()
	case settings.MiniLyrics:
		return locales.MiniPanelCloseLyrics()
	case settings.MiniOutput:
		return locales.MiniPanelCloseOutput()
	}
	return locales.MiniPanelCloseError()
}

// queuePlace is the place of the entry at, of n, as the queue's panel
// tells it: "3 of 24".
func queuePlace(at, n int) string { return locales.MiniPanelPlace(at+1, n) }

// miniQueueRow is the height of an entry of the mini player's queue.
const miniQueueRow = 44

// queueIndexOf finds the queue entry with UID uid in q, or -1.
func queueIndexOf(q []player.Item, uid string) int {
	for i := range q {
		if q[i].UID == uid {
			return i
		}
	}
	return -1
}

// miniQueue lists the track playing and what plays next, from it: a click
// on an entry plays it, the current one plays or pauses, and each has its
// menu, as in the main window's queue.
func (s *shell) miniQueue(m *playbackui.Model) {
	ui.Show(func() bool {
		q := m.Queue.Get()
		return q.Index < 0 || q.Index >= len(q.Items)
	}, func() {
		s.miniNote(locales.MiniPanelEmptyQueue())
	}, func() {
		items := func() []player.Item {
			q := m.Queue.Get()
			if q.Index < 0 || q.Index >= len(q.Items) {
				return nil
			}
			return q.Items[q.Index:]
		}
		ui.List(items, func(it player.Item) string { return it.UID }, func(it player.Item, r ui.ListRow) {
			s.miniQueueEntry(m, it, r)
		}).RowHeight(miniQueueRow).Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 4, 6)).Label(locales.RailUpNext()).Key("mini-queue")
	})
}

// miniQueueEntry is a queue entry, the current one (the list's first)
// flooded with the accent: its cover, title and artists, and its length.
func (s *shell) miniQueueEntry(m *playbackui.Model, it player.Item, r ui.ListRow) {
	k := &s.lk
	t := it.Track
	current := ui.NewMemo(func() bool { return r.Index() == 0 })
	hover := ui.NewSignal(false)
	label := func() string {
		if current.Get() {
			return locales.MiniPanelPlaying(t.Title)
		}
		return locales.MiniPanelPlay(t.Title)
	}
	row := s.buttonBase().Key("mq-"+it.UID).Style(
		style.Height(miniQueueRow), style.Padding(0, 8), style.Gap(10), style.Justify(style.Start),
		style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
		style.Dynamic(func() style.Attr {
			switch {
			case current.Get():
				return style.Background(k.selected)
			case hover.Get():
				return style.Background(k.hover)
			}
			return style.Attr{}
		}),
	).Label(label)
	row.OnHover(func(in bool) { hover.Set(in) })
	row.ContextMenu(func(mu *ui.Menu) {
		q := m.Queue.Peek()
		i := queueIndexOf(q.Items, it.UID)
		s.trackMenuAt(mu, t, i)
	})
	row.OnClick(func() {
		if current.Peek() {
			m.Toggle()
		} else {
			q := m.Queue.Peek()
			if i := queueIndexOf(q.Items, it.UID); i >= 0 {
				s.playAt(i)
			}
		}
	})
	row.Children(func() {
		s.cover("mq-cover-"+it.UID, t.Artwork, 32, false)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text(t.Title).Style(
				style.FontSize(k.smallSize()), style.SingleLine(true), style.MinWidth(0),
				style.TextColor(func() style.Color {
					if current.Get() {
						return k.selectedText
					}
					if it.Skip != "" {
						return k.muted
					}
					return k.text
				}),
			)
			ui.Text(names(t.Artists)).Style(
				style.FontSize(k.captionSize()), style.SingleLine(true), style.MinWidth(0),
				style.TextColor(func() style.Color {
					if current.Get() {
						return k.selectedSub
					}
					return k.muted
				}),
			)
		})
		if t.DurationMs > 0 {
			ui.Text(clockLength(ms(t.DurationMs))).Style(
				style.FontSize(k.captionSize()), style.FontFeatures("tnum"), style.NoShrink(true),
				style.TextColor(func() style.Color {
					if current.Get() {
						return k.selectedSub
					}
					return k.muted
				}),
			)
		}
	})
}

// miniNote is a line of the panel that tells why it shows nothing more.
func (s *shell) miniNote(text string) {
	ui.Text(text).Style(
		style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.Padding(8, 12),
	)
}

// miniLyrics shows the line of the lyrics sung now, word by word where
// the lyrics have the words' times, and the line after it, following the
// music, in Latin letters as the lyrics panel shows them; plain lyrics
// show whole, and lyrics that aren't there say why. An episode shows its
// chapter in their place.
func (s *shell) miniLyrics(m *playbackui.Model) {
	k := &s.lk
	type lyricKey struct {
		id     string
		rev    uint64
		timing uint64
	}
	ui.DynamicOn(func() lyricKey {
		t := m.Track.Get()
		id := ""
		if t.Present {
			id = t.Track.ID
		}
		var timing uint64
		if s.lyricsTimingRev != nil {
			timing = s.lyricsTimingRev.Get()
		}
		return lyricKey{id: id, rev: s.loadRev(), timing: timing}
	}, func(key lyricKey) {
		id := key.id
		if id == "" {
			s.miniNote(locales.MiniPanelLyricsEmpty())
			return
		}
		t := m.Track.Peek().Track
		if t.IsEpisode() {
			s.miniChapters(m, t)
			return
		}
		l := fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
		switch {
		case !l.done:
			s.miniNote(locales.MiniPanelLyricsLooking())
			return
		case l.err != nil:
			s.miniNote(l.err.Error())
			// A track without lyrics stays so; a failure may pass.
			if !errors.Is(l.err, lyrics.ErrNotFound) {
				ui.Row().Style(style.Padding(0, 12)).Children(func() {
					s.buttonBase().Key("mini-lyrics-retry").Style(
						style.FontSize(k.smallSize()), style.Cursor(style.CursorPointer),
					).Label(locales.WidgetsTryAgain()).OnClick(func() {
						s.forget("lyrics:" + t.ID)
						s.refreshDialogs()
					}).Children(func() {
						ui.Text(k.sentence(locales.WidgetsTryAgain()))
					})
				})
			}
			return
		case l.value.Instrumental:
			s.miniNote(locales.MiniPanelInstrumental())
			return
		}
		ly := l.value
		if !ly.Synced || len(ly.Lines) == 0 {
			ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(4, 12, 12)).Children(func() {
				idx := make([]int, len(ly.Lines))
				for i := range idx {
					idx[i] = i
				}
				ui.For(idx, func(i int) int { return i }, func(i int) {
					ui.Text(cmp.Or(ly.Lines[i].Text, "♪")).Style(style.FontSize(k.smallSize()))
				})
				s.miniCredit(ly)
			})
			return
		}
		lines := ly.Lines
		latin, how := s.latinLines(t, ly)
		at := ui.NewMemo(func() int {
			s.watchLyricsTiming()
			pos := playbackLyricsAt(s, m, t, ly)
			return sort.Search(len(lines), func(i int) bool { return ms(lines[i].TimeMs) > pos }) - 1
		})
		line := func(i int) string { return notchLine(lines, latin, how, i) }
		shift := lyricsTimingShift(s, m.Source.Peek().Speed, t, ly)
		ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Gap(6), style.Justify(style.Center), style.Padding(4, 12, 8)).Children(func() {
			ui.DynamicOn(func() int { return at.Get() }, func(cur int) {
				text := line(cur)
				var words []lyrics.Word
				if cur >= 0 && cur < len(lines) && text == lines[cur].Text {
					words = lines[cur].Words
				}
				s.lyricsText(text, k.size(1.25), k.leadWeight(), k.accent, words, shift, 0, 0).Style(style.MinWidth(0))
				if under := notchUnder(latin, how, cur); under != "" {
					ui.Text(under).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MinWidth(0))
				}
				if cur+1 < len(lines) {
					ui.Text(line(cur+1)).Style(
						style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxLines(2), style.MinWidth(0),
					)
				}
			})
		})
		s.miniCredit(ly)
	})
}

// miniCredit names where the lyrics come from, and who gave them to it,
// as the lyrics panel does, smaller.
func (s *shell) miniCredit(ly lyrics.Lyrics) {
	k := &s.lk
	if ly.Source == "" {
		return
	}
	ui.RichText(func() {
		s.creditParts(ly)
	}).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.NoShrink(true), style.Padding(0, 12, 8))
}

// miniChapters shows the chapter of the episode t that plays now, and the
// one after it, as the lyrics show the line sung now.
func (s *shell) miniChapters(m *playbackui.Model, t media.Track) {
	k := &s.lk
	key, l := s.episodeDetailsOf(t)
	switch {
	case !l.done:
		s.miniNote(locales.MiniPanelDetailsLooking())
		return
	case l.err != nil:
		s.miniNote(l.err.Error())
		if !errors.Is(l.err, app.ErrNoEpisodeDetails) {
			ui.Row().Style(style.Padding(0, 12)).Children(func() {
				s.buttonBase().Key("mini-details-retry").Style(
					style.FontSize(k.smallSize()), style.Cursor(style.CursorPointer),
				).Label(locales.WidgetsTryAgain()).OnClick(func() {
					s.forget(key)
					s.refreshDialogs()
				}).Children(func() {
					ui.Text(k.sentence(locales.WidgetsTryAgain()))
				})
			})
		}
		return
	}
	chapters := l.value.Chapters
	limit := m.Duration.Peek()
	if m.Source.Peek().Live {
		limit = 0
	} else if limit <= 0 && t.DurationMs > 0 {
		limit = ms(t.DurationMs)
	}
	if limit <= 0 {
		limit = ms(l.value.DurationMs)
	}
	in := chapterAt(chapters, max(limit, 0), limit) + 1
	if in == 0 {
		s.miniNote(locales.MiniPanelNoChapters())
		return
	}
	at := ui.NewMemo(func() int {
		pos := m.Position.Get() + lyricsLead(m.Source.Get().Speed)
		return max(chapterAt(chapters[:in], pos, limit), 0)
	})
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Gap(6), style.Justify(style.Center), style.Padding(4, 12, 8)).Children(func() {
		ui.DynamicOn(func() int { return at.Get() }, func(cur int) {
			ui.Text(chapters[cur].Title).Style(
				style.FontSize(k.size(1.25)), style.FontWeight(style.Weight(k.leadWeight())),
				style.TextColor(k.accent), style.MaxLines(2), style.MinWidth(0),
			)
			if cur+1 < in {
				ui.Text(chapters[cur+1].Title).Style(
					style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxLines(2), style.MinWidth(0),
				)
			}
		})
	})
}

// loadRev changes as fetch answers land (through the shell's update
// dispatch), so a panel showing an asynchronous load can follow it.
func (s *shell) loadRev() uint64 {
	if s.dialogsRev == nil {
		return 0
	}
	return s.dialogsRev.Get()
}

// miniOutput lists where what plays can play: the output devices of this
// computer, then the cast devices on the network and the Spotify Connect
// devices, as the player bar's buttons list them where it shows them.
func (s *shell) miniOutput(m *playbackui.Model) {
	type outputKey struct{ out, rev uint64 }
	ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 4, 8)).Children(func() {
		ui.DynamicOn(func() outputKey {
			return outputKey{out: s.mini.outputRev.Get(), rev: s.loadRev()}
		}, func(outputKey) {
			shown := false
			if settings.NativeAudio && !onPhone {
				shown = true
				s.miniOutputDevices(m)
			}
			if s.castShown() {
				shown = true
				s.miniCastDevices()
			}
			if s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect {
				shown = true
				s.miniConnectDevices()
			}
			if !shown {
				s.miniNote(locales.MiniPanelSystemDevice())
			}
		})
	})
}

// miniSection is a group of the output panel's choices, titled.
func (s *shell) miniSection(key, title string, choices func()) {
	k := &s.lk
	ui.Column().Key(key).Role(ui.RoleRadioGroup).Label(title).Style(style.Padding(6, 0, 0)).Children(func() {
		ui.Text(k.words(title)).Style(
			style.FontSize(k.captionSize()), style.FontWeight(style.Weight(k.leadWeight())),
			style.TextColor(k.muted), style.Padding(2, 8),
		)
		choices()
	})
}

// miniOutputAside tells why what plays now doesn't play on the output
// device, from the playback model.
func (s *shell) miniOutputAside(m *playbackui.Model) string {
	if d, on := s.svc.Player.CastingTo(); on {
		return locales.OutputChoiceAsideCast(d.Name)
	}
	src := ui.Untrack(m.Source.Get)
	if src.HasSource && src.Mode != player.ModeStream {
		if src.Mode == player.ModeConnect {
			return locales.OutputChoiceAsideConnect()
		}
		return locales.OutputChoiceAsideSystem()
	}
	return ""
}

// miniChoice is a choice of the output panel, which a click chooses: its
// label, what tells more of it, and a check while it's the one chosen.
func (s *shell) miniChoice(key, label, detail string, on, disabled bool, choose func()) {
	k := &s.lk
	name := label
	if detail != "" {
		name += ", " + detail
	}
	b := s.buttonBase().Key(key).Style(
		style.Justify(style.Start), style.Gap(8), style.Padding(5, 8), style.MinHeight(34),
		style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(k.hover)),
	).Role(ui.RoleRadio).Checked(on).Label(name).Disabled(disabled)
	if disabled {
		b.Style(style.Disabled(style.Opacity(0.5))).DimDisabled(false)
	}
	if choose != nil && !disabled {
		b.OnClick(choose)
	}
	b.Children(func() {
		ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if on {
				ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
			}
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(label).Style(
				style.FontSize(k.smallSize()), style.SingleLine(true), style.MinWidth(0),
				style.TextColor(func() style.Color {
					if on {
						return k.accent
					}
					return k.text
				}),
			)
			if detail != "" {
				ui.Text(detail).Style(
					style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0),
				)
			}
		})
	})
}

// miniOutputDevices are the output devices MixMusic's own player can play
// on (outputChoices), and why what plays now doesn't play there, if it
// doesn't.
func (s *shell) miniOutputDevices(m *playbackui.Model) {
	devices := s.outputDevices()
	s.miniSection("mini-output-devices", locales.MiniPanelOnComputer(), func() {
		ui.DynamicOn(func() string { return s.miniOutputAside(m) }, func(aside string) {
			if aside != "" {
				s.miniNote(aside)
			}
		})
		for _, o := range outputChoices(devices.value, devices.done && devices.err == nil, s.set.OutputDevice) {
			o := o
			s.miniChoice("mini-output-"+o.Device.ID, o.Label, o.Detail, o.Chosen, false, func() {
				s.chooseOutput(o.Device)
				s.mini.outputRev.Update(func(n uint64) uint64 { return n + 1 })
			})
		}
		switch {
		case !devices.done:
			s.miniNote(locales.PlayerLooking())
		case devices.err != nil:
			s.miniNote(devices.err.Error())
		}
	})
}

// miniCastDevices are the cast devices on the network, beside this
// computer, as the cast button lists them.
func (s *shell) miniCastDevices() {
	casting, on := s.svc.Player.CastingTo()
	starting, connecting := s.svc.Player.CastStarting()
	s.miniSection("mini-cast", locales.MiniPanelCast(), func() {
		s.miniChoice("mini-cast-here", locales.CastThisComputer(), "", !on, connecting, func() {
			if on {
				go s.svc.Player.StopCasting()
				s.mini.outputRev.Update(func(n uint64) uint64 { return n + 1 })
			}
		})
		for _, d := range s.svc.Player.CastDevices() {
			d := d
			detail := d.Model
			if connecting && starting.ID == d.ID {
				detail = strings.TrimPrefix(detail+" · "+locales.CastConnecting(), " · ")
			}
			s.miniChoice("mini-cast-"+d.ID, d.Name, detail, on && casting.ID == d.ID, connecting, func() {
				s.castTo(d)
				s.mini.outputRev.Update(func(n uint64) uint64 { return n + 1 })
			})
		}
	})
}

// miniConnectDevices are the Spotify Connect devices that can play Spotify
// tracks, as the player bar's devices button lists them.
func (s *shell) miniConnectDevices() {
	chosen := s.set.SpotifyDevice
	devices := fetch(s, "devices", s.svc.Player.Devices)
	s.miniSection("mini-connect", "Spotify Connect", func() {
		s.miniChoice("mini-connect-active", locales.PlayerDeviceDefault(), "", chosen == "", false, func() {
			s.setDevice("")
			s.mini.outputRev.Update(func(n uint64) uint64 { return n + 1 })
		})
		switch {
		case !devices.done:
			s.miniNote(locales.PlayerLooking())
		case devices.err != nil:
			s.miniNote(devices.err.Error())
		case len(devices.value) == 0:
			s.miniNote(locales.PlayerNoDevices())
		}
		for _, d := range devices.value {
			d := d
			detail := ""
			if d.Active {
				detail = locales.MiniPanelActive()
			}
			s.miniChoice("mini-connect-"+d.ID, d.Name, detail, chosen == d.ID, d.Restricted, func() {
				s.setDevice(d.ID)
				s.mini.outputRev.Update(func(n uint64) uint64 { return n + 1 })
			})
		}
	})
}

// miniErrorPanel shows the details of the latest track that couldn't
// play, with Copy (failureDetails).
func (s *shell) miniErrorPanel() {
	ui.DynamicOn(func() uint64 { return s.mini.failureRev.Get() }, func(uint64) {
		f := s.p.Failures()
		if len(f) == 0 {
			s.miniNote(locales.MiniPanelNoFailure())
			return
		}
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(4, 12, 12)).Children(func() {
			s.failureDetails(f[0])
		})
	})
}
