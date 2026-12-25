package main

// Editing Home: Edit home, at its top, lists its shelves in the order Home
// shows them. The user drags one onto another, which it takes the place
// of, or moves it a place up or down with Alt+Up and Alt+Down, as a mix's
// tracks move (mixorder.go's way, for shelves); hides it, or removes one
// they added; brings hidden ones back from the list under them; adds a
// shelf; and Reset puts Home back as it comes. Each change is kept at once
// in settings.json (homelayout.go).

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// homeArrange is Home's own state: whether it shows as the user edits it,
// the shelf the keys moved last, which takes the focus at its new place,
// whether Reset asks, and the items of the shelves made of the library
// and the downloads (homeshelves.go).
type homeArrange struct {
	editing, resetting bool
	focus              string
	memos              map[string]*homeMemo
}

// homeShelfDrag is a shelf of the list of Edit home dragged, by its key.
type homeShelfDrag struct{ key string }

// setHomeShelves keeps layout as Home's arrangement.
func (s *shell) setHomeShelves(layout []settings.HomeShelf) {
	if layout == nil {
		layout = []settings.HomeShelf{}
	}
	s.set.HomeShelves = layout
	s.save()
}

// homeArrangement returns the arrangement an edit of Home starts from,
// with every shelf Home shows now in its place (arranged), and whether
// the edit lists the shelf of a key: one Home shows now, one the user
// added, or one whose service still loads or failed, which may still
// have it. A shelf of a service that answered with others is gone.
func homeArrangement(layout []settings.HomeShelf, groups []*homeGroup) (full []settings.HomeShelf, listed func(key string) bool) {
	var rows []homeRow
	shows := map[string]bool{}
	for _, g := range groups {
		if g.added {
			rows = append(rows, homeRow{key: g.key, title: g.title})
			shows[g.key] = true
			continue
		}
		if !g.done {
			continue
		}
		for _, sh := range g.shelves {
			rows = append(rows, homeRow{key: sh.key, title: sh.title})
			shows[sh.key] = true
		}
	}
	// service is the group of the service of key, nil for the user's own.
	service := func(key string) *homeGroup {
		if g := groupOf(groups, key); g != nil && g.source != "" && !g.added {
			return g
		}
		return nil
	}
	gone := func(key string) bool {
		g := service(key)
		return g != nil && g.done && g.err == nil && len(g.shelves) > 0
	}
	listed = func(key string) bool {
		if shows[key] {
			return true
		}
		g := service(key)
		return g != nil && (!g.done || g.err != nil)
	}
	return arranged(layout, rows, gone), listed
}

// homeSourceLabel names where the shelves of source come from, as Home's
// pivots do: "Yours" for the user's own.
func homeSourceLabel(source media.Source) string {
	if _, _, plugin := media.ParsePluginSource(source); plugin {
		return sourceName(source)
	}
	for _, f := range homeFilters {
		if f.source == source {
			return f.label()
		}
	}
	return homeFilters[1].label()
}

// homeEditor is Home as the user edits it, as the package's comment
// tells.
func (s *shell) homeEditor() {
	k := &s.lk
	// The menu of Add a shelf lists what was fetched as it opened.
	s.fetchShelfChoices()
	layout := s.set.HomeShelves
	_, playlistSources := s.pluginLibrarySources()
	groups := s.homeGroups(layout, playlistSources)
	full, listed := homeArrangement(layout, groups)
	var shown, hidden []settings.HomeShelf
	for _, e := range full {
		switch {
		case e.Hidden:
			hidden = append(hidden, e)
		case listed(e.Key):
			shown = append(shown, e)
		}
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(0, 0, 16).Children(func() {
		// TODO(mygo 1.0): this handler changes s.home.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("home-done", locales.HomeEditDone(), true).OnClick(func() {
			s.home.editing = false
		})
		s.button("home-add", locales.HomeEditAddShelf(), false).Menu(func(m *ui.Menu) { s.addShelfMenu(m, full) })
		// TODO(mygo 1.0): this handler changes s.home.resetting, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("home-reset", locales.HomeEditReset(), false).Disabled(len(layout) == 0).OnClick(func() {
			s.home.resetting = true
		})
	})
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(locales.HomeEditHint()).
		Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640)).Margin(0, 0, 24)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Key("home-shelves").Style(style.Gap(4)).Margin(0, 0, k.sections()).Children(func() {
		for i, e := range shown {
			s.homeEditRow(i, e, shown, full)
		}
	})
	for _, g := range groups {
		if !g.done && !g.added {
			s.loading()
			break
		}
	}
	if len(hidden) > 0 {
		s.sectionTitle(locales.HomeEditHidden())
		ui.Column().Key("home-hidden").Style(style.Gap(4)).Children(func() {
			for _, e := range hidden {
				s.homeHiddenRow(e, full)
			}
		})
	}
	if s.confirm("home-reset", &s.home.resetting, locales.HomeEditReset(),
		locales.HomeEditResetBody(), locales.HomeEditResetButton()) {
		s.setHomeShelves(nil)
	}
}

