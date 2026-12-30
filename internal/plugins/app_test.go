package plugins

import (
	"context"
	"io/fs"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// New creates a Host backed by an *app.App for package-internal tests.
func New(a *app.App, p *player.Player) *Host {
	return NewHost(appTestEnv{a}, p)
}

type appTestEnv struct{ a *app.App }

func (e appTestEnv) PluginSources() *pluginsources.Registry { return e.a.PluginSources() }
func (e appTestEnv) AddonFiles(kind addons.Kind, id string) (fs.FS, error) {
	return e.a.AddonFiles(kind, id)
}
func (e appTestEnv) Version() string                { return e.a.Services().System.Info().Version }
func (e appTestEnv) Locale() string                 { return "zh-Hans" }
func (e appTestEnv) Preferences() settings.Settings { return e.a.Services().Preferences.Get() }
func (e appTestEnv) Storage(pluginID string) (map[string]string, error) {
	return e.a.Services().Addons.Storage(pluginID)
}
func (e appTestEnv) StorageSet(pluginID, key, value string) error {
	return e.a.Services().Addons.StorageSet(pluginID, key, value)
}
func (e appTestEnv) StorageDelete(pluginID, key string) error {
	return e.a.Services().Addons.StorageDelete(pluginID, key)
}
func (e appTestEnv) RegisterLyricsProvider(id, name string, query func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error)) func() {
	return e.a.RegisterLyricsProvider(app.LyricsProvider{ID: id, Name: name, Query: query})
}
func (e appTestEnv) SearchBuiltin(ctx context.Context, query string) (any, error) {
	return e.a.Services().Catalog.SearchBuiltin(ctx, query)
}
func (e appTestEnv) Album(ctx context.Context, id string) (any, error) {
	return e.a.Services().Catalog.Album(ctx, id)
}
func (e appTestEnv) Artist(ctx context.Context, id string) (any, error) {
	return e.a.Services().Catalog.Artist(ctx, id)
}
func (e appTestEnv) Playlist(ctx context.Context, id string) (any, error) {
	return e.a.Services().Catalog.Playlist(ctx, id)
}
func (e appTestEnv) Radio(ctx context.Context, track media.Track) (any, error) {
	return e.a.Services().Catalog.Radio(ctx, track)
}
func (e appTestEnv) Lyrics(ctx context.Context, track media.Track, nativeOnly bool) (any, error) {
	if nativeOnly {
		ctx = app.WithNativeOnlyLyrics(ctx)
	}
	return e.a.Services().Catalog.LyricsMoved(ctx, track)
}
func (e appTestEnv) IsLiked(id string) bool { return e.a.IsLiked(id) }
func (e appTestEnv) SetLiked(ctx context.Context, track media.Track, liked bool) error {
	return e.a.Services().Collection.SetLiked(ctx, track, liked)
}
func (e appTestEnv) IsDisliked(id string) bool { return e.a.IsDisliked(id) }
func (e appTestEnv) SetDisliked(ctx context.Context, track media.Track, disliked bool) error {
	return e.a.Services().Collection.SetDisliked(ctx, track, disliked)
}
func (e appTestEnv) Mixes() []media.Playlist { return e.a.Services().Collection.Playlists() }
func (e appTestEnv) CreateMix(title string, tracks []media.Track) (media.Playlist, error) {
	return e.a.Services().Collection.CreatePlaylist(title, "", tracks)
}
func (e appTestEnv) Notify(title, body string) error {
	return e.a.Services().System.Notify(title, body)
}
func (e appTestEnv) OpenExternal(url string) error { return e.a.Services().System.OpenExternal(url) }
func (e appTestEnv) NativeAnalyser(decibels, waveform bool) AnalyserData {
	d := e.a.Services().Player.NativeAnalyser(decibels, waveform)
	return AnalyserData{Bytes: d.Bytes, Decibels: d.Decibels, Waveform: d.Waveform}
}
