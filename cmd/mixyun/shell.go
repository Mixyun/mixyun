package main

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// view builds the main window: the rail, the top bar over the main pane
// and the side panel, and the player bar beneath them; or, in a
// window as narrow as a phone's, the phone's layout (phoneShell).
func (s *shell) view(c *ui.Context) {
	if s.searchRun != nil && s.router.Location() != s.searchRun.location {
		s.stopSearch()
	}
	// One registry snapshot per frame: the search's scope indices, their
	// labels and the results read by an index must agree throughout it.
	s.captureSearchSources()
	s.syncPluginSourceLoads()
	s.art.startFrame()
	s.followDarkModeSchedule(c)
	s.moving.frameAt = s.moving.clock()
	s.st = s.p.State()
	s.startPage()
	s.kept = s.svc.Downloads.Snapshot()
	s.applyZoom(c)
	s.usePhone(c)
	if s.phone.on {
		s.nowControls = playbackEdges{}
	}
	if s.svc.System.RecordingPerformance() {
		w, h := c.Size()
		s.svc.System.PerformanceFrame(performancePage(s.router.Path(), s.phone.sheet), s.phoneGlassOverContent(c), w, h, s.pixelsOf())
	}
	// A window that turns narrow or wide drops the fold the user gave
	// its rail.
	if w, _ := c.Size(); (w <= narrowWidth) != s.narrow {
		s.narrow, s.narrowFold = w <= narrowWidth, nil
	}
	if s.narrow && !s.canExpandRail(c) {
		s.narrowFold = nil
	}
	s.followArtwork()
	s.keepYouTubePlaylists()
	s.keepSpotifyPlaylists()
	s.keepYouTubeSongs()
	c.SetTheme(&s.lk.theme)
	if onPhone {
		c.SetMenuPresentation(ui.PopoverMenus)
	} else {
		c.SetMenuPresentation(ui.SystemMenus)
	}
	s.toasts(c)
	s.fileToast(c)
	s.runShortcuts(c)
	s.zoomInKey()
	s.followOnTop()
	k := &s.lk
	root := ui.Column(c).Fill().Background(k.bg).TextColor(k.text).Font(k.body).DrawOver(s.notePixels)
	s.ground(c, root)
	root.Children(func() {
		if s.phone.on {
			s.phoneShell(c)
			s.picksBar(c)
			s.overlay(c)
			return
		}
		// Absolute elements paint above their siblings: the window's
		// content is one too, keyed, placed after the backdrop to paint
		// above it.
		s.coverBackdrop(c)
		ui.Column(c.Key("window")).Absolute().Top(0).Right(0).Bottom(0).Left(0).Children(func() { s.windowContent(c) })
	})
	s.lyricStage(c, root)
	s.dialogs(c)
}

func (s *shell) desktopPlaying() bool {
	_, ok := s.st.Current()
	return ok && !s.phone.on && s.router.Path() == "/now-playing"
}

// windowContent is the window's rail, top bar, page, panel and player bar.
func (s *shell) windowContent(c *ui.Context) {
	body := ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch)
	playing := s.desktopPlaying()
	if !playing {
		s.nowQueue = false
	}
	edges := &s.nowControls
	if playing && c.Preferences().Hover() && !s.stage.open {
		edges.track(c, body)
	} else {
		*edges = playbackEdges{active: playing && c.Preferences().Hover()}
	}
	body.Children(func() {
		s.rail(c, *edges)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			s.topBar(c, *edges)
			row := ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch)
			open := float32(0)
			if !playing {
				open = s.panelOpen(row)
			}
			row.Children(func() {
				s.mainPane(c)
				if open > 0 {
					s.sidePanel(c, open)
				}
			})
			if !playing {
				s.playerBar(c)
			}
		})
	})
	s.picksBar(c)
	s.overlay(c)
}

const playbackIdle = 3 * time.Second

// Sample the stationary page so sliding controls and scrolling lyrics
// don't count as pointer movement.
type playbackEdges struct {
	active, over, visible bool
	expanded              bool
	topInset              float32
	x, y                  float32
	until                 time.Time
}

func (p *playbackEdges) track(c *ui.Context, body ui.Element) {
	x, y, over := body.PointerPosition()
	now := c.Now()
	if over && (!p.over || x != p.x || y != p.y) {
		p.until = now.Add(playbackIdle)
	}
	p.active, p.over, p.x, p.y = true, over, x, y
	p.visible = over && now.Before(p.until)
	if p.visible {
		c.After(p.until.Sub(now))
	}
}

func (p playbackEdges) slide(c *ui.Context, bar ui.Element, dx, dy float32) float32 {
	if !p.active {
		return 0
	}
	shown := b2f(p.visible || bar.FocusWithin())
	if !c.Preferences().ReduceMotion {
		shown = bar.Animate("edge", shown, 180*time.Millisecond)
	}
	bar.Translate(dx*(shown-1), dy*(shown-1)).Opacity(shown)
	return shown
}

