package main

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/locales"
)

// view builds the main window: the rail, the top bar over the main pane
// and the side panel, and the player bar beneath them; or, in a
// window as narrow as a phone's, the phone's layout (phoneShell).
func (s *shell) view() {
	c := ui.Current()
	s.usePlayback(c)
	s.followCoverScale()
	// The artwork and controls rise into Now Playing from the player bar on
	// one window-long animated value, so rebuilding the page does not
	// restart it.
	initial := float32(0)
	if s.move.library != "" && ui.Untrack(s.desktopPlaying) {
		initial = 1
	}
	anim := ui.NewAnimated(initial, stageEnterAnim)
	s.move.coverAnim = anim
	s.move.coverArmed = false
	if initial == 1 {
		s.setFromBar(false)
	}
	ui.Watch(anim.Settled, func(settled, _ bool) {
		if settled && s.move.coverArmed && s.move.fromBar {
			s.setFromBar(false)
			s.move.coverArmed = false
		}
	})
	s.post = c.Post
	if s.searchRun != nil && ui.Untrack(s.router.Location) != s.searchRun.location {
		s.stopSearch()
	}
	// One registry snapshot per frame: the search's scope indices, their
	// labels and the results read by an index must agree throughout it.
	s.captureSearchSources()
	s.syncPluginSourceLoads()
	s.followDarkModeSchedule()
	s.startPage()
	s.kept = s.svc.Downloads.Snapshot()
	s.applyZoom()
	s.phone.pages.covered = ui.NewSignal(false)
	s.usePhone()
	if s.svc.System.RecordingPerformance() {
		sz := c.Size().Peek()
		s.svc.System.PerformanceFrame(performancePage(ui.Untrack(s.router.Path), s.phone.sheet), s.phoneGlassOverContent(), sz.Width, sz.Height, s.pixelsOf())
	}
	s.followArtwork()
	s.keepMenuLists()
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
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Dynamic(func() style.Attr {
		if s.chromeRev != nil {
			s.chromeRev.Get()
		}
		k := &s.lk
		bg := k.bg
		if onPhone {
			bg = style.Transparent
		}
		return style.Of(style.Background(bg), style.TextColor(k.text), style.Font(k.body))
	})).DrawOver(s.notePixels)
	if onPhone {
		s.ground(c.Root())
	} else {
		s.ground(root)
	}
	root.Children(func() {
		ui.DynamicOn(func() windowKey {
			if s.phone.on {
				return windowKey{chrome: s.chromeRev.Get()}
			}
			// Keep both routes in the same View for the shared animation.
			k := s.windowKey()
			if k.route == "/now-playing" && s.move.library != "" {
				k.route = s.move.library
			}
			return k
		}, func(_ windowKey) {
			if s.phone.on {
				s.nowControls.reset(false)
				// Keep source geometry and scroll state available to the first
				// drag frame, but skip the page and both glass bars at full cover.
				ui.Column().Style(style.Grow(1), style.MinHeight(0), ui.LiveOpacity(func() float32 {
					if s.phone.pages.covered.Get() {
						return 0
					}
					return 1
				})).Children(s.phoneShell)
				s.overlay()
				return
			}
			s.router.View(s.desktopWindow).Style(style.Grow(1), style.MinHeight(0))
		})
		// Keep the sheet's drag and entrance animation alive across playback updates.
		ui.Show(func() bool { return c.Size().Get().Width < phoneWidth }, s.nowSheet)
	})
	// Frame hooks drive what follows playback without rebuilding the view,
	// on every device, whether or not the stage is offered.
	ui.Box().Key("lyric-hooks").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0),
		style.Width(1), style.Height(1), style.Invisible(true),
	).Children(func() { s.hookFrame() })
	// A foldable can start narrow. Install the listeners once and let
	// toggleStage check the current width when the user opens the stage.
	if onPhone {
		s.lyricStage(root)
	}
	ui.DynamicOn(func() uint64 { return s.dialogsRev.Get() }, func(_ uint64) { s.dialogs() })
}

func (s *shell) desktopPlaying() bool {
	ok := false
	if s.playback != nil {
		ok = s.playback.Current.Peek().Present
	} else {
		_, ok = s.st.Current()
	}
	return ok && !s.phone.on && s.router.Path() == "/now-playing"
}

