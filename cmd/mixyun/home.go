package main

import (
	"context"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// homeFilter is a pivot of the home page, and the source it keeps.
type homeFilter struct {
	label  func() string
	source media.Source
}

// homeFilters are the home page's pivots.
var homeFilters = []homeFilter{{locales.HomeFilterEverything, ""}, {locales.HomeFilterYours, media.SourceLocal}, {func() string { return "Spotify" }, media.SourceSpotify},
	{func() string { return "YouTube Music" }, media.SourceYouTube}}

// homePivots are the tabs of the sources with Home content.
func (s *shell) homePivots() []homeFilter {
	var out []homeFilter
	services := 0
	for _, f := range homeFilters {
		if s.sourceOn(f.source) {
			out = append(out, f)
			if f.source != "" && f.source != media.SourceLocal {
				services++
			}
		}
	}
	builtIn := len(out)
	for _, entry := range s.a.PluginSources().List() {
		if s.sourceOn(entry.Source) && (entry.Home || entry.LibraryLists) {
			out = append(out, homeFilter{func() string { return entry.Name }, entry.Source})
		}
	}
	if services < 2 && len(out) == builtIn {
		return homeFilters[:1]
	}
	return out
}

// networkOnline tells whether the network answers, as last checked; tests
// answer for it.
var networkOnline = func(s *shell) bool { return s.svc.Downloads.Online() }

// discoveryHeader keeps actions next to the title when there's room. Source
// filters and mode controls get the full width below it.
func (s *shell) discoveryHeader(title string, actions func()) {
	k := &s.lk
	tok := k.tokens()
	s.headTitle = title
	// TODO(mygo 1.0): .Gap(tok.Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(tok.Space4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Align(style.Center), style.Justify(style.SpaceBetween), style.Wrap(true), style.Gap(tok.Space3), style.Padding(tok.Space4, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !tabBarNames(s) {
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(tok.TypeTitle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(title)).Style(style.Font(k.display), style.FontWeight(style.Weight(k.displayWeight())), style.FontSize(tok.TypeTitle), style.TextColor(k.text))
		}
		// TODO(mygo 1.0): .Gap(tok.Space2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(tok.Space2), style.Wrap(true)).Children(actions)
	})
}

func (s *shell) discoveryWidth() float32 {
	return max(0, s.paneWidth()-2*s.lk.gutter)
}

// homePage shows the user's own tiles, then the shelves of every service,
// in the order the user arranged them (homelayout.go), or, while they
// edit it, the list they arrange them in (homeedit.go).
func (s *shell) homePage() {
	k := &s.lk
	s.pageScroll(func() {
		if s.home.editing {
			s.pageHeader(locales.HomeTitle(), nil, nil)
			s.homeEditor()
			return
		}
		// The pivot chosen last stays chosen, across launches too: one of a
		// source turned off since shows Everything, until it's on again.
		pivots := s.homePivots()
		pick := max(slices.IndexFunc(pivots, func(f homeFilter) bool { return string(f.source) == s.set.HomePivot }), 0)
		before := pick
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.phone.on {
			s.phoneHomeHeader(pivots, &pick)
		} else {
			s.discoveryHeader(locales.HomeTitle(), func() {
				// TODO(mygo 1.0): this handler changes s.home.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("home-edit", locales.HomeEditButton(), false).OnClick(func() {
					s.home.editing = true
				})
			})
			if len(pivots) > 1 {
				labels := make([]string, len(pivots))
				for i, f := range pivots {
					labels[i] = k.words(f.label())
				}
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Column().Margin(0, 0, k.tokens().Space5).Children(func() { s.chips(labels, nil, &pick) })
			}
		}
		if pick != before {
			s.set.HomePivot = string(pivots[pick].source)
			s.save()
		}
		s.toolProblems()
		accounts := fetch(s, "accounts", func(ctx context.Context) (app.AccountsStatus, error) { return s.svc.Accounts.Status(ctx), nil })

		// The track played last, as the library has it now.
		var last *media.Track
		if recent := s.svc.Collection.History(1); len(recent) > 0 {
			last = &recent[0].Track
		} else if cur, ok := s.st.Current(); ok {
			last = &cur.Track
		}
		if last != nil && s.hides(*last) {
			last = nil // the settings hide it (explicit.go)
		}
		// shortcut: the top tiles are fixed; hide and move them as Edit home does shelves once users ask (#6).
		likedSources, playlistSources := s.pluginLibrarySources()
		likedCaption := locales.HomeTrackCount(len(s.svc.Collection.Liked()))
		if len(likedSources) > 0 {
			likedCaption = ""
		}
		mixesCaption := locales.HomeMixCount(len(s.svc.Collection.Playlists()))
		if len(playlistSources) > 0 {
			mixesCaption = ""
		}
		s.tileGrid(func(columns int) {
			title, caption, label := locales.HomeStartHere(), k.words(locales.HomeStartCaption()), locales.HomeSearchMusic()
			glyph := icon("search")
			var art []media.Image
			if last != nil {
				title, caption, label = locales.HomeJumpBack(), trackLine(*last), locales.HomePlayAgain(last.Title)
				art = last.Artwork
				glyph = icon("play")
			}
			// A phone's Home has the search box over it: no tile to search.
			if (last != nil || !s.phone.on) && s.flatTile("tile-last", 0, tileLarge, columns, title, caption, label, glyph, art) {
				if last != nil {
					s.playTracks([]media.Track{*last}, 0)
				} else {
					s.navigate("/search")
				}
			}
			offer := s.sourceOn(media.SourceSpotify) && accounts.done && !accounts.value.Spotify.SignedIn
			span := tileWide
			if columns == 2 {
				span = tileSmall
			}
			if offer {
				account := tileTall
				span = tileSmall
				if columns == 2 {
					account = tileWide
				}
				if s.flatTile("tile-spotify", 3, account, columns, locales.HomeAddSpotify(), k.words(locales.HomeAddSpotifyCaption()), locales.HomeAddSpotify(), icon("plus"), nil) {
					s.navigate("/settings/accounts")
				}
			}
			if s.flatTile("tile-liked", 1, span, columns, locales.RailLikedSongs(), likedCaption, locales.RailLikedSongs(), solidIcons["heart"], nil) {
				s.navigate("/library/liked")
			}
			if s.flatTile("tile-mixes", 2, span, columns, locales.RailYourMixes(), mixesCaption, locales.RailYourMixes(), icon("queue"), nil) {
				s.navigate("/library/mixes")
			}
		})
		// The user's own shelves show at once, then those of each service
		// once they came: one that still loads holds back those after it,
		// which would move once it came (homePlaces).
		source := pivots[pick].source
		layout := s.set.HomeShelves
		shown, pending, failed := 0, false, false
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, p := range homePlaces(layout, s.homeGroups(layout, playlistSources), source) {
			g := p.group
			switch {
			case p.shelf != nil:
				shown += s.showHomeShelf(p.shelf, source)
			case !g.done:
				if !pending {
					s.loading()
					pending = true
				}
			case g.added:
				// A shelf the user added that couldn't come says why where
				// it shows.
				key := g.key
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Column().Key("home-added-"+key).Margin(0, 0, k.sections()).Children(func() {
					s.sectionTitle(g.title)
					s.problem(g.err, func() { s.forget(key) })
				})
			default:
				key := g.key
				s.problem(g.err, func() { s.forget(key) })
				// Offline, the downloads still play: they're offered once,
				// under the first service that failed.
				if !failed && !networkOnline(s) && s.kept.Status().Tracks > 0 {
					// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
					ui.Row().Margin(16, 0, 0).Children(func() {
						s.button("home-downloads", locales.HomeOpenDownloads(), true).OnClick(func() {
							s.navigate("/library/downloads")
						})
					})
				}
				failed = true
			}
		}
		if shown == 0 && !pending && !failed {
			switch source {
			case media.SourceSpotify:
				s.emptyLine(locales.HomeSpotifyEmpty())
			case media.SourceLocal:
				s.emptyLine(locales.HomeLocalEmpty())
			default:
				s.emptyLine(locales.HomeNothingYet())
			}
		}
	})
}

