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
	if p.a.settings != nil && p.a.streamQuality(p.a.settings.Get()) == settings.QualitySaver {
		quality = pluginsources.QualitySaver
	}
	audio, err := p.a.PluginSources().ResolveQuality(ctx, track, quality)
	if err != nil {
		return PlaybackSource{}, err
	}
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

// pluginTokenValid reports whether token is the opaque handle shape the
// stream scheme gives a prepared plugin source's audio.
func pluginTokenValid(token string) bool {
	if len(token) != 32 {
		return false
	}
	for _, r := range token {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return !strings.ContainsAny(token, "/?#")
}
