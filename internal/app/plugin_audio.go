package app

import (
	"context"
	"net/http"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

// pluginAudioClient builds the http client of one plugin source. Tests may
// replace it to serve a local fixture without touching the network.
var pluginAudioClient = pluginsources.DefaultAudioClient

// openPluginAudio opens the prepared audio of a plugin source for the
// engine, with range requests so it can seek. The handle is rechecked
// against the registry, so disabling the plugin mid-queue stops it.
func (a *App) openPluginAudio(ctx context.Context, token string, interrupted func() bool) (audio.Source, error) {
	return pluginsources.OpenAudio(ctx, a.PluginSources(), token, interrupted, func(hosts []string) *http.Client {
		return pluginAudioClient(hosts)
	})
}