// homeEditRow is the row of the shelf e, at i of the shelves shown, which
// drags onto another and moves with Alt+Up and Alt+Down while it has the
// focus; full is the arrangement the edit changes.
func (s *shell) homeEditRow(i int, e settings.HomeShelf, shown, full []settings.HomeShelf) {
	k := &s.lk
	from := homeSourceLabel(keySource(e.Key))
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key("home-row-"+e.Key).Style(style.Height(56), style.Padding(0, 8, 0, 0), style.Gap(0), style.Radius(k.radiusSm), style.Background(k.surface2)).Label(locales.HomeEditRowLabel(e.Title, from)).Focusable()
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.surface2.Mix(k.text, 0.06))
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d, over := ui.DragOver[homeShelfDrag](row); over && d.key != e.Key {
		// The accent's line shows where it goes: below, from above, and
		// above, from below.
		if shelfAt(shown, d.key) < i {
			// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			row.InsetShadow(0, -2, 0, 0, k.accent)
		} else {
			// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			row.InsetShadow(0, 2, 0, 0, k.accent)
		}
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d, ok := ui.Drop[homeShelfDrag](row); ok && d.key != e.Key {
		s.tick(feelSelection)
		s.setHomeShelves(movedOnto(full, d.key, e.Key))
	}
	step := func(to int) {
		if to >= 0 && to < len(shown) {
			s.setHomeShelves(movedOnto(full, e.Key, shown[to].Key))
			s.home.focus = e.Key
		}
	}
	row.OnShortcut(ui.Alt, ui.KeyUp, func() { step(i - 1) })
	row.OnShortcut(ui.Alt, ui.KeyDown, func() { step(i + 1) })
	if s.home.focus == e.Key {
		s.home.focus = ""
		// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		row.Focus().ScrollIntoView()
	}
	var grip ui.Element
	row.Children(func() {
		grip = s.gripDrag("home-grip-"+e.Key, homeShelfDrag{e.Key})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(0, 12, 0, 2), style.Gap(2)).IgnoreInput(true).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(e.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(from).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if addedKind(e.Key) {
			s.iconButton("home-remove-"+e.Key, "trash", locales.HomeEditRemove(e.Title), false, 16).OnClick(func() {
				s.setHomeShelves(withoutShelf(full, e.Key))
			})
		} else if s.iconButton("home-hide-"+e.Key, "close", locales.HomeEditHide(e.Title), false, 16).Clicked() {
			s.setHomeShelves(withHidden(full, e.Key, true))
		}
	})
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if grip.Dragging() {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		row.Style(ui.LiveOpacity(0.4))
	}
}

// homeHiddenRow is the row of the shelf e the user hid, which Show brings
// back where it was.
func (s *shell) homeHiddenRow(e settings.HomeShelf, full []settings.HomeShelf) {
	k := &s.lk
	ui.Row().Key("home-hidden-"+e.Key).Style(style.Height(56), style.Padding(0, 8, 0, 16), style.Gap(12)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(e.Title).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(homeSourceLabel(keySource(e.Key))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
		s.button("home-show-"+e.Key, locales.HomeEditShow(), false).Label(locales.HomeEditShowTitle(e.Title)).OnClick(func() {
			s.setHomeShelves(withHidden(full, e.Key, false))
		})
	})
}

// gripDragWidth is the width of the left drag handle on reorderable rows.
const gripDragWidth = 36

// gripDrag is the dots handle that starts dragging a reorderable row: only
// pressing the handle drags, so swiping over the row's text scrolls the page.
func (s *shell) gripDrag(key string, value any) ui.Element {
	ink := s.lk.muted
	handle := ui.Box().Key(key).Style(style.Width(gripDragWidth), style.AlignSelf(style.Stretch), style.NoShrink(true), style.Cursor(style.CursorGrab))
	handle.Drag(value)
	handle.Draw(func(p *ui.Painter, r ui.Rect) {
		x0 := r.X + 16
		y0 := r.Y + (r.H-16)/2
		for row := range 3 {
			for col := range 2 {
				p.Fill(ui.Rect{X: x0 + 1 + float32(col)*5, Y: y0 + 2 + float32(row)*5, W: 3, H: 3}, ink, 1.5)
			}
		}
	})
	return handle
}

