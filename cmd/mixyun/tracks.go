package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// trackListOptions say what a track list shows.
type trackListOptions struct {
	// art shows each track's artwork; else its number.
	art bool
	// album shows the album column.
	album bool
	// plays shows how many times each track played, where its service
	// says: in a search, to tell the original from the covers.
	plays bool
	// move, if set, moves the track at from to to, as the user drags it
	// onto another or presses Alt+Up or Alt+Down on it (movable).
	move func(from, to int)
	// menu adds items to a track's menu, as removing it from a playlist.
	menu       func(m *ui.Menu, i int, t media.Track)
	empty      string
	activePlay *searchPlayTarget
	rowKey     func(i int, t media.Track) string
	sourceSlot func(i int, t media.Track, current bool)
	titleBadge func(i int, t media.Track, ink, sub style.Color)
}

// trackList lists tracks: number or art, title and artists, album, source,
// like and duration. Playing a track plays the list from it; the playing
// row floods with the accent.
func (s *shell) trackList(key string, tracks []media.Track, o trackListOptions) {
	if len(tracks) == 0 {
		empty := o.empty
		if empty == "" {
			empty = locales.TracksEmpty()
		}
		s.emptyLine(empty)
		return
	}
	cur, hasCur := s.st.Current()
	list := ui.Column().Key(key)
	s.pickList(list, key, tracks)
	from, to := s.nearRows(key, list, len(tracks), s.lk.row)
	list.Children(func() {
		// The rows far from the view take their room, and build nothing.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if from > 0 {
			// TODO(mygo 1.0): .Height(float32(from) * s.lk.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(float32(from) * s.lk.row))
		}
		for i := from; i < to; i++ {
			t := tracks[i]
			s.trackRow(key, i, t, tracks, hasCur && cur.Track.ID == t.ID, o)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if to < len(tracks) {
			// TODO(mygo 1.0): .Height(float32(len(tracks)-to) * s.lk.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(float32(len(tracks)-to) * s.lk.row))
		}
	})
}

func trackRowSuffix(i int, t media.Track, o trackListOptions) (rowKey, itemKey string) {
	if o.rowKey != nil {
		itemKey = o.rowKey(i, t)
		return itemKey, itemKey
	}
	itemKey = count(i)
	return itemKey + "-" + t.ID, itemKey
}

func (s *shell) trackRow(key string, i int, t media.Track, tracks []media.Track, current bool, o trackListOptions) {
	// A finger swipes a phone's row aside to like the track, or to queue
	// it (#912), but while tracks are picked, when a tap picks.
	if onPhone && !s.picking(key) {
		rowSuffix, _ := trackRowSuffix(i, t, o)
		mobile.SwipeRow(nil, s.trackSwipes(t), func() {
			s.trackRowBody(key, i, t, tracks, current, o)
		}).Key(key + "-swipe-" + rowSuffix)
		return
	}
	s.trackRowBody(key, i, t, tracks, current, o)
}

// trackSwipes are the actions a finger reveals behind a track's row: going
// right, like it, or no longer; going left, play it next, or add it to the
// queue. A long swipe takes the first of its side.
func (s *shell) trackSwipes(t media.Track) mobile.SwipeOptions {
	// Short words, for buttons 80 points wide.
	like := locales.PlayerLike()
	if s.a.IsLiked(t.ID) {
		like = locales.SwipeUnlike()
	}
	return mobile.SwipeOptions{
		Leading: []mobile.SwipeAction{{Label: like, OnTap: func() { s.setLiked(t, !s.a.IsLiked(t.ID)) }}},
		Trailing: []mobile.SwipeAction{
			{Label: locales.PanelPlayNext(), OnTap: func() { s.playNextTrack(t) }},
			{Label: locales.PanelAddToQueue(), OnTap: func() { s.queueTrack(t) }},
		},
	}
}

