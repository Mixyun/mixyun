// Package app wires MixMusic together: the services its windows call, the
// player, and its place on the desktop: windows, the tray, media keys and
// notifications.
package app

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/clips"
	"github.com/fzn0x/mixmusic/internal/diag"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/gitsync"
	"github.com/fzn0x/mixmusic/internal/jellyfin"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/internal/romaji"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/subsonic"
	"github.com/fzn0x/mixmusic/internal/taskbar"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/lyrics"
)

// artworkLimit bounds the artwork kept on disk, in bytes.
const artworkLimit = 256 << 20

// streamScheme is the scheme of the addresses of the audio PrepareStream
// finds, which the audio engine opens, and of the picture of music videos,
// which their page fetches.
const streamScheme = "stream"

// Options configure the app.
type Options struct {
	// DataDir keeps the user's settings, library and add-ons.
	DataDir string
	// CacheDir keeps what can be fetched again: audio, yt-dlp's cache.
	CacheDir string
	// DownloadsDir keeps the downloads, unless the user chose another
	// folder: DataDir's downloads when it's empty.
	DownloadsDir string
	// WatchMusic, when set, watches a folder of music for changes in place
	// of the system, from the first scan on, not only once the app started:
	// tests set it.
	WatchMusic localfiles.WatchFolder
	// Builtin holds the add-ons MixMusic ships with.
	Builtin fs.FS
	// TrayIcon is the PNG of the tray icon.
	TrayIcon []byte
	// Version is the app's version, for LRCLIB's user agent.
	Version string
	// LogsDir holds the log and the crash reports.
	LogsDir string
	// LastCrash is the crash report of the run before, when it crashed.
	LastCrash string
	// Interface opens the main window, hidden when asked, and Mini the
	// mini player: windows drawn by cmd/mixyun.
	Interface func(a *App, hidden bool) *mygo.Window
	Mini      func(a *App) *mygo.Window
	// TaskbarPlayer opens the player that the cover of the taskbar's
	// lyrics expands, above the taskbar, which closes as it loses the
	// keyboard (Windows).
	TaskbarPlayer func(a *App) *mygo.Window
	// Float opens the floating lyrics, a window without a background
	// over the others.
	Float func(a *App) *mygo.Window
	// Notch opens the player around the notch of a MacBook's screen, or
	// returns nil where no screen has a camera housing (#46).
	Notch func(a *App) *mygo.Window
	// Hotkeys registers the user's global shortcuts: mygo.GlobalShortcut
	// when nil, once the app is ready.
	Hotkeys Hotkeys
	// SecretKeeper keeps every secret in place of the system's credential
	// store when set: tests fake it to keep off the real keychain. The
	// keepers below override it for one secret.
	SecretKeeper SecretKeeper
	// SyncRemote makes the repository the sync goes through, GitHub's
	// when nil, and SyncKeeper keeps its token, the credential store when
	// nil: tests fake them.
	SyncRemote func(owner, name, token string) gitsync.Remote
	SyncKeeper SecretKeeper
	// NASSecretKeeper keeps the NAS password and certificate pin in place
	// of the credential store when set: tests fake it.
	NASSecretKeeper SecretKeeper
	// JellyfinSecretKeeper keeps the Jellyfin API token in place of the
	// credential store when set: tests fake it.
	JellyfinSecretKeeper SecretKeeper
	// ProblemWait is how long a settings.json with a mistake waits to be
	// told of, a second when zero: tests shorten it, at once when
	// negative.
	ProblemWait time.Duration
	// RomajiURL is where the dictionary of the readings of kanji, which
	// romaji downloads, comes from: romaji.DictionaryURL when empty. Tests
	// give their own.
	RomajiURL string
	// QQMusicBaseURL and QQMusicQRBaseURL override QQ Music's gateway and QR
	// login endpoints: tests set them to a local test server.
	QQMusicBaseURL   string
	QQMusicQRBaseURL string
	// Clips finds the clips of the albums' moving covers: none while it's
	// nil, as until a source of them is chosen (#569).
	Clips ClipSource
	// AddonsHTTP fetches the marketplace registry and add-ons in place of
	// the default HTTPS client: tests set it for an isolated mock server.
	AddonsHTTP *http.Client
	// CastBrowse, when set, finds the cast devices on the network in place
	// of mDNS: tests set it.
	CastBrowse func(ctx context.Context) ([]cast.Device, error)
	// Browsers, when set, finds the browsers that sign in to YouTube Music,
	// and signs in with one, in place of those installed: tests set it
	// (youtube_browser.go).
	Browsers *BrowserSignIn
	// Remote, when set, has remote control find the other computers,
	// listen and keep its key in place of the network and the credential
	// store: tests set it (remote.go).
	Remote *RemoteOptions
	// PhoneMusic, when set, has the app read its music as a phone does,
	// from the folder it names: tests set it (phonemusic.go).
	PhoneMusic *PhoneMusicOptions
	// Firewall, when set, reads and changes the firewall in place of
	// Windows Defender Firewall; one with no Check is none: tests set it
	// (firewall.go).
	Firewall *Firewall
	// OutputDevices, when set, lists the audio output devices in place of
	// the system: tests set it.
	OutputDevices func() ([]OutputDevice, error)
	// Controls, when set, reaches the system's media controls in place of
	// nowplaying.Open on MyGo's main thread: tests, which run no event
	// loop, set it, since macOS's controls would wait for one for ever.
	Controls func(handle func(nowplaying.Request)) (*nowplaying.Controls, error)
	// OverlayListen, when set, opens the listener of the server of overlays
	// in place of net.Listen: tests, which listen on a port the system
	// picks, set it.
	OverlayListen OverlayListen
}

