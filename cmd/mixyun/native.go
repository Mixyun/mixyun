// Package native draws MixMusic's native interface, a beta beside the web
// one: windows MyGo draws itself with its ui package, without a webview.
// They show what the web interface shows, from the same services, and play
// through the queue in Go (internal/player).
package main

import (
	"context"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Open opens the native interface's main window, hidden when asked.
func Open(a *app.App, hidden bool) *mygo.Window {
	registerFonts()
	s := newShell(a, a.GoPlayer())
	s.main = true
	s.welcomeFirstRun()
	// A screen smaller than the window, as a laptop's, gets one that fits.
	work := mygo.Screen.PrimaryDisplay().WorkArea
	size := fitIn(mygo.Rectangle{X: work.X, Y: work.Y, Width: 1280, Height: 820}, work)
	least := fitIn(mygo.Rectangle{X: work.X, Y: work.Y, Width: 940, Height: 600}, work)
	s.attach(mygo.NewWindow(mygo.WindowOptions{
		Title:           "Mixyun",
		Width:           size.Width,
		Height:          size.Height,
		MinWidth:        least.Width,
		MinHeight:       least.Height,
		BackgroundColor: hexColor(s.lk.bg),
		StateKey:        "main",
		TitleBarStyle:   titleBarStyle(runtime.GOOS),
		Hidden:          hidden,
		AlwaysOnTop:     s.startOnTop(),
		Content:         ui.View(s.view),
	}))
	fitOnScreen(s.win)
	s.start()
	// The place the system ended MixMusic at comes back, before the first
	// start's page, which a new install shows instead.
	s.keepPlace()
	s.useMenuBar()
	s.watchMemory()
	s.useKeypad()
	s.usePlugins()
	s.offerCrashReport()
	s.captureFromEnv()
	return s.win
}

// fitOnScreen moves the window into the work area of its display, as the
// place it had at the last run, which comes back, may leave its title bar
// out of reach there.
func fitOnScreen(w *mygo.Window) {
	if w.IsMaximized() || w.IsFullScreen() {
		return
	}
	b := w.Bounds()
	if r := fitIn(b, mygo.Screen.DisplayMatching(b).WorkArea); r != b {
		w.SetBounds(r)
	}
}

// fitIn returns the bounds r of a window within work, the work area of its
// display, where r is taller or wider than work or starts above it: as on
// a screen smaller than the window, its title bar is out of reach then.
// Other bounds stay as they are.
func fitIn(r, work mygo.Rectangle) mygo.Rectangle {
	if work.Width <= 0 || work.Height <= 0 || r.Y >= work.Y && r.Width <= work.Width && r.Height <= work.Height {
		return r
	}
	r.Width, r.Height = min(r.Width, work.Width), min(r.Height, work.Height)
	r.X = min(max(r.X, work.X), work.X+work.Width-r.Width)
	r.Y = min(max(r.Y, work.Y), work.Y+work.Height-r.Height)
	return r
}

// titleBarStyle is the main window's title bar on goos: hidden on macOS
// and Windows, where the page fills the window and the system's buttons sit
// over it (the traffic lights; minimize, maximize and close as Windows 11
// draws them), and the system's own elsewhere, where the desktop decides
// which buttons show.
func titleBarStyle(goos string) mygo.TitleBarStyle {
	if goos == "darwin" || goos == "windows" {
		return mygo.TitleBarHidden
	}
	return mygo.TitleBarDefault
}

// shell is the main window: its state, which belongs to the main thread
// but where its methods say otherwise.
type shell struct {
	a          *app.App
	svc        app.Services
	p          *player.Player
	win        *mygo.Window
	playback   *playbackui.Model // this window's playback signals, made in its view
	stateBound bool

	router *ui.Router
	visits pageHistory
	// phone is the phone's layout, while the window is narrow (#889).
	phone phoneState
	// orient is how a phone's screen may turn (#895).
	orient orientationState
	// set is the settings, as the window's controls change them, and base
	// what refresh read last, which save tells the changes from.
	set, base settings.Settings
	inv       addons.Inventory
	lk        look
	// colorFile is what the app read of the colour file the settings
	// name, and oneMode is set while the look wears a file with one set of
	// colours, which decides light or dark.
	colorFile app.ColorFileStatus
	oneMode   bool
	art       *artworks
	loads     map[string]any
	loadClock uint64
	// Player dwell time and last desktop heap reclamation.
	playerSince, lastRelease time.Time
	playerTrimmed            bool
	playerCancel             func()
	// lyricsProviders is the provider revision the lyrics loads in loads
	// were fetched with; a change drops them so each window asks again.
	lyricsProviders   uint64
	notes             []player.Notice
	actionToasts      []actionToast
	notesRev          *ui.Signal[uint64]
	actionsRev        *ui.Signal[uint64]
	pageRevs          map[string]*ui.Signal[uint64]
	pageRefreshQueued bool
	dialogsRev        *ui.Signal[uint64]
	chromeRev         *ui.Signal[uint64]
	pageHeadRev       *ui.Signal[uint64]
	groundRoots       []ui.Element
	post              func(func())
	toastPosted       bool
	stop              []func()
	// clearingCovers is set while the covers kept on disk are removed.
	clearingCovers bool
	// peqProblem is why the last headphone profile didn't import, "" when
	// it did.
	peqProblem string
	// pending holds what update ran without a window, which pendingMu
	// guards with win while it's set.
	pendingMu sync.Mutex
	pending   []func()

	// st is what the player does, as the frame shows it, and kept what the
	// downloads hold and do.
	st   player.State
	kept *downloads.Snapshot
	// artURL is the artwork the accent follows, and artColor its colour,
	// once known: the colour Greenroom's and Glasshouse's grounds take
	// too.
	artURL, artColor string
	// artPalette is the cover's palette once known, artPaletteOK set when
	// it is, and artPaletteKey the artwork and mode it was made for.
	// artPaletteAsk is the artwork and mode being asked for now, which
	// differs from artPaletteKey while a new cover's palette loads: the old
	// palette is not the new cover's until artPaletteKey moves to it.
	artPalette    artwork.Palette
	artPaletteOK  bool
	artPaletteKey string
	artPaletteAsk string
	// The player and lyrics share one cover animation and audio sample per frame.
	backdrop backdropState
	// tint is the colour of the cover the ground takes, as it changes;
	// impact is the track that last burst Anime's speed lines as it
	// started to play, tone Anime's screentone, drawn once for the
	// window's size, and rise how long Mochi's sparkles have risen.
	tint   tint
	impact impact
	tone   tone
	rise   rise
	// lights are Aurora's or Glasshouse's, drawn once for their colours.
	lights groundLights
	// asking is the question a dialog asks before an action, if any.
	asking *question
	// failure is the dialog of the details of a track that couldn't play
	// (playbackerrors.go).
	failure failureView
	// remote is the page of a computer controlled, and the dialog of the
	// code this one shows (remote.go).
	remote remoteView
	// firewall is what the settings know of Windows Firewall
	// (settings_firewall.go).
	firewall firewallView
	// panel is "queue" or "".
	panel string
	// Now Playing opens the queue independently over its lyrics.
	nowQueue    bool
	nowControls playbackEdges
	// lyricsTimingRev changes when a track's lyrics timing or Settings'
	// timing of every song changes, so lyrics views follow it.
	lyricsTimingRev *ui.Signal[uint64]
	// outputDevicesRev changes when the output devices load answers.
	outputDevicesRev *ui.Signal[uint64]
	// darkCancel cancels the scheduled dark mode check.
	darkCancel func()
	// move is how the page coming in moves (motion.go).
	move pageMove
	// mini is what the mini player keeps from frame to frame: its panel,
	// and its window as the panel grows it (minipanel.go).
	mini miniState
	// query is what the search box holds, typed last at queryAt; suggested
	// is what it suggested for suggestedFor.
	query             string
	queryAt           time.Time
	suggested         media.Suggestions
	suggestedFor      string
	searchRun         *interactiveSearch
	roamContext       context.Context
	cancelRoam        context.CancelFunc
	suggestContext    context.Context
	cancelSuggestions context.CancelFunc
	// The folded search button and capture mode can request suggestions
	// before the field is mounted.
	showSuggestions *bool
	// seeking and seekTo are the seek bar while the user drags it, and
	// seekPin its offset as a Draggable, which never moves (pinAcross).
	seeking bool
	seekTo  *ui.Signal[float64]
	seekPin *ui.Signal[ui.Point]
	volume  float64
	// fl is the floating window's lock, in its shell.
	fl floatLock

	// narrow is set while the window is at most narrowWidth wide, which
	// folds the rail; narrowFold is the fold the user gave it there.
	narrow     bool
	narrowFold *bool
	// wordmark is the size of MixMusic's name in the rail (wordmarkSize).
	wordmark wordmarkFit
	// zoom is the zoom the window shows, zoomRoom the largest it has room
	// for, and zoomToast set when the next frame tells of a new zoom.
	zoom, zoomRoom float64
	// pixelScale is how many device pixels a DIP of the window is, the
	// zoom's and the display's, as its last frame painted (notePixels).
	pixelScale float32
	zoomToast  bool
	// zoomIn is macOS's View › Zoom In, and zoomInAccelerator its key
	// (zoomInKey).
	zoomIn            *mygo.MenuItem
	zoomInAccelerator string
	// onTop is whether the main window was kept on top (keepontop.go).
	onTop onTop
	// video is the picture of music videos on the now playing page.
	video videoView
	// moving is the covers that move (movingcover.go).
	moving movingCovers
	// home is Home's own state, as the user arranges it (homeedit.go).
	home homeArrange
	// The pages' own state. local are the home page's own shelves, of the
	// library at localVersion once localBuilt.
	local        []media.Shelf
	localVersion uint64
	localBuilt   bool
	searchPivot  int
	// roamProfile caches the local taste summary and counts until the app's
	// roam profile version changes.
	roamPreviewVersion string
	roamProfileReady   bool
	roamProfileVersion uint64
	roamProfileItems   []app.RoamPreference
	roamProfileTracks  int
	roamProfileArtists int
	roamProfileGenres  int
	roamPrefsOpen      bool
	// shelfScroll keeps horizontal shelves and secondary scroll views for this visit.
	shelfScroll map[string]*ui.ScrollState
	// versions are the versions of the albums the lists showed, and the
	// version each album's page shows (versions.go).
	versions albumVersions
	// artistPivot is the pivot chosen on the page of the artist artistOf.
	artistPivot int
	artistOf    string
	searchScope int
	// frameSearchSources is the plugin sources captured once at the start
	// of a frame, so scope indices, labels and result selection all use the
	// same ordered list even if a plugin unregisters a source mid-frame.
	frameSearchSources   []searchSourceInfo
	frameSourcesSet      bool
	frameSourcesRevision uint64
	// searchSort is the order chosen for the search results (searchsort.go).
	searchSort        searchSorting
	searchGroups      searchGroupState
	searchGroupsCache searchGroupsCache
	libraryTab        int
	settingsTab       int
	statsRange        int
	taste             *tasteState
	// statsDay is the day the stats' chart tells of, and statsTable
	// whether its days show as a table too, whose rows keep their place.
	statsDay   dayTip
	statsTable bool
	statsRows  *ui.Set[int]
	// recapPick is the year of the recap on the stats, by its place in
	// the years it lists, the latest first.
	recapPick int
	// welcome is the guide of the first launch (firstrun.go).
	welcome welcomeGuide
	// The command palette, what it searches, and its row chosen;
	// paletteMoved is set in the frame the keys move the choice.
	paletteOpen  bool
	paletteQuery string
	paletteAt    int
	paletteMoved bool
	lyricsView   lyricsState
	// stage is the full-screen lyrics' (lyricsstage.go).
	stage stageState
	// pagePath is the path of the page being built.
	pagePath string
	// headTitle is the title the header of the page being built shows,
	// which names a page that shows what it is named by (titleByHead).
	headTitle string
	// shown are the keys of what the page shown and the side panel fetched
	// in the frame before, which a refresh asks again for; showing those
	// of the frame being built, while collecting is set. refreshAt is the
	// page a refresh asked again for, until it ended, and refreshTold is
	// set once one of its answers failed, which a toast told. refreshOff
	// and refreshBusy are what the refresh button showed in the frame:
	// dimmed, or a spinner; refreshTip its tooltip, of the keys
	// refreshTipOf.
	shown, showing           map[string]bool
	used                     map[string]bool
	collecting               bool
	collectGen, shownGen     uint64
	inWindowBuild            bool
	refreshAt                string
	refreshTold              bool
	refreshOff, refreshBusy  bool
	refreshTip, refreshTipOf string
	refreshRev               *ui.Signal[uint64]
	outputSlot               outputSlot
	volumeRest               *ui.Signal[float32]
	pageScrolls              map[string]*ui.ScrollState
	pluginsRev               *ui.Signal[uint64]
	panelOpenSig             *ui.Signal[bool]
	searchFocused            *ui.Signal[bool]
	suggestRev               *ui.Signal[uint64]
	// freshTimer wakes the window when what keepFresh keeps is due again.
	freshTimer *time.Timer
	// pull is a pull of the page shown down past its top, which refreshes
	// it once let go (pullrefresh.go).
	pull pullState
	// capScroll scrolls the pages in capture mode, nil otherwise.
	capScroll *ui.ScrollState
	// here is what the top bar and the rows pinned under it know of the
	// page shown: where it scrolled, and its head.
	here shownPage
	// back holds a pending scroll restoration after navigation or restart.
	back *backTo
	// Dialogs, and their subjects; naming asks for a name, as a new mix's.
	// dialogScrolls are where the bodies of the dialogs shown are
	// scrolled, by their keys.
	dialogScrolls                       map[string]*dialogScroll
	naming                              *namePrompt
	renaming, deleting, clearingHistory bool
	renameTo, renameID                  string
	deleteID, deleteTitle               string
	// covering changes the cover of a mix (mixcover.go).
	covering mixCovering
	// lyricPick is the lines of lyrics being chosen to share (lyricsshare.go).
	lyricPick lyricsPick
	// lyricsChoice is the per-track lyrics source, confirmation and timing
	// dialog (lyricschoice.go).
	lyricsChoice lyricsChoiceView
	// spotifyLiked are the liked songs on Spotify the library shows: the
	// first page, of answer spotifyLikedAt of spotifyLikedOf, then those
	// loaded past it, while loadingMore.
	spotifyLiked   []media.Track
	spotifyLikedOf *loaded[app.TrackPage]
	spotifyLikedAt int
	loadingMore    bool
	// keeping holds the pages whose saving or following waits for the
	// service, by their keys.
	keeping map[string]bool
	// drafts are the texts of the settings' inputs, by key; the Last.fm
	// sign-in's fields; and the service whose sign-in waits.
	drafts                  map[string]*draft
	lastfmKey, lastfmSecret string
	// The Navidrome connection's fields.
	navidromeServer, navidromeUser, navidromePassword string
	// The Jellyfin connection's fields.
	jellyfinServer, jellyfinToken string
	nas                           nasBrowser
	nasScanCancel                 context.CancelFunc
	nasScanToken                  *int
	nasResults                    nasSearchResults
	libraryLikes                  libraryLikes
	likedRequests                 map[string]*likedRequest
	likedAction                   *likedAction
	pluginSourceRevision          uint64
	pluginLikeBusy                bool
	localLikesBusy                bool
	pluginQR                      *pluginQRDialog
	providerForm                  string
	signingIn                     string
	// llmCustom is Translate with's Custom, chosen while its server is
	// yet to be typed.
	llmCustom bool
	// youtubeCookies is the YouTube Music sign-in with a browser's cookies:
	// the browsers to import from, their names, which the search of the
	// settings finds the sign-in by too, the one chosen and its profile, the
	// header pasted, and why the last try failed; youtubePick asks for the
	// account and channel of the session it signed in with.
	youtubeCookies struct {
		browsers         []app.YouTubeBrowser
		names            []string
		words            string
		browser, profile string
		pasted, problem  string
	}
	// youtubeBrowser is the YouTube Music sign-in through a browser of the
	// user's, with a profile of its own (accounts_browser.go).
	youtubeBrowser youtubeBrowserSignIn
	youtubePick    bool
	// wells are the colour wells' colours, by key; tools are how the user
	// sorted and searched the lists of tracks, by key.
	wells map[string]*colorWell
	tools map[string]*trackTool
	// moves is what the keys moved last in a mix (mixorder.go).
	moves rowMoves
	// picks are the tracks selected in a track list, which the bar above
	// the player bar acts on (trackselect.go).
	picks        trackPicks
	pendingPicks *savedPicks
	// exports is whether the tracks selected have any to export
	// (export.go).
	exports exportMemo
	// cardLooks are the looks of the themes' cards in Settings, by theme,
	// made for the themes cardThemes in the layout design cardLayout.
	cardLooks  map[string]*look
	cardThemes []addons.Theme
	cardLayout settings.Layout
	// lowLayoutChoices are the layout designs' choices in Tiles' words.
	lowLayoutChoices []choice
	// find is the search of the settings.
	find settingsFind

	// plugins runs the app's plugins, for the main window; nil in others.
	plugins *plugins.Host
	// mountedViews are the plugins' views the window mounted, seenViews
	// those the frame showed; pluginInputs the texts of their inputs,
	// canvasSizes the sizes their canvases drew at, cssColors the colours
	// they drew in, and svgs their icons.
	mountedViews, seenViews map[*plugins.View]bool
	pluginInputs            map[string]*string
	canvasSizes             map[*plugins.Canvas][2]float32
	cssColors               map[string]style.Color
	svgs                    map[string]*ui.SVG
	// licenseOpen is the license shown, and licensesShown whether a phone,
	// which folds their list into a row, shows it.
	licenseOpen   int
	licensesShown bool
	// trackInfo is the dialog of a track's Track info (trackinfo.go).
	trackInfo trackInfoView
	comments  *commentView
	inspector audioInspector
	// nowQuality is when the now playing page started, and last asked
	// for, what the track playing's audio is (nowquality.go).
	nowQuality nowQualityView
	// tagDialogs edit the tags of the music on this computer
	// (localtags.go).
	tagDialogs tagDialogs
	// copies is the dialog of a song's copies (copies.go).
	copies copiesView
	// installing is set while yt-dlp installs, which installDone of
	// installTotal bytes came of.
	installing                bool
	installDone, installTotal int64
	// resetting asks to reset the settings; recording is the command whose
	// shortcut the user presses the keys of, recordingFocused whether its
	// button had the focus in the last frame.
	resetting bool
	// importing asks before importing the backup at importPath.
	importing  bool
	importPath string
	// syncBusy tells that Settings › General checks or starts the sync
	// through GitHub, and syncMerge asks, in its group, before a first
	// sync merges with a repository that holds another computer's data.
	syncBusy         bool
	syncProvider     int
	syncMerge        *syncQuestion
	recording        string
	recordingFocused bool
	// plainKeys are the commands' keys without modifiers that a focused
	// control takes, as the frame's runShortcuts found them;
	// themeCommands choose the themes, made once for the add-ons.
	plainKeys              []plainKey
	themeCommands          []command
	keyCommands, styleKeys []command
	// offer is the new version the window offers, until the user answers;
	// updating is set while it downloads, updated once it is installed.
	offer                   *app.Release
	updating                bool
	updateDone, updateTotal int64
	updated                 string
	// The add-on installing, and the plugin whose install the user
	// confirms.
	installingAddon  string
	pluginToInstall  addons.Entry
	pluginSource     string
	confirmingPlugin bool
	pluginConfirm    *ui.Signal[bool]
	pluginPending    *ui.Signal[addons.Entry]
	pluginSourceSig  *ui.Signal[string]
	registryBusy     bool
	// The downloads: what the pages miss of their collections, the
	// collection the downloads page shows, the tracks it lists, and the
	// move of their folder under way, which moveDone of moveTotal bytes
	// came of.
	missingMemos        map[string]missingMemo
	syncMemos           map[string]syncMemo // the pages their downloads took the tracks of last
	downloadsOf         string
	downloadsList       downloadsView
	movingDownloads     bool
	moveDone, moveTotal int64

	// podcasts is what the podcasts' pages keep between frames.
	podcasts podcastPages

	// computer is what Library › On this computer keeps between frames.
	computer computerPage

	// main is set in the main window, which alone tells of settings.json.
	// file is settings.json as refresh read it last, toldFile the last of
	// its notices the window told or let go, and fileNotice the one the
	// next frame tells.
	main       bool
	file       app.SettingsFile
	toldFile   int
	fileNotice *app.FileNotice
}

func (s *shell) bumpLyricsTiming() {
	if s.lyricsTimingRev != nil {
		s.lyricsTimingRev.Set(s.lyricsTimingRev.Peek() + 1)
	}
}

func (s *shell) lyricsProviderChanged() {
	if s.post != nil {
		s.post(s.refreshPageNow)
		return
	}
	s.refreshPageNow()
}

func (s *shell) watchLyricsTiming() {
	if s.lyricsTimingRev != nil {
		s.lyricsTimingRev.Get()
	}
}

func newShell(a *app.App, p *player.Player) *shell {
	s := &shell{a: a, svc: a.Services(), p: p, router: ui.NewRouter("/"), loads: map[string]any{}, drafts: map[string]*draft{}, shelfScroll: map[string]*ui.ScrollState{}, seekPin: ui.NewSignal(ui.Point{}), seekTo: ui.NewSignal(float64(0)), statsRows: ui.NewSet[int](), notesRev: ui.NewSignal(uint64(0)), actionsRev: ui.NewSignal(uint64(0)), pageRevs: map[string]*ui.Signal[uint64]{}, dialogsRev: ui.NewSignal(uint64(0)), chromeRev: ui.NewSignal(uint64(0)), pageHeadRev: ui.NewSignal(uint64(0)), refreshRev: ui.NewSignal(uint64(0)), pluginsRev: ui.NewSignal(uint64(0)), searchFocused: ui.NewSignal(false), suggestRev: ui.NewSignal(uint64(0)),
		wells: map[string]*colorWell{}, pageScrolls: map[string]*ui.ScrollState{}, tools: map[string]*trackTool{}, keeping: map[string]bool{}, licenseOpen: -1,
		mountedViews: map[*plugins.View]bool{}, seenViews: map[*plugins.View]bool{}, pluginInputs: map[string]*string{},
		canvasSizes: map[*plugins.Canvas][2]float32{}, cssColors: map[string]style.Color{}, svgs: map[string]*ui.SVG{},
		dialogScrolls: map[string]*dialogScroll{}, shown: map[string]bool{}, showing: map[string]bool{}, used: map[string]bool{}, missingMemos: map[string]missingMemo{}}
	s.lyricsTimingRev = ui.NewSignal(uint64(0))
	s.move.moveRev = ui.NewSignal(0)
	s.fl.lockedSig = ui.NewSignal(s.set.FloatLocked)
	s.fl.hoverSig = ui.NewSignal(s.fl.hover)
	s.fl.overSig = ui.NewSignal(s.fl.overButton)
	s.nowControls.vis = ui.NewSignal(false)
	s.outputDevicesRev = ui.NewSignal(uint64(0))
	s.stop = append(s.stop, a.OnLyricsOffset(s.bumpLyricsTiming), a.OnLyricsProvider(s.lyricsProviderChanged))
	// Pages fade, whichever they are: how deep a page is, the app says
	// (pageEntry), not the shape of its path.
	s.router.Transition = ui.PageFade
	s.router.BeforeNavigate = s.beforeNavigate
	// The covers the downloads keep show without the network, as those of
	// the music on this computer do.
	s.art = newArtworks(s.postUI, keptArt{s.localArt, s.svc.System.Artwork()})
	s.stop = append(s.stop, s.followCast(), s.followRemote())
	s.syncRemoteCode()
	s.kept = s.svc.Downloads.Snapshot()
	s.refresh()
	if a.RoamLearning() {
		s.p.SetLearning(true)
	}
	// The side panel the user left.
	s.panel = shownPanel(s.set.Panel)
	// What became of settings.json before the window opened, as the tray
	// opens it again, it doesn't tell.
	s.toldFile = s.file.Seq
	return s
}

// shownPanel is the side panel shown for the setting panel: "" for none.
func shownPanel(panel string) string {
	if panel != "queue" {
		return ""
	}
	return panel
}

// start follows the player and the app, until the window closes, and
// shows the player's notices and the pages that deep links ask for, and
// takes MixMusic's global keys as the user records keys. The colours the
// settings' wells hold back are saved as the window closes, and as
// MixMusic quits, as Windows ending the session doesn't close it.
func (s *shell) start() {
	s.follow(
		s.p.Notices(func(n player.Notice) { s.updateNoPage(func() { s.pushNote(n) }) }),
		s.a.OnNavigate(func(target string) { s.update(func() { s.open(target) }) }),
		s.followRemote(),
		s.followOutput(),
		s.a.OnGlobalShortcut(s.globalPress),
		s.a.OnFlush(s.keepColors),
		s.keepColors,
		// No frame comes while the window is hidden, as in the tray, or
		// minimized, to stop the picture of a music video.
		s.win.OnHide(func() { s.update(s.idleWindow) }),
		s.win.OnMinimize(func() { s.update(s.idleWindow) }),
		// Music files dropped on the window play.
		s.win.OnFileDrop(s.dropFiles),
		s.closeVideo,
		s.stopRoamRequest,
	)
}

// follow redraws the window as the player, the app and the computer's
// appearance change, until it closes, and runs stop then too.
func (s *shell) follow(stop ...func()) {
	s.stop = append(s.stop,
		s.a.Watch(func() { s.update(s.refresh) }),
		s.followLyricsTiming(),
		s.svc.Downloads.Watch(func() { s.win.Invalidate() }),
		s.svc.LocalFiles.Watch(func() { s.win.Invalidate() }),
		s.svc.Downloads.OnNetwork(func(online bool) { s.update(func() { s.followNetwork(online) }) }),
		mygo.Theme.OnUpdated(func() { s.update(s.restyle) }),
	)
	s.stop = append(s.stop, stop...)
	s.win.OnClosed(func() {
		if s.moving.sweep != nil {
			s.moving.sweep.Stop()
		}
		s.moving.closed = true
		s.inspector.stop()
		s.cancelPluginQR()
		s.closeComments()
		s.pruneLikedRequests(true)
		for _, load := range s.loads {
			if read, ok := load.(*playlistRead); ok && read.cancel != nil {
				read.cancel()
			}
		}
		s.closePlayback()
		if s.move.leaveCancel != nil {
			s.move.leaveCancel()
		}
		if s.playerCancel != nil {
			s.playerCancel()
		}
		for _, fn := range s.stop {
			fn()
		}
	})
}

// update runs fn on the main thread, then redraws. Until the shell has its
// window, which its first frame comes before, fn waits for it; without
// one, as in tests, for drain.
func (s *shell) update(fn func()) { s.updateWith(fn, func() bool { return true }) }

// updateNoPage is update for a change no page shows, which doesn't remake
// the page shown.
func (s *shell) updateNoPage(fn func()) { s.updateWith(fn, func() bool { return false }) }

// updateLoad is update for a fetch's answer, which remakes the page only
// when the page shows what it fetched.
func (s *shell) updateLoad(fn func(), key string) {
	s.updateWith(fn, func() bool {
		return strings.HasPrefix(key, "clip:") || s.used[key] || s.shown[key] || s.showing[key]
	})
}

func (s *shell) updateWith(fn func(), page func() bool) {
	wrapped := func() {
		fn()
		if page() {
			s.refreshPageView()
		}
		s.refreshDialogs()
		s.syncRefreshState()
		if s.suggestRev != nil {
			s.suggestRev.Set(s.suggestRev.Peek() + 1)
		}
	}
	s.postUI(wrapped)
}

// postUI dispatches changes with their own reactive dependencies without
// invalidating the whole page, dialogs and suggestions.
func (s *shell) postUI(wrapped func()) {
	s.pendingMu.Lock()
	win := s.win
	if win == nil {
		s.pending = append(s.pending, wrapped)
	}
	s.pendingMu.Unlock()
	if win != nil {
		win.Update(wrapped)
	}
}

// attach gives the shell its window, which runs what update kept for it.
func (s *shell) attach(win *mygo.Window) {
	s.pendingMu.Lock()
	s.win = win
	fns := s.pending
	s.pending = nil
	s.pendingMu.Unlock()
	for _, fn := range fns {
		win.Update(fn)
	}
}

// drain runs what update kept without a window.
func (s *shell) drain() {
	s.pendingMu.Lock()
	fns := s.pending
	s.pending = nil
	s.pendingMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// refresh reads the settings and the add-ons again, and the look they make.
// It asks for the accounts again too, which show as they were until the
// answer comes: forgotten, they read as signed out meanwhile, and Spotify
// blinked out of the pages each time the app told of a change (#50).
func (s *shell) refresh() {
	// Before the first, base is the zero value, whose theme no settings
	// read have.
	old, first := s.set, s.base.Theme == ""
	s.set = s.svc.Preferences.Get()
	s.inv = s.svc.Addons.List()
	s.syncPlugins()
	s.set = s.a.PluginSources().WithProviders(s.set)
	// A copy of its own, as the controls change s.set's maps and slices.
	s.base = s.set.Clean()
	s.colorFile = s.svc.Preferences.ColorFile()
	s.file = s.svc.Preferences.File()
	if !first {
		s.followSettings(old)
	}
	if !s.sourceOn(media.SourceNAS) {
		s.stopNASRequests()
	}
	if s.main && s.file.Seq > s.toldFile {
		s.toldFile = s.file.Seq
		n := s.file.Notice
		s.fileNotice = &n
	}
	// A command to choose each theme, which the frames list.
	s.themeCommands = s.themeCommands[:0]
	for _, t := range s.inv.Themes {
		id := t.ID
		s.themeCommands = append(s.themeCommands, command{"theme." + id, locales.CmdThemeTitle(t.Name), "", "themes", func() { s.chooseTheme(id) }})
	}
	s.refetch("accounts")
	if s.offer == nil {
		s.offer = s.svc.System.UpdateOffer()
	}
	s.restyle()
}

// restyle makes the look again, of the settings, the colour file, the
// computer's appearance and the artwork playing. The windows' own parts,
// as the title bar and its buttons, take the theme's light or dark: the
// computer's while the theme follows it, which it reads then. A colour
// file with one set of colours, as pywal's, decides light or dark instead,
// and while the theme follows the computer, the theme of the file's mode
// shows. The appearance is set straight to the file's mode then, never to
// the computer's first, which would make the title bar flicker.
func (s *shell) restyle() {
	s.restyleAt(time.Now())
}

func (s *shell) restyleAt(now time.Time) {
	var file colorfile.Colors
	if s.set.ColorSource != settings.ColorsTheme {
		file = s.colorFile.Colors
	}
	dark, one := fileMode(file)
	s.oneMode = one
	follow := s.set.FollowSystem && !s.set.ScheduleDarkMode && !one
	switch {
	case s.set.ScheduleDarkMode:
		dark = s.set.ScheduledDark(now.Local())
	case !one:
		if follow {
			setAppearance(mygo.ThemeSystem)
		}
		dark = isDark()
	}
	s.lk = newLook(s.set, s.inv.Themes, dark, s.artColor, file)
	switch {
	case follow:
	case s.lk.dark:
		setAppearance(mygo.ThemeDark)
	default:
		setAppearance(mygo.ThemeLight)
	}
	s.art.phosphor = s.lk.fx.phosphor
	s.plugins.SetTheme(pluginTheme(&s.lk))
	// The look made again keeps the phone's measures, and a phone's
	// status bar draws its icons to read on the theme's ground.
	s.phoneLook(s.phone.on)
	if onPhone {
		setBarStyle(barStyleOf(s.lk.dark || s.phone.sheet))
	}
	s.refreshChrome()
	s.repaintGrounds()
}

// artColorRetry is how long the accent waits to ask for the colour of
// artwork that couldn't load again; tests shorten it.
var artColorRetry = 10 * time.Second

// followArtwork takes the accent from the artwork of what plays, as the
// settings ask, or the theme's ground does: once a track with other
// artwork starts, it asks for the artwork's colour, beside the main
// thread, and again a while after it couldn't.
func (s *shell) followArtwork() {
	url := ""
	if cur, ok := s.st.Current(); ok {
		url = artworkURL(cur.Track.Artwork, 120)
	}
	key := paletteKey(url, s.lk.dark)
	switch {
	case url == "":
		s.artURL = ""
		s.artPaletteAsk = ""
		if s.artColor != "" || s.artPaletteOK {
			s.artColor = ""
			s.artPalette, s.artPaletteOK, s.artPaletteKey = artwork.Palette{}, false, ""
			s.restyle()
		}
		return
	case !s.wantsArtworkPalette(), key == s.artPaletteAsk && s.artURL == url:
		return
	}
	s.artURL, s.artPaletteAsk = url, key
	dark := s.lk.dark
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		pal, err := s.svc.System.ArtworkPalette(ctx, url, dark)
		s.update(func() {
			if s.artPaletteAsk != key {
				return // another track's meanwhile
			}
			color := ""
			if err != nil {
				time.AfterFunc(artColorWait(err), func() {
					s.update(func() {
						if s.artPaletteAsk == key {
							s.artURL, s.artPaletteAsk = "", "" // the next frame asks again
						}
					})
				})
			} else {
				color = artwork.Hex(pal.Accent)
				// The palette becomes the new cover's only now: until here
				// the previous cover's palette stays under its own key.
				s.artPalette, s.artPaletteOK, s.artPaletteKey = pal, true, key
			}
			if color != s.artColor {
				s.artColor = color
				s.restyle()
			}
		})
	}()
}

// paletteKey names a palette by its artwork address and the interface's
// mode.
func paletteKey(url string, dark bool) string {
	if dark {
		return url + "|dark"
	}
	return url + "|light"
}

// wantsArtworkPalette reports whether the cover's palette is used now: by
// the accent, a theme's ground, or the now playing page's backdrop.
func (s *shell) wantsArtworkPalette() bool {
	return s.set.DynamicAccent || s.lk.fx.wash || s.lk.fx.cover ||
		(s.set.CoverBackdrop && ui.Untrack(s.router.Path) == "/now-playing")
}

// question is what a dialog asks before an action: run does it, and
// cancel, if set, runs when the user turns it down.
type question struct {
	title, message, ok string
	run, cancel        func()
}

// ask has a dialog ask the user before run does what it says.
func (s *shell) ask(title, message, ok string, run func()) {
	s.asking = &question{title: title, message: message, ok: ok, run: run}
	s.refreshDialogs()
}

// questionDialog shows the question asked, if any.
func (s *shell) questionDialog() {
	q := s.asking
	if q == nil {
		return
	}
	open := ui.NewSignal(true)
	s.confirm("question", open, q.title, q.message, q.ok, func() {
		if s.asking == q {
			s.asking = nil
			q.run()
		}
	})
	ui.Watch(open.Get, func(on, prev bool) {
		if on || !prev || s.asking != q {
			return
		}
		s.asking = nil
		if q.cancel != nil {
			q.cancel()
		}
	})
}

// namePrompt asks for a name, as a new mix's: what the dialog says, the
// name so far, and what is done with it once confirmed.
type namePrompt struct {
	title, label, value, confirm string
	done                         func(name string)
}

// promptName asks for a name, starting from value, and runs done with it
// once the user confirms it.
func (s *shell) promptName(title, label, value, confirm string, done func(name string)) {
	s.naming = &namePrompt{title: title, label: label, value: value, confirm: confirm, done: done}
	s.refreshDialogs()
}

// promptDialog shows the name asked for, if any.
func (s *shell) promptDialog() {
	p := s.naming
	if p == nil {
		return
	}
	open := ui.NewSignal(true)
	value := ui.NewSignal(p.value)
	submit := func() {
		name := strings.TrimSpace(value.Peek())
		if name == "" {
			return
		}
		s.naming = nil
		p.value = name
		p.done(name)
	}
	s.dialog(open, dialogOptions{key: "prompt", title: s.lk.words(p.title)}, func() {
		input := ui.TextInput(value)
		input.OnSubmit(submit)
		keyboard(input, fieldName).Key("prompt").AutoFocus().Label(p.label).Style(style.Width(360))
		if s.phone.on {
			input.Style(style.Width(style.Fill), style.MinHeight(44))
		}
	}, func() {
		s.dialogButton("prompt-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
			open.Set(false)
			s.naming = nil
		})
		ok := s.dialogButton("prompt-ok", p.confirm, true).Disabled(func() bool {
			return strings.TrimSpace(value.Get()) == ""
		})
		ok.OnClick(func() {
			open.Set(false)
			submit()
		})
	})
	ui.Watch(open.Get, func(on, prev bool) {
		if !on && prev && s.naming == p {
			s.naming = nil
		}
	})
}