// dialogs are the window's palette and dialogs, and what follows the
// frame.
func (s *shell) dialogs(c *ui.Context) {
	s.welcomeDialog(c)
	s.palette(c)
	s.coverDialog(c)
	s.updateOffer(c)
	s.audioAsAccountOffer(c)
	s.questionDialog(c)
	s.trackInfoDialog(c)
	s.lyricsChoiceDialog(c)
	s.tagDialog(c)
	s.moveDialog(c)
	s.copiesDialog(c)
	s.promptDialog(c)
	s.failureDialog(c)
	s.remoteCodeDialog(c)
	s.roamPrefsDialog(c)
	s.pluginSignInDialog(c)
	s.sweepDialogs()
	s.sweepViews()
	s.followVideo()
	s.sweepMovingCovers()
	s.keepShown(c)
}

// mainPane shows the page of the router's path. Pages scroll themselves,
// as pageScroll does, or as lists, which build only the rows in view.
func (s *shell) mainPane(c *ui.Context) {
	// The router may handle Back inside View. Keep the outgoing page mounted
	// until the last frame of the crossfade, including keyboard navigation.
	wasPlaying := s.move.path == "/now-playing"
	s.followPage(c)
	if !s.phone.on && !c.Preferences().ReduceMotion && (wasPlaying || s.move.leaving) {
		previous, anim := s.router.Transition, s.router.Animation
		// View handles keyboard Back before it builds the routes. Give that
		// exit its timing now, but only switch to a matched crossfade once
		// the destination changes. Otherwise a normal fade into the player
		// would remount the previous page on the next build.
		s.router.Animation = &stageExitAnim
		if s.router.Path() != "/now-playing" {
			s.router.Transition = ui.TransitionMatch
		}
		defer func() { s.router.Transition, s.router.Animation = previous, anim }()
	}
	s.move.leaving = false
	if s.move.fromBar && !wasPlaying {
		// Keep the artwork visible from the first frame instead of fading it in.
		previous := s.router.Transition
		s.router.Transition = ui.TransitionNone
		defer func() { s.router.Transition = previous }()
	}
	s.router.View(c, func(r *ui.Route) {
		// The page's own column, which its move poses.
		page := ui.Column(c).Grow(1).MinWidth(0).MinHeight(0)
		leaving := false
		if r.Path() == "/now-playing" && !s.phone.on {
			leaving = r.Path() != s.router.Path()
			s.move.leaving = leaving
			if dy := page.AnimateTo("exit", b2f(leaving), stageExitAnim); leaving {
				w, h := c.Size()
				// Keep lyrics at their full width as the rail and title bar return.
				page.Absolute().Size(w, h).Translate(0, 80*dy)
				if !s.nowControls.active && c.Preferences().Hover() {
					page.Left(-s.railWidth()).Top(-max(48, c.TitleBar().Height))
				}
			}
		}
		if !leaving {
			s.movePage(c, page)
		}
		page.Children(func() { s.page(c, r) })
	}).Grow(1).MinWidth(0)
}

// titleByHead names the page of r, which is named by what it shows, as an
// album's, by the title its header showed, or the kind of page while it
// loads: screen readers read the name as the page shows (#915).
func (s *shell) titleByHead(r *ui.Route) { r.Title(s.headTitle) }

