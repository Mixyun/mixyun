package main

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// view builds the main window: the rail, the top bar over the main pane
// and the side panel, and the player bar beneath them; or, in a
// window as narrow as a phone's, the phone's layout (phoneShell).
func (s *shell) view() {
	c := ui.Current()
	if s.searchRun != nil && s.router.Location() != s.searchRun.location {
		s.stopSearch()
	}
	// One registry snapshot per frame: the search's scope indices, their
	// labels and the results read by an index must agree throughout it.
	s.captureSearchSources()
	s.syncPluginSourceLoads()
	s.art.startFrame()
	s.followDarkModeSchedule()
	s.moving.frameAt = s.moving.clock()
	s.st = s.p.State()
	s.startPage()
	s.kept = s.svc.Downloads.Snapshot()
	s.applyZoom()
	s.usePhone()
	if s.phone.on {
		s.nowControls = playbackEdges{}
	}
	if s.svc.System.RecordingPerformance() {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		w, h := c.Size()
		s.svc.System.PerformanceFrame(performancePage(s.router.Path(), s.phone.sheet), s.phoneGlassOverContent(), w, h, s.pixelsOf())
	}
	// A window that turns narrow or wide drops the fold the user gave
	// its rail.
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	if w, _ := c.Size(); (w <= narrowWidth) != s.narrow {
		s.narrow, s.narrowFold = w <= narrowWidth, nil
	}
	if s.narrow && !s.canExpandRail() {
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
	s.toasts()
	s.fileToast()
	s.runShortcuts()
	s.zoomInKey()
	s.followOnTop()
	k := &s.lk
	// TODO(mygo 1.0): .Background(k.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Font(k.body) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(k.bg), style.TextColor(k.text), style.Font(k.body)).DrawOver(s.notePixels)
	s.ground(root)
	root.Children(func() {
		if s.phone.on {
			s.phoneShell()
			s.picksBar()
			s.overlay()
			return
		}
		// Absolute elements paint above their siblings: the window's
		// content is one too, keyed, placed after the backdrop to paint
		// above it.
		s.coverBackdrop()
		ui.Column().Key("window").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0)).Children(func() { s.windowContent() })
	})
	s.lyricStage(root)
	s.dialogs()
}

func (s *shell) desktopPlaying() bool {
	_, ok := s.st.Current()
	return ok && !s.phone.on && s.router.Path() == "/now-playing"
}

// windowContent is the window's rail, top bar, page, panel and player bar.
func (s *shell) windowContent() {
	c := ui.Current()
	body := ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch))
	playing := s.desktopPlaying()
	if !playing {
		s.nowQueue = false
	}
	edges := &s.nowControls
	if playing && c.Preferences().Hover() && !s.stage.open {
		edges.track(body)
	} else {
		*edges = playbackEdges{active: playing && c.Preferences().Hover()}
	}
	body.Children(func() {
		s.rail(*edges)
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.topBar(*edges)
			row := ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch))
			open := float32(0)
			if !playing {
				open = s.panelOpen(row)
			}
			row.Children(func() {
				s.mainPane()
				if open > 0 {
					s.sidePanel(open)
				}
			})
			if !playing {
				s.playerBar()
			}
		})
	})
	s.picksBar()
	s.overlay()
}

const playbackIdle = 3 * time.Second

// Sample the stationary page so sliding controls and scrolling lyrics
// don't count as pointer movement.
type playbackEdges struct {
	active, over, visible bool
	expanded              bool
	x, y                  float32
	until                 time.Time
}

func (p *playbackEdges) track(body ui.Element) {
	c := ui.Current()
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	x, y, over := body.PointerPosition()
	now := c.Now()
	if over && (!p.over || x != p.x || y != p.y) {
		p.until = now.Add(playbackIdle)
	}
	p.active, p.over, p.x, p.y = true, over, x, y
	p.visible = over && now.Before(p.until)
	if p.visible {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(p.until.Sub(now))
	}
}

func (p playbackEdges) slide(bar ui.Element, dx, dy float32) {
	c := ui.Current()
	if !p.active {
		return
	}
	shown := b2f(p.visible || bar.FocusWithin())
	if !c.Preferences().ReduceMotion {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		shown = bar.Animate("edge", shown, 180*time.Millisecond)
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	bar.Translate(dx*(shown-1), dy*(shown-1)).Style(ui.LiveOpacity(shown))
}

// dialogs are the window's palette and dialogs, and what follows the
// frame.
func (s *shell) dialogs() {
	s.welcomeDialog()
	s.palette()
	s.coverDialog()
	s.updateOffer()
	s.audioAsAccountOffer()
	s.questionDialog()
	s.trackInfoDialog()
	s.lyricsChoiceDialog()
	s.tagDialog()
	s.moveDialog()
	s.copiesDialog()
	s.promptDialog()
	s.failureDialog()
	s.remoteCodeDialog()
	s.roamPrefsDialog()
	s.pluginSignInDialog()
	s.sweepDialogs()
	s.sweepViews()
	s.followVideo()
	s.sweepMovingCovers()
	s.keepShown()
}

// mainPane shows the page of the router's path. Pages scroll themselves,
// as pageScroll does, or as lists, which build only the rows in view.
func (s *shell) mainPane() {
	s.followPage()
	s.router.View(func(r *ui.Route) {
		// The page's own column, which its move poses.
		page := ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0))
		s.movePage(page)
		page.Children(func() { s.page(r) })
	}).Grow(1).MinWidth(0)
}

