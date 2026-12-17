package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/core/engine"
	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/core/secrets"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/jellyfin"
	"github.com/fzn0x/mixmusic/internal/kugou"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/subsonic"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/internal/tui"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/lyrics"
)

type navidromeLogin struct {
	Server   string `json:"server"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// StandaloneBackend runs Mixyun's own core (player, audio engine, services,
// library, lyrics) directly inside the terminal client with lazy initialization so the
// first frame renders before any network or keyring call.
type StandaloneBackend struct {
	dirs   paths.Dirs
	keeper secrets.Keeper

	settingsFile *store.File[settings.Settings]
	library      *library.Library
	positions    *library.Positions
	queueFile    *store.File[player.Saved]
	player       *player.Player

	// Lazy audio engine (created on first Load/Crossfade).
	engMu     sync.Mutex
	eng       *audio.Engine
	engClosed bool

	// Lazy service clients & stores.
	neteaseOnce  sync.Once
	netease      *netease.Client
	neteaseStore secrets.JSON[string]
	neteaseMu    sync.Mutex
	neteaseMe    *netease.Profile

	youtubeOnce sync.Once
	youtube     *youtube.Client

	spotifyOnce sync.Once
	spotifyAuth *spotify.Auth
	spotify     *spotify.Client
	spotifyTok  secrets.JSON[spotify.Token]
	spotifyMu   sync.Mutex
	spotifyUID  string

	navidromeOnce  sync.Once
	navidrome      *subsonic.Client
	navidromeStore secrets.JSON[navidromeLogin]

	jellyfinOnce  sync.Once
	jellyfin      *jellyfin.Client
	jellyfinStore secrets.JSON[jellyfinCredential]
	jellyfinMu    sync.Mutex
	jellyfinState jellyfinCredential

	localOnce  sync.Once
	localFiles *localfiles.Index

	streamOnce sync.Once
	toolsMgr   *tools.Manager
	resolver   *stream.Resolver
	cache      *stream.Cache
	proxy      *stream.Proxy
	matcher    *match.Matcher
	onlineMon  *online.Watch
	downloads  *downloads.Manager
	direct     *stream.Direct

	lyricsOnce   sync.Once
	lrclib       *lyrics.Client
	unison       *lyrics.Unison
	betterLyrics *lyrics.BetterLyrics

	pluginOnce        sync.Once
	pluginSources     *pluginsources.Registry
	pluginHostOnce    sync.Once
	addonsMgr         *addons.Manager
	addonStorage      *addons.Storage
	pluginHost        *plugins.Host
	pluginSyncMu      sync.Mutex
	pluginInitialized bool
	pluginClosed      bool

	// Subscribers notified on player state changes.
	stopControl func()
	reportMu    sync.Mutex
	onReport    func(player.Now)

	// qqMu orders the QQ Music access questions a play asks: a choice
	// made meanwhile makes a question of an older one stale (qqplay.go).
	qqMu    sync.Mutex
	qqAsked int
}

// NewStandalone opens only the minimal local state files (settings, library,
// positions, queue) so the first frame draws immediately with zero network or
// keyring overhead.
func NewStandalone(dirs paths.Dirs) (*StandaloneBackend, error) {
	if err := dirs.Ensure(); err != nil {
		return nil, err
	}
	setFile, err := store.OpenWith(filepath.Join(dirs.Data, "settings.json"), settings.Default(), settings.Decode)
	if err != nil {
		return nil, fmt.Errorf("opening settings.json: %w", err)
	}
	lib, err := library.Open(filepath.Join(dirs.Data, "library.json"))
	if err != nil {
		return nil, fmt.Errorf("opening library.json: %w", err)
	}
	pos, err := library.OpenPositions(filepath.Join(dirs.Data, "positions.json"))
	if err != nil {
		return nil, fmt.Errorf("opening positions.json: %w", err)
	}
	qf, err := store.Open(filepath.Join(dirs.Data, "queue.json"), player.Saved{})
	if err != nil {
		return nil, fmt.Errorf("opening queue.json: %w", err)
	}

	b := &StandaloneBackend{
		dirs:         dirs,
		keeper:       secrets.SystemKeeper(secrets.DefaultService),
		settingsFile: setFile,
		library:      lib,
		positions:    pos,
		queueFile:    qf,
	}
	b.player = player.New(tuiPlayerServices{b}, lazyAudioStream{b}, tuiConnectDevice{b}, qf.Get())
	return b, nil
}

// SetReportHook attaches a callback (such as Linux MPRIS) invoked when the
// player reports state changes.
func (b *StandaloneBackend) SetReportHook(fn func(player.Now)) {
	b.reportMu.Lock()
	defer b.reportMu.Unlock()
	b.onReport = fn
}

func (b *StandaloneBackend) Settings() settings.Settings {
	return b.settingsFile.Get().Clean()
}

func (b *StandaloneBackend) Snapshot() tui.Snapshot {
	st := b.player.State()
	snap := tui.Snapshot{
		Playing:    st.Playing || (st.Waiting && st.WillPlay),
		Loading:    st.Loading,
		Live:       st.Live,
		Position:   st.Position,
		CapturedAt: time.Now(),
		Duration:   st.Duration,
		Speed:      st.Speed,
		Volume:     st.Volume,
		Muted:      st.Muted,
		Shuffle:    st.Shuffle,
		Repeat:     st.Repeat,
		Index:      st.Index,
		Error:      st.Error,
	}
	if snap.Speed <= 0 {
		snap.Speed = 1
	}
	if cur, ok := st.Current(); ok {
		t := cur.Track
		snap.Track = &t
		if snap.Duration <= 0 && !snap.Live && t.DurationMs > 0 {
			snap.Duration = time.Duration(t.DurationMs) * time.Millisecond
		}
	}
	snap.Queue = make([]tui.QueueItem, len(st.Queue))
	for i, it := range st.Queue {
		snap.Queue[i] = tui.QueueItem{UID: it.UID, Track: it.Track}
	}
	return snap
}

func (b *StandaloneBackend) Subscribe(fn func()) (cancel func()) {
	return b.player.Subscribe(func(player.Event) { fn() })
}

func (b *StandaloneBackend) Toggle() {
	st := b.player.State()
	if !(st.Playing || st.Waiting && st.WillPlay) {
		if cur, ok := st.Current(); ok && (b.bilibiliOff(cur.Track) || b.pluginSourceOff(cur.Track)) {
			b.refuse(errBilibiliOff)
			return
		}
	}
	b.player.ToggleOnce()
}
func (b *StandaloneBackend) Play() {
	if cur, ok := b.player.State().Current(); ok && (b.bilibiliOff(cur.Track) || b.pluginSourceOff(cur.Track)) {
		b.refuse(errBilibiliOff)
		return
	}
	b.player.Play()
}
func (b *StandaloneBackend) Pause() { b.player.Pause() }
func (b *StandaloneBackend) Next() {
	if !b.player.NextWhen(func(it player.Item) bool { return !b.bilibiliOff(it.Track) && !b.pluginSourceOff(it.Track) }) {
		b.refuse(errBilibiliOff)
		return
	}
	b.chosen()
}
func (b *StandaloneBackend) Previous() {
	if !b.player.PreviousWhen(func(it player.Item) bool { return !b.bilibiliOff(it.Track) && !b.pluginSourceOff(it.Track) }) {
		b.refuse(errBilibiliOff)
		return
	}
	b.chosen()
}
func (b *StandaloneBackend) Seek(pos time.Duration) {
	st := b.player.State()
	if st.Source == nil {
		if cur, ok := st.Current(); ok && (b.bilibiliOff(cur.Track) || b.pluginSourceOff(cur.Track)) {
			b.refuse(errBilibiliOff)
			return
		}
	}
	b.player.Seek(pos)
}
func (b *StandaloneBackend) SetVolume(v float64)                { b.player.SetVolume(v) }
func (b *StandaloneBackend) ChangeVolume(delta float64)         { b.player.ChangeVolume(delta) }
func (b *StandaloneBackend) ToggleMute()                        { b.player.ToggleMute() }
func (b *StandaloneBackend) SetShuffle(on bool)                 { b.player.SetShuffle(on) }
func (b *StandaloneBackend) ToggleShuffle()                     { b.player.ToggleShuffle() }
func (b *StandaloneBackend) CycleRepeat()                       { b.player.CycleRepeat() }
func (b *StandaloneBackend) MoveEntry(uid, toUID string)        { b.player.MoveEntry(uid, toUID) }
func (b *StandaloneBackend) RemoveEntry(uid string)             { b.player.RemoveEntry(uid) }
func (b *StandaloneBackend) ClearUpcoming()                     { b.player.ClearUpcoming() }
func (b *StandaloneBackend) PlayTracks(ts []media.Track, i int) { b.playTracks(ts, i) }
func (b *StandaloneBackend) Enqueue(t media.Track)              { b.player.Enqueue([]media.Track{t}) }

// Notices has fn told of the player's notices, as a refused QQ Music play.
func (b *StandaloneBackend) Notices(fn func(player.Notice)) (cancel func()) {
	return b.player.Notices(fn)
}

func (b *StandaloneBackend) IsLiked(id string) bool { return b.library.IsLiked(id) }

func (b *StandaloneBackend) ToggleLike(_ context.Context, t media.Track) (bool, error) {
	liked := !b.library.IsLiked(t.ID)
	if err := b.library.SetLiked(t, liked); err != nil {
		return false, err
	}
	return liked, nil
}

func (b *StandaloneBackend) LikedTracks() []media.Track        { return b.library.Liked() }
func (b *StandaloneBackend) MixyunPlaylists() []media.Playlist { return b.library.Playlists() }
func (b *StandaloneBackend) History() []media.Track            { return b.library.RecentTracks(100) }

func (b *StandaloneBackend) ServicePlaylists(ctx context.Context) ([]tui.ServicePlaylistGroup, error) {
	var groups []tui.ServicePlaylistGroup
	var errs []string

	if ne := b.getNetEase(); ne.SignedIn() {
		if me, err := b.neteaseProfile(ctx); err == nil && me.ID != "" {
			if pls, err := ne.UserPlaylists(ctx, me.ID); err == nil && len(pls) > 0 {
				groups = append(groups, tui.ServicePlaylistGroup{Service: "NetEase", Playlists: pls})
			} else if err != nil {
				errs = append(errs, "NetEase: "+err.Error())
			}
		}
	}
	if yt := b.getYouTube(); yt.SignedIn() {
		if pls, err := yt.LibraryPlaylists(ctx); err == nil && len(pls) > 0 {
			groups = append(groups, tui.ServicePlaylistGroup{Service: "YouTube Music", Playlists: pls})
		} else if err != nil {
			errs = append(errs, "YouTube: "+err.Error())
		}
	}
	if sp := b.getSpotify(); sp.SignedIn() {
		if pls, err := sp.MyPlaylists(ctx, b.spotifyUserID(ctx)); err == nil && len(pls) > 0 {
			groups = append(groups, tui.ServicePlaylistGroup{Service: "Spotify", Playlists: pls})
		} else if err != nil {
			errs = append(errs, "Spotify: "+err.Error())
		}
	}
	if b.Settings().MediaOn(media.SourceJellyfin) {
		b.getJellyfin()
		if jf := b.jellyfinCredentialState(); jf.Server != "" && jf.Token != "" {
			if pls, err := b.jellyfinPlaylists(ctx); err == nil && len(pls) > 0 {
				groups = append(groups, tui.ServicePlaylistGroup{Service: "Jellyfin", Playlists: pls})
			} else if err != nil {
				errs = append(errs, "Jellyfin: "+err.Error())
			}
		}
	}
	if nd := b.getNavidrome(); navidromeSignedIn(nd) {
		if albums, err := nd.Albums(ctx); err == nil && len(albums) > 0 {
			pls := make([]media.Playlist, 0, min(len(albums), 50))
			for _, al := range albums[:min(len(albums), 50)] {
				pls = append(pls, media.Playlist{
					ID:     al.ID,
					Source: media.SourceNavidrome,
					Title:  al.Title,
					Owner:  "Navidrome",
				})
			}
			groups = append(groups, tui.ServicePlaylistGroup{Service: "Navidrome", Playlists: pls})
		}
	}
	if lf := b.getLocalFiles(); lf != nil {
		if tracks := lf.Tracks(); len(tracks) > 0 {
			groups = append(groups, tui.ServicePlaylistGroup{
				Service: "Local",
				Playlists: []media.Playlist{{
					ID:         "local:all",
					Source:     media.SourceFile,
					Title:      "Local Library",
					TrackCount: len(tracks),
				}},
			})
		}
	}
	if len(groups) == 0 && len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "; "))
	}
	return groups, nil
}

func (b *StandaloneBackend) PlaylistTracks(ctx context.Context, id string) ([]media.Track, error) {
	if id == "local:all" {
		if lf := b.getLocalFiles(); lf != nil {
			return lf.Tracks(), nil
		}
		return nil, nil
	}
	if pl, err := b.library.Playlist(id); err == nil {
		return pl.Tracks, nil
	}
	src, native, err := media.ParseID(id)
	if err != nil {
		return nil, err
	}
	switch src {
	case media.SourceNetEase:
		uid := ""
		if me, err := b.neteaseProfile(ctx); err == nil {
			uid = me.ID
		}
		pl, err := b.getNetEase().Playlist(ctx, native, uid)
		return pl.Tracks, err
	case media.SourceYouTube:
		pl, err := b.getYouTube().Playlist(ctx, native)
		return pl.Tracks, err
	case media.SourceSpotify:
		pl, err := b.getSpotify().Playlist(ctx, native, b.spotifyUserID(ctx))
		return pl.Tracks, err
	case media.SourceNavidrome:
		al, err := b.getNavidrome().Album(ctx, native)
		return al.Tracks, err
	case media.SourceJellyfin:
		return b.jellyfinPlaylistTracks(ctx, native)
	case media.SourceFile:
		if lf := b.getLocalFiles(); lf != nil {
			if al, ok := lf.Album(id); ok {
				return al.Tracks, nil
			}
		}
	}
	return nil, fmt.Errorf("unknown playlist %s", id)
}

func (b *StandaloneBackend) AlbumTracks(ctx context.Context, id string) ([]media.Track, error) {
	src, native, err := media.ParseID(id)
	if err != nil {
		return nil, err
	}
	switch src {
	case media.SourceNetEase:
		al, err := b.getNetEase().Album(ctx, native)
		return al.Tracks, err
	case media.SourceYouTube:
		al, err := b.getYouTube().Album(ctx, native)
		return al.Tracks, err
	case media.SourceSpotify:
		al, err := b.getSpotify().Album(ctx, native)
		return al.Tracks, err
	case media.SourceNavidrome:
		al, err := b.getNavidrome().Album(ctx, native)
		return al.Tracks, err
	case media.SourceFile:
		if lf := b.getLocalFiles(); lf != nil {
			if al, ok := lf.Album(id); ok {
				return al.Tracks, nil
			}
		}
	}
	return nil, fmt.Errorf("unknown album %s", id)
}

func (b *StandaloneBackend) ArtistTracks(ctx context.Context, id string) ([]media.Track, error) {
	src, native, err := media.ParseID(id)
	if err != nil {
		return nil, err
	}
	switch src {
	case media.SourceNetEase:
		ar, err := b.getNetEase().Artist(ctx, native)
		return ar.TopTracks, err
	case media.SourceYouTube:
		ar, err := b.getYouTube().Artist(ctx, native)
		return ar.TopTracks, err
	case media.SourceSpotify:
		ar, err := b.getSpotify().Artist(ctx, native)
		return ar.TopTracks, err
	case media.SourceNavidrome:
		ar, err := b.getNavidrome().Artist(ctx, native)
		var tracks []media.Track
		for _, al := range ar.Albums {
			if full, err := b.getNavidrome().Album(ctx, strings.TrimPrefix(al.ID, string(media.SourceNavidrome)+":")); err == nil {
				tracks = append(tracks, full.Tracks...)
			}
		}
		return tracks, err
	case media.SourceFile:
		if lf := b.getLocalFiles(); lf != nil {
			if ar, ok := lf.Artist(id); ok {
				return ar.TopTracks, nil
			}
		}
	}
	return nil, fmt.Errorf("unknown artist %s", id)
}

// SearchFuncs initializes only enabled clients. A retry asks for one source.
func (b *StandaloneBackend) SearchFuncs(only media.Source) catalog.SearchFuncs {
	return b.searchFuncs(only, searchNavidrome)
}

func (b *StandaloneBackend) terminalSearch(only media.Source) catalog.SearchFuncs {
	return b.searchFuncs(only, func(ctx context.Context, nd *subsonic.Client, q string) (media.SearchResults, error) {
		return nd.SearchTracks(ctx, q)
	})
}

func (b *StandaloneBackend) searchFuncs(only media.Source, searchND func(context.Context, *subsonic.Client, string) (media.SearchResults, error)) catalog.SearchFuncs {
	b.syncPlugins()
	fn := b.builtinSearchFuncs(only, searchND)
	for _, entry := range b.PluginSources().List() {
		source := entry.Source
		if only != "" && only != source {
			continue
		}
		fn.Register(source, func(ctx context.Context, q string) (media.SearchResults, error) {
			tracks, err := b.PluginSources().Search(ctx, source, q)
			out := catalog.EmptyResults()
			out.Tracks = tracks
			return out, err
		})
	}
	return fn
}

func (b *StandaloneBackend) builtinSearchFuncs(only media.Source, searchND func(context.Context, *subsonic.Client, string) (media.SearchResults, error)) catalog.SearchFuncs {
	set := b.Settings()
	fn := catalog.SearchFuncs{Settings: set}
	want := func(source media.Source) bool { return (only == "" || only == source) && set.MediaOn(source) }
	if want(media.SourceFile) {
		fn.Register(media.SourceFile, func(_ context.Context, q string) (media.SearchResults, error) {
			if lf := b.getLocalFiles(); lf != nil {
				return lf.Search(q, 30), nil
			}
			return catalog.EmptyResults(), nil
		})
	}
	if want(media.SourceNetEase) {
		fn.Register(media.SourceNetEase, b.getNetEase().Search)
	}
	if want(media.SourceBilibili) {
		fn.Register(media.SourceBilibili, bilibili.Search)
	}
	if want(media.SourceQQMusic) {
		fn.Register(media.SourceQQMusic, qqmusic.Search)
	}
	if want(media.SourceKugou) {
		fn.Register(media.SourceKugou, kugou.Search)
	}
	if want(media.SourceYouTube) {
		fn.Register(media.SourceYouTube, b.getYouTube().SearchAll)
	}
	if want(media.SourceSpotify) {
		sp := b.getSpotify()
		if sp.SignedIn() {
			fn.SpotifySignedIn = true
			fn.Register(media.SourceSpotify, func(ctx context.Context, q string) (media.SearchResults, error) {
				return sp.Search(ctx, q, b.spotifyUserID(ctx))
			})
		}
	}
	if want(media.SourceNavidrome) {
		if nd := b.getNavidrome(); navidromeSignedIn(nd) {
			fn.Register(media.SourceNavidrome, func(ctx context.Context, q string) (media.SearchResults, error) {
				return searchND(ctx, nd, q)
			})
		}
	}
	if want(media.SourceJellyfin) {
		if _, err := b.jellyfinSourceCredential(); err == nil {
			fn.Register(media.SourceJellyfin, b.jellyfinSearch)
		}
	}
	return fn
}

func (b *StandaloneBackend) RecordSearch(query string) { _ = b.library.AddSearch(query) }

func searchNavidrome(ctx context.Context, nd *subsonic.Client, query string) (media.SearchResults, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	out := catalog.EmptyResults()
	if q == "" {
		return out, nil
	}
	albums, err := nd.Albums(ctx)
	if err != nil {
		return out, err
	}
	for _, al := range albums {
		if strings.Contains(strings.ToLower(al.Title), q) {
			out.Albums = append(out.Albums, al)
			continue
		}
		for _, ar := range al.Artists {
			if strings.Contains(strings.ToLower(ar.Name), q) {
				out.Albums = append(out.Albums, al)
				break
			}
		}
	}
	artists, err := nd.Artists(ctx)
	if err == nil {
		for _, ar := range artists {
			if strings.Contains(strings.ToLower(ar.Name), q) {
				out.Artists = append(out.Artists, ar)
			}
		}
	}
	return out, nil
}

// lyricsOf returns a track's lyrics and the translation that came with
// them, before the translation the settings ask for, the romanization and
// the timing the display applies: the terminal's CLI reads the current line
// from this alone, without asking a translation service.
func (b *StandaloneBackend) lyricsOf(ctx context.Context, track media.Track) (lyrics.Lyrics, *lyrics.Translation, error) {
	set := b.Settings()
	if _, _, ok := media.ParsePluginSource(track.RecordingSource()); ok {
		b.syncPlugins()
		if l, has, err := b.PluginSources().Lyrics(ctx, track); err == nil && has && (len(l.Lines) > 0 || l.Instrumental) {
			return l, nil, nil
		}
	}
	var localLyr lyrics.Lyrics
	hasLocal := false
	if track.Source == media.SourceFile {
		if lf := b.getLocalFiles(); lf != nil {
			var filePaths []string
			if p, ok := lf.FileOf(track.ID); ok {
				filePaths = append(filePaths, p)
			}
			if s, ok := lf.Song(track.ID); ok {
				for _, cp := range s.Copies {
					if !slices.Contains(filePaths, cp.Path) {
						filePaths = append(filePaths, cp.Path)
					}
				}
			}
			localLyr, hasLocal = lyricssources.LocalLyrics(filePaths)
			if hasLocal && localLyr.Synced {
				return localLyr, nil, nil
			}
		}
	}

	// QQ Music's own lyrics come first for its recordings: they are of that
	// recording, not of a match elsewhere. Its translation of them comes
	// with them, line by line.
	l, found, ok, err := lyricssources.QQMusicLyricsOf(ctx, track, set.Customize, qqGetLyrics)
	if err != nil && !errors.Is(err, qqmusic.ErrNoLyrics) {
		log.Printf("mixyun: the lyrics of %s, on QQ Music: %v", track.ID, err)
	}
	if ok {
		var tr *lyrics.Translation
		to := set.Translation.LyricsTranslateTo
		if to == "" {
			to = "zh"
		}
		if t, ok := lyricssources.AlignQQMusicTranslation(found, l, to); ok {
			tr = &t
		}
		return l, tr, nil
	}

	// NetEase lyrics first for NetEase tracks or tracks matched to NetEase,
	// when the user left its source on: switched off, they read what the
	// other sources have, and ask it nothing.
	b.initStream()
	if b.Settings().SourceOn(settings.SourceNetEase) {
		if neTrack, ok := b.matcher.Matched(track); ok && neTrack.Source == media.SourceNetEase {
			if _, native, err := media.ParseID(neTrack.ID); err == nil {
				if found, err := b.getNetEase().Lyrics(ctx, native); err == nil {
					if l, ok := lyricssources.ParseNetEase(found); ok {
						var tr *lyrics.Translation
						to := set.Translation.LyricsTranslateTo
						if to == "" {
							to = "zh"
						}
						if t, ok := lyricssources.AlignNetEaseTranslation(found, l, to); ok {
							tr = &t
						}
						return l, tr, nil
					}
				}
			}
		}
	}

	b.initLyrics()
	q := lyricssources.Query(track)
	lookups := map[string]lyricssources.Lookup{
		settings.LyricsBetterLyrics: func(ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			if !b.betterLyrics.Asks(q) {
				return lyrics.Lyrics{}, lyricssources.ErrNotAsked
			}
			return b.betterLyrics.Get(ctx, q)
		},
		settings.LyricsUnison: func(ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			return b.unison.Get(ctx, q)
		},
		settings.LyricsLRCLIB: func(ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
			return b.lrclib.Get(ctx, q)
		},
		settings.LyricsYouTubeMusic: func(ctx context.Context, t media.Track, _ lyrics.Query) (lyrics.Lyrics, error) {
			ytTrack := t
			if t.Source != media.SourceYouTube {
				var err error
				ytTrack, err = b.matcher.Match(ctx, t)
				if err != nil {
					return lyrics.Lyrics{}, err
				}
			}
			if ytTrack.Source != media.SourceYouTube {
				return lyrics.Lyrics{}, lyricssources.ErrNotAsked
			}
			_, vid, err := media.ParseID(ytTrack.ID)
			if err != nil {
				return lyrics.Lyrics{}, err
			}
			text, source, err := b.getYouTube().Lyrics(ctx, vid)
			if err != nil {
				return lyrics.Lyrics{}, err
			}
			return lyrics.Plain(text, strings.TrimPrefix(source, "Source: ")), nil
		},
	}

	l, err = lyricssources.Ask(ctx, track, q, set.Lyrics, lookups)
	if err != nil {
		if hasLocal {
			return localLyr, nil, nil
		}
		return lyrics.Lyrics{}, nil, err
	}
	if hasLocal && !l.Synced {
		return localLyr, nil, nil
	}
	return l, nil, nil
}

// Lyrics returns a track's lyrics with the translation and romanization the
// settings ask for, ready for the terminal's display.
func (b *StandaloneBackend) Lyrics(ctx context.Context, track media.Track) (tui.LyricsBundle, error) {
	set := b.Settings()
	l, tr, err := b.lyricsOf(ctx, track)
	if err != nil {
		return tui.LyricsBundle{}, err
	}
	return buildLyricsBundle(ctx, l, set, b.getUnison(), tr), nil
}

func (b *StandaloneBackend) AccountStatuses(ctx context.Context) []tui.AccountStatus {
	ne := b.getNetEase()
	neDetail := ""
	if ne.SignedIn() {
		if me, err := b.neteaseProfile(ctx); err == nil {
			neDetail = me.Name
		}
	}
	yt := b.getYouTube()
	sp := b.getSpotify()
	nd := b.getNavidrome()
	ndServer, ndUser := nd.Login()
	ndDetail := ""
	if ndServer != "" {
		ndDetail = ndUser + "@" + ndServer
	}
	b.getJellyfin()
	jf := b.jellyfinCredentialState()
	jfDetail := ""
	if jf.Server != "" {
		jfDetail = jf.Server
		if jf.LibraryName != "" {
			jfDetail += " · " + jf.LibraryName
		}
		if jf.UserName != "" {
			jfDetail += " · " + jf.UserName
		} else if jf.UserID == "" {
			jfDetail += " · user access token needed for playlists"
		}
	}
	return []tui.AccountStatus{
		{ID: "netease", Name: "NetEase Cloud Music", SignedIn: ne.SignedIn(), Detail: neDetail, SupportsQR: true},
		{ID: "youtube", Name: "YouTube Music", SignedIn: yt.SignedIn(), DesktopOnly: true},
		{ID: "spotify", Name: "Spotify", SignedIn: sp.SignedIn(), DesktopOnly: true},
		{ID: "navidrome", Name: "Navidrome", SignedIn: ndServer != "", Detail: ndDetail, DesktopOnly: true},
		{ID: "jellyfin", Name: "Jellyfin", SignedIn: jf.Server != "" && jf.Token != "", Detail: jfDetail, DesktopOnly: true},
	}
}

func navidromeSignedIn(nd *subsonic.Client) bool {
	if nd == nil {
		return false
	}
	srv, _ := nd.Login()
	return srv != ""
}

func (b *StandaloneBackend) StartNetEaseQR(ctx context.Context) (tui.QRLogin, error) {
	ne := b.getNetEase()
	key, err := ne.QRKey(ctx)
	if err != nil {
		return tui.QRLogin{}, err
	}
	u := netease.QRURL(key)
	matrix, err := netease.QRMatrix(u)
	if err != nil {
		return tui.QRLogin{}, err
	}
	return tui.QRLogin{Key: key, URL: u, Matrix: matrix}, nil
}

func (b *StandaloneBackend) CheckNetEaseQR(ctx context.Context, key string) (netease.QRStatus, string, error) {
	ne := b.getNetEase()
	st, musicU, err := ne.QRCheck(ctx, key)
	if err != nil {
		return 0, "", err
	}
	if st == netease.QRSigned && musicU != "" {
		ne.SetSession(musicU)
		if err := b.neteaseStore.Save(musicU); err != nil {
			return st, "", err
		}
		b.neteaseMu.Lock()
		b.neteaseMe = nil
		b.neteaseMu.Unlock()
		if me, err := b.neteaseProfile(ctx); err == nil {
			return st, me.Name, nil
		}
	}
	return st, "", nil
}

// Flush persists player queue/volume, positions, settings, and closes the audio
// engine cleanly so nothing is lost on q, SIGINT, or SIGTERM.
func (b *StandaloneBackend) Flush() error {
	if b.stopControl != nil {
		b.stopControl()
	}
	b.closePlugins()
	b.player.Flush()
	b.player.Close()
	b.engMu.Lock()
	eng := b.eng
	b.engClosed = true
	b.engMu.Unlock()
	if eng != nil {
		eng.Stop()
	}
	errPos := b.positions.Flush()
	errSet := b.settingsFile.Flush()
	errQueue := b.queueFile.Flush()
	return errors.Join(errPos, errSet, errQueue)
}

// --- Lazy initializers ---

func (b *StandaloneBackend) getNetEase() *netease.Client {
	b.neteaseOnce.Do(func() {
		b.netease = netease.New()
		b.neteaseStore = secrets.JSON[string]{
			Store: secrets.NewStoreWith(b.dirs.Data, secrets.KeyNetEase, "netease-session.json", "netease-session.dpapi", b.keeper, nil),
		}
		// Use default OS store (includes Windows DPAPI fallback).
		b.neteaseStore = secrets.JSON[string]{
			Store: secrets.NewStore(b.dirs.Data, secrets.KeyNetEase, "netease-session.json", "netease-session.dpapi"),
		}
		if u, err := b.neteaseStore.Load(); err == nil && u != "" {
			b.netease.SetSession(u)
		}
	})
	return b.netease
}

func (b *StandaloneBackend) neteaseProfile(ctx context.Context) (netease.Profile, error) {
	b.neteaseMu.Lock()
	me := b.neteaseMe
	b.neteaseMu.Unlock()
	if me != nil {
		return *me, nil
	}
	p, err := b.getNetEase().Me(ctx)
	if err != nil {
		return netease.Profile{}, err
	}
	b.neteaseMu.Lock()
	b.neteaseMe = &p
	b.neteaseMu.Unlock()
	return p, nil
}

func (b *StandaloneBackend) getYouTube() *youtube.Client {
	b.youtubeOnce.Do(func() {
		b.youtube = youtube.New()
		if sess, err := secrets.LoadYouTubeSession(b.dirs.Data, b.keeper); err == nil && len(sess.Cookies) > 0 {
			b.youtube.SetCookies(sess.Cookies)
			b.youtube.SetAuthUser(sess.AuthUser)
			if ch := b.Settings().YouTubeChannel; ch != "" {
				b.youtube.SetChannel(ch)
			}
		}
	})
	return b.youtube
}

func (b *StandaloneBackend) getSpotify() *spotify.Client {
	b.spotifyOnce.Do(func() {
		s := b.Settings()
		b.spotifyAuth = spotify.NewAuth(s.SpotifyClientID)
		b.spotify = spotify.NewClient(b.spotifyAuth)
		b.spotifyTok = secrets.JSON[spotify.Token]{
			Store: secrets.NewStore(b.dirs.Data, secrets.KeySpotify, "spotify-token.json", "spotify-token.dpapi"),
		}
		b.spotify.OnToken = func(t spotify.Token) {
			_ = b.spotifyTok.Save(t)
		}
		if t, err := b.spotifyTok.Load(); err == nil && t.AccessToken != "" {
			b.spotify.SetToken(t)
		}
	})
	return b.spotify
}

func (b *StandaloneBackend) spotifyUserID(ctx context.Context) string {
	b.spotifyMu.Lock()
	uid := b.spotifyUID
	b.spotifyMu.Unlock()
	if uid != "" {
		return uid
	}
	if me, err := b.getSpotify().Me(ctx); err == nil {
		b.spotifyMu.Lock()
		b.spotifyUID = me.ID
		b.spotifyMu.Unlock()
		return me.ID
	}
	return ""
}

func (b *StandaloneBackend) getNavidrome() *subsonic.Client {
	b.navidromeOnce.Do(func() {
		b.navidrome = subsonic.New()
		b.navidromeStore = secrets.JSON[navidromeLogin]{
			Store: secrets.NewStore(b.dirs.Data, secrets.KeyNavidrome, "navidrome.json", "navidrome.dpapi"),
		}
		if l, err := b.navidromeStore.Load(); err == nil && l.Server != "" {
			b.navidrome.SetLogin(l.Server, l.User, l.Password)
		}
	})
	return b.navidrome
}

func (b *StandaloneBackend) getLocalFiles() *localfiles.Index {
	b.localOnce.Do(func() {
		idx, err := localfiles.Open(
			filepath.Join(b.dirs.Data, "local-files.json"),
			filepath.Join(b.dirs.Cache, "local-art"),
			audio.Probe,
		)
		if err != nil {
			log.Printf("mixyun: opening local files index: %v", err)
			return
		}
		b.localFiles = idx
	})
	return b.localFiles
}

func (b *StandaloneBackend) initLyrics() {
	b.lyricsOnce.Do(func() {
		ua := tuiUserAgent()
		b.lrclib = lyrics.New(ua)
		b.unison = lyrics.NewUnison(ua)
		b.betterLyrics = lyrics.NewBetterLyrics(ua)
	})
}

func (b *StandaloneBackend) getUnison() *lyrics.Unison {
	b.initLyrics()
	return b.unison
}

// Avoid opening online account stores when the engine only plays local files.
type lazySearcher func() match.Searcher

func (get lazySearcher) Search(ctx context.Context, q string, filter youtube.Filter) ([]media.Item, error) {
	return get().Search(ctx, q, filter)
}

func (b *StandaloneBackend) initStream() {
	b.streamOnce.Do(func() {
		s := b.Settings()
		b.toolsMgr = tools.New(filepath.Join(b.dirs.Data, "bin"))
		b.toolsMgr.Configure(s.YTDLPPath, s.JSRuntime)

		b.resolver = stream.NewResolver(b.toolsMgr, filepath.Join(b.dirs.Cache, "yt-dlp"))
		b.direct = stream.NewDirect()
		if os.Getenv("MIXMUSIC_YTDLP_ONLY") == "" {
			b.resolver.Direct = b.direct
		}
		b.resolver.NetEase = func(ctx context.Context, songID string, q stream.Quality) (stream.Stream, error) {
			return engine.ResolveNetEaseStream(ctx, b.getNetEase(), songID, engine.NetEaseLevel(q))
		}
		b.resolver.Navidrome = func(ctx context.Context, songID string) (stream.Stream, error) {
			return engine.ResolveNavidromeStream(ctx, b.getNavidrome(), songID)
		}
		if s.Quality == settings.QualitySaver {
			b.resolver.SetQuality(stream.QualitySaver)
		} else {
			b.resolver.SetQuality(stream.QualityBest)
		}

		b.cache = stream.NewCache(filepath.Join(b.dirs.Cache, "audio"), int64(s.CacheSizeMB)<<20)
		b.proxy = stream.NewProxy(b.resolver)
		b.proxy.Cache = b.cache
		b.onlineMon = online.New(online.Probe)
		b.proxy.Seen = b.onlineMon.Seen

		matches, _ := store.Open(filepath.Join(b.dirs.Cache, "matches-netease.json"), map[string]media.Track{})
		primary := lazySearcher(func() match.Searcher { return engine.NetEaseSearcher{Client: b.getNetEase()} })
		b.matcher = match.New(primary, matches)
		b.matcher.Fallback = lazySearcher(func() match.Searcher { return b.getYouTube() })

		dlDir := s.DownloadsFolder
		if dlDir == "" {
			dlDir = b.dirs.Downloads
		}
		b.downloads = downloads.Open(dlDir, downloads.Options{})
	})
}

func (b *StandaloneBackend) getEngine() *audio.Engine {
	b.engMu.Lock()
	defer b.engMu.Unlock()
	if b.eng != nil || b.engClosed || !settings.NativeAudio {
		return b.eng
	}
	start := b.startOutput
	if os.Getenv("MIXMUSIC_SILENT") != "" {
		start = startSilentOutput
	}
	e := audio.NewEngine(b.openAudioSource, start, b.player)
	engine.ApplySettings(e, b.Settings())
	b.eng = e
	return e
}

func (b *StandaloneBackend) openAudioSource(ctx context.Context, rawURL string, interrupted func() bool) (audio.Source, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if native, ok := strings.CutPrefix(u.Path, "/file/"); ok {
		if lf := b.getLocalFiles(); lf != nil {
			if p, ok := lf.FileOf(string(media.SourceFile) + ":" + native); ok {
				return openLocalAudio(p)
			}
		}
		return nil, errors.New("local audio file not found")
	}
	if native, ok := strings.CutPrefix(u.Path, "/jellyfin/"); ok {
		return b.openJellyfinStream(ctx, native, interrupted)
	}
	if token, ok := strings.CutPrefix(u.Path, "/plugin/"); ok {
		return pluginsources.OpenAudio(ctx, b.PluginSources(), token, interrupted, nil)
	}
	b.initStream()
	if videoID, ok := strings.CutPrefix(u.Path, stream.LivePath("")); ok {
		return b.proxy.OpenLive(ctx, videoID, interrupted)
	}
	videoID, ok := strings.CutPrefix(u.Path, "/yt/")
	videoID, surround := strings.CutSuffix(videoID, stream.SurroundSuffix)
	if !ok || !stream.ValidVideoID(videoID) {
		return nil, fmt.Errorf("invalid stream URL: %s", rawURL)
	}
	if surround {
		return b.proxy.OpenSurround(ctx, videoID, interrupted)
	}
	return b.proxy.Open(ctx, videoID, interrupted)
}

func openLocalAudio(path string) (audio.Source, error) {
	f, err := store.OpenShared(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return localFileSource{File: f, size: info.Size()}, nil
}

type localFileSource struct {
	*os.File
	size int64
}

func (s localFileSource) Size() int64      { return s.size }
func (s localFileSource) MimeType() string { return "" }
func (s localFileSource) Wake()            {}
func (s localFileSource) Local() bool      { return true }

func (b *StandaloneBackend) startOutput(channels, rate int, render func([]float32, int), failed func(error)) (audio.Output, error) {
	dev := b.Settings().OutputDevice
	s, err := output.Open(output.Options{
		Rate:     rate,
		Channels: channels,
		Render:   render,
		Failed: func(err error) {
			if errors.Is(err, output.ErrInterrupted) {
				failed(fmt.Errorf("%w: %w", audio.ErrInterrupted, err))
				return
			}
			failed(err)
		},
		Device: dev.ID,
	})
	if errors.Is(err, output.ErrNoDevice) {
		return nil, errors.New("no audio output device")
	}
	return s, err
}

func startSilentOutput(_, rate int, render func([]float32, int), _ func(error)) (audio.Output, error) {
	o := &silentOut{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(o.done)
		period := make([]float32, 2*rate/100)
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-o.stop:
				return
			case <-tick.C:
				render(period, 2)
			}
		}
	}()
	return o, nil
}

type silentOut struct {
	once       sync.Once
	stop, done chan struct{}
}

func (o *silentOut) Stop() {
	o.once.Do(func() { close(o.stop) })
	<-o.done
}

func (o *silentOut) Delay() time.Duration { return 0 }

// --- player.Services adapter ---

type tuiPlayerServices struct{ b *StandaloneBackend }

func (s tuiPlayerServices) Prepare(ctx context.Context, track media.Track) (player.Source, error) {
	if track.RecordingSource().Info().Playback == media.SpotifyPlayback && s.b.Settings().SpotifyPlayback == settings.SpotifyPlaybackConnect {
		track.Source = media.SourceSpotify
		return player.Source{Mode: player.ModeConnect, Track: track}, nil
	}
	return s.PrepareStream(ctx, track)
}

func (s tuiPlayerServices) PrepareStream(ctx context.Context, track media.Track) (player.Source, error) {
	track.Source = track.RecordingSource()
	if _, _, ok := media.ParsePluginSource(track.Source); ok {
		return s.b.preparePluginStream(ctx, track)
	}
	if track.Source == media.SourceKugou {
		if err := kugou.VerifyTrack(ctx, track); err != nil {
			return player.Source{}, err
		}
	}
	switch track.Source.Info().Playback {
	case media.NoPlayback:
		return player.Source{}, media.ErrBadID
	case media.NASFile:
		return player.Source{}, match.ErrLocal
	case media.LocalFile:
		_, native, err := media.ParseID(track.ID)
		if err != nil {
			return player.Source{}, err
		}
		return player.Source{Mode: player.ModeStream, URL: "stream://mixyun/file/" + native, Track: track}, nil
	case media.JellyfinFile:
		return s.b.prepareJellyfinStream(ctx, track)
	}
	s.b.initStream()
	if k, ok := s.b.downloads.Lookup(track.ID); ok {
		return player.Source{Mode: player.ModeStream, URL: "stream://mixyun" + stream.Path(k.Video), Track: k.Track}, nil
	}
	matched, err := s.b.matcher.Match(ctx, track)
	if err != nil {
		return player.Source{}, err
	}
	key, err := engine.StreamKey(matched)
	if err != nil {
		return player.Source{}, err
	}
	src := player.Source{
		Mode:  player.ModeStream,
		URL:   "stream://mixyun" + stream.Path(key),
		Track: matched,
	}
	quality := s.b.resolver.Quality()
	keys := stream.CacheKeys(key, quality)
	if s.b.onlineMon != nil && s.b.onlineMon.Offline() {
		keys = stream.OfflineCacheKeys(key, quality)
	}
	if s.b.cache.HasAny(keys...) {
		return src, nil
	}
	st, err := s.b.resolver.Resolve(ctx, key)
	if err != nil {
		if s.b.cache.HasAny(stream.OfflineCacheKeys(key, quality)...) {
			return src, nil
		}
		return player.Source{}, err
	}
	if track.Source == media.SourceKugou {
		if err := kugou.ConfirmAudio(ctx, st.URL, int64(track.DurationMs)); err != nil {
			s.b.resolver.Forget(key)
			return player.Source{}, err
		}
	}
	if st.Live {
		src.Live = true
		src.URL = "stream://mixyun" + stream.LivePath(key)
	} else if st.Surround != nil {
		src.SurroundURL = "stream://mixyun" + stream.SurroundPath(key)
	}
	return src, nil
}

func (s tuiPlayerServices) StreamFailure(t media.Track) string {
	s.b.initStream()
	key, err := engine.StreamKey(t)
	if err != nil {
		return ""
	}
	return s.b.proxy.Failure(key)
}

func (s tuiPlayerServices) RecordPlay(t media.Track) {
	_ = s.b.library.RecordPlay(t)
}

func (s tuiPlayerServices) Radio(ctx context.Context, t media.Track) ([]media.Track, error) {
	s.b.initStream()
	matched, err := s.b.matcher.Match(ctx, t)
	if err != nil {
		return nil, err
	}
	if matched.Source == media.SourceYouTube {
		_, vid, err := media.ParseID(matched.ID)
		if err != nil {
			return nil, err
		}
		return s.b.getYouTube().Radio(ctx, vid)
	}
	return nil, nil
}

func (s tuiPlayerServices) Skip(t media.Track) string {
	if s.b.Settings().SkipDisliked && s.b.library.IsDisliked(t.ID) {
		return player.SkipDisliked
	}
	return ""
}

func (s tuiPlayerServices) Settings() settings.Settings { return s.b.Settings() }

func (s tuiPlayerServices) SaveVolume(v float64) {
	_ = s.b.settingsFile.Update(func(st *settings.Settings) error {
		st.Volume = v
		return nil
	})
}

func (s tuiPlayerServices) Report(now player.Now) {
	if now.Track != nil && now.Track.IsEpisode() {
		s.b.positions.Keep(*now.Track, now.Position, now.Duration)
	}
	s.b.reportMu.Lock()
	report := s.b.onReport
	s.b.reportMu.Unlock()
	if report != nil {
		report(now)
	}
}

func (s tuiPlayerServices) SaveQueue(saved player.Saved) {
	_ = s.b.queueFile.Update(func(v *player.Saved) error {
		*v = saved
		return nil
	})
}

// --- lazy player.Stream wrapper around *audio.Engine ---

type lazyAudioStream struct{ b *StandaloneBackend }

func (l lazyAudioStream) Load(u string, cue audio.Cue) error {
	e := l.b.getEngine()
	if e == nil {
		return errors.New("native audio engine unavailable")
	}
	return e.Load(u, cue)
}

func (l lazyAudioStream) Preload(u string) {
	if e := l.b.getEngine(); e != nil {
		e.Preload(u)
	}
}

func (l lazyAudioStream) Follow(u string) {
	if e := l.b.getEngine(); e != nil {
		e.Follow(u)
	}
}

func (l lazyAudioStream) Crossfade(u string, d time.Duration, cue audio.Cue) error {
	e := l.b.getEngine()
	if e == nil {
		return errors.New("native audio engine unavailable")
	}
	return e.Crossfade(u, d, cue)
}

func (l lazyAudioStream) Fading() bool {
	l.b.engMu.Lock()
	e := l.b.eng
	l.b.engMu.Unlock()
	return e != nil && e.Fading()
}

func (l lazyAudioStream) Play() error {
	e := l.b.getEngine()
	if e == nil {
		return errors.New("native audio engine unavailable")
	}
	return e.Play()
}

func (l lazyAudioStream) Pause() {
	l.b.engMu.Lock()
	e := l.b.eng
	l.b.engMu.Unlock()
	if e != nil {
		e.Pause()
	}
}

func (l lazyAudioStream) Stop() {
	l.b.engMu.Lock()
	e := l.b.eng
	l.b.engMu.Unlock()
	if e != nil {
		e.Stop()
	}
}

func (l lazyAudioStream) Unload() {
	l.b.engMu.Lock()
	e := l.b.eng
	l.b.engMu.Unlock()
	if e != nil {
		e.Unload()
	}
}

func (l lazyAudioStream) Seek(t time.Duration) {
	l.b.engMu.Lock()
	e := l.b.eng
	l.b.engMu.Unlock()
	if e != nil {
		e.Seek(t)
	}
}

func (l lazyAudioStream) SetVolume(v float64) {
	l.b.engMu.Lock()
	e := l.b.eng
	l.b.engMu.Unlock()
	if e != nil {
		e.SetVolume(v)
	}
}

func (l lazyAudioStream) SetSpeed(speed float64) {
	l.b.engMu.Lock()
	e := l.b.eng
	l.b.engMu.Unlock()
	if e != nil {
		e.SetSpeed(speed)
	}
}

// --- Spotify Connect device adapter ---

type tuiConnectDevice struct{ b *StandaloneBackend }

func (d tuiConnectDevice) Play(ctx context.Context, track media.Track, pos time.Duration) error {
	_, id, err := media.ParseID(track.ID)
	if err != nil {
		return err
	}
	return d.b.getSpotify().Play(ctx, "", []string{"spotify:track:" + id}, int(pos.Milliseconds()))
}

func (d tuiConnectDevice) Pause(ctx context.Context) error  { return d.b.getSpotify().Pause(ctx, "") }
func (d tuiConnectDevice) Resume(ctx context.Context) error { return d.b.getSpotify().Resume(ctx, "") }
func (d tuiConnectDevice) Seek(ctx context.Context, pos time.Duration) error {
	return d.b.getSpotify().Seek(ctx, "", int(pos.Milliseconds()))
}
func (d tuiConnectDevice) SetVolume(ctx context.Context, v float64) error {
	return d.b.getSpotify().SetVolume(ctx, "", int(v*100+0.5))
}
func (d tuiConnectDevice) State(ctx context.Context) (*player.DeviceState, error) {
	st, err := d.b.getSpotify().State(ctx)
	if err != nil || st == nil {
		return nil, err
	}
	return &player.DeviceState{
		Playing:  st.Playing,
		Progress: time.Duration(st.ProgressMs) * time.Millisecond,
		Track:    st.Track,
	}, nil
}

func tuiUserAgent() string {
	return "Mixyun/" + version + " (https://github.com/Shizuku11451/mixyun)"
}
