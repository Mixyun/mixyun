package main

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

var errPluginSourceOff = errors.New("source disabled")

// PluginSources returns the standalone backend's runtime registry of music
// sources registered by plugins.
func (b *StandaloneBackend) PluginSources() *pluginsources.Registry {
	b.pluginOnce.Do(func() {
		b.pluginSources = pluginsources.New()
	})
	return b.pluginSources
}

func (b *StandaloneBackend) ensurePluginHost() (*addons.Manager, *addons.Storage, *plugins.Host) {
	b.pluginHostOnce.Do(func() {
		b.addonsMgr = addons.NewManager(filepath.Join(b.dirs.Data, "addons"), builtin.FS)
		b.addonStorage = addons.NewStorage(filepath.Join(b.dirs.Data, "addons", ".storage"))
		b.pluginHost = plugins.NewHost(standalonePluginEnv{b}, b.player)
	})
	return b.addonsMgr, b.addonStorage, b.pluginHost
}

// syncPlugins ensures the plugin host matches Settings().EnabledPlugins and
// waits for any newly started plugins to register their sources. Syncs are
// serialized, but the wait happens without pluginSyncMu so closePlugins can
// cancel it and close the host instead of deadlocking with it.
func (b *StandaloneBackend) syncPlugins() {
	b.pluginSyncRunMu.Lock()
	defer b.pluginSyncRunMu.Unlock()

	b.pluginSyncMu.Lock()
	if b.pluginClosed {
		b.pluginSyncMu.Unlock()
		return
	}
	enabled := b.Settings().EnabledPlugins
	if len(enabled) == 0 && !b.pluginInitialized {
		b.pluginSyncMu.Unlock()
		return
	}
	mgr, _, host := b.ensurePluginHost()
	b.pluginInitialized = true
	inv := mgr.List()
	ctx := b.pluginCtx
	b.pluginSyncMu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	host.SyncAndWaitContext(ctx, enabled, inv.Plugins)
}

func (b *StandaloneBackend) closePlugins() {
	b.pluginSyncMu.Lock()
	b.pluginClosed = true
	cancel := b.pluginCancel
	host := b.pluginHost
	b.pluginSyncMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if host != nil {
		host.Close()
	}
}

// pluginSourceDisabled reports whether t belongs to a plugin source that
// is currently not registered. It does not sync plugins and is safe to
// call from the player's actor goroutine.
func (b *StandaloneBackend) pluginSourceDisabled(t media.Track) bool {
	src := t.RecordingSource()
	if _, _, ok := media.ParsePluginSource(src); !ok {
		return false
	}
	return !b.PluginSources().Has(src)
}

func (b *StandaloneBackend) pluginSourceOff(t media.Track) bool {
	src := t.RecordingSource()
	if _, _, ok := media.ParsePluginSource(src); !ok {
		return false
	}
	b.syncPlugins()
	return !b.PluginSources().Has(src)
}

func (b *StandaloneBackend) preparePluginStream(ctx context.Context, track media.Track) (player.Source, error) {
	b.syncPlugins()
	source, _, err := media.ParseID(track.ID)
	if err != nil || source != track.Source {
		return player.Source{}, media.ErrBadID
	}
	if _, _, ok := media.ParsePluginSource(source); !ok {
		return player.Source{}, media.ErrBadID
	}
	if !b.PluginSources().Has(source) {
		return player.Source{}, errPluginSourceOff
	}
	b.initStream()
	if b.onlineMon != nil && b.onlineMon.Offline() {
		return player.Source{}, player.ErrOffline
	}
	quality := pluginsources.QualityBest
	if b.Settings().Quality == settings.QualitySaver {
		quality = pluginsources.QualitySaver
	}
	audio, err := b.PluginSources().ResolveQuality(ctx, track, quality)
	if err != nil {
		return player.Source{}, err
	}
	token, err := b.PluginSources().Hold(track, audio)
	if err != nil {
		return player.Source{}, err
	}
	return player.Source{
		Mode:  player.ModeStream,
		URL:   "stream://mixyun/plugin/" + token,
		Track: track,
	}, nil
}