// offerCrashReport asks, when MixMusic crashed the time before, to report
// it on GitHub; either way, it doesn't ask again.
func (s *shell) offerCrashReport() {
	report := s.svc.System.LastCrash()
	if report == "" {
		return
	}
	s.asking = &question{
		title:   locales.NativeCrashTitle(),
		message: locales.NativeCrashMessage(report),
		ok:      locales.NativeCrashReport(),
		run: func() {
			s.svc.System.DismissCrash()
			go func() {
				_ = s.svc.System.OpenExternal(s.svc.System.ReportURL(context.Background()))
				_ = s.svc.System.OpenLogsFolder()
			}()
		},
		cancel: s.svc.System.DismissCrash,
	}
	s.refreshDialogs()
}

// isDark reports whether the computer is in dark mode. It asks MyGo's main
// loop, which tests don't run.
var isDark = func() bool { return mygo.Theme.IsDark() }

// setAppearance gives the windows' own parts, their title bars and the
// system's menus, a light or dark appearance, or the computer's. Once set,
// isDark tells it.
var setAppearance = func(source mygo.ThemeSource) {
	if mygo.Theme.Source() != source {
		mygo.Theme.SetSource(source)
	}
}

// copyText puts text on the computer's clipboard. It asks MyGo's main
// loop, which tests don't run.
var copyText = func(text string) { mygo.Clipboard.WriteText(text) }

