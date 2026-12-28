package main

import (
	"time"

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
	list.Children(func() {
		pageRows(len(tracks), s.lk.row, nil, func(i int) {
			t := tracks[i]
			if s.playback != nil {
				ui.DynamicOn(func() bool {
					tr := s.playback.Track.Get()
					return tr.Present && tr.Track.ID == t.ID
				}, func(active bool) { s.trackRow(key, i, t, tracks, active, o) })
				return
			}
			s.trackRow(key, i, t, tracks, hasCur && cur.Track.ID == t.ID, o)
		})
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
	if current && !s.phone.on && s.playback != nil {
		ui.DynamicOn(s.playback.Playing.Get, func(bool) { s.trackRowContent(key, i, t, tracks, current, o) })
		return
	}
	if s.phone.on && s.playback != nil {
		rev := s.phoneRatings()
		ui.DynamicOn(func() [3]bool {
			rev.Get()
			return [3]bool{current && s.playback.Playing.Get(), s.a.IsLiked(t.ID), s.a.IsDisliked(t.ID)}
		}, func([3]bool) { s.trackRowContent(key, i, t, tracks, current, o) })
		return
	}
	s.trackRowContent(key, i, t, tracks, current, o)
}

func (s *shell) trackRowContent(key string, i int, t media.Track, tracks []media.Track, current bool, o trackListOptions) {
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
	if s.phone.on {
		rowAttrs = append(rowAttrs, style.Padding(0), style.Gap(12))
	} else if compact {
		rowAttrs = append(rowAttrs, style.Padding(0, 4), style.Gap(8))
	}
	ink, sub := k.text, k.muted
	disliked := s.a.IsDisliked(t.ID)
	missing := s.missingFile(t)
	if disliked || missing || s.hides(t) {
		ink = k.muted
	}
	switch {
	case current && s.phone.on:
		ink = k.phonePlayingInk()
	case current:
		rowAttrs = append(rowAttrs, style.Background(k.selected))
		ink, sub = k.selectedText, k.selectedSub
	default:
		rowAttrs = append(rowAttrs, style.Hover(style.Background(k.hover)))
	}
	row := ui.Row().Key(key + "-" + rowSuffix).Style(rowAttrs...).Tooltip(t.Title)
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
	var lastPress time.Time
	pressed := func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress {
			return
		}
		if s.picking(key) {
			lastPress = time.Time{}
			return
		}
		now := ui.Current().Now()
		if ev.Clicks >= 2 || !lastPress.IsZero() && now.Sub(lastPress) <= 500*time.Millisecond {
			lastPress = time.Time{}
			play()
			return
		}
		lastPress = now
	}
	if !onPhone {
		row.OnPointer(pressed)
	}
	if !s.phone.on {
		row.OnShortcut(0, ui.KeyEscape, func() {
			if len(s.picks.ids) > 0 {
				s.clearPicks()
			}
		})
	}
	s.pickRow(row, key, i, t, tracks, current)
	if onPhone {
		row.OnClick(func() {
			// Deselecting the last row must not turn the same tap into Play.
			mods := ui.Current().Modifiers()
			if s.picking(key) || mods&(ui.Cmd|ui.Shift) != 0 {
				s.pickClick(key, i, t, tracks, mods)
				return
			}
			play()
		})
	}
	menu := func(m *ui.Menu) {
		s.trackMenu(m, t)
		if o.menu != nil {
			o.menu(m, i, t)
		}
		s.pickItem(m, key, t, tracks)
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
		lead := s.buttonBase().Style(style.Width(art), style.Height(art), style.NoShrink(true), style.Cursor(style.CursorPointer))
		label := locales.TracksPlay(t.Title)
		if current && s.st.Playing {
			label = locales.TracksPause(t.Title)
		}
		if onPhone && s.picking(key) {
			label = locales.TrackSelectRow(t.Title)
			if s.picks.ids[t.ID] {
				label = locales.TrackSelectDeselect() + " · " + t.Title
			}
		}
		lead.Label(label)
		if o.activePlay != nil {
			mark := func() {
				*o.activePlay = searchPlayTarget{trackID: t.ID, index: i, pivot: searchPivots[s.searchPivot]}
			}
			lead.OnFocus(func(focused bool) {
				if focused {
					mark()
				} else if o.activePlay.trackID == t.ID {
					*o.activePlay = searchPlayTarget{}
				}
			})
			lead.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					mark()
					if s.searchRun != nil {
						s.searchRun.press(true)
					}
				case ui.PointerRelease, ui.PointerCancel:
					if s.searchRun != nil {
						s.searchRun.press(false)
					}
				}
			})
		}
		lead.OnClick(func() {
			if onPhone && s.picking(key) {
				s.pickClick(key, i, t, tracks, ui.Current().Modifiers())
				return
			}
			if o.activePlay != nil {
				*o.activePlay = searchPlayTarget{}
			}
			play()
		})
		if o.move != nil {
			s.movable(row, lead, key, i, len(tracks), o.move)
		}
		lead.Children(func() {
			switch {
			case o.art:
				s.cover(key+"-cover-"+itemKey, t.Artwork, art, false)
				ui.Show(func() bool { return hovered.Get() || current }, func() {
					name := "play"
					if current && s.st.Playing {
						name = "pause"
					}
					scrim, fg := k.scrim, k.text
					if s.phone.on {
						scrim, fg = style.RGBA(0, 0, 0, 0.24), style.RGB(255, 255, 255)
						if name == "pause" {
							name = "playing"
						}
					}
					ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(art), style.Height(art), style.Background(scrim), style.Radius(k.scrimRadius()), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(icon(name)).Style(style.FontSize(18), style.TextColor(fg))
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
				title := ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
				if s.phone.on {
					title.Style(style.FontWeight(550), style.FontSize(k.size(1)))
				}
				s.explicitMark(t, sub)
				if o.titleBadge != nil {
					o.titleBadge(i, t, ink, sub)
				}
			})
			switch {
			case missing:
				ui.Text(locales.TracksFileNotFound()).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true))
			case playsAfter != "":
				// The artists give way; the plays keep their width.
				ui.Row().Style(style.MinWidth(0), style.Gap(k.smallSize()/4)).Children(func() {
					s.artistLine(key+"-artists-"+itemKey, t, sub)
					ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.NoShrink(true))
					ui.Text(playsAfter).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
				})
			default:
				s.artistLine(key+"-artists-"+itemKey, t, sub)
			}
		})
		// A narrow pane gives the title the album's room.
		if album {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				if t.Album == nil {
					return
				}
				if t.Album.ID == "" {
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
					return
				}
				// A button keeps its width; the link gives way, as its name.
				link := s.buttonBase().Style(style.Shrink(1), style.MinWidth(0), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(t.Album.Name)
				link.OnClick(func() {
					s.navigate(albumPath(t.Album.ID))
				})
				link.Children(func() {
					ui.Text(t.Album.Name).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
				})
			})
		}
		if plays {
			// Its column stays where none is said, to keep the others in
			// line.
			ui.Text(playsLabel(t)).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.Width(k.size(6)), style.SingleLine(true), style.TextAlign(style.End), style.NoShrink(true))
		}
		if o.sourceSlot != nil {
			o.sourceSlot(i, t, current)
		} else if !s.phone.on {
			s.sourceMark(t.Source, current)
		}
		s.downloadMark(key+"-dl-"+itemKey, t, current)
		// The thumb takes the heart's place on a disliked song. A phone
		// keeps no room for a heart it doesn't show: a finger likes with a
		// swipe (#912), and the title needs the room.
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
		if !s.phone.on {
			duration := ""
			if t.DurationMs > 0 {
				duration = clockLength(ms(t.DurationMs))
			}
			ui.Text(duration).Style(style.FontSize(k.smallSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.TextAlign(style.End), style.Width(k.size(3)), style.SingleLine(true), style.Shrink(0))
		}
		// The menu, without a right click: shown on the row the pointer is
		// on, or while its focus shows a ring, as Tab's does, and kept in
		// its place on the others. The focus a click leaves on it shows
		// none, and it goes with the pointer.
		// A finger has no pointer to show it: on a phone it always shows.
		more := s.iconButton(key+"-more-"+itemKey, "more", locales.TracksMoreFor(t.Title), false, 18)
		s.trackActionsButton(more, t, "", menu)
		if !s.phone.on {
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
	ui.Row().Style(style.MinWidth(0), style.Gap(k.smallSize()/4), style.Overflow(style.Clip)).Children(func() {
		for j, a := range artists {
			name := a.Name
			if j < len(artists)-1 {
				name += ","
			}
			if a.ID == "" {
				ui.Text(name).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
				continue
			}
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
