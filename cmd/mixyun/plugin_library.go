package main

import (
	"context"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) pluginLibraryEntries() []pluginsources.Entry {
	var entries []pluginsources.Entry
	for _, entry := range s.a.PluginSources().List() {
		if s.sourceOn(entry.Source) && (entry.LibraryLiked || entry.LibraryLists) {
			entries = append(entries, entry)
		}
	}
	return entries
}

func (s *shell) pluginLibrarySources() (liked, playlists []pluginsources.Entry) {
	return s.pluginLibraryCollections(s.pluginLibraryEntries())
}

func (s *shell) pluginLibraryCollections(entries []pluginsources.Entry) (liked, playlists []pluginsources.Entry) {
	for _, entry := range entries {
		if entry.Auth && !s.pluginAccountStatus(entry.Source).value.SignedIn {
			continue
		}
		if entry.LibraryLiked {
			liked = append(liked, entry)
		}
		if entry.LibraryLists {
			playlists = append(playlists, entry)
		}
	}
	return liked, playlists
}

func (s *shell) pluginLibrary(entry pluginsources.Entry) {
	source := entry.Source
	if entry.Auth {
		account := s.pluginAccountStatus(source)
		switch {
		case !account.done:
			s.loading()
			return
		case account.err != nil:
			s.problem(account.err, func() { s.forget(pluginAccountLoad + string(source)) })
			return
		case !account.value.SignedIn:
			s.pluginAccount(entry)
			return
		}
	}
	if entry.LibraryLists {
		key, lists := s.pluginPlaylists(source)
		switch {
		case !lists.done:
			// TODO(mygo 1.0): loading no longer takes a context: give the key to the element it makes with .Key
			s.loading()
		case lists.err != nil:
			// TODO(mygo 1.0): problem no longer takes a context: give the key to the element it makes with .Key
			s.problem(lists.err, func() { s.forget(key) })
		case len(lists.value) == 0:
			s.sectionTitle(locales.LibraryPlaylists())
			s.emptyLine(locales.HomeEditNoPlaylists())
		default:
			s.servicePlaylistShelf(string(source), lists.value, nil, nil)
		}
	}
	if entry.LibraryLiked {
		s.sectionTitle(locales.RailLikedSongs())
		key, liked := s.pluginLiked(source)
		switch {
		case !liked.done:
			// TODO(mygo 1.0): loading no longer takes a context: give the key to the element it makes with .Key
			s.loading()
		case liked.err != nil:
			// TODO(mygo 1.0): problem no longer takes a context: give the key to the element it makes with .Key
			s.problem(liked.err, func() { s.forget(key) })
		default:
			view := s.trackTools(key, "list", liked.value)
			s.trackList(key, view.tracks, trackListOptions{art: true, album: true})
		}
	}
}

func (s *shell) pluginPlaylists(source media.Source) (string, *loaded[[]media.Playlist]) {
	key := "plugin-lists:" + string(source)
	s.keepFresh(key, homeFresh)
	return key, fetch(s, key, func(ctx context.Context) ([]media.Playlist, error) {
		return s.a.PluginSources().PersonalPlaylists(ctx, source)
	})
}

func (s *shell) pluginLiked(source media.Source) (string, *loaded[[]media.Track]) {
	key := "plugin-liked:" + string(source)
	s.keepFresh(key, homeFresh)
	return key, fetch(s, key, func(ctx context.Context) ([]media.Track, error) {
		return s.a.PluginSources().Liked(ctx, source)
	})
}

// A pending or failed source leaves the rest of the library usable.
func showLibraryLoad[T any](s *shell, key, name string, l *loaded[[]T]) bool {
	if !l.done {
		// TODO(mygo 1.0): loading no longer takes a context: give the key to the element it makes with .Key
		s.loading()
		return true
	}
	if l.err != nil {
		s.sectionTitle(name)
		// TODO(mygo 1.0): problem no longer takes a context: give the key to the element it makes with .Key
		s.problem(l.err, func() { s.forget(key) })
	}
	return false
}

// The library and fetch replace their track slices on updates. Keep the
// combined slice stable so sorting and searching can reuse their view.
type likedSlice struct {
	first *media.Track
	size  int
}

type libraryLikes struct {
	inputs []likedSlice
	tracks []media.Track
}

func (m *libraryLikes) merge(lists [][]media.Track) []media.Track {
	if len(lists) == 1 {
		*m = libraryLikes{}
		return lists[0]
	}
	inputs := make([]likedSlice, 0, len(lists))
	for _, tracks := range lists {
		if len(tracks) > 0 {
			inputs = append(inputs, likedSlice{&tracks[0], len(tracks)})
		}
	}
	if !slices.Equal(m.inputs, inputs) {
		seen := make(map[string]bool)
		var tracks []media.Track
		for _, list := range lists {
			for _, track := range list {
				if !seen[track.ID] {
					seen[track.ID] = true
					tracks = append(tracks, track)
				}
			}
		}
		*m = libraryLikes{inputs: inputs, tracks: tracks}
	}
	return m.tracks
}
