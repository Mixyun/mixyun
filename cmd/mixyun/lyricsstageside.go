package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
// It tells whether it was pressed. The stage's ink is white, whatever the
// theme, as the ground is dark.
func (s *shell) stageButton(key, name, label string, size, glyph float32, main bool) bool {
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := s.buttonBase().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size/2), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
	ink := stageInk
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case main:
		bg := stageInk
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			bg = stageInk.Alpha(0.86)
		}
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(bg)
		// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
		ink = style.Color{A: 255}
	case b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(stageInk.Alpha(0.28))
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(stageInk.Alpha(0.16))
	}
	s.pressMotion(b, 0.9)
	b.Children(func() { ui.Icon(icon(name)).Style(style.FontSize(glyph), style.TextColor(ink)) })
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
}

// stageControls are the buttons at the left of the cover, in a column as tall
// as the cover, so that they lie at its middle: the previous track, play or
// pause, and the next track.
func (s *shell) stageControls(cover float32) {
	name, label := toggleOf(s.st)
	ui.Column().Key("stage-controls").Style(style.Width(stageControlsW), style.Height(cover), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).
		Label(locales.LyricsStageControls()).Children(func() {
		if s.stageButton("stage-previous", "previous", locales.CmdPlayerPrevious(), 40, 18, false) {
			s.prevTrack()
		}
		if s.stageButton("stage-toggle", name, label, 52, 22, true) {
			s.p.Toggle()
		}
		if s.stageButton("stage-next", "next", locales.CmdPlayerNext(), 40, 18, false) {
			s.nextTrack()
		}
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
	q, at := s.st.Queue, s.st.Index
	room := min(max(int((h-2*80+gap)/(size+gap)), 0), stageQueueCovers)
	blank, from, to := stageQueueWindow(len(q), at, room)
	// The covers start where room of them would, centred, so that the one
	// playing keeps its spot as the queue runs out at either end.
	top := max((h-float32(room)*(size+gap)+gap)/2, 0)
	// TODO(mygo 1.0): .Padding(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("stage-queue").Style(style.Width(stageQueueW), style.Height(h), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Start), style.Gap(gap), style.Padding(top, 0, 0, 0)).
		Label(locales.PanelUpNext()).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for range blank {
			ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
		}
		for i := from; i < to; i++ {
			s.stageQueueCover(i, q[i], i-at, size)
		}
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
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	b := s.buttonBase().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(10), style.Overflow(style.Clip)).
		Tooltip(t.Title + " · " + names(t.Artists)).
		Transition(ui.ElementTransition{Position: true, Enter: &ui.Motion{}, Exit: &ui.Motion{}})
	if rank == 0 {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.Label(locales.MiniPanelPlaying(t.Title)).Border(2, stageInk)
		b.Children(func() { s.cover("stage-q-cover-"+it.UID, t.Artwork, size, false) })
		return
	}
	// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
	b.Label(locales.TracksPlay(t.Title)).Cursor(style.CursorPointer)
	op := float32(0.3)
	if rank > 0 {
		op = max(1-0.09*float32(rank-1), 0.45)
	}
	if it.Skip != "" {
		op = min(op, 0.35)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		op = 1
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.Border(2, stageInk)
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	b.Style(ui.LiveOpacity(op))
	b.Children(func() { s.cover("stage-q-cover-"+it.UID, t.Artwork, size, false) })
	b.OnClick(func() {
		s.playAt(i)
	})
}
