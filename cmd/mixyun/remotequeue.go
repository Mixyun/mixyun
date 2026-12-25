package main

// The queue of a computer controlled, on its page (remote control, #353):
// the tracks after the one that plays there, which play, move and go as
// those of this computer's queue do (panel.go), by the entries its states
// name.

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteDrag is an entry of another computer's queue dragged, by its name
// there.
type remoteDrag struct{ entry string }

// remoteQueue lists the tracks after the one that plays on the computer
// id: a click on one's cover, or a double click on it, plays it there; its
// cross, or its menu, takes it out; dragging it onto another moves it to
// that one's place; and Clear empties the queue there. Those of a
// computer whose MixMusic is older only show.
func (s *shell) remoteQueue(id string, v app.RemoteView) {
	k := &s.lk
	name := v.Computer.Name
	if len(v.State.Next) == 0 {
		return
	}
	s.sectionHead(locales.RemoteQueueNext(name), func() {
		if !v.CanQueue {
			return
		}
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		clear := s.buttonBase().Label(locales.RemoteQueueClearLabel(name)).Style(style.Cursor(style.CursorPointer))
		clear.OnClick(func() {
			s.remoteDo(id, remote.Command{Op: remote.OpClear})
		})
		clear.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.RemoteQueueClear())).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent))
		})
	})
	ui.Column().Style(style.Gap(2), style.MaxWidth(640)).Children(func() {
		for _, t := range v.State.Next {
			if v.CanQueue && t.Entry != "" {
				s.remoteQueueRow(id, name, t)
				continue
			}
			line := t.Title
			if len(t.Artists) > 0 {
				line = locales.RemoteQueueLine(t.Title, strings.Join(t.Artists, ", "))
			}
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(k.smallSize()), style.SingleLine(true), style.MinWidth(0))
		}
	})
}

// remoteQueueRow is the track t of the queue of the computer id, named
// name, which the user plays, moves and takes out as an entry of this
// computer's queue.
func (s *shell) remoteQueueRow(id, name string, t remote.Track) {
	k := &s.lk
	c := ui.Current()
	hoverAllowed := !onPhone && !c.Preferences().NoHover
	hovered := ui.NewSignal(false)
	dragging := ui.NewSignal(false)
	over := ui.NewSignal(false)
	play := func() { s.remoteDo(id, remote.Command{Op: remote.OpPlayEntry, Entry: t.Entry}) }
	remove := func() { s.remoteDo(id, remote.Command{Op: remote.OpRemove, Entry: t.Entry}) }
	row := ui.Row().Key("rq-"+t.Entry).Style(
		style.Height(queueRowHeight), style.Padding(0, 8), style.Gap(10), style.Radius(k.radiusSm), style.Cursor(style.CursorDefault),
		style.When(hoverAllowed, style.Hover(style.Background(k.hover))),
		style.When(dragging, style.Opacity(0.4)),
		style.When(over, style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 0, Spread: 0, Color: k.accent, Inset: true})),
	)
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(locales.PlayerPlay()).OnClick(func() {
			play()
		})
		m.Item(locales.RemoteQueueRemove()).OnClick(func() {
			remove()
		})
	})
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
			play()
		}
	})
	row.Drag(remoteDrag{t.Entry})
	row.OnDragging(func(on bool) { dragging.Set(on) })
	row.OnDragOver(func(_ remoteDrag, on bool) { over.Set(on) })
	row.OnDrop(func(d remoteDrag, _ ui.Point) {
		if d.entry != t.Entry {
			s.remoteDo(id, remote.Command{Op: remote.OpMove, Entry: d.entry, To: t.Entry})
		}
	})
	row.OnHover(func(in bool) { hovered.Set(hoverAllowed && in) })
	row.Children(func() {
		art := s.buttonBase().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.RemoteQueuePlayOn(t.Title, name))
		art.OnClick(func() {
			play()
		})
		art.Children(func() {
			var images []media.Image
			if t.Artwork != "" {
				images = []media.Image{{URL: t.Artwork}}
			}
			s.cover("rq-cover-"+t.Entry, images, 40, false)
			ui.Show(hovered, func() {
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(40), style.Height(40), style.Background(k.scrim), style.Radius(k.scrimRadius()), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(icon("play")).Style(style.FontSize(14), style.TextColor(k.text))
				})
			})
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
			if len(t.Artists) > 0 {
				ui.Text(strings.Join(t.Artists, ", ")).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			}
		})
		ui.Show(hovered, func() {
			s.iconButton("rq-remove-"+t.Entry, "close", locales.RemoteQueueRemoveOn(t.Title, name), false, 14).OnClick(func() {
				remove()
			})
		})
	})
}

// remoteOlder tells what the computer of v can't do from here, as its
// MixMusic is older.
func (s *shell) remoteOlder(v app.RemoteView) {
	if v.CanQueue && v.CanHandOver {
		return
	}
	// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RemoteQueueOlder(v.Computer.Name)).
		Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.MaxWidth(640))
}