// page builds the page of a route.
func (s *shell) page(c *ui.Context, r *ui.Route) {
	s.pagePath = r.Path()
	s.headTitle = ""
	// The page shown, not one that slides away, is what a refresh asks
	// again for.
	s.collecting = r.Path() == s.router.Path()
	switch {
	case r.Match("/"):
		r.Title(locales.ShellTitleHome())
		s.homePage(c)
	case r.Match("/search"):
		r.Title(locales.ShellTitleSearch())
		if s.collecting && s.phone.searchSubmitted {
			s.phone.searchSubmitted = false
			r.Page().Focus(ui.FocusOptions{PreventScroll: true})
		}
		s.searchPage(c, r.Query("q"))
	case r.Match("/album/{id}"):
		s.albumPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/artist/{id}"):
		s.artistPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/playlist/{id}"):
		s.playlistPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/podcast/{id}"):
		s.podcastPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/library"):
		r.Title(locales.RailLibrary())
		s.libraryPage(c, "")
	case r.Match("/library/{tab}"):
		s.libraryPage(c, r.Param("tab"))
		s.titleByHead(r)
	case r.Match("/now-playing"):
		r.Title(locales.NowPlayingTitle())
		s.nowPlayingPage(c)
	case r.Match("/remote/{id}"):
		s.remotePage(c, r.Param("id"))
		s.titleByHead(r)
		s.titleByHead(r)
	case r.Match("/settings"):
		r.Title(locales.SettingsTitle())
		s.settingsPage(c, "", r.Query("q"))
	case r.Match(phoneThemesPath):
		r.Title(locales.AppearanceThemes())
		s.themesPage(c)
	case r.Match("/settings/{tab}"):
		if r.Param("tab") == "sources" {
			// The old standalone Music sources page now lives in the
			// marketplace's Sources tab.
			s.router.Replace("/marketplace/sources")
			r.Title(locales.MarketplaceTitle())
			s.marketplacePage(c, "sources")
			s.titleByHead(r)
			return
		}
		// Named by its header: on a phone, the section's.
		s.settingsPage(c, r.Param("tab"), r.Query("q"))
		s.titleByHead(r)
	case r.Match("/explore"):
		r.Title(locales.ExploreTitle())
		s.explorePage(c, "")
	case r.Match("/explore/{tab}"):
		r.Title(locales.ExploreTitle())
		s.explorePage(c, r.Param("tab"))
	case r.Match("/mood/{params}"):
		s.moodPage(c, r.Param("params"))
		s.titleByHead(r)
	case r.Match("/roam"), r.Match("/roam/styles"), r.Match("/roam/styles/{id}"):
		r.Title(locales.RoamTitle())
		s.roamPage(c)
	case r.Match("/stats"):
		r.Title(locales.StatsTitle())
		s.statsPage(c)
	case r.Match(morePath):
		if s.router.Path() == morePath {
			s.router.Replace("/settings")
		}
		r.Title(locales.SettingsTitle())
		s.settingsPage(c, "", r.Query("q"))
	case r.Match("/plugin/{plugin}/{page}"):
		s.pluginPage(c, "/plugin/"+r.Param("plugin")+"/"+r.Param("page"))
		s.titleByHead(r)
	case r.Match("/marketplace"):
		r.Title(locales.MarketplaceTitle())
		s.marketplacePage(c, "")
	case r.Match("/marketplace/{tab}"):
		r.Title(locales.MarketplaceTitle())
		s.marketplacePage(c, r.Param("tab"))
	default:
		s.lost(c, locales.ShellLostWhy())
		s.titleByHead(r)
	}
	s.collecting = false
}

// lost stands for a page there is none of, saying why.
func (s *shell) lost(c *ui.Context, why string) {
	k := &s.lk
	s.pageScroll(c, func() {
		s.pageHeader(c, locales.ShellLost(), nil, nil)
		ui.Text(c, k.words(locales.ShellNothingHere())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
		ui.Text(c, why).FontSize(k.subtitleSize()).FontWeight(k.leadWeight()).Margin(0, 0, 24)
		if s.button(c, "go-home", locales.ShellGoHome(), true).Clicked() {
			s.navigate("/")
		}
	})
}

// toasts shows what the player told, as toasts above the player bar.
func (s *shell) toasts(c *ui.Context) {
	for _, n := range s.notes {
		switch {
		case n.FallbackSource != "":
			c.Toast(locales.PlaybackAutoSourceNotice(s.searchScopeSourceLabel(n.FallbackSource)))
		case n.Settings:
			c.ToastAction(n.Message, locales.ShellToastSettings(), func() { s.navigate("/settings/content") })
		case n.Undo != nil:
			c.ToastAction(n.Message, locales.PlayerUndo(), n.Undo)
		case n.Failure != 0:
			s.failureToast(c, n)
		case n.Error:
			c.AddToast(ui.Toast{Title: n.Message, Type: "error"})
		default:
			c.Toast(n.Message)
		}
	}
	s.notes = s.notes[:0]
	for _, a := range s.actionToasts {
		c.ToastAction(a.message, a.action, a.run)
	}
	s.actionToasts = s.actionToasts[:0]
}

// actionToast is a toast with an action, as "use it" once a theme
// installed.
type actionToast struct {
	message, action string
	run             func()
}

// showMini shows the mini player.
func (s *shell) showMini() { go s.svc.System.ShowMiniPlayer() }

// Paths of the pages of things.

func albumPath(id string) string    { return "/album/" + url.PathEscape(id) }
func artistPath(id string) string   { return "/artist/" + url.PathEscape(id) }
func playlistPath(id string) string { return "/playlist/" + url.PathEscape(id) }
func searchPath(q string) string    { return "/search?q=" + url.QueryEscape(q) }

// itemPath is the page of a shelf's item, or "" for a track.
func itemPath(it media.Item) string {
	switch {
	case it.Album != nil:
		return albumPath(it.Album.ID)
	case it.Artist != nil:
		return artistPath(it.Artist.ID)
	case it.Playlist != nil:
		return playlistPath(it.Playlist.ID)
	case it.Podcast != nil:
		return podcastPath(it.Podcast.ID)
	}
	return ""
}

// count writes n, small, as a pivot's count.
func count(n int) string { return strconv.Itoa(n) }

// lower is s in lower case, as the interface's own words are.
func lower(s string) string { return strings.ToLower(s) }