// navigate shows the page at path.
func (s *shell) navigate(path string) {
	if s.phone.on && (path == "/now-playing" || path == "/lyrics") {
		s.openNowSheet()
		if path == "/lyrics" {
			s.phone.pages.pageSignal().Set(sheetLyrics)
		}
		return
	}
	// Pushing the current location produces no route change to dismiss the sheets.
	if s.phone.on && path == s.router.Location() {
		s.closePhoneSheets()
		return
	}
	s.router.Push(path)
}

// Legacy lyrics links open Now Playing. A search fills the search box too.
func (s *shell) open(target string) {
	if target == "/lyrics" && !s.phone.on {
		if s.router.Path() != "/now-playing" {
			s.navigate("/now-playing")
		}
		return
	}
	s.navigate(target)
	// A link to the current search has no navigation event. It still
	// replaces any draft in the field with the submitted query.
	if target == s.router.Location() && s.router.Path() == "/search" {
		s.setSearchQuery(s.router.Query("q"))
	}
}

// loaded is what a page shows that comes from the network.
type loaded[T any] struct {
	readySig *ui.Signal[int]
	used     uint64
	pending  bool
	value    T
	err      error
	done     bool
	// again has fetch ask once more; asks counts the times it asked, and
	// answers the answers it took.
	again   bool
	asks    int
	answers int
	// refreshing is set from the user's refresh until its answer comes.
	refreshing bool
	// quiet is set from freshen until its answer comes, which keeps what
	// fetch got if it fails, without a word. at is when fetch took its last
	// answer, and askedAt when it last asked, by the wall's clock.
	quiet       bool
	at, askedAt time.Time
	start       func()
}