// fetchShelfChoices fetches what Add a shelf offers of the services the
// user signed in to: their playlists, and the artists they follow there.
func (s *shell) fetchShelfChoices() {
	accounts := s.accounts()
	col := s.svc.Collection
	if accounts.YouTube.SignedIn {
		s.youtubePlaylists()
		s.youtubeArtists()
	}
	if accounts.Spotify.SignedIn {
		fetch(s, "spotify:playlists", col.SpotifyPlaylists)
		fetch(s, "spotify:artists", col.SpotifyArtists)
	}
}

// addShelfMenu is the menu of Add a shelf: one of the user's mixes, a
// playlist of their library on a service, an artist's new releases, what
// they played lately or most this month, or their downloads. Each is
// checked while Home shows it, and choosing it again takes it off; one
// added goes first, where the user sees it.
func (s *shell) addShelfMenu(m *ui.Menu, full []settings.HomeShelf) {
	item := func(m *ui.Menu, key, title string) {
		i := shelfAt(full, key)
		on := i >= 0 && !full[i].Hidden
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if !m.Item(title).Checked(on).Chosen() {
			return
		}
		switch {
		case !on:
			s.setHomeShelves(withAdded(full, key, title))
		case addedKind(key):
			s.setHomeShelves(withoutShelf(full, key))
		default:
			s.setHomeShelves(withHidden(full, key, true))
		}
	}
	m.Submenu(locales.HomeEditOneMix(), func(m *ui.Menu) {
		mixes := s.svc.Collection.Playlists()
		if len(mixes) == 0 {
			m.Item(locales.HomeEditNoMixes()).Disabled(true)
		}
		for _, p := range mixes {
			item(m, homePlaylist+p.ID, p.Title)
		}
	})
	accounts := s.accounts()
	playlists := func(title string, source media.Source, l *loaded[[]media.Playlist]) {
		m.Submenu(title, func(m *ui.Menu) {
			switch {
			case !l.done:
				m.Item(locales.HomeEditLoadingPlaylists()).Disabled(true)
			case !listCame(l.err):
				m.Item(locales.HomeEditLoadFailed()).Disabled(true)
			case len(l.value) == 0:
				m.Item(locales.HomeEditNoPlaylists()).Disabled(true)
			}
			hidden := 0
			for _, p := range l.value {
				if tracksHidden(p) {
					hidden++
					continue
				}
				item(m, homePlaylist+p.ID, p.Title)
			}
			if hidden > 0 {
				m.Item(locales.HomeEditSpotifyHidden()).Disabled(true)
			}
			// Of a list that came in part, those that came, and how many.
			s.shortListItem(m, string(source)+":playlists", "playlists", source, l.err)
		})
	}
	if accounts.YouTube.SignedIn {
		playlists(locales.HomeEditYouTubePlaylist(), media.SourceYouTube, s.youtubePlaylists())
	}
	if accounts.Spotify.SignedIn {
		playlists(locales.HomeEditSpotifyPlaylist(), media.SourceSpotify, fetch(s, "spotify:playlists", s.svc.Collection.SpotifyPlaylists))
	}
	m.Submenu(locales.HomeEditArtistReleases(), func(m *ui.Menu) {
		artists := s.followedEverywhere()
		if len(artists) == 0 {
			m.Item(locales.HomeEditFollowArtist()).Disabled(true)
		}
		for _, a := range artists {
			item(m, homeArtist+a.ID, locales.HomeEditNewFrom(a.Name))
		}
	})
	m.Separator()
	item(m, homeRecent, locales.HomeEditRecent())
	item(m, homeTopMonth, locales.HomeEditMostPlayed())
	item(m, homeDownloads, locales.RailDownloads())
}

// followedEverywhere returns the artists the user follows, in MixMusic,
// then on the services they signed in to, as those were read, whole or in
// part, each once.
func (s *shell) followedEverywhere() []media.Artist {
	artists := s.svc.Collection.FollowedArtists()
	seen := map[string]bool{}
	for _, a := range artists {
		seen[a.ID] = true
	}
	for _, key := range []string{"youtube:artists", "spotify:artists"} {
		if l, ok := s.loads[key].(*loaded[[]media.Artist]); ok && l.done && listCame(l.err) && s.signedIn(keySource(key)) {
			for _, a := range l.value {
				if !seen[a.ID] {
					seen[a.ID] = true
					artists = append(artists, a)
				}
			}
		}
	}
	return artists
}
