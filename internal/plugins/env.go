package plugins

import (
	"context"
	"io/fs"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// AnalyserData mirrors the audio analysis values exposed to plugin visualizers.
type AnalyserData struct {
	Bytes    []int
	Decibels []float64
	Waveform []float64
}

// Environment supplies the main program's services to Host without coupling
// plugins to the desktop shell.
type Environment interface {
	PluginSources() *pluginsources.Registry
	AddonFiles(kind addons.Kind, id string) (fs.FS, error)
	Version() string
	Locale() string // Active UI language tag, or empty for a headless host.
	Preferences() settings.Settings
	Storage(pluginID string) (map[string]string, error)
	StorageSet(pluginID, key, value string) error
	StorageDelete(pluginID, key string) error
	RegisterLyricsProvider(id, name string, query func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error)) func()
	SearchBuiltin(ctx context.Context, query string) (any, error)
	Album(ctx context.Context, id string) (any, error)
	Artist(ctx context.Context, id string) (any, error)
	Playlist(ctx context.Context, id string) (any, error)
	Radio(ctx context.Context, track media.Track) (any, error)
	Lyrics(ctx context.Context, track media.Track, nativeOnly bool) (any, error)
	IsLiked(id string) bool
	SetLiked(ctx context.Context, track media.Track, liked bool) error
	IsDisliked(id string) bool
	SetDisliked(ctx context.Context, track media.Track, disliked bool) error
	Mixes() []media.Playlist
	CreateMix(title string, tracks []media.Track) (media.Playlist, error)
	Notify(title, body string) error
	OpenExternal(url string) error
	NativeAnalyser(decibels, waveform bool) AnalyserData
}
