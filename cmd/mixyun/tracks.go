package main

import (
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
	menu func(m *ui.Menu, i int, t media.Track)
	// parts, if set, plays the Bilibili video the track at i is a page of
	// from that page on, as the menu right after Play says; a click still
	// plays the one.
	parts      func(i int, t media.Track)
	empty      string
	activePlay *searchPlayTarget
	rowKey     func(i int, t media.Track) string
	sourceSlot func(c *ui.Context, i int, t media.Track, current bool)
	titleBadge func(c *ui.Context, i int, t media.Track, ink, sub ui.Color)
}

// trackList lists tracks: number or art, title and artists, album, source,
// like and duration. Playing a track plays the list from it; the playing
// row floods with the accent.
func (s *shell) trackList(c *ui.Context, key string, tracks []media.Track, o trackListOptions) {
	if len(tracks) == 0 {
		empty := o.empty
		if empty == "" {
			empty = locales.TracksEmpty()
		}
		s.emptyLine(c, empty)
		return
	}
	cur, hasCur := s.st.Current()
	list := ui.Column(c.Key(key))
	s.pickList(list, key, tracks)
	from, to := s.nearRows(c, key, list, len(tracks), s.lk.row)
	list.Children(func() {
		// The rows far from the view take their room, and build nothing.
		if from > 0 {
			ui.Box(c).Height(float32(from) * s.lk.row)
		}
		for i := from; i < to; i++ {
			t := tracks[i]
			s.trackRow(c, key, i, t, tracks, hasCur && cur.Track.ID == t.ID, o)
		}
		if to < len(tracks) {
			ui.Box(c).Height(float32(len(tracks)-to) * s.lk.row)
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

func (s *shell) trackRow(c *ui.Context, key string, i int, t media.Track, tracks []media.Track, current bool, o trackListOptions) {
	// A finger swipes a phone's row aside to like the track, or to queue
	// it (#912), but while tracks are picked, when a tap picks.
	if onPhone && !s.picking(key) {
		rowSuffix, _ := trackRowSuffix(i, t, o)
		mobile.SwipeRow(c.Key(key+"-swipe-"+rowSuffix), nil, s.trackSwipes(t), func() {
			s.trackRowBody(c, key, i, t, tracks, current, o)
		})
		return
	}
	s.trackRowBody(c, key, i, t, tracks, current, o)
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
func (s *shell) trackRowBody(c *ui.Context, key string, i int, t media.Track, tracks []media.Track, current bool, o trackListOptions) {
	k := &s.lk
	rowSuffix, itemKey := trackRowSuffix(i, t, o)
	row := ui.Row(c.Key(key+"-"+rowSuffix)).Height(k.row).Padding(0, 8).Gap(16).Radius(k.radiusSm)
	if s.phone.on {
		row.Gap(8).Padding(0, 4)
	}
	ink, sub := k.text, k.muted
	disliked := s.a.IsDisliked(t.ID)
	missing := s.missingFile(t)
	if disliked || missing || s.hides(t) {
		ink = k.muted
	}
	switch {
	case current:
		row.Background(k.selected)
		ink, sub = k.selectedText, k.selectedSub
	case hovers(c, row):
		row.Background(k.hover)
	}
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
	if (row.DoubleClicked() || onPhone && row.Clicked()) && !s.picking(key) {
		play()
	}
	s.pickRow(row, key, i, t, tracks, current)
	menu := func(m *ui.Menu) {
		if o.parts != nil && t.RecordingSource() == media.SourceBilibili {
			s.trackMenuWith(m, t, -1, locales.TracksPlayFromPart(bilibiliPartLabel(t)), func() { o.parts(i, t) })
		} else {
			s.trackMenu(m, t)
		}
		if o.menu != nil {
			o.menu(m, i, t)
		}
		s.pickItem(m, key, t)
	}
	row.ContextMenu(menu)
	hovered := hovers(c, row)
	// A phone's row has no room for a computer's columns of the album and
	// the plays: with them, the title's column, which starts from nothing,
	// got none, and only the "e" of an explicit song showed. The plays go
	// after the artists instead.
	album, plays := o.album && !s.phone.on, o.plays && !s.phone.on
	playsAfter := ""
	if o.plays && s.phone.on {
		playsAfter = playsLabel(t)
	}
	// A row of 60px or more shows larger artwork.
	art := float32(40)
	if k.row >= 60 {
		art = 48
	}
	row.Children(func() {
		s.pickBox(c, key, i, t, tracks)
		lead := s.buttonBase(c.Key(key+"-lead-"+itemKey)).Size(art, art).Shrink(0).Cursor(ui.CursorPointer)
		label := locales.TracksPlay(t.Title)
		if current && s.st.Playing {
			label = locales.TracksPause(t.Title)
		}
		lead.Label(label)
		if o.activePlay != nil && (lead.Pressed() || lead.FocusVisible()) {
			*o.activePlay = searchPlayTarget{trackID: t.ID, index: i, pivot: searchPivots[s.searchPivot]}
		}
		if lead.Clicked() {
			play()
		}
		if o.move != nil {
			s.movable(row, lead, key, i, len(tracks), o.move)
		}
		lead.Children(func() {
			switch {
			case o.art:
				s.cover(c, key+"-cover-"+itemKey, t.Artwork, art, false)
				if hovered || current {
					name := "play"
					if current && s.st.Playing {
						name = "pause"
					}
					ui.Box(c).Absolute().Top(0).Left(0).Size(art, art).Background(k.scrim).Radius(k.scrimRadius()).Center().Children(func() {
						ui.Icon(c, icon(name)).FontSize(16).TextColor(k.text)
					})
				}
			case hovered || current:
				name := "play"
				if current && s.st.Playing {
					name = "pause"
				}
				ui.Icon(c, icon(name)).FontSize(16).TextColor(ink)
			default:
				ui.Text(c, count(i+1)).FontSize(k.smallSize()).TextColor(sub).FontFeatures("tnum")
			}
		})
		ui.Column(c).Grow(2).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(6).MinWidth(0).Children(func() {
				ui.Text(c, t.Title).FontSize(k.bodySize()).TextColor(ink).SingleLine().MinWidth(0)
				s.explicitMark(c, t, sub)
				if o.titleBadge != nil {
					o.titleBadge(c, i, t, ink, sub)
				}
			})
			switch {
			case missing:
				ui.Text(c, locales.TracksFileNotFound()).FontSize(k.smallSize()).TextColor(sub).SingleLine()
			case playsAfter != "":
				// The artists give way; the plays keep their width.
				ui.Row(c).MinWidth(0).Gap(k.smallSize() / 4).Children(func() {
					s.artistLine(c, key+"-artists-"+itemKey, t, sub)
					ui.Text(c, "·").FontSize(k.smallSize()).TextColor(sub).Shrink(0)
					ui.Text(c, playsAfter).FontSize(k.smallSize()).TextColor(sub).FontFeatures("tnum").SingleLine().Shrink(0)
				})
			default:
				s.artistLine(c, key+"-artists-"+itemKey, t, sub)
			}
		})
		// A narrow pane gives the title the album's room.
		if album && s.paneWidth(c) >= 640 {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				if t.Album == nil {
					return
				}
				if t.Album.ID == "" {
					ui.Text(c, t.Album.Name).FontSize(k.smallSize()).TextColor(sub).SingleLine().MinWidth(0)
					return
				}
				// A button keeps its width; the link gives way, as its name.
				link := s.buttonBase(c.Key(key + "-album-" + itemKey)).Shrink(1).MinWidth(0).Justify(ui.Start).Label(t.Album.Name).Cursor(ui.CursorPointer)
				if link.Clicked() {
					s.navigate(albumPath(t.Album.ID))
				}
				link.Children(func() {
					ui.Text(c, t.Album.Name).FontSize(k.smallSize()).TextColor(sub).SingleLine().MinWidth(0)
				})
			})
		}
		if plays {
			// Its column stays where none is said, to keep the others in
			// line.
			ui.Text(c, playsLabel(t)).FontSize(k.smallSize()).TextColor(sub).FontFeatures("tnum").
				Width(88).TextAlign(ui.End).Shrink(0)
		}
		if o.sourceSlot != nil {
			o.sourceSlot(c, i, t, current)
		} else {
			s.sourceMark(c, t.Source, current)
		}
		s.downloadMark(c, key+"-dl-"+itemKey, t, current)
		// The thumb takes the heart's place on a disliked song. A phone
		// keeps no room for a heart it doesn't show: a finger likes with a
		// swipe (#912), and the title needs the room.
		switch {
		case disliked:
			s.dislikeButton(c, key+"-dislike-"+itemKey, t, 16)
		case hovered || s.a.IsLiked(t.ID):
			s.likeButton(c, key+"-like-"+itemKey, t, 16)
		case !s.phone.on:
			ui.Box(c).Size(32, 32).Shrink(0)
		}
		duration := ""
		if t.DurationMs > 0 {
			duration = clockLength(ms(t.DurationMs))
		}
		if !s.phone.on || duration != "" {
			time := ui.Text(c, duration).FontSize(k.smallSize()).TextColor(sub).FontFeatures("tnum").TextAlign(ui.End)
			if s.phone.on {
				time.Shrink(0)
			} else {
				time.Width(48)
			}
		}
		// The menu, without a right click: shown on the row the pointer is
		// on, or while its focus shows a ring, as Tab's does, and kept in
		// its place on the others. The focus a click leaves on it shows
		// none, and it goes with the pointer.
		// A finger has no pointer to show it: on a phone it always shows.
		if o.parts != nil && t.RecordingSource() == media.SourceBilibili {
			// A page of a Bilibili video plays on from here through the
			// video, beside Play that still plays this page alone.
			parts := s.iconButton(c, key+"-parts-"+itemKey, "queue", locales.TracksPlayFromPart(bilibiliPartLabel(t)), false, 18)
			if parts.Clicked() {
				o.parts(i, t)
			}
			if !hovered && !parts.FocusVisible() && !onPhone {
				parts.Opacity(0)
			}
		}
		more := s.iconButton(c, key+"-more-"+itemKey, "more", locales.TracksMoreFor(t.Title), false, 18).Menu(menu)
		if s.phone.on {
			more.Size(44, min(44, k.row)).Shrink(0)
		}
		if !hovered && !more.FocusVisible() && !onPhone {
			more.Opacity(0)
		}
	})
}

// artistLinks writes artists, each a link to its page when it has one.
func (s *shell) artistLinks(c *ui.Context, key string, artists []media.Ref, ink ui.Color) {
	k := &s.lk
	// A text drops the space it ends with: the gap spaces the names.
	ui.Row(c).MinWidth(0).Gap(k.smallSize() / 4).Clip().Children(func() {
		for j, a := range artists {
			name := a.Name
			if j < len(artists)-1 {
				name += ","
			}
			if a.ID == "" {
				ui.Text(c, name).FontSize(k.smallSize()).TextColor(ink).SingleLine().Shrink(0)
				continue
			}
			link := s.buttonBase(c.Key(key + "-" + count(j))).Shrink(0).Label(a.Name).Cursor(ui.CursorPointer)
			if link.Clicked() {
				s.navigate(artistPath(a.ID))
			}
			hovered := link.Hovered()
			link.Children(func() {
				t := ui.Text(c, name).FontSize(k.smallSize()).TextColor(ink).SingleLine()
				if hovered {
					t.Underline()
				}
			})
		}
	})
}