// App is MixMusic.
type App struct {
	opts Options
	// lastCrash is the crash report of the run before, until the user
	// answers about it.
	lastCrash string
	// pluginSources holds the music sources plugins registered at runtime,
	// and the temporary audio handles prepared for them.
	pluginSourcesOnce sync.Once
	pluginSources     *pluginsources.Registry
	// memory records how MixMusic uses its memory while the user asks, in
	// the logs folder (memory.go): made at its first use.
	memory      *diag.MemoryRecorder
	memoryOnce  sync.Once
	performance *diag.Performance

	settings  *store.File[settings.Settings]
	library   *library.Library
	positions *library.Positions
	// sync syncs the data folder through a private GitHub repository.
	sync         *syncer
	youtube      *youtube.Client
	netease      *netease.Client
	neteaseStore jsonSecret[string]
	// qq asks QQ Music for its own lyrics of its recordings and plays its
	// songs as the signed-in account.
	qq             *qqmusic.Client
	qqOnce         sync.Once
	qqSessionStore jsonSecret[qqmusic.Session]
	qqMu           sync.Mutex
	qqGen          uint64
	qqExpired      bool
	qqExpiredUIN   string
	// qqLyricsMemo keeps QQ Music's answers by MID: the lyrics of a song,
	// with their translation, come in one answer, which its translation
	// reads too.
	qqLyricsMemo *memo[qqmusic.SongLyrics]

	bili biliAccount
	// navidrome is the user's Navidrome server, through its Subsonic API.
	navidrome      *subsonic.Client
	navidromeStore jsonSecret[navidromeLogin]
	// jellyfin is the user's Jellyfin server, read-only for now.
	jellyfin           *jellyfin.Client
	jellyfinStore      jsonSecret[jellyfinCredential]
	jellyfinMu         sync.Mutex
	jellyfinState      jellyfinCredential
	jellyfinGeneration uint64
	nasStore           jsonSecret[nasCredential]
	nasTransport       http.RoundTripper
	nasMu              sync.Mutex
	nasScanMu          sync.Mutex
	nasSession         context.Context
	nasStop            context.CancelFunc

	auth         *spotify.Auth
	spotify      *spotify.Client
	tokens       tokenStore
	lastfmStore  lastfmStore
	youtubeStore *youtubeStore
	tools        *tools.Manager
	resolver     *stream.Resolver
	proxy        *stream.Proxy
	online       *online.Watch
	cache        *stream.Cache
	downloads    *downloads.Manager
	// localFiles is the index of the music on the computer, and
	// localScans its scans; phoneMedia the permission to read a phone's
	// (phonemusic.go).
	localFiles    *localfiles.Index
	localScans    localScans
	phoneMedia    phoneMedia
	loudness      *loudnessBook
	matcher       *match.Matcher
	labels        *labelCache
	parts         *partCache
	lyrics        *lyrics.Client
	lyricsPlugins lyricsPluginRegistry
	unison        *lyrics.Unison
	llm           llmKeyStore
	betterLyrics  *lyrics.BetterLyrics
	// captions reads the captions of videos, which lyrics come from too.
	captions     *stream.Direct
	translations *translations
	romaji       *romaji.Dictionary
	addons       *addons.Manager
	storage      *addons.Storage
	lyricsMemo   *memo[lyrics.Lyrics]
	// lyricsTiming times music videos' lyrics to them (lyricsvideo.go).
	lyricsTiming lyricsTiming
	// lyricsOffset keeps how far the listener moved tracks' lyrics
	// (lyricsoffset.go).
	lyricsOffset *lyricsOffsets
	// lyricsPicks keeps each track's lyrics preference: the candidate
	// picked, its translation source, timing and version confirmation
	// (lyricspick.go).
	lyricsPicks *lyricsPicks
	related     *memo[[]media.Shelf]
	artwork     *artwork.Client
	artStore    *artwork.Store
	clips       *clips.Store // the clips of moving covers (movingcovers.go)
	colors      *memo[string]
	palettes    *memo[artwork.Palette]
	// colorFile follows the colour file the settings name.
	colorFile colorFile
	// episodeDetails keeps the details of the episodes the player showed.
	episodeDetails *memo[media.EpisodeDetails]
	// releases keeps what the artists the user follows put out lately.
	releases releaseBook
	// roamPushed keeps what each roam tag pushed last, so that its next
	// roam leads with other songs (netease.go).
	roamMu      sync.Mutex
	roamPushed  map[string][]string
	roamChoices map[string]recommend.Choice
	roamPrefs   *store.File[roamPrefs]
	taste       *recommend.Profile
	clock       func() time.Time

	presence presence
	// overlay serves what plays to the overlays of streams (overlay.go).
	overlay overlayHost
	// assistants serves the AI assistants of this computer (assistant.go).
	assistants assistantHost
	// watchtime reports the listening to YouTube Music's episodes to the
	// history there.
	watchtime watchtime
	// native is MixMusic's own audio engine, made at its first use.
	native     *audio.Engine
	nativeOnce sync.Once
	// controls shows the engine's track in the system's media controls.
	controls controls
	// goPlayer is the player, once the main window opened, and queue its
	// queue as kept between runs.
	goPlayer atomic.Pointer[player.Player]
	queue    *store.File[player.Saved]
	// listen hears what the player plays outside the engine, with the
	// player.
	listen atomic.Pointer[listener]
	// here is MixMusic's own Spotify device, which the player plays
	// Spotify tracks on where it can.
	here spotifyHere
	// cast is the cast devices found, and the one the player plays on.
	cast castState
	// remote is remote control's: the server, the computers found and
	// paired, and the one controlled (remote.go).
	remote remoteState
	// output is the audio output device the engine plays on.
	output outputState
	// videoPage is the page of the main window that plays the picture of
	// music videos, while it is open.
	videoPage atomic.Pointer[mygo.Page]
	// miniOpen is set while the mini player is open, which the main
	// window's frames ask without taking mu.
	miniOpen atomic.Bool
	// notch is the player around the notch, while it shows.
	notch notchPlayer
	// status is the lyrics shown in the menu bar or over the taskbar.
	status statusLyrics
	// onNavigate shows the pages of the main window.
	onNavigate *func(target string)
	// updates keeps the user's choices of updates.
	updates *store.File[updatePrefs]
	// checkUpdates has MixMusic look for a new version at once.
	checkUpdates chan struct{}
	// readingProfiles is set while the accounts' profiles are read in the
	// background.
	readingProfiles atomic.Bool
	// youtubeChecking is set while a new YouTube session waits for YouTube
	// Music to take it: the cookies YouTube changes meanwhile aren't kept.
	youtubeChecking atomic.Bool
	// updating is held while an update installs.
	updating sync.Mutex
	// quitting is set once MixMusic starts to quit: its windows close then,
	// even with close to the tray on.
	quitting atomic.Bool
	// trayHide hides the main window in the tray, out of full screen first
	// on macOS (#84).
	trayHide trayHide
	// global holds the user's global shortcuts as registered (#80).
	global globalShortcuts
	// metered is set while the system tells the connection is metered.
	metered atomic.Bool

	mu         sync.Mutex
	installed  string // the version installed to run at the next start
	lastfm     *scrobbles
	youtubeMe  *youtube.Account
	spotifyMe  *spotify.Profile
	neteaseMe  *netease.Profile
	nowPlaying NowPlaying
	// listenbrainz is the ListenBrainz connection, beside Last.fm's.
	listenbrainz listenbrainzState
	// started is the ID of the track whose start the reports told last
	// (startOf).
	started    string
	main, mini *mygo.Window
	// float is the floating lyrics' window while it is open.
	float *mygo.Window
	// retitling is set while the main window's title waits to change.
	retitling bool
	tray      *mygo.Tray
	// taskbar is the buttons on the thumbnail of the main window's
	// taskbar button, on Windows.
	taskbar   *taskbar.Bar
	mediaKeys bool
	// offer is the new version the main window offers, until the user
	// answers; putOff the one they put off until putOffUntil.
	offer       *Release
	putOff      string
	putOffUntil time.Time
	// profileErrs is why the accounts' profiles could not be read, until
	// they are, or the user signs in or out.
	profileErrs profileErrors
	// flushers save what the windows hold back, as MixMusic quits.
	flushers []*func()
	// stopWatch stops the watch of settings.json, as MixMusic quits.
	stopWatch context.CancelFunc

	// fileMu guards file, what the windows are told of settings.json;
	// watcher is its watch, while one runs.
	fileMu  sync.Mutex
	file    fileState
	watcher atomic.Pointer[mygo.FileWatcher]
}

