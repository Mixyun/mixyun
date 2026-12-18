package main

import (
	"context"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

func (s *shell) pluginLibrarySources() (liked, playlists []pluginsources.Entry) {
	for _, entry := range s.a.PluginSources().List() {
		if !s.sourceOn(entry.Source) || (!entry.LibraryLiked && !entry.LibraryLists) {
			continue
		}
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

func (s *shell) pluginPlaylists(source media.Source) (string, *loaded[[]media.Playlist]) {
	key := "plugin-lists:" + string(source)
	s.keepFresh(key, homeFresh)
	return key, fetch(s, key, func(ctx context.Context) ([]media.Playlist, error) {
		return s.a.PluginSources().PersonalPlaylists(ctx, source)
	})
}

// A pending or failed source leaves the rest of the library usable.
func showLibraryLoad[T any](s *shell, c *ui.Context, key, name string, l *loaded[[]T]) bool {
	if !l.done {
		s.loading(c.Key(key))
		return true
	}
	if l.err != nil {
		s.sectionTitle(c, name)
		s.problem(c.Key(key), l.err, func() { s.forget(key) })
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