// titleByHead names the page of r, which is named by what it shows, as an
// album's, by the title its header showed, or the kind of page while it
// loads: screen readers read the name as the page shows (#915).
func (s *shell) titleByHead(r *ui.Route) { r.Title(s.headTitle) }

// page builds the page of a route.
func (s *shell) page(r *ui.Route) {
	s.pagePath = r.Path()
	s.headTitle = ""
	// The page shown, not one that slides away, is what a refresh asks
	// again for.
	s.collecting = r.Path() == s.router.Path()
	switch {
	case r.Match("/"):
		r.Title(locales.ShellTitleHome())
		s.homePage()
	case r.Match("/search"):
		r.Title(locales.ShellTitleSearch())
		if s.collecting && s.phone.searchSubmitted {
			s.phone.searchSubmitted = false
			r.Page().Focus(ui.FocusOptions{PreventScroll: true})
		}
		s.searchPage(r.Query("q"))
	case r.Match("/album/{id}"):
		s.albumPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/artist/{id}"):
		s.artistPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/playlist/{id}"):
		s.playlistPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/podcast/{id}"):
		s.podcastPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/library"):
		r.Title(locales.RailLibrary())
		s.libraryPage("")
	case r.Match("/library/{tab}"):
		s.libraryPage(r.Param("tab"))
		s.titleByHead(r)
	case r.Match("/now-playing"):
		r.Title(locales.NowPlayingTitle())
		s.nowPlayingPage()
	case r.Match("/remote/{id}"):
		s.remotePage(r.Param("id"))
		s.titleByHead(r)
		s.titleByHead(r)
	case r.Match("/settings"):
		r.Title(locales.SettingsTitle())
		s.settingsPage("", r.Query("q"))
	case r.Match(phoneThemesPath):
		r.Title(locales.AppearanceThemes())
		s.themesPage()
	case r.Match("/settings/{tab}"):
		if r.Param("tab") == "sources" {
			// The old standalone Music sources page now lives in the
			// marketplace's Sources tab.
			s.router.Replace("/marketplace/sources")
			r.Title(locales.MarketplaceTitle())
			s.marketplacePage("sources")
			s.titleByHead(r)
			return
		}
		// Named by its header: on a phone, the section's.
		s.settingsPage(r.Param("tab"), r.Query("q"))
		s.titleByHead(r)
	case r.Match("/explore"):
		r.Title(locales.ExploreTitle())
		s.explorePage("")
	case r.Match("/explore/{tab}"):
		r.Title(locales.ExploreTitle())
		s.explorePage(r.Param("tab"))
	case r.Match("/mood/{params}"):
		s.moodPage(r.Param("params"))
		s.titleByHead(r)
	case r.Match("/roam"), r.Match("/roam/styles"), r.Match("/roam/styles/{id}"):
		r.Title(locales.RoamTitle())
		s.roamPage()
	case r.Match("/stats"):
		r.Title(locales.StatsTitle())
		s.statsPage()
	case r.Match(morePath):
		if s.router.Path() == morePath {
			s.router.Replace("/settings")
		}
		r.Title(locales.SettingsTitle())
		s.settingsPage("", r.Query("q"))
	case r.Match("/plugin/{plugin}/{page}"):
		s.pluginPage("/plugin/" + r.Param("plugin") + "/" + r.Param("page"))
		s.titleByHead(r)
	case r.Match("/marketplace"):
		r.Title(locales.MarketplaceTitle())
		s.marketplacePage("")
	case r.Match("/marketplace/{tab}"):
		r.Title(locales.MarketplaceTitle())
		s.marketplacePage(r.Param("tab"))
	default:
		s.lost(locales.ShellLostWhy())
		s.titleByHead(r)
	}
	s.collecting = false
}

// lost stands for a page there is none of, saying why.
func (s *shell) lost(why string) {
	k := &s.lk
	s.pageScroll(func() {
		s.pageHeader(locales.ShellLost(), nil, nil)
		// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.ShellNothingHere())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(why).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))).Margin(0, 0, 24)
		s.button("go-home", locales.ShellGoHome(), true).OnClick(func() {
			s.navigate("/")
		})
	})
}

// toasts shows what the player told, as toasts above the player bar.
func (s *shell) toasts() {
	c := ui.Current()
	for _, n := range s.notes {
		switch {
		case n.FallbackSource != "":
			c.Toast(locales.PlaybackAutoSourceNotice(s.searchScopeSourceLabel(n.FallbackSource)))
		case n.Settings:
			c.ToastAction(n.Message, locales.ShellToastSettings(), func() { s.navigate("/settings/content") })
		case n.Undo != nil:
			c.ToastAction(n.Message, locales.PlayerUndo(), n.Undo)
		case n.Failure != 0:
			s.failureToast(n)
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