// New opens what the app keeps in opts.DataDir and opts.CacheDir.
func New(opts Options) (*App, error) {
	a := &App{opts: opts, lastCrash: opts.LastCrash}
	a.here.a = a
	a.global.repeats = runtime.GOOS == "linux"
	if err := applyPendingBackup(opts.DataDir); err != nil {
		log.Printf("mixmusic: the imported backup wasn't put in place, and the data stays as it was: %v", err)
	}
	// What the other computers pushed comes in before anything opens it.
	if err := a.openSync(); err != nil {
		return nil, fmt.Errorf("opening the sync: %w", err)
	}
	var err error
	path := filepath.Join(opts.DataDir, "settings.json")
	if a.settings, err = store.OpenWith(path, settings.Default(), settings.Decode); err != nil {
		return nil, fmt.Errorf("opening settings: %w", err)
	}
	if err := a.settings.Aside(); err != nil {
		log.Printf("mixmusic: settings.json didn't read (%v): kept it as settings.json.broken, and started with the settings of a new install", err)
	}
	if a.library, err = library.Open(filepath.Join(opts.DataDir, "library.json")); err != nil {
		return nil, fmt.Errorf("opening the library: %w", err)
	}
	if a.positions, err = library.OpenPositions(filepath.Join(opts.DataDir, "positions.json")); err != nil {
		return nil, fmt.Errorf("opening where episodes were left: %w", err)
	}
	if a.roamPrefs, err = store.Open(filepath.Join(opts.DataDir, "roam.json"), roamPrefs{Mode: recommend.RoamBalanced.String()}); err != nil {
		return nil, fmt.Errorf("opening roam preferences: %w", err)
	}
	if a.taste, err = recommend.OpenProfile(filepath.Join(opts.DataDir, "recommend.json")); err != nil {
		return nil, fmt.Errorf("opening the taste profile: %w", err)
	}
	a.lyricsOffset = newLyricsOffsets(filepath.Join(opts.DataDir, "lyrics-offsets"))
	a.OnFlush(a.lyricsOffset.flush)
	a.lyricsPicks = newLyricsPicks(filepath.Join(opts.DataDir, "lyrics-picks"))
	if a.updates, err = store.Open(filepath.Join(opts.DataDir, "updater.json"), updatePrefs{}); err != nil {
		return nil, fmt.Errorf("opening the update preferences: %w", err)
	}
	a.checkUpdates = make(chan struct{}, 1)
	matches, err := store.Open(filepath.Join(opts.CacheDir, "matches-netease.json"), map[string]media.Track{})
	if err != nil {
		return nil, fmt.Errorf("opening matches: %w", err)
	}
	loudness, err := store.Open(filepath.Join(opts.CacheDir, "loudness.json"), map[string]float64{})
	if err != nil {
		return nil, fmt.Errorf("opening loudness: %w", err)
	}
	aiLabels, err := store.Open(filepath.Join(opts.CacheDir, "ai-labels.json"), map[string]int64{})
	if err != nil {
		return nil, fmt.Errorf("opening AI labels: %w", err)
	}
	marked, err := store.Open(filepath.Join(opts.CacheDir, "sponsorblock.json"), map[string]keptParts{})
	if err != nil {
		return nil, fmt.Errorf("opening the parts SponsorBlock marks: %w", err)
	}
	s := a.settings.Get().Clean()

	a.youtube = youtube.New()
	a.netease = netease.New()
	a.qq = qqmusic.New()
	if opts.QQMusicBaseURL != "" {
		a.qq.BaseURL = opts.QQMusicBaseURL
	}
	if opts.QQMusicQRBaseURL != "" {
		a.qq.QRBaseURL = opts.QQMusicQRBaseURL
	}
	a.bili.init(opts.DataDir, opts.SecretKeeper)
	a.neteaseStore = jsonSecret[string]{a.secretStore(opts.DataDir, neteaseSecret, "netease-session.json", "netease-session.dpapi")}
	a.qqSessionStore = jsonSecret[qqmusic.Session]{a.secretStore(opts.DataDir, qqMusicSecret, "qqmusic-session.json", "qqmusic-session.dpapi")}
	a.navidrome = subsonic.New()
	a.navidromeStore = jsonSecret[navidromeLogin]{a.secretStore(opts.DataDir, navidromeSecret, "navidrome.json", "navidrome.dpapi")}
	a.jellyfin = jellyfin.New()
	if opts.JellyfinSecretKeeper != nil {
		a.jellyfinStore = jsonSecret[jellyfinCredential]{&secretStore{key: jellyfinSecret, keep: opts.JellyfinSecretKeeper}}
	} else {
		a.jellyfinStore = jsonSecret[jellyfinCredential]{a.secretStore(opts.DataDir, jellyfinSecret, "", "jellyfin.dpapi")}
	}
	if opts.NASSecretKeeper != nil {
		a.nasStore = jsonSecret[nasCredential]{&secretStore{key: "webdav-music", keep: opts.NASSecretKeeper}}
	} else {
		a.nasStore = jsonSecret[nasCredential]{a.secretStore(opts.DataDir, "webdav-music", "", "webdav-music.dpapi")}
	}
	a.auth = spotify.NewAuth(s.SpotifyClientID)
	a.spotify = spotify.NewClient(a.auth)
	a.tokens = tokenStore{a.secretStore(opts.DataDir, tokenSecret, "spotify-token.json", "spotify-token.dpapi")}
	a.spotify.OnToken = func(t spotify.Token) {
		if err := a.tokens.Save(t); err != nil {
			log.Printf("mixmusic: keeping the Spotify token: %v", err)
		}
	}
	if t, err := a.tokens.Load(); err == nil {
		a.spotify.SetToken(t)
	}
	a.lastfmStore = lastfmStore{a.secretStore(opts.DataDir, lastfmSecret, "lastfm.json", "lastfm.dpapi")}
	a.openLastfm()
	a.listenbrainz.store = listenbrainzStore{a.secretStore(opts.DataDir, listenbrainzSecret, "listenbrainz.json", "listenbrainz.dpapi")}
	a.openListenBrainz()
	a.tools = tools.New(filepath.Join(opts.DataDir, "bin"))
	a.tools.Bundled = bundledYTDLP()
	// Phones run no yt-dlp: YouTube's player API alone finds the streams
	// there (#887).
	a.tools.Phone = onPhone
	a.resolver = stream.NewResolver(a.tools, filepath.Join(opts.CacheDir, "yt-dlp"))
	a.resolver.Told = a.surroundTold
	a.resolver.Session = a.audioAsAccountSession
	// MIXMUSIC_YTDLP_ONLY has yt-dlp find every stream, as before MixMusic
	// asked YouTube's player API: to time one against the other, or to
	// tell which fails. The API still tells how loud tracks are.
	direct := stream.NewDirect()
	if os.Getenv("MIXMUSIC_YTDLP_ONLY") == "" {
		a.resolver.Direct = direct
	} else {
		log.Print("mixmusic: yt-dlp alone finds the streams (MIXMUSIC_YTDLP_ONLY)")
	}
	a.loudness = newLoudnessBook(direct.Loudness, loudness)
	a.cache = stream.NewCache(filepath.Join(opts.CacheDir, "audio"), 0)
	a.proxy = stream.NewProxy(a.resolver)
	a.openNetEase()
	a.openQQMusic()
	a.openNavidrome()
	a.openJellyfin()
	// The player asks whether the network answers, which audio coming
	// tells too.
	a.online = online.New(online.Probe)
	a.proxy.Seen = a.online.Seen
	a.youtubeStore = newYouTubeStore(opts.DataDir, opts.SecretKeeper)
	a.openYouTube()
	a.proxy.Cache = a.cache
	a.matcher = match.New(neteaseSearcher{a.netease}, matches)
	// A track NetEase Cloud Music doesn't have plays from YouTube Music.
	a.matcher.Fallback = a.youtube
	a.labels = newLabelCache(a.youtube.MadeWithAI, aiLabels, time.Now)
	userAgent := a.userAgent()
	a.parts = a.newSponsorBlock(userAgent, marked)
	a.lyrics = lyrics.New(userAgent)
	a.unison = lyrics.NewUnison(userAgent)
	a.betterLyrics = lyrics.NewBetterLyrics(userAgent)
	a.captions = direct
	a.translations = newTranslations(filepath.Join(opts.CacheDir, "lyrics-translations"))
	a.llm.key = jsonSecret[string]{a.secretStore(opts.DataDir, llmSecret, "lyrics-llm-key.json", "lyrics-llm-key.dpapi")}
	a.romaji = newRomaji(opts, userAgent)
	a.lyricsMemo = newMemo[lyrics.Lyrics](200)
	a.qqLyricsMemo = newMemo[qqmusic.SongLyrics](100)
	a.related = newMemo[[]media.Shelf](100)
	a.episodeDetails = newMemo[media.EpisodeDetails](100)
	a.artStore = artwork.NewStore(filepath.Join(opts.CacheDir, "artwork"), artworkLimit)
	a.clips = clips.NewStore(filepath.Join(opts.CacheDir, "moving-covers"), clipLimit(s.MovingCoversMB))
	a.artwork = artwork.New()
	a.artwork.Store = a.artStore
	a.colors = newMemo[string](500)
	a.palettes = newMemo[artwork.Palette](500)
	a.addons = addons.NewManager(filepath.Join(opts.DataDir, "addons"), opts.Builtin)
	if opts.AddonsHTTP != nil {
		a.addons.HTTP = opts.AddonsHTTP
	}
	a.storage = addons.NewStorage(filepath.Join(opts.DataDir, "addons", ".storage"))
	a.openDownloads(s.DownloadsFolder)
	if err := a.openLocalFiles(); err != nil {
		return nil, fmt.Errorf("opening the index of the music on this computer: %w", err)
	}
	a.apply(s)
	return a, nil
}

