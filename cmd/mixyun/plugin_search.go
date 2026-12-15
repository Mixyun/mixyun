package main

// Plugin music sources in the desktop search. The built-in scopes keep
// their numbers; enabled plugins add one scope each afterwards. A source
// is only searched by the app's catalog, once per query, and the results
// it returns are already validated by the main program's bridge.

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// pluginScopeBase is the first scope of a plugin source, after the
// built-in services' scopes and YouTube's own videos.
const pluginScopeBase = 8

// pluginSearchSources returns the enabled plugins' sources in scope order.
func (s *shell) pluginSearchSources() []media.Source {
	if s == nil || s.a == nil {
		return nil
	}
	entries := s.a.PluginSources().List()
	out := make([]media.Source, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.Source)
	}
	return out
}

// pluginScopeSource maps a scope past the built-in ones to its source.
func pluginScopeSource(scope int, sources []media.Source) (media.Source, bool) {
	if scope < pluginScopeBase || scope-pluginScopeBase >= len(sources) {
		return "", false
	}
	return sources[scope-pluginScopeBase], true
}

// pluginSourceOn tells whether a plugin source is still loaded. A disabled
// plugin's source never contributes to a search, even from a cached answer.
func (s *shell) pluginSourceOn(source media.Source) bool {
	if s == nil || s.a == nil {
		return false
	}
	return s.a.PluginSources().Has(source)
}

// searchScopeLabels names the scopes of this search: the built-in ones,
// then one for each source a plugin registered. The static
// searchScopeLabels keeps the built-in names for clients that need them.
func (s *shell) searchScopeLabels() []string {
	labels := searchScopeLabels()
	for _, source := range s.pluginSearchSources() {
		name := source.Info().Name
		if name == "" {
			name = sourceName(source)
		}
		labels = append(labels, name)
	}
	return labels
}

// searchScopeSourceLabel names one scope's source, for a source that
// arrived from a search update rather than from the scope list.
func searchScopeSourceLabel(source media.Source) string {
	if _, _, plugin := media.ParsePluginSource(source); plugin {
		if name := source.Info().Name; name != "" {
			return name
		}
	}
	return sourceName(source)
}

// pluginTrackAmong reports whether tracks hold one from a plugin source,
// which the search status and results use to keep such results apart.
func pluginTrackAmong(tracks []media.Track) bool {
	return slices.ContainsFunc(tracks, func(t media.Track) bool {
		_, _, plugin := media.ParsePluginSource(t.RecordingSource())
		return plugin
	})
}