// The route owns the entire desktop surface, so the library can stay
// visible underneath while Now Playing opens out of the floating bar.
func (s *shell) desktopWindow(r *ui.Route) {
	c := ui.Current()
	m := &s.move
	playing := s.desktopPlaying()
	// A new window for a playback update must not match the old controls.
	r.KeepAlive(false)
	opening := playing && m.fromBar && m.path != r.Path()
	closing := m.path == "/now-playing" && !playing && m.library != "" && m.library == ui.Untrack(s.router.Location)
	if !opening && !closing {
		m.flight++
	}
	s.followPage()
	window := ui.Column().Key("window").Style(style.Position(style.Absolute), style.Insets(0))
	if playing && m.library != "" {
		r.Transition(ui.PageMatch)
		r.Animation(stageEnterAnim)
		if opening {
			m.coverArmed = true
			m.coverAnim.Set(1)
		}
		progress, radius := m.coverAnim, s.lk.radius
		window.Style(style.Background(s.lk.bg), style.ClipInset(func() style.Inset {
			return playerInset(m.origin, c.Size().Get(), radius, 1-clamp01f(progress.Get()))
		}))
	} else if !playing {
		m.coverArmed = false
		if closing {
			m.coverAnim.Animate(0, stageExitAnim)
		} else if m.library != "" {
			m.coverAnim.Jump(0)
		}
		m.library = ""
	}
	window.Children(func() {
		if playing {
			s.coverBackdrop()
		}
		ui.Column().Style(style.Position(style.Absolute), style.Insets(0)).Children(func() { s.windowContent(r) })
		if !playing {
			s.playerUnderlay(r, closing)
		}
	})
}

// Mask list text under the moving glass even while the router crossfades
// the two pages. Keep it out of the settled view and the input tree.
func (s *shell) playerUnderlay(r *ui.Route, closing bool) {
	c := ui.Current()
	m := &s.move
	ui.Show(func() bool {
		return !r.Active() && m.fromBar || closing && m.coverAnim.Get() > 0
	}, func() {
		ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Insets(0),
			style.Background(s.lk.bg), ui.LiveOpacity(func() float32 {
				if closing && r.Active() {
					return clamp01f(m.coverAnim.Get() * 12)
				}
				return 1
			}), style.ClipInset(func() style.Inset {
				return playerInset(m.origin, c.Size().Get(), s.lk.radius, 1-clamp01f(m.coverAnim.Get()))
			}))
	})
}

// windowContent is the window's rail, top bar, page, panel and player bar.
func (s *shell) windowContent(r *ui.Route) {
	s.inWindowBuild = true
	defer func() { s.inWindowBuild = false }()
	c := ui.Current()
	k := &s.lk
	body := ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch))
	playing := s.desktopPlaying()
	if !playing {
		s.nowQueue = false
	}
	edges := &s.nowControls
	active := playing && ui.Untrack(func() bool { return c.Preferences().Hover() })
	if active && !s.stageOpenSignal().Peek() {
		edges.active = true
		edges.track(body)
	} else {
		edges.reset(active)
	}
	body.Children(func() {
		s.rail(*edges)
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.topBar(*edges)
			row := ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch))
			panelTarget := s.panelOpenSignal()
			initial := float32(0)
			if !playing && panelTarget.Peek() {
				initial = 1
			}
			open := ui.NewAnimated(initial, k.spring(true))
			firstPanel := true
			ui.Watch(panelTarget.Get, func(on, _ bool) {
				if firstPanel {
					firstPanel = false
					return
				}
				val := float32(0)
				if on && !s.desktopPlaying() {
					val = 1
				}
				if !k.moves() {
					open.Jump(val)
					return
				}
				a := k.spring(true)
				if val == 0 {
					a = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
				}
				open.Animate(val, a)
			})
			row.Children(func() {
				s.routePane(r)
				if !playing {
					ui.Show(func() bool { return open.Get() > 0 }, func() { s.sidePanel(open) })
				}
			})
			if !playing {
				ui.DynamicOn(s.controlsKey, func(controlsKey) {
					bar := s.playerBar()
					// The new page draws the shared controls while both routes are visible.
					bar.Hidden(func() bool { return !r.Active() })
				})
			}
		})
	})
	s.picksBar()
	s.overlay()
	s.keepShown()
}

const playbackIdle = 3 * time.Second

var controlsFade = ui.Animation{
	Duration:  180 * time.Millisecond,
	Ease:      ui.EaseInOut,
	NonMotion: true,
}

// Sample the stationary page so sliding controls and scrolling lyrics
// don't count as pointer movement.
type playbackEdges struct {
	active, over, expanded bool
	x, y                   float32
	cancelIdle             func()
	// Keep one visibility signal across page and window rebuilds.
	vis *ui.Signal[bool]
}