// apply makes settings take effect in the parts of the app they configure.
func (a *App) apply(s settings.Settings) {
	a.tools.Configure(s.YTDLPPath, s.JSRuntime)
	a.resolver.SetQuality(stream.Quality(a.streamQuality(s)))
	// It takes yt-dlp, which phones don't run: its switch hides there, and
	// settings brought over from a computer don't turn it on.
	a.resolver.SetAsAccount(s.AudioAsAccount && !onPhone)
	a.cache.SetLimit(int64(s.CacheSizeMB) << 20)
	a.clips.SetLimit(clipLimit(s.MovingCoversMB))
	a.downloads.SetMetered(a.metered.Load(), s.DownloadOnMetered)
	a.followLocalFiles(s)
	if a.auth.ClientID() != s.SpotifyClientID {
		a.auth.SetClientID(s.SpotifyClientID)
	}
	if mygo.App.IsReady() {
		a.applyMediaKeys(s.MediaKeys)
	}
	// Whether they can register yet, hotkeys tells, which tests give
	// their own. The settings' save tells the windows of the problems.
	a.applyGlobalShortcuts(false)
	// Discord shows what plays as the settings now choose, or nothing, at
	// once, even while paused, when no report comes.
	a.mu.Lock()
	np := a.nowPlaying
	a.mu.Unlock()
	a.presence.update(s.Desktop, np)
	a.applyOverlay(s)
	a.applyAssistants(s)
	if p := a.goPlayer.Load(); p != nil {
		p.SettingsChanged(s)
		a.applyEngine(s)
	}
	if s.SpotifyPlayback != settings.SpotifyPlaybackHere {
		a.here.close()
	}
	if a.youtube.SignedIn() && a.youtube.Channel() != s.YouTubeChannel {
		a.youtube.SetChannel(s.YouTubeChannel)
	}
	a.followColorFile(s)
	a.retitle()
}

