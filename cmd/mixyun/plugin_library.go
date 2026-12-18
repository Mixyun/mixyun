package main

import (
	"context"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

// librarySourceFilter is shared by the existing Liked and Mixes sections.
// The choice stores a source ID so reloading plugins cannot move the selection.
func (s *shell) librarySourceFilter(c *ui.Context, tab string, entries []pluginsources.Entry) media.Source {
	if len(entries) == 0 {
		return ""
	}
	ids := []media.Source{"", media.SourceLocal}
	labels := []string{locales.SearchAllServices(), sourceName(media.SourceLocal)}
	selected := 0
	for _, entry := range entries {
		ids = append(ids, entry.Source)
		labels = append(labels, entry.Name)
	}
	counts := make(map[string]int, len(labels))
	for _, name := range labels {
		counts[name]++
	}
	for i, name := range labels {
		if counts[name] > 1 {
			labels[i] = name + " (" + string(ids[i]) + ")"
		}
	}
	if i := slices.Index(ids, s.librarySourceFilters[tab]); i >= 0 {
		selected = i
	}
	ui.Row(c).Margin(0, 0, 16).Children(func() {
		chosen := labels[selected]
		if s.selectOf(c.Key("library-sources-"+tab), &chosen, labels).Width(220).Label(locales.LibrarySourceFilter()).Changed() {
			if s.librarySourceFilters == nil {
				s.librarySourceFilters = make(map[string]media.Source)
			}
			selected = max(0, slices.Index(labels, chosen))
			s.librarySourceFilters[tab] = ids[selected]
		}
	})
	return ids[selected]
}

func (s *shell) pluginLibrarySources(liked bool) []pluginsources.Entry {
	var out []pluginsources.Entry
	for _, entry := range s.a.PluginSources().List() {
		if !s.sourceOn(entry.Source) || (liked && !entry.LibraryLiked) || (!liked && !entry.LibraryLists) {
			continue
		}
		if entry.Auth {
			status := s.pluginAccountStatus(entry.Source)
			if !status.value.SignedIn {
				continue
			}
		}
		out = append(out, entry)
	}
	return out
}

func (s *shell) pluginLikedSongs(c *ui.Context, entry pluginsources.Entry) {
	key := "plugin-liked:" + string(entry.Source)
	s.keepFresh(key, homeFresh)
	res := fetch(s, key, func(ctx context.Context) ([]media.Track, error) {
		return s.a.PluginSources().Liked(ctx, entry.Source)
	})
	s.sectionTitle(c, entry.Name)
	if !res.done {
		s.loading(c)
		return
	}
	if res.err != nil {
		s.problem(c.Key(key+"-problem"), res.err, func() { s.forget(key) })
		return
	}
	tracks := res.value
	if len(tracks) > 0 {
		ui.Row(c).Gap(8).Wrap().Margin(0, 0, 12).Children(func() {
			if s.button(c, key+"-play", locales.LibraryPlay(), true).Clicked() {
				s.playAll(tracks, false)
			}
			if s.button(c, key+"-shuffle", locales.LibraryShuffle(), false).Clicked() {
				s.shuffled(tracks)
			}
		})
	}
	view := s.trackTools(c, key, "list", tracks)
	s.trackList(c, key, view.tracks, trackListOptions{art: true, album: true,
		empty: locales.LibraryNoLikedMatch(s.searching(key))})
}

func (s *shell) pluginPlaylistTiles(c *ui.Context, entry pluginsources.Entry) {
	key := "plugin-lists:" + string(entry.Source)
	s.keepFresh(key, homeFresh)
	res := fetch(s, key, func(ctx context.Context) ([]media.Playlist, error) {
		return s.a.PluginSources().PersonalPlaylists(ctx, entry.Source)
	})
	s.sectionTitle(c, entry.Name)
	switch {
	case !res.done:
		s.loading(c)
	case res.err != nil:
		s.problem(c.Key(key+"-problem"), res.err, func() { s.forget(key) })
	case len(res.value) == 0:
		s.emptyLine(c, locales.LibraryPluginNoPlaylists())
	default:
		s.tileWrap(c, func() {
			for _, p := range res.value {
				s.playlistTile(c, key+"-"+p.ID, p)
			}
		})
	}
}