func (s *shell) phoneHomeHeader(pivots []homeFilter, pick *int) {
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Key("home-toolbar").Padding(8, 0, 12).Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		if len(pivots) > 1 {
			label := pivots[*pick].label()
			s.phoneMenuButton("home-source", label, label, func(m *ui.Menu) {
				for i, f := range pivots {
					// TODO(mygo 1.0): this handler changes *pick, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					m.Item(f.label()).Checked(i == *pick).OnClick(func() {
						*pick = i
					})
				}
			})
		}
		ui.Box().Style(style.Grow(1))
		// TODO(mygo 1.0): this handler changes s.home.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.iconButton("home-edit", "edit", locales.HomeEditButton(), false, 20).Style(style.Width(44), style.Height(44), style.NoShrink(true)).OnClick(func() {
			s.home.editing = true
		})
	})
}

// showHomeShelf shows the shelf sh of Home, of the pivot of source, and
// returns how many items it shows.
func (s *shell) showHomeShelf(sh *homeShelf, source media.Source) int {
	if sh.build != nil {
		return sh.build(sh.ui, source)
	}
	s.itemShelf(sh.ui, sh.shelf)
	return len(sh.shelf.Items)
}

// localShelves are the home page's shelves of what the user played and
// made, built again only once the library changed.
func (s *shell) localShelves() []media.Shelf {
	if v := s.svc.Collection.Version(); !s.localBuilt || v != s.localVersion {
		s.local, s.localVersion, s.localBuilt = s.svc.Catalog.LocalShelves(), v, true
	}
	return s.local
}

// pageScroll is a page that scrolls, inside the pane's gutter. The page
// the router shows keeps where it scrolled for the top bar and the rows
// pinned under it (showPage), or, in capture mode, has it scrolled
// (act:scroll): not the one it leaves, which shows beside it while it
// slides in. The page shown may be pulled down past its top to refresh it,
// which opens a strip above its content (pullStrip): the content is keyed,
// so that what it holds keeps its state as the strip comes and goes.
func (s *shell) pageScroll(content func()) {
	page := ui.ScrollView().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0))
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var track *ui.ScrollState
	if s.pagePath == s.router.Path() && !s.here.built {
		track = s.showPage(page)
		s.scrollBack(track)
	}
	page.Children(func() {
		if track != nil && !onPhone {
			s.pullStrip()
		}
		bottom := float32(64)
		top := float32(0)
		if s.phone.on {
			// The bars at the foot float over the page, as the search box
			// over its head: the last item scrolls clear of them.
			bottom = phoneFoot + phoneFloat
			top = s.phonePageTop()
		}
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		col := ui.Column().Key("page-content").Padding(top, s.lk.gutter, bottom)
		if track != nil {
			s.takeContent(page, col)
		}
		col.Children(content)
		if track != nil && s.here.room > 0 {
			// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
			col.MinHeight(s.here.room)
		}
	})
	// Once the content took where the page is: it may have moved it.
	switch {
	case track != nil && onPhone:
		page.TrackScroll(track)
		s.touchPull(page)
	case track != nil:
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		page.TrackScroll(track).HandleInput(s.pullInput)
	}
}