// trackRowBody is the row of a track itself, as trackRow shows it.
func (s *shell) trackRowBody(key string, i int, t media.Track, tracks []media.Track, current bool, o trackListOptions) {
	k := &s.lk
	rowSuffix, itemKey := trackRowSuffix(i, t, o)
	rowAttrs := []style.Attr{style.Height(k.row), style.Padding(0, 8), style.Gap(16), style.Radius(k.radiusSm)}
	width := s.catalogWidth()
	compact := width < k.size(43)
	if s.phone.on || compact {
		rowAttrs = append(rowAttrs, style.Padding(0, 4), style.Gap(8))
	}
	ink, sub := k.text, k.muted
	disliked := s.a.IsDisliked(t.ID)
	missing := s.missingFile(t)
	if disliked || missing || s.hides(t) {
		ink = k.muted
	}
	switch {
	case current:
		rowAttrs = append(rowAttrs, style.Background(k.selected))
		ink, sub = k.selectedText, k.selectedSub
	default:
		rowAttrs = append(rowAttrs, style.Hover(style.Background(k.hover)))
	}
	row := ui.Row().Key(key + "-" + rowSuffix).Style(rowAttrs...)
	play := func() {
		if current {
			s.p.Toggle()
		} else {
			s.playTracks(tracks, i)
		}
	}
	// While the list has tracks selected, a click selects, and a double
	// click is two of them. On a phone or a tablet a tap plays, as a
	// finger has no double click (#891); held, it opens the menu, and
	// lifted then, it taps nothing.
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks >= 2 && !s.picking(key) {
			play()
		}
	})
	if onPhone {
		row.OnClick(func() {
			if !s.picking(key) {
				play()
			}
		})
	}
	s.pickRow(row, key, i, t, tracks, current)
	menu := func(m *ui.Menu) {
		s.trackMenu(m, t)
		if o.menu != nil {
			o.menu(m, i, t)
		}
		s.pickItem(m, key, t)
	}
	row.ContextMenu(menu)
	hovered := ui.NewSignal(false)
	row.OnHover(hovered.Set)
	// Reserve room for the source picker before adding secondary columns.
	album := o.album && !s.phone.on && width >= k.size(36) && (!o.plays || width >= k.size(53))
	plays := o.plays && !s.phone.on && !compact
	playsAfter := ""
	if o.plays && !plays && (s.phone.on || width >= k.size(25)) {
		playsAfter = playsLabel(t)
	}
	// A row of 60px or more shows larger artwork.
	art := float32(40)
	if k.row >= 60 {
		art = 48
	}
	row.Children(func() {
		s.pickBox(key, i, t, tracks)
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		lead := s.buttonBase().Style(style.Width(art), style.Height(art), style.NoShrink(true), style.Cursor(style.CursorPointer))
		label := locales.TracksPlay(t.Title)
		if current && s.st.Playing {
			label = locales.TracksPause(t.Title)
		}
		lead.Label(label)
		lead.OnClick(func() {
			if o.activePlay != nil {
				*o.activePlay = searchPlayTarget{trackID: t.ID, index: i, pivot: searchPivots[s.searchPivot]}
			}
			play()
		})
		if o.move != nil {
			s.movable(row, lead, key, i, len(tracks), o.move)
		}
		lead.Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case o.art:
				s.cover(key+"-cover-"+itemKey, t.Artwork, art, false)
				ui.Show(func() bool { return hovered.Get() || current }, func() {
					name := "play"
					if current && s.st.Playing {
						name = "pause"
					}
					ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(art), style.Height(art), style.Background(k.scrim), style.Radius(k.scrimRadius()), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(icon(name)).Style(style.FontSize(16), style.TextColor(k.text))
					})
				})
			default:
				ui.Show(func() bool { return hovered.Get() || current }, func() {
					name := "play"
					if current && s.st.Playing {
						name = "pause"
					}
					ui.Icon(icon(name)).Style(style.FontSize(16), style.TextColor(ink))
				}, func() {
					ui.Text(count(i+1)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"))
				})
			}
		})
		ui.Column().Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0)).Tooltip(t.Title)
				s.explicitMark(t, sub)
				if o.titleBadge != nil {
					o.titleBadge(i, t, ink, sub)
				}
			})
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case missing:
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.TracksFileNotFound()).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true))
			case playsAfter != "":
				// The artists give way; the plays keep their width.
				// TODO(mygo 1.0): .Gap(k.smallSize() / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.MinWidth(0), style.Gap(k.smallSize()/4)).Children(func() {
					s.artistLine(key+"-artists-"+itemKey, t, sub)
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.NoShrink(true))
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(playsAfter).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
				})
			default:
				s.artistLine(key+"-artists-"+itemKey, t, sub)
			}
		})
		// A narrow pane gives the title the album's room.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if album {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				if t.Album == nil {
					return
				}
				if t.Album.ID == "" {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
					return
				}
				// A button keeps its width; the link gives way, as its name.
				// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
				link := s.buttonBase().Style(style.Shrink(1), style.MinWidth(0), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(t.Album.Name)
				link.OnClick(func() {
					s.navigate(albumPath(t.Album.ID))
				})
				link.Children(func() {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
				})
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if plays {
			// Its column stays where none is said, to keep the others in
			// line.
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(k.size(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(playsLabel(t)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.Width(k.size(6)), style.SingleLine(true), style.TextAlign(style.End), style.NoShrink(true))
		}
		if o.sourceSlot != nil {
			o.sourceSlot(i, t, current)
		} else {
			s.sourceMark(t.Source, current)
		}
		s.downloadMark(key+"-dl-"+itemKey, t, current)
		// The thumb takes the heart's place on a disliked song. A phone
		// keeps no room for a heart it doesn't show: a finger likes with a
		// swipe (#912), and the title needs the room.
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		liked := s.a.IsLiked(t.ID)
		if disliked {
			s.dislikeButton(key+"-dislike-"+itemKey, t, 16)
		} else {
			ui.Show(func() bool { return hovered.Get() || liked }, func() {
				s.likeButton(key+"-like-"+itemKey, t, 16)
			}, func() {
				if !s.phone.on {
					ui.Box().Style(style.Width(32), style.Height(32), style.NoShrink(true))
				}
			})
		}
		duration := ""
		if t.DurationMs > 0 {
			duration = clockLength(ms(t.DurationMs))
		}
		if !s.phone.on || duration != "" {
			timeAttrs := []style.Attr{style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.TextAlign(style.End)}
			if s.phone.on {
				timeAttrs = append(timeAttrs, style.Shrink(0))
			} else {
				timeAttrs = append(timeAttrs, style.Width(k.size(3)), style.SingleLine(true), style.Shrink(0))
			}
			ui.Text(duration).Style(timeAttrs...)
		}
		// The menu, without a right click: shown on the row the pointer is
		// on, or while its focus shows a ring, as Tab's does, and kept in
		// its place on the others. The focus a click leaves on it shows
		// none, and it goes with the pointer.
		// A finger has no pointer to show it: on a phone it always shows.
		more := s.iconButton(key+"-more-"+itemKey, "more", locales.TracksMoreFor(t.Title), false, 18).Menu(menu)
		if s.phone.on {
			more.Style(style.Width(44), style.Height(min(44, k.row)), style.Shrink(0))
		}
		if !onPhone {
			more.Style(style.Opacity(func() float32 {
				if hovered.Get() {
					return 1
				}
				return 0
			}), style.FocusVisible(style.Opacity(1)))
		}
	})
}

// artistLinks writes artists, each a link to its page when it has one.
func (s *shell) artistLinks(key string, artists []media.Ref, ink style.Color) {
	k := &s.lk
	// A text drops the space it ends with: the gap spaces the names.
	// TODO(mygo 1.0): .Gap(k.smallSize() / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.MinWidth(0), style.Gap(k.smallSize()/4), style.Overflow(style.Clip)).Children(func() {
		for j, a := range artists {
			name := a.Name
			if j < len(artists)-1 {
				name += ","
			}
			if a.ID == "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(name).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
				continue
			}
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			link := s.buttonBase().Style(style.NoShrink(true), style.Cursor(style.CursorPointer), style.Hover(style.Underline(true))).Label(a.Name)
			link.OnClick(func() {
				s.navigate(artistPath(a.ID))
			})
			link.Children(func() {
				ui.Text(name).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true))
			})
		}
	})
}
