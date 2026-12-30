package main

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/locales"
)

// listOnYouTube lists the playlists of the user's library on YouTube
// Music; tests answer for YouTube.
var listOnYouTube = func(s *shell, ctx context.Context) ([]media.Playlist, error) {
	return s.svc.Collection.YouTubePlaylists(ctx)
}

// youtubePlaylists returns the playlists of the user's library on YouTube
// Music, which the library shows and the track menu adds to.
func (s *shell) youtubePlaylists() *loaded[[]media.Playlist] {
	list := listOnYouTube
	return wholeList(s, "youtube:playlists", func(ctx context.Context) ([]media.Playlist, error) { return list(s, ctx) })
}

// keepMenuLists primes track menus when account results arrive or a page
// is built after an invalidation. System menus keep their initial contents: a
// fetch started on open would leave the menu showing Loading (#260).
func (s *shell) keepMenuLists() {
	accounts := s.accounts()
	if accounts.YouTube.SignedIn {
		s.youtubePlaylists()
		s.youtubeSongs()
	}
	if accounts.Spotify.SignedIn {
		s.spotifyPlaylists()
	}
}

// addToMenus are the track menu's ways to keep a track: in a mix, or in a
// YouTube Music playlist of the user's.
func (s *shell) addToMenus(m *ui.Menu, tracks []media.Track) {
	m.Submenu(locales.ExploreAddToMix(), func(m *ui.Menu) { s.mixItems(m, tracks) })
	if !s.accounts().YouTube.SignedIn || len(tracks) != 1 || tracks[0].Source == media.SourceFile {
		return
	}
	t := tracks[0]
	m.Submenu(locales.ExploreAddToYouTube(), func(m *ui.Menu) {
		m.Item(locales.ExploreNewPlaylist()).OnClick(func() {
			s.promptName(locales.ExploreNewYouTubePlaylist(), locales.RailName(), t.Title, locales.RailCreate(), func(name string) {
				s.createYouTubePlaylist(name, []media.Track{t}, nil)
			})
		})
		own := s.youtubePlaylists()
		switch {
		case !own.done:
			// Only until the answer the window asked for ahead comes.
			m.Item(locales.ExploreLoadingPlaylists()).Disabled(true)
			return
		case !listCame(own.err):
			// Asked again, as a refresh asks, unless they already are:
			// they may be there the next time the menu opens.
			own.refresh()
			m.Item(locales.ExploreLoadPlaylistsFailed()).Disabled(true)
			return
		}
		editable := slices.DeleteFunc(slices.Clone(own.value), func(p media.Playlist) bool { return !p.Editable })
		if len(editable) > 0 {
			m.Separator()
		}
		for _, p := range editable {
			// One the user collaborates on tells whose it is.
			label := p.Title
			if p.Collaborative && !p.Mine && p.Owner != "" {
				label += " · " + p.Owner
			}
			m.Item(label).OnClick(func() {
				s.addToYouTubePlaylist(p, t)
			})
		}
		if len(editable) == 0 {
			m.Item(locales.ExploreNoPlaylists()).Disabled(true)
		}
		// Of a list that came in part, those that came, and how many.
		s.shortListItem(m, "youtube:playlists", "playlists", media.SourceYouTube, own.err)
	})
}

// mixItems are the items of Add to mix, of a track's menu or of the bar
// of the tracks selected: New mix…, then the user's mixes.
func (s *shell) mixItems(m *ui.Menu, tracks []media.Track) {
	m.Item(locales.ExploreNewMixItem()).OnClick(func() {
		s.newMixOf(tracks)
	})
	mixes := s.svc.Collection.Playlists()
	if len(mixes) > 0 {
		m.Separator()
	}
	for _, p := range mixes {
		m.Item(p.Title).OnClick(func() {
			s.addToMix(p, tracks)
		})
	}
}

// addToMix adds tracks to a mix, but those it holds already, which the
// toast offers to add anyway (toldMixAdd).
func (s *shell) addToMix(p media.Playlist, tracks []media.Track) {
	go func() {
		held, err := s.svc.Collection.AddToMix(p.ID, tracks)
		s.update(func() { s.toldMixAdd(p, tracks, held, err) })
	}()
}

// createYouTubePlaylist makes a playlist of tracks on YouTube Music, named
// title, and runs done with it, if any.
func (s *shell) createYouTubePlaylist(title string, tracks []media.Track, done func(media.Playlist)) {
	if slices.ContainsFunc(tracks, func(t media.Track) bool { return t.Source != media.SourceYouTube }) {
		s.pushNote(notice(locales.ExploreFinding()))
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		p, err := s.svc.Collection.CreateYouTubePlaylist(ctx, title, tracks)
		s.update(func() {
			if err != nil {
				s.pushNote(player.Notice{Message: locales.ExploreCouldntCreate(title, err.Error()), Error: true})
				return
			}
			s.keepPlaylist("youtube:playlists", p)
			s.pushNote(notice(locales.ExploreCreatedOnYouTube(p.Title)))
			if done != nil {
				done(p)
			}
		})
	}()
}

// newMixOf asks for the name of a mix of tracks, the first's title to
// start with, and makes it, staying where the user is.
func (s *shell) newMixOf(tracks []media.Track) {
	value := ""
	if len(tracks) > 0 {
		value = tracks[0].Title
	}
	s.promptName(locales.RailNewMix(), locales.RailName(), value, locales.RailCreate(), func(name string) {
		p, err := s.svc.Collection.CreatePlaylist(name, "", tracks)
		if err != nil {
			s.pushNote(noticeOf(err))
			return
		}
		s.pushNote(notice(locales.ExploreCreated(p.Title)))
	})
}
