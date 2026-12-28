package main

import (
	"context"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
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
	ui.Row().Style(style.Align(style.Center), style.Justify(style.SpaceBetween), style.Wrap(true), style.Gap(tok.Space3), style.Padding(tok.Space4, 0)).Children(func() {
		if !tabBarNames(s) {
			ui.Text(k.words(title)).Style(style.Font(k.display), style.FontWeight(style.Weight(k.displayWeight())), style.FontSize(tok.TypeTitle), style.TextColor(k.text))
		}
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
	pivots := s.homePivots()
	pick := ui.NewSignal(max(slices.IndexFunc(pivots, func(f homeFilter) bool { return string(f.source) == s.set.HomePivot }), 0))
	ui.Watch(pick.Get, func(v, _ int) {
		if v >= 0 && v < len(pivots) {
			if src := string(pivots[v].source); s.set.HomePivot != src {
				s.set.HomePivot = src
				s.save()
			}
		}
	})
	s.pageScroll(func() {
		ui.Dynamic(func() {
			if s.home.editing.Get() {
				s.pageHeader(locales.HomeTitle(), nil, nil)
				s.homeEditor()
				return
			}
			showPluginButton := !slices.ContainsFunc(settings.MusicSources, s.set.SourceOn) && len(s.a.PluginSources().List()) == 0
			if showPluginButton {
				s.button("home-plugins", locales.PluginSettingsGetPlugins(), true).OnClick(func() { s.navigate("/marketplace/plugins") })
			}
			pickIdx := pick.Get()
			if pickIdx < 0 || pickIdx >= len(pivots) {
				pickIdx = 0
			}
			if s.phone.on {
				s.phoneHomeHeader(pivots, pickIdx, pick)
			} else {
				s.discoveryHeader(locales.HomeTitle(), func() {
					s.button("home-edit", locales.HomeEditButton(), false).OnClick(func() {
						s.home.editing.Set(true)
					})
				})
				if len(pivots) > 1 {
					labels := make([]string, len(pivots))
					for i, f := range pivots {
						labels[i] = k.words(f.label())
					}
					ui.Column().Style(style.Margin(0, 0, k.tokens().Space5)).Children(func() { s.chips(labels, nil, pick) })
				}
			}
			s.toolProblems()
			accounts := fetch(s, "accounts", func(ctx context.Context) (app.AccountsStatus, error) { return s.svc.Accounts.Status(ctx), nil })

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
			if s.phone.on {
				s.phoneHomeMusic(s.lastHomeTrack(), likedCaption, mixesCaption)
				if pivots[pickIdx].source == media.SourceSpotify && accounts.done && !accounts.value.Spotify.SignedIn {
					s.listGroup(func() {
						s.phoneHomeShortcut("tile-spotify", locales.HomeAddSpotify(), k.words(locales.HomeAddSpotifyCaption()), locales.HomeAddSpotify(), icon("plus"), nil, func() { s.navigate("/settings/accounts") })
					})
				}
			} else {
				s.tileGrid(func(columns int) {
					ui.Dynamic(func() {
						last := s.lastHomeTrack()
						title, caption, label := locales.HomeStartHere(), k.words(locales.HomeStartCaption()), locales.HomeSearchMusic()
						glyph := icon("search")
						var art []media.Image
						if last != nil {
							title, caption, label = locales.HomeJumpBack(), trackLine(*last), locales.HomePlayAgain(last.Title)
							art = last.Artwork
							glyph = icon("play")
						}
						s.flatTile("tile-last", 0, tileLarge, columns, title, caption, label, glyph, art, func() {
							if last != nil {
								s.playTracks([]media.Track{*last}, 0)
							} else {
								s.navigate("/search")
							}
						})
					})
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
						s.flatTile("tile-spotify", 3, account, columns, locales.HomeAddSpotify(), k.words(locales.HomeAddSpotifyCaption()), locales.HomeAddSpotify(), icon("plus"), nil, func() {
							s.navigate("/settings/accounts")
						})
					}
					s.flatTile("tile-liked", 1, span, columns, locales.RailLikedSongs(), likedCaption, locales.RailLikedSongs(), solidIcons["heart"], nil, func() {
						s.navigate("/library/liked")
					})
					s.flatTile("tile-mixes", 2, span, columns, locales.RailYourMixes(), mixesCaption, locales.RailYourMixes(), icon("queue"), nil, func() {
						s.navigate("/library/mixes")
					})
				})
			}
			// The user's own shelves show at once, then those of each service
			// once they came: one that still loads holds back those after it,
			// which would move once it came (homePlaces).
			source := pivots[pickIdx].source
			layout := s.set.HomeShelves
			shown, pending, failed := 0, false, false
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
					ui.Column().Key("home-added-" + key).Style(style.Margin(0, 0, k.sections())).Children(func() {
						s.sectionTitle(g.title)
						s.problem(g.err, func() { s.forget(key) })
					})
				default:
					key := g.key
					if s.phone.on {
						s.phoneSourceError(g)
					} else {
						s.problem(g.err, func() { s.forget(key) })
					}
					// Offline, the downloads still play: they're offered once,
					// under the first service that failed.
					if !failed && !networkOnline(s) && s.kept.Status().Tracks > 0 {
						ui.Row().Style(style.Margin(16, 0, 0, 0)).Children(func() {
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
					if s.phone.on && source == "" {
						s.phoneStartMusic(!showPluginButton)
					} else {
						s.emptyLine(locales.HomeNothingYet())
					}
				}
			}
		})
	})
}

func (s *shell) phoneHomeHeader(pivots []homeFilter, selected int, pick *ui.Signal[int]) {
	ui.Row().Key("home-toolbar").Style(style.Gap(8), style.Align(style.Center), style.Padding(0, 0, 12, 0)).Children(func() {
		if len(pivots) > 1 {
			label := pivots[selected].label()
			s.phoneMenuButton("home-source", label, label, func(m *ui.Menu) {
				for i, f := range pivots {
					i := i
					m.Item(f.label()).Checked(i == pick.Peek()).OnClick(func() {
						pick.Set(i)
					})
				}
			})
		}
		ui.Box().Style(style.Grow(1))
		s.iconButton("home-edit", "edit", locales.HomeEditButton(), false, 20).Style(style.Width(44), style.Height(44), style.NoShrink(true)).OnClick(func() {
			s.home.editing.Set(true)
		})
	})
}

// lastHomeTrack follows the first play even before history has an entry.
func (s *shell) lastHomeTrack() *media.Track {
	var last *media.Track
	cur, ok := s.currentTrack()
	if recent := s.svc.Collection.History(1); len(recent) > 0 {
		last = &recent[0].Track
	} else if ok {
		last = &cur
	}
	if last != nil && s.hides(*last) {
		return nil
	}
	return last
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
	var track *ui.ScrollState
	if s.pagePath == ui.Untrack(s.router.Path) && !s.here.built {
		track = s.showPage(page)
		s.scrollBack(track)
	}
	page.Children(func() {
		if track != nil && !onPhone {
			s.pullStrip()
		}
		bottom := float32(64)
		if !s.phone.on {
			bottom += s.playerRoom()
		}
		top := float32(0)
		if s.phone.on {
			// The bars at the foot float over the page, as the search box
			// over its head: the last item scrolls clear of them.
			bottom = phoneFoot + phoneFloat
			top = s.phonePageTop()
		}
		colAttrs := []style.Attr{style.Padding(top, s.lk.gutter, bottom, s.lk.gutter)}
		if s.phone.on {
			safe := ui.Current().SafeArea()
			colAttrs = append(colAttrs, style.Dynamic(func() style.Attr {
				if safe.Get().Bottom > 120 {
					return style.PaddingBottom(phoneFloat)
				}
				return style.PaddingBottom(s.phoneBottom() + phoneFloat)
			}))
		}
		col := ui.Column().Key("page-content")
		if track != nil {
			s.takeContent(page, col)
		}
		col.Style(colAttrs...)
		col.Children(content)
		if track != nil && s.here.room > 0 {
			col.Style(style.MinHeight(s.here.room))
		}
	})
	// Once the content took where the page is: it may have moved it.
	switch {
	case track != nil && onPhone:
		page.TrackScroll(track)
		s.touchPull(page)
	case track != nil:
		page.TrackScroll(track).OnScroll(s.pullInput)
	}
}

// Keep lengthy connection errors from displacing the working shelves.
func (s *shell) phoneSourceError(g *homeGroup) {
	k := &s.lk
	expanded := ui.NewSignal(false)
	ui.Column().Key("offline-"+g.key).Style(style.Background(k.surface), style.Radius(phoneBlockRadius), style.Padding(12, 16), style.Gap(8), style.Margin(0, 0, 12)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			details := s.buttonBase().Key("details").Style(style.Grow(1), style.MinWidth(0), style.Height(46), style.Justify(style.Start), style.Gap(8)).Expanded(expanded.Get).Label(locales.PlaybackErrorsDetailsOf(sourceName(g.source)))
			details.OnClick(func() { expanded.Set(!expanded.Peek()) })
			details.Children(func() {
				ui.Text(sourceName(g.source)).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MinWidth(0), style.SingleLine(true))
				ui.Icon(icon("chevronDown")).Style(style.FontSize(16), style.TextColor(k.muted))
			})
			s.button("retry", locales.WidgetsTryAgain(), false).OnClick(func() { s.forget(g.key) })
		})
		ui.Show(expanded, func() { ui.Text(g.err.Error()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)) })
	})
}