// ready lets a retained child started after page collection follow its own load.
func (l *loaded[T]) ready() bool {
	if l.readySig == nil {
		l.readySig = ui.NewSignal(l.answers)
	}
	l.readySig.Get()
	return l.done
}

// fetch returns what get gives for key, which it asks for once, beside the
// main thread: until it comes, the result isn't done. Asked to ask again,
// by refetch or a refresh, it keeps what it got until the new answer
// comes, and a refresh that fails keeps it after.
func fetch[T any](s *shell, key string, get func(ctx context.Context) (T, error)) *loaded[T] {
	// A plugin registering or releasing a lyrics provider changes which
	// source answers a track. Drop each window's lyrics, candidates and
	// derived text before serving any of them again.
	if strings.HasPrefix(key, "lyrics:") || strings.HasPrefix(key, "lyrics-candidates:") {
		if rev := s.a.LyricsProviderRevision(); rev != s.lyricsProviders {
			s.lyricsProviders = rev
			for k := range s.loads {
				kind, _, _ := strings.Cut(k, ":")
				switch kind {
				case "lyrics", "lyrics-candidates", "lyrics-translation", "lyrics-romaji", "lyrics-romanized":
					delete(s.loads, k)
				}
			}
		}
	}
	// What the page shown fetches, a refresh asks again for. The accounts
	// follow the app's changes (refresh): no page refreshes them.
	if s.collecting {
		s.used[key] = true
		if key != "accounts" && key != "nas-index" && key != "nas-account" {
			s.showing[key] = true
		}
	}
	l, ok := s.loads[key].(*loaded[T])
	if !ok {
		l = &loaded[T]{}
		s.loads[key] = l
	}
	s.loadClock++
	l.used = s.loadClock
	l.start = func() {
		l.asks++
		l.askedAt = time.Now().Round(0)
		ask, refreshing, quiet := l.asks, l.refreshing, l.quiet
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			v, err := get(ctx)
			changed := true
			done := func(fn func()) {
				s.updateWith(fn, func() bool {
					// A refreshed answer that same as the last tells no page to remake.
					if !changed {
						return false
					}
					return strings.HasPrefix(key, "clip:") || s.used[key] || s.shown[key] || s.showing[key]
				})
			}
			if key == outputDevicesKey {
				done = s.updateNoPage
			}
			done(func() {
				// Ignore answers superseded by another ask or an invalidation.
				if l.asks != ask || s.loads[key] != l {
					return
				}
				l.pending = false
				if prefix, limit := queryBudget(key); limit > 0 {
					defer s.pruneQueries(prefix, limit)
				}
				l.refreshing, l.quiet = false, false
				if (refreshing || quiet) && err != nil && l.done && l.err == nil {
					// Unless the page forgot it meanwhile, as after signing in.
					if cur, _ := s.loads[key].(*loaded[T]); cur == l && refreshing {
						s.refreshFailed(err)
					}
					return
				}
				if trackID, isLyrics := strings.CutPrefix(key, "lyrics:"); isLyrics && l.done && err == nil {
					s.updateTrackLyricsExtras(trackID, l.value, v)
				}
				if l.done && err == nil && l.err == nil && reflect.DeepEqual(l.value, v) {
					changed = false
				}
				l.value, l.err, l.done = v, err, true
				l.at = time.Now().Round(0)
				l.answers++
				if key == "accounts" && changed && s.lyricsView.frameSeeded {
					s.keepMenuLists()
				}
				if l.readySig != nil {
					l.readySig.Set(l.answers)
				}
				if key == outputDevicesKey {
					if s.outputDevicesRev != nil {
						s.outputDevicesRev.Set(s.outputDevicesRev.Peek() + 1)
					}
					// Only the settings pages that show the output device's row need
					// remaking: a fetch finishing elsewhere must not close a popup.
					if s.pagePath == "/settings" || s.pagePath == "/settings/audio" {
						s.refreshPageView()
					}
				}
			})
		}()
	}
	if ok && !l.again {
		return l
	}
	l.pending = true
	l.again = false
	l.start()
	return l
}

// forget drops what fetch got for key, so that the page asks again.
func (s *shell) forget(key string) {
	delete(s.loads, key)
	if s.shown[key] || s.showing[key] || strings.HasPrefix(key, "clip:") {
		s.refreshPageView()
	}
}

// refetch has fetch ask again for key, while the page goes on showing what
// it got: forgotten, it would show nothing, or what a zero value means,
// until the answer comes.
func (s *shell) refetch(key string) {
	if l, ok := s.loads[key].(interface{ askAgain() }); ok {
		l.askAgain()
	}
	if key == outputDevicesKey {
		s.outputDevices()
	}
	s.refreshPageView()
}

func (l *loaded[T]) askAgain() { l.again = true }

func hexColor(c style.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
