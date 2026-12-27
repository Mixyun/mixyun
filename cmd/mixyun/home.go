package main

import (
	"context"
	"slices"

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
func (s *shell) discoveryHeader(c *ui.Context, title string, actions func()) {
	k := &s.lk
	tok := k.tokens()
	s.headTitle = title
	ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Wrap().Gap(tok.Space3).Padding(tok.Space4, 0).Children(func() {
		if !tabBarNames(s, c) {
			ui.Text(c, k.words(title)).Font(k.display).FontWeight(k.displayWeight()).FontSize(tok.TypeTitle).TextColor(k.text)
		}
		ui.Row(c).Gap(tok.Space2).Wrap().Children(actions)
	})
}

func (s *shell) discoveryWidth(c *ui.Context) float32 {
	return max(0, s.paneWidth(c)-2*s.lk.gutter)
}

// homePage shows the user's own tiles, then the shelves of every service,
// in the order the user arranged them (homelayout.go), or, while they
// edit it, the list they arrange them in (homeedit.go).
func (s *shell) homePage(c *ui.Context) {
	k := &s.lk
	s.pageScroll(c, func() {
		if s.home.editing {
			s.pageHeader(c, locales.HomeTitle(), nil, nil)
			s.homeEditor(c)
			return
		}
		// The pivot chosen last stays chosen, across launches too: one of a
		// source turned off since shows Everything, until it's on again.
		pivots := s.homePivots()
		pick := max(slices.IndexFunc(pivots, func(f homeFilter) bool { return string(f.source) == s.set.HomePivot }), 0)
		before := pick
		if s.phone.on {
			s.phoneHomeHeader(c, pivots, &pick)
		} else {
			s.discoveryHeader(c, locales.HomeTitle(), func() {
				if s.button(c, "home-edit", locales.HomeEditButton(), false).Clicked() {
					s.home.editing = true
				}
			})
			if len(pivots) > 1 {
				labels := make([]string, len(pivots))
				for i, f := range pivots {
					labels[i] = k.words(f.label())
				}
				ui.Column(c).Margin(0, 0, k.tokens().Space5).Children(func() { s.chips(c, labels, nil, &pick) })
			}
		}
		if pick != before {
			s.set.HomePivot = string(pivots[pick].source)
			s.save()
		}
		s.toolProblems(c)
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
		s.tileGrid(c, func(columns int) {
			title, caption, label := locales.HomeStartHere(), k.words(locales.HomeStartCaption()), locales.HomeSearchMusic()
			glyph := icon("search")
			var art []media.Image
			if last != nil {
				title, caption, label = locales.HomeJumpBack(), trackLine(*last), locales.HomePlayAgain(last.Title)
				art = last.Artwork
				glyph = icon("play")
			}
			// A phone's Home has the search box over it: no tile to search.
			if (last != nil || !s.phone.on) && s.flatTile(c, "tile-last", 0, tileLarge, columns, title, caption, label, glyph, art) {
				if last == nil {
					s.navigate("/search")
				} else if cur, ok := s.st.Current(); s.phone.on && ok && cur.Track.ID == last.ID {
					if !s.st.Playing && !s.st.Loading {
						s.p.Toggle()
					}
					s.openNowSheet()
				} else {
					s.playTracks([]media.Track{*last}, 0)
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
				if s.flatTile(c, "tile-spotify", 3, account, columns, locales.HomeAddSpotify(), k.words(locales.HomeAddSpotifyCaption()), locales.HomeAddSpotify(), icon("plus"), nil) {
					s.navigate("/settings/accounts")
				}
			}
			if s.flatTile(c, "tile-liked", 1, span, columns, locales.RailLikedSongs(), likedCaption, locales.RailLikedSongs(), solidIcons["heart"], nil) {
				s.navigate("/library/liked")
			}
			if s.flatTile(c, "tile-mixes", 2, span, columns, locales.RailYourMixes(), mixesCaption, locales.RailYourMixes(), icon("queue"), nil) {
				s.navigate("/library/mixes")
			}
		})
		// The user's own shelves show at once, then those of each service
		// once they came: one that still loads holds back those after it,
		// which would move once it came (homePlaces).
		source := pivots[pick].source
		layout := s.set.HomeShelves
		shown, pending, failed := 0, false, false
		for _, p := range homePlaces(layout, s.homeGroups(layout, playlistSources), source) {
			g := p.group
			switch {
			case p.shelf != nil:
				shown += s.showHomeShelf(c, p.shelf, source)
			case !g.done:
				if !pending {
					s.loading(c)
					pending = true
				}
			case g.added:
				// A shelf the user added that couldn't come says why where
				// it shows.
				key := g.key
				ui.Column(c.Key("home-added-"+key)).Margin(0, 0, k.sections()).Children(func() {
					s.sectionTitle(c, g.title)
					s.problem(c, g.err, func() { s.forget(key) })
				})
			default:
				key := g.key
				if s.phone.on {
					s.phoneSourceError(c, g)
				} else {
					s.problem(c, g.err, func() { s.forget(key) })
				}
				// Offline, the downloads still play: they're offered once,
				// under the first service that failed.
				if !failed && !networkOnline(s) && s.kept.Status().Tracks > 0 {
					ui.Row(c).Margin(16, 0, 0).Children(func() {
						if s.button(c, "home-downloads", locales.HomeOpenDownloads(), true).Clicked() {
							s.navigate("/library/downloads")
						}
					})
				}
				failed = true
			}
		}
		if shown == 0 && !pending && !failed {
			switch source {
			case media.SourceSpotify:
				s.emptyLine(c, locales.HomeSpotifyEmpty())
			case media.SourceLocal:
				s.emptyLine(c, locales.HomeLocalEmpty())
			default:
				s.emptyLine(c, locales.HomeNothingYet())
			}
		}
	})
}

func (s *shell) phoneHomeHeader(c *ui.Context, pivots []homeFilter, pick *int) {
	ui.Row(c.Key("home-toolbar")).Padding(8, 0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		if len(pivots) > 1 {
			label := pivots[*pick].label()
			s.phoneMenuButton(c, "home-source", label, label, func(m *ui.Menu) {
				for i, f := range pivots {
					if m.Item(f.label()).Checked(i == *pick).Chosen() {
						*pick = i
					}
				}
			})
		}
		ui.Box(c).Grow(1)
		if s.iconButton(c, "home-edit", "edit", locales.HomeEditButton(), false, 20).Size(44, 44).Shrink(0).Clicked() {
			s.home.editing = true
		}
	})
}

// showHomeShelf shows the shelf sh of Home, of the pivot of source, and
// returns how many items it shows.
func (s *shell) showHomeShelf(c *ui.Context, sh *homeShelf, source media.Source) int {
	if sh.build != nil {
		return sh.build(c, sh.ui, source)
	}
	s.itemShelf(c, sh.ui, sh.shelf)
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
func (s *shell) pageScroll(c *ui.Context, content func()) {
	page := ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0)
	var track *ui.ScrollState
	if s.pagePath == s.router.Path() && !s.here.built {
		track = s.showPage(page)
		s.scrollBack(c, track)
	}
	page.Children(func() {
		if track != nil && !onPhone {
			s.pullStrip(c)
		}
		bottom := float32(64)
		top := float32(0)
		if s.phone.on {
			// The bars at the foot float over the page, as the search box
			// over its head: the last item scrolls clear of them.
			bottom = s.phone.foot + phoneFloat
			if onPhone && (s.pagePath == "/" || s.pagePath == "/search") {
				top = phoneSearchHeight
			}
		}
		col := ui.Column(c.Key("page-content")).Padding(top, s.lk.gutter, bottom)
		if track != nil {
			s.takeContent(page, col)
		}
		col.Children(content)
		if track != nil && s.here.room > 0 {
			col.MinHeight(s.here.room)
		}
	})
	// Once the content took where the page is: it may have moved it.
	switch {
	case track != nil && onPhone:
		page.TrackScroll(track)
		s.touchPull(page)
	case track != nil:
		page.TrackScroll(track).HandleInput(s.pullInput)
	}
}

// Connection errors can include several endpoints. Keep the full message
// available on demand without pushing the working shelves off screen.
func (s *shell) phoneSourceError(c *ui.Context, g *homeGroup) {
	k := &s.lk
	panel := ui.Column(c.Key("offline-"+g.key)).Background(k.surface).Radius(14).Padding(8, 12).Gap(8).Margin(0, 0, 12)
	expanded := ui.Local(panel, "details", func() bool { return false })
	panel.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			details := s.buttonBase(c.Key("details")).Grow(1).MinWidth(0).Height(46).Justify(ui.Start).Gap(8).Expanded(*expanded).Label(locales.PlaybackErrorsDetailsOf(sourceName(g.source)))
			if details.Clicked() {
				*expanded = !*expanded
			}
			details.Children(func() {
				ui.Text(c, sourceName(g.source)).FontSize(k.bodySize()).TextColor(k.muted).MinWidth(0).SingleLine()
				ui.Icon(c, icon("chevronDown")).FontSize(16).TextColor(k.muted)
			})
			if s.button(c, "retry", locales.WidgetsTryAgain(), false).Clicked() {
				s.forget(g.key)
			}
		})
		if *expanded {
			ui.Text(c, g.err.Error()).FontSize(k.smallSize()).TextColor(k.muted)
		}
	})
}