// Bind registers what the page of MixMusic's own Spotify device calls, and
// the stream scheme, at which the page of the picture of music videos
// fetches it. It must run before mygo.App.Run.
func (a *App) Bind() {
	mygo.Bind(&SpotifyPage{a})
	a.handleVideo()
}

// needWebView tells why what, which takes a window showing a web page,
// can't be done, or nil when it can: MixMusic's own windows need no
// webview, so it runs on systems without one, where opening such a window
// would panic.
func needWebView(what string) error {
	if webViewAvailable() {
		return nil
	}
	switch runtime.GOOS {
	case "windows":
		return fmt.Errorf("%s needs Microsoft's WebView2 Runtime, which this computer doesn't have: get it from https://go.microsoft.com/fwlink/p/?LinkId=2124703", what)
	case "linux":
		return fmt.Errorf("%s needs WebKitGTK, which this computer doesn't have: install libwebkit2gtk-4.1-0 on Debian and Ubuntu, webkit2gtk4.1 on Fedora", what)
	}
	return fmt.Errorf("%s needs the system's webview, which this computer doesn't have", what)
}

// webViewAvailable is mygo.WebViewAvailable, asked on the main thread. On
// Linux the first call loads WebKitGTK and keeps its cookies in a file,
// which creates WebKit's default web context on the calling thread. Created
// on another thread than GTK's, the context makes the web view of the next
// window abort as GTK's thread creates it (#51).
func webViewAvailable() bool {
	var available bool
	mygo.RunOnMain(func() { available = mygo.WebViewAvailable() })
	return available
}

