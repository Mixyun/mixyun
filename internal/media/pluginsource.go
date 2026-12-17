package media

// Plugin sources extend the catalog at runtime. A plugin source is named
// "plugin:<plugin id>/<source id>" and its tracks are "pl:<plugin id>/<source
// id>:<native id>". The shape is parsable without the plugin being loaded, so
// a saved queue entry keeps naming its source while the plugin is disabled,
// and cannot be mistaken for a built-in source. Only a loaded source has
// capabilities, and the catalog and player ask its registered callbacks.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

const pluginPrefix = "pl"

var pluginPartRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
var pluginNativeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~-]{0,255}$`)

var pluginSources struct {
	sync.RWMutex
	info map[Source]SourceInfo
}

// PluginSource returns the source of a plugin's source id.
func PluginSource(plugin, id string) Source { return Source("plugin:" + plugin + "/" + id) }

// ParsePluginSource splits a plugin source into its plugin and source id.
func ParsePluginSource(source Source) (plugin, id string, ok bool) {
	rest, found := strings.CutPrefix(string(source), "plugin:")
	if !found {
		return "", "", false
	}
	plugin, id, found = strings.Cut(rest, "/")
	if !found || !pluginPartRe.MatchString(plugin) || !pluginPartRe.MatchString(id) {
		return "", "", false
	}
	return plugin, id, true
}

// PluginSourceID returns the track ID of a native id of a plugin source.
func PluginSourceID(plugin, id, native string) string {
	return pluginPrefix + ":" + plugin + "/" + id + ":" + native
}

// ValidPluginNative reports whether id can name a recording of a plugin
// source: a short URL-safe token without a path separator or colon.
func ValidPluginNative(id string) bool { return pluginNativeRe.MatchString(id) }

// PluginSourceCapabilities are the optional capabilities a plugin source
// declares beyond search and playback.
type PluginSourceCapabilities struct {
	// SelectQuality is set when the source resolves audio at the quality
	// Settings asks for: best or data saver.
	SelectQuality bool
	// Lyrics is set when the source supplies its own lyrics for its tracks.
	Lyrics bool
	// Playlists is set when the source opens playlists.
	Playlists bool
	// Radio is set when the source makes a radio of a track.
	Radio bool
	// Suggestions is set when the source suggests searches and tracks.
	Suggestions bool
}

// RegisterPluginSource makes a plugin source known to catalog lookups and
// the player. It refuses a malformed or built-in source, and one already
// registered. The returned function removes it, and is idempotent.
func RegisterPluginSource(plugin, id, name string, caps ...PluginSourceCapabilities) (func(), error) {
	if !pluginPartRe.MatchString(plugin) || !pluginPartRe.MatchString(id) {
		return nil, errors.New("media: plugin source ids must be lowercase letters, digits and dashes")
	}
	var cap PluginSourceCapabilities
	if len(caps) > 0 {
		cap = caps[0]
	}
	source := PluginSource(plugin, id)
	if _, builtin := sources[source]; builtin {
		return nil, fmt.Errorf("media: source %q is built in", source)
	}
	pluginSources.Lock()
	if _, exists := pluginSources.info[source]; exists {
		pluginSources.Unlock()
		return nil, fmt.Errorf("media: source %q is already registered", source)
	}
	if pluginSources.info == nil {
		pluginSources.info = map[Source]SourceInfo{}
	}
	pluginSources.info[source] = SourceInfo{
		Prefix:        pluginPrefix + ":" + plugin + "/" + id,
		Name:          strings.TrimSpace(name),
		Playback:      PluginPlayback,
		Search:        true,
		SelectQuality: cap.SelectQuality,
		NativeLyrics:  cap.Lyrics,
		Playlists:     cap.Playlists,
		Radio:         cap.Radio,
		Suggestions:   cap.Suggestions,
	}
	pluginSources.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			pluginSources.Lock()
			delete(pluginSources.info, source)
			pluginSources.Unlock()
		})
	}, nil
}

// pluginInfo returns the capabilities of a loaded plugin source.
func pluginInfo(s Source) (SourceInfo, bool) {
	pluginSources.RLock()
	info, ok := pluginSources.info[s]
	pluginSources.RUnlock()
	return info, ok
}

// parsePluginID parses ids shaped "pl:<plugin>/<source>:<native>".
func parsePluginID(native string) (Source, string, error) {
	plugin, rest, found := strings.Cut(native, "/")
	if !found {
		return "", "", ErrBadID
	}
	id, value, found := strings.Cut(rest, ":")
	if !found || !pluginPartRe.MatchString(plugin) || !pluginPartRe.MatchString(id) || !ValidPluginNative(value) {
		return "", "", ErrBadID
	}
	return PluginSource(plugin, id), value, nil
}
