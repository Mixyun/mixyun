package main

// Plugin music sources in the desktop search. The built-in scopes keep
// their numbers; enabled plugins add one scope each afterwards. A source
// is only searched by the app's catalog, once per query, and the results
// it returns are already validated by the main program's bridge.

import (
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// searchSourceInfo is one plugin source's scope data, captured with its
// name so an unregister during a frame cannot change a label or an index.
type searchSourceInfo struct {
	Source media.Source
	Name   string
}

// captureSearchSources takes the frame's ordered snapshot of plugin sources
// directly from the registry. It must not call pluginSearchSources, which
// reads the snapshot it sets.
func (s *shell) captureSearchSources() {
	var sources []searchSourceInfo
	if s != nil && s.a != nil {
		registry := s.a.PluginSources()
		// Read before List: a concurrent edit can only cause a redundant refresh
		// on the next frame, never an old list marked with a newer revision.
		revision := registry.Revision()
		if s.frameSourcesSet && s.frameSourcesRevision == revision {
			return
		}
		s.frameSourcesRevision = revision
		for _, entry := range registry.List() {
			name := entry.Name
			if name == "" {
				name = entry.Source.Info().Name
			}
			sources = append(sources, searchSourceInfo{Source: entry.Source, Name: name})
		}
	}
	// A cached query predating a newly enabled source has no answer from it.
	if s.frameSourcesSet && slices.ContainsFunc(sources, func(now searchSourceInfo) bool {
		return !slices.ContainsFunc(s.frameSearchSources, func(was searchSourceInfo) bool { return was.Source == now.Source })
	}) {
		for key := range s.loads {
			if strings.HasPrefix(key, "search:") {
				delete(s.loads, key)
			}
		}
	}
	s.frameSearchSources = sources
	s.frameSourcesSet = true
}

func (s *shell) pluginSearchSourceInfos() []searchSourceInfo {
	if s == nil {
		return nil
	}
	if !s.frameSourcesSet {
		s.captureSearchSources()
	}
	return append([]searchSourceInfo(nil), s.frameSearchSources...)
}

// pluginSearchSources returns the frame's plugin sources in scope order.
func (s *shell) pluginSearchSources() []media.Source {
	infos := s.pluginSearchSourceInfos()
	out := make([]media.Source, 0, len(infos))
	for _, info := range infos {
		out = append(out, info.Source)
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
	for _, info := range s.pluginSearchSourceInfos() {
		name := info.Name
		if name == "" {
			name = sourceName(info.Source)
		}
		labels = append(labels, name)
	}
	return labels
}

// searchScopeSourceLabel names one scope's source from the frame's snapshot,
// or from the registry for a source that arrived in a search update.
func (s *shell) searchScopeSourceLabel(source media.Source) string {
	if _, _, plugin := media.ParsePluginSource(source); plugin {
		for _, info := range s.pluginSearchSourceInfos() {
			if info.Source == source && info.Name != "" {
				return info.Name
			}
		}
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
