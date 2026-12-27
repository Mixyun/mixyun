package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// What the full-screen lyrics (lyricsstage.go) show at their sides: at the
// left of the cover, the buttons that play and pause, and go to the next and
// the previous track; at the right, beside the lyrics' scroll bar, the covers
// of the queue around the track playing, which a click plays.

const (
	// stageControlsW is the width of the column of buttons at the left of the
	// cover.
	stageControlsW = 52
	// stageQueueW is the width of the strip of the queue's covers. The
	// stage keeps it whether or not there are tracks next, so that the lyrics
	// don't change width, and wrap anew, as the queue runs out.
	stageQueueW = 68
	// stageQueueCovers is the most covers the strip shows.
	stageQueueCovers = 10
)

// stageButton is a round button of the stage's ink, size across with a glyph
// of the size given: filled, if main, and outlined by its hover otherwise.
// The stage's ink is white, whatever the theme, as the ground is dark.
func (s *shell) stageButton(key string, name, label func() string, size, glyph float32, main bool) ui.Element {
	attrs := []style.Attr{
		style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size / 2),
		style.Cursor(style.CursorPointer),
	}
	ink := stageInk
	if main {
		attrs = append(attrs, style.Background(stageInk), style.Hover(style.Background(stageInk.Alpha(0.86))))
		ink = style.RGB(0, 0, 0)
	} else {
		attrs = append(attrs,
			style.Hover(style.Background(stageInk.Alpha(0.16))),
			style.Pressed(style.Background(stageInk.Alpha(0.28))),
		)
	}
	b := s.buttonBase().Key(key).Style(attrs...).Label(label).Tooltip(label)
	s.pressMotion(b, 0.9)
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return icon(name()) }).Style(style.FontSize(glyph), style.TextColor(ink))
	})
	return b
}

// stageControls are the buttons at the left of the cover, in a column as tall
// as the cover, so that they lie at its middle: the previous track, play or
// pause, and the next track.
func (s *shell) stageControls(cover float32) {
	name := func() string {
		if s.playback != nil {
			return playbackui.ToggleIcon(s.playback)
		}
		n, _ := toggleOf(s.st)
		return n
	}
	label := func() string {
		if s.playback != nil {
			return playbackui.ToggleLabel(s.playback)
		}
		_, l := toggleOf(s.st)
		return l
	}
	ui.Column().Key("stage-controls").Style(style.Width(stageControlsW), style.Height(cover), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).
		Label(locales.LyricsStageControls()).Children(func() {
		s.stageButton("stage-previous", func() string { return "previous" }, func() string { return locales.CmdPlayerPrevious() }, 40, 18, false).OnClick(func() {
			s.prevTrack()
		})
		s.stageButton("stage-toggle", name, label, 52, 22, true).OnClick(func() {
			if s.playback != nil {
				s.playback.Toggle()
			} else {
				s.p.Toggle()
			}
		})
		s.stageButton("stage-next", func() string { return "next" }, func() string { return locales.CmdPlayerNext() }, 40, 18, false).OnClick(func() {
			s.nextTrack()
		})
	})
}

// stageQueue is the strip of the covers of the queue, h high, as many as fit
// between the close button and the foot: the entry playing at a fixed spot,
// a third of the way down, with the entries played before it above and those
// next below it, as the queue panel reads. A click on a cover plays its
// entry. When the entry playing changes, the covers slide to their new
// places, those leaving fading out and those coming fading in (MyGo leaves
// the sliding out while the desktop asks for less motion). The strip takes
// its room even when it is empty.
func (s *shell) stageQueue(h float32) {
	const size, gap = 52, 12
	room := min(max(int((h-2*80+gap)/(size+gap)), 0), stageQueueCovers)
	// The covers start where room of them would, centred, so that the one
	// playing keeps its spot as the queue runs out at either end.
	top := max((h-float32(room)*(size+gap)+gap)/2, 0)
	ui.Column().Key("stage-queue").Style(style.Width(stageQueueW), style.Height(h), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Start), style.Gap(gap), style.Padding(top, 0, 0, 0)).
		Label(locales.PanelUpNext()).Children(func() {
		ui.Dynamic(func() {
			var q []player.Item
			at := -1
			if s.playback != nil {
				snap := s.playback.Queue.Get()
				q, at = snap.Items, snap.Index
			} else {
				q, at = s.st.Queue, s.st.Index
			}
			blank, from, to := stageQueueWindow(len(q), at, room)
			for range blank {
				ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
			}
			for i := from; i < to; i++ {
				s.stageQueueCover(i, q[i], i-at, size)
			}
		})
	})
}

// stageQueueWindow is which of the n entries of a queue the strip shows, room
// covers at most, around the entry at playing: blank empty spots, then the
// entries from from to to (not included), so that the one playing lies at
// the spot room/3, after blank spots and the entries played before it. With
// nothing playing (at -1), it is the queue from its start.
func stageQueueWindow(n, at, room int) (blank, from, to int) {
	if room <= 0 || n == 0 {
		return 0, 0, 0
	}
	if at < 0 || at >= n {
		return 0, 0, min(n, room)
	}
	lead := room / 3
	from = max(at-lead, 0)
	blank = lead - (at - from)
	return blank, from, min(n, from+room-blank)
}

// stageQueueCover is the cover of the entry i of the queue, rank places after
// the one playing (negative before it, 0 for it). The one playing shows
// plain, ringed in the stage's ink, and a click on it does nothing; the
// nearer to playing one next lies, the plainer it shows; those played show
// dimmer still, and an entry the queue passes over shows dim.
func (s *shell) stageQueueCover(i int, it player.Item, rank int, size float32) {
	t := it.Track
	attrs := []style.Attr{
		style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(10), style.Overflow(style.Clip),
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(&ui.Transition{
			Position: true, Size: true, Colors: true, Shadow: true,
			Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
		}),
	}
	if rank == 0 {
		attrs = append(attrs, style.BorderWidth(2), style.BorderColor(stageInk))
		b := s.buttonBase().Key("stage-q-button-playing").Style(attrs...).Tooltip(t.Title + " · " + names(t.Artists)).Label(locales.MiniPanelPlaying(t.Title))
		b.Children(func() { s.cover("stage-q-cover-"+it.UID, t.Artwork, size, false) })
		return
	}
	op := float32(0.3)
	if rank > 0 {
		op = max(1-0.09*float32(rank-1), 0.45)
	}
	if it.Skip != "" {
		op = min(op, 0.35)
	}
	attrs = append(attrs,
		style.Cursor(style.CursorPointer), style.Opacity(op),
		style.Hover(style.Opacity(1), style.BorderWidth(2), style.BorderColor(stageInk)),
	)
	b := s.buttonBase().Key("stage-q-button-" + it.UID).Style(attrs...).Tooltip(t.Title + " · " + names(t.Artists)).Label(locales.TracksPlay(t.Title))
	b.Children(func() { s.cover("stage-q-cover-"+it.UID, t.Artwork, size, false) })
	b.OnClick(func() {
		s.playAt(i)
	})
}