// schemeURL returns the base URL of a custom scheme, as the system's web
// view serves custom schemes: the stream addresses PrepareStream gives keep
// that form.
func schemeURL(scheme string) string { return schemeURLOn(runtime.GOOS, scheme) }

// schemeURLOn is schemeURL on goos: WebView2 serves custom schemes at
// http://<scheme>.localhost, and Android's WebView, through MyGo, at
// https://<scheme>.localhost (#904); WebKit at <scheme>://localhost. The
// engine reads a stream's address by its path alone, whichever it is.
func schemeURLOn(goos, scheme string) string {
	switch goos {
	case "windows":
		return "http://" + scheme + ".localhost/"
	case "android":
		return "https://" + scheme + ".localhost/"
	}
	return scheme + "://localhost/"
}

// memo remembers the results of lookups, up to a number of keys.
type memo[T any] struct {
	mu    sync.Mutex
	max   int
	order []string
	items map[string]T
}

func newMemo[T any](max int) *memo[T] {
	return &memo[T]{max: max, items: map[string]T{}}
}

func (m *memo[T]) get(key string) (T, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.items[key]
	return v, ok
}

// clear forgets every result.
func (m *memo[T]) clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.items)
	m.order = nil
}

func (m *memo[T]) put(key string, v T) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.items[key]; !ok {
		m.order = append(m.order, key)
		if len(m.order) > m.max {
			delete(m.items, m.order[0])
			m.order = m.order[1:]
		}
	}
	m.items[key] = v
}
