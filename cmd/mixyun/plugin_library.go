package main

import (
	"context"
	"errors"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/plugins"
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

// Each eligible source is either ready, or waiting on its account check.
// A failed check belongs to the affected Library tabs, never to Home shelves.
type librarySource struct {
	pluginsources.Entry
	account *loaded[pluginsources.AccountStatus]
}

func (s *shell) pluginLibrarySources() (liked, playlists []pluginsources.Entry) {
	ready := func(sources []librarySource) []pluginsources.Entry {
		var entries []pluginsources.Entry
		for _, src := range sources {
			if src.account == nil {
				entries = append(entries, src.Entry)
			}
		}
		return entries
	}
	l, p := s.librarySources(s.pluginLibraryEntries())
	return ready(l), ready(p)
}

func (s *shell) librarySources(entries []pluginsources.Entry) (liked, playlists []librarySource) {
	for _, entry := range entries {
		src := librarySource{Entry: entry}
		if entry.Auth {
			account := s.pluginAccountStatus(entry.Source)
			switch {
			case !account.done || account.err != nil:
				src.account = account
			case !account.value.SignedIn:
				continue
			}
		}
		if src.LibraryLiked {
			liked = append(liked, src)
		}
		if src.LibraryLists {
			playlists = append(playlists, src)
		}
	}
	return liked, playlists
}

func (src librarySource) waiting(s *shell) bool {
	return src.account != nil && showLibraryLoad(s, pluginAccountLoad+string(src.Source), src.Name, src.account)
}

func (s *shell) pluginLibrary(entry pluginsources.Entry) {
	source := entry.Source
	if entry.Auth {
		account := s.pluginAccountStatus(source)
		if showLibraryLoad(s, pluginAccountLoad+string(source), "", account) {
			return
		}
		if !account.value.SignedIn {
			s.pluginAccount(entry)
			return
		}
	}
	if entry.LibraryLists {
		key, lists := s.pluginPlaylists(source)
		if !showLibraryLoad(s, key, locales.LibraryPlaylists(), lists) {
			if len(lists.value) == 0 {
				s.sectionTitle(locales.LibraryPlaylists())
				s.emptyLine(locales.HomeEditNoPlaylists())
			} else {
				s.servicePlaylistShelf(string(source), lists.value, nil, nil)
			}
		}
	}
	if entry.LibraryLiked {
		s.sectionTitle(locales.RailLikedSongs())
		key, liked := s.pluginLiked(source)
		if !showLibraryLoad(s, key, "", liked) {
			view := s.trackTools(key, "list", liked.value)
			s.trackList(key, view.tracks, trackListOptions{art: true, album: true})
		}
	}
}

// These loads are also used by refresh notices, Home and account settings.
// Keep the plugin's error message out of all of them. Localize on display.
type libraryError string

func (e libraryError) Error() string { return locales.PluginDiagnosticsReason(string(e)) }

func libraryRead[T any](value T, err error) (T, error) {
	if err == nil {
		return value, nil
	}
	var zero T
	var sourceErr *plugins.SourceError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return zero, libraryError("TIMEOUT")
	case errors.As(err, &sourceErr):
		return zero, libraryError(sourceErr.Code)
	default:
		return zero, libraryError("PLUGIN_ERROR")
	}
}

func (s *shell) pluginPlaylists(source media.Source) (string, *loaded[[]media.Playlist]) {
	key := "plugin-lists:" + string(source)
	s.keepFresh(key, homeFresh)
	return key, fetch(s, key, func(ctx context.Context) ([]media.Playlist, error) {
		return libraryRead(s.a.PluginSources().PersonalPlaylists(ctx, source))
	})
}

func (s *shell) pluginLiked(source media.Source) (string, *loaded[[]media.Track]) {
	key := "plugin-liked:" + string(source)
	s.keepFresh(key, homeFresh)
	return key, fetch(s, key, func(ctx context.Context) ([]media.Track, error) {
		return libraryRead(s.a.PluginSources().Liked(ctx, source))
	})
}

// A pending or failed source leaves the rest of the library usable. Only
// report an empty collection when every relevant read succeeded.
func showLibraryLoad[T any](s *shell, key, name string, l *loaded[T]) bool {
	if !l.done {
		s.loading()
		return true
	}
	if l.err == nil {
		return false
	}
	if name != "" {
		s.sectionTitle(name)
	}
	s.problem(l.err, func() { s.forget(key) })
	return true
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
