package app

import (
	"context"
	"errors"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// PluginSources returns the app's registry of music sources that plugins
// register at runtime. It is shared by the plugin host, the catalog and the
// player, and prepared audio handles never outlive their source.
func (a *App) PluginSources() *pluginsources.Registry {
	a.pluginSourcesOnce.Do(func() {
		a.pluginSources = pluginsources.New()
	})
	return a.pluginSources
}

func (s playerServices) PluginPreloadValid(src player.Source) bool {
	token, ok := strings.CutPrefix(src.URL, schemeURL(streamScheme)+"plugin/")
	return ok && s.a.PluginSources().Holds(token, src.Track.ID)
}

// pluginRecording upgrades old built-in NetEase IDs only for playback.
// Preserve saved playlist IDs and never guess the provider of a bare number.
func pluginRecording(t media.Track) media.Track {
	id, old := strings.CutPrefix(t.ID, "ne:")
	if old && (t.Source == "" || t.Source == "netease") && media.ValidPluginNative(id) && strings.Trim(id, "0123456789") == "" {
		t.Source = media.PluginSource("netease", "netease")
		t.ID = media.PluginSourceID("netease", "netease", id)
	}
	return t
}

// preparePluginStream asks a loaded plugin source for a track's temporary
// audio address, validates it through the main program's bridge, and keeps
// it under an opaque handle for the engine to open. A track of a disabled
// or removed plugin source is refused before the queue changes.
func (p *Player) preparePluginStream(ctx context.Context, track media.Track) (PlaybackSource, error) {
	source, _, err := media.ParseID(track.ID)
	if err != nil || source != track.Source {
		return PlaybackSource{}, media.ErrBadID
	}
	if _, _, ok := media.ParsePluginSource(source); !ok {
		return PlaybackSource{}, media.ErrBadID
	}
	if !p.a.PluginSources().Has(source) {
		return PlaybackSource{}, errors.New("source disabled")
	}
	if p.a.offline() {
		return PlaybackSource{}, player.ErrOffline
	}
	quality := pluginsources.QualityBest
	metered := false
	if p.a.settings != nil {
		st := p.a.settings.Get()
		if p.a.streamQuality(st) == settings.QualitySaver {
			quality = pluginsources.QualitySaver
			metered = st.Quality != settings.QualitySaver
		}
	}
	audio, err := p.a.PluginSources().ResolveQuality(ctx, track, quality)
	if err != nil {
		return PlaybackSource{}, err
	}
	audio.Quality.Metered = metered && audio.Quality.Requested != ""
	token, err := p.a.PluginSources().Hold(track, audio)
	if err != nil {
		return PlaybackSource{}, err
	}
	return PlaybackSource{
		Mode:  PlaybackStream,
		URL:   schemeURL(streamScheme) + "plugin/" + token,
		Track: track,
	}, nil
}

func (a *App) sourceOn(key string) bool {
	return a.settings == nil || a.currentSettings().SourceOn(key)
}

func (a *App) mediaOn(source media.Source) bool {
	return a.settings == nil || a.currentSettings().MediaOn(source)
}

func (a *App) trackSourceEnabled(track media.Track) bool {
	src := pluginRecording(track).RecordingSource()
	if src == "" || track.ID == "" {
		return false
	}
	if a.settings != nil && !a.currentSettings().TrackOn(pluginRecording(track)) {
		return false
	}
	if _, _, isPlugin := media.ParsePluginSource(src); isPlugin {
		return a.PluginSources().Has(src)
	}
	// Legacy service IDs can survive in the library after a source moves to a plugin.
	return src.Info().Playback != media.NoPlayback
}