func (p *playbackEdges) reset(active bool) {
	if p.cancelIdle != nil {
		p.cancelIdle()
	}
	p.vis.Set(false)
	*p = playbackEdges{active: active, vis: p.vis}
}

func (p *playbackEdges) track(body ui.Element) {
	c := ui.Current()
	body.OnPointerMove(func(x, y float32) {
		if p.over && x == p.x && y == p.y {
			return
		}
		p.over, p.x, p.y = true, x, y
		if p.cancelIdle != nil {
			p.cancelIdle()
		}
		p.vis.Set(true)
		p.cancelIdle = c.After(playbackIdle, func() {
			p.cancelIdle = nil
			p.vis.Set(false)
		})
	})
	body.OnHover(func(over bool) {
		if !over {
			p.over = false
			p.vis.Set(false)
		}
	})
}

func (p playbackEdges) slide(bar ui.Element, dx, dy float32, keepOpen *ui.Signal[bool]) {
	if !p.active {
		return
	}
	c := ui.Current()
	visible := func() bool {
		// Entering a popup leaves the page. Keep its anchor in place
		// even after the page's pointer idle timeout expires.
		if c.PopoverMenuOpen() || keepOpen.Get() {
			return true
		}
		return p.vis.Get()
	}
	fade := ui.AnimateTo(func() float32 {
		shown := b2f(visible())
		return shown
	}, controlsFade)
	bar.Style(
		ui.LiveOpacity(fade),
		ui.LivePose(func() style.Transform {
			if c.Preferences().ReduceMotion {
				return style.Transform{}
			}
			shown := fade.Get()
			return style.Transform{X: dx * (shown - 1), Y: dy * (shown - 1)}
		}),
	)
	bar.IgnoreInput(func() bool { return !visible() })
	bar.AccessHidden(func() bool { return !visible() })
	// Input and accessibility follow the pointer at once; painting stays
	// mounted until the fade finishes so the exit remains visible.
	bar.Hidden(func() bool { return !visible() && fade.Target() == 0 && fade.Settled() })
}

// dialogs are the window's palette and dialogs, and what follows the
// frame.
func (s *shell) dialogs() {
	s.welcomeDialog()
	s.palette()
	s.coverDialog()
	s.updateOffer()
	s.audioAsAccountOffer()
	s.providerAccountDialog()
	s.questionDialog()
	s.trackInfoDialog()
	s.commentsDialog()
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
}

// mainPane shows the page of the router's path. Pages scroll themselves,
// as pageScroll does, or as lists, which build only the rows in view.
func (s *shell) mainPane() {
	s.followPage()
	s.router.View(s.routePane).Style(style.Grow(1), style.MinWidth(0))
}

func (s *shell) routePane(r *ui.Route) {
	// The page's own column, which its move poses.
	page := ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0))
	s.movePage(page)
	page.Children(func() {
		path := r.Path()
		rev := s.pageRevFor(path)
		ui.DynamicOn(func() uint64 { return rev.Get() }, func(_ uint64) {
			s.startPage()
			s.page(r)
			s.here.was = true
			if !s.inWindowBuild {
				s.keepShown()
			}
		})
	})
}

// titleByHead names the page of r, which is named by what it shows, as an
// album's, by the title its header showed, or the kind of page while it
// loads: screen readers read the name as the page shows (#915).
func (s *shell) titleByHead(r *ui.Route) { r.Title(s.headTitle) }