func (s tuiPlayerServices) SourceEnabled(t media.Track) bool {
	source := t.RecordingSource()
	if _, _, plugin := media.ParsePluginSource(source); plugin && !s.b.PluginSources().Has(source) {
		return false
	}
	return s.b.Settings().MediaOn(source)
}

func (s tuiPlayerServices) PluginPreloadValid(src player.Source) bool {
	token, ok := strings.CutPrefix(src.URL, "stream://mixyun/plugin/")
	return ok && s.b.PluginSources().Holds(token, src.Track.ID)
}

type standalonePluginEnv struct{ b *StandaloneBackend }

func (e standalonePluginEnv) PluginSources() *pluginsources.Registry { return e.b.PluginSources() }

func (e standalonePluginEnv) AddonFiles(kind addons.Kind, id string) (fs.FS, error) {
	mgr, _, _ := e.b.ensurePluginHost()
	return mgr.Files(kind, id)
}

func (e standalonePluginEnv) Version() string { return version }

func (e standalonePluginEnv) Preferences() settings.Settings { return e.b.Settings() }

func (e standalonePluginEnv) Storage(pluginID string) (map[string]string, error) {
	_, st, _ := e.b.ensurePluginHost()
	return st.All(pluginID)
}

func (e standalonePluginEnv) StorageSet(pluginID, key, value string) error {
	_, st, _ := e.b.ensurePluginHost()
	return st.Set(pluginID, key, value)
}

func (e standalonePluginEnv) StorageDelete(pluginID, key string) error {
	_, st, _ := e.b.ensurePluginHost()
	return st.Delete(pluginID, key)
}

func (e standalonePluginEnv) RegisterLyricsProvider(string, string, func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error)) func() {
	return func() {}
}

func (e standalonePluginEnv) SearchBuiltin(ctx context.Context, query string) (any, error) {
	return catalog.Search(ctx, query, e.b.builtinSearchFuncs("", searchNavidrome))
}

func (e standalonePluginEnv) Album(ctx context.Context, id string) (any, error) {
	tracks, err := e.b.AlbumTracks(ctx, id)
	if err != nil {
		return nil, err
	}
	return media.Album{ID: id, Tracks: tracks}, nil
}

func (e standalonePluginEnv) Artist(ctx context.Context, id string) (any, error) {
	tracks, err := e.b.ArtistTracks(ctx, id)
	if err != nil {
		return nil, err
	}
	return media.Artist{ID: id, TopTracks: tracks}, nil
}

func (e standalonePluginEnv) Playlist(ctx context.Context, id string) (any, error) {
	tracks, err := e.b.PlaylistTracks(ctx, id)
	if err != nil {
		return nil, err
	}
	return media.Playlist{ID: id, Tracks: tracks}, nil
}

func (e standalonePluginEnv) Radio(ctx context.Context, track media.Track) (any, error) {
	return (tuiPlayerServices{e.b}).Radio(ctx, track)
}

func (e standalonePluginEnv) Lyrics(ctx context.Context, track media.Track, _ bool) (any, error) {
	l, err := e.b.lyricsOf(ctx, track)
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (e standalonePluginEnv) IsLiked(id string) bool { return e.b.library.IsLiked(id) }

func (e standalonePluginEnv) SetLiked(_ context.Context, track media.Track, liked bool) error {
	return e.b.library.SetLiked(track, liked)
}

func (e standalonePluginEnv) IsDisliked(id string) bool { return e.b.library.IsDisliked(id) }

func (e standalonePluginEnv) SetDisliked(_ context.Context, track media.Track, disliked bool) error {
	_, err := e.b.library.SetDisliked(track, disliked)
	return err
}

func (e standalonePluginEnv) Mixes() []media.Playlist { return e.b.library.Playlists() }

func (e standalonePluginEnv) CreateMix(title string, tracks []media.Track) (media.Playlist, error) {
	return e.b.library.CreatePlaylist(title, "", tracks)
}

func (e standalonePluginEnv) Notify(string, string) error { return nil }

func (e standalonePluginEnv) OpenExternal(string) error {
	return errors.New("opening external links is unsupported in terminal mode")
}

func (e standalonePluginEnv) NativeAnalyser(bool, bool) plugins.AnalyserData {
	return plugins.AnalyserData{}
}