// page builds the page of a route.
func (s *shell) page(r *ui.Route) {
	s.keepMenuLists()
	s.syncPluginSourceLoads()
	s.pagePath = r.Path()
	s.headTitle = ""
	// The page shown, not one that slides away, is what a refresh asks
	// again for.
	s.collecting = r.Path() == ui.Untrack(s.router.Path)
	if s.collecting {
		clear(s.showing)
		clear(s.used)
		s.collectGen++
	}
	switch {
	case r.Match("/"):
		r.Title(locales.ShellTitleHome())
		s.homePage()
	case r.Match("/home/recommendations"):
		s.homePlaylistPage(homeRecommendations)
		s.titleByHead(r)
	case r.Match("/library/history/recent"):
		s.homePlaylistPage(homeRecent)
		s.titleByHead(r)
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
		s.nowPlayingPage(r)
	case r.Match("/remote/{id}"):
		s.remotePage(r.Param("id"))
		s.titleByHead(r)
		s.titleByHead(r)
	case r.Match("/settings"):
		r.Title(locales.SettingsTitle())
		s.settingsPage("", r.Query("q"))
	case r.Match("/settings/appearance/themes"):
		s.router.Replace("/marketplace/themes")
		r.Title(locales.MarketplaceTitle())
		s.marketplacePage("themes")
	case r.Match("/settings/sources"), r.Match("/marketplace/sources"):
		s.router.Replace("/marketplace/plugins")
		r.Title(locales.MarketplaceTitle())
		s.marketplacePage("plugins")
		s.titleByHead(r)
	case r.Match("/settings/{tab}"):
		// Named by its header: on a phone, the section's.
		s.settingsPage(r.Param("tab"), r.Query("q"))
		s.titleByHead(r)
	case r.Match("/roam"), r.Match("/roam/styles"), r.Match("/roam/styles/{id}"):
		r.Title(locales.RoamTitle())
		s.roamPage()
	case r.Match("/stats"):
		r.Title(locales.StatsTitle())
		s.statsPage()
	case r.Match(morePath):
		if ui.Untrack(s.router.Path) == morePath {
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
		ui.Text(k.words(locales.ShellNothingHere())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		ui.Text(why).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.Margin(0, 0, 24))
		s.button("go-home", locales.ShellGoHome(), true).OnClick(func() {
			s.navigate("/")
		})
	})
}

func (s *shell) pushNote(n player.Notice) {
	s.notes = append(s.notes, n)
	if s.notesRev != nil {
		s.notesRev.Set(s.notesRev.Peek() + 1)
	}
}

func (s *shell) pushActionToast(a actionToast) {
	s.actionToasts = append(s.actionToasts, a)
	if s.actionsRev != nil {
		s.actionsRev.Set(s.actionsRev.Peek() + 1)
	}
}

// toasts shows what the player told, as toasts above the player bar.
func (s *shell) toasts() {
	ui.Watch(func() uint64 {
		n := uint64(0)
		if s.notesRev != nil {
			n = s.notesRev.Get()
		}
		if s.actionsRev != nil {
			n += s.actionsRev.Get()
		}
		return n
	}, func(_, _ uint64) { s.postToastFlush() })
}

// postToastFlush shows the notes and action toasts in the next frame, as the
// old per-frame view did, so notes pushed off the frame keep for it.
func (s *shell) postToastFlush() {
	if s.toastPosted {
		return
	}
	s.toastPosted = true
	post := s.post
	if post == nil {
		s.toastPosted = false
		s.flushToasts()
		return
	}
	post(func() {
		s.toastPosted = false
		s.flushToasts()
	})
}

func (s *shell) flushToasts() {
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

// pageRevFor is the revision signal of a page's content: changing it remakes
// that page's retained subtree when data or shell state it reads has changed.
func (s *shell) pageRevFor(path string) *ui.Signal[uint64] {
	if s.pageRevs == nil {
		s.pageRevs = map[string]*ui.Signal[uint64]{}
	}
	rev := s.pageRevs[path]
	if rev == nil {
		rev = ui.NewSignal(uint64(0))
		s.pageRevs[path] = rev
	}
	return rev
}

func (s *shell) refreshPageView() {
	if s.pagePath == "" || s.pageRevs == nil {
		return
	}
	if s.post != nil {
		if s.pageRefreshQueued {
			return
		}
		s.pageRefreshQueued = true
		s.post(func() {
			s.pageRefreshQueued = false
			s.refreshPageNow()
		})
		return
	}
	s.refreshPageNow()
}

func (s *shell) refreshPageNow() {
	if s.pagePath == "" || s.pageRevs == nil {
		return
	}
	s.syncPluginSourceLoads()
	if rev := s.pageRevs[s.pagePath]; rev != nil {
		rev.Set(rev.Peek() + 1)
	}
}

func (s *shell) refreshDialogs() {
	if s.dialogsRev != nil {
		s.dialogsRev.Set(s.dialogsRev.Peek() + 1)
	}
}

type windowKey struct {
	route           string
	stageOpen, deck bool
	chrome          uint64
}

func (s *shell) refreshChrome() {
	if s.chromeRev != nil {
		s.chromeRev.Set(s.chromeRev.Peek() + 1)
	}
}

func (s *shell) windowKey() windowKey {
	k := windowKey{
		route:     s.router.Location(),
		stageOpen: s.stageOpenSignal().Get(),
		chrome:    s.chromeRev.Get(),
	}
	// Only entering or leaving the full player changes the window layout.
	if s.router.Path() == "/now-playing" && s.playback != nil {
		k.deck = s.playback.Current.Get().Present
	}
	return k
}
