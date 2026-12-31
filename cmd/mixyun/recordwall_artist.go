package main

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/locales"
)

// A named artist spans the user's sources. An artist opened from a catalog
// has a source-specific ID so namesakes from other services stay separate.
func (s *shell) openArtistWall(artist media.Ref) {
	s.showArtistWall(artist, wallArtistSearch{})
}

func (s *shell) showArtistWall(artist media.Ref, search wallArtistSearch) {
	s.wall.artistSearch = search
	s.wall.source = "artist"
	s.wall.artist = artist
	s.wall.camera.reset()
	if s.router.Path() == "/wall" {
		s.refreshPageView()
		return
	}
	s.navigate("/wall")
}

// Keep one sleeve per song, including collaborations and separate songs
// on the same release. Repeated plays of the same recording count once.
func wallSongs(lists [][]media.Track, name string) []wallRecord {
	var records []wallRecord
	seen := make(map[string]bool)
	for _, tracks := range lists {
		for i, t := range tracks {
			if t.IsEpisode() || t.ID != "" && seen[t.ID] {
				continue
			}
			if name != "" && !slices.ContainsFunc(t.Artists, func(a media.Ref) bool {
				return strings.EqualFold(strings.TrimSpace(a.Name), name)
			}) {
				continue
			}
			seen[t.ID] = true
			records = append(records, wallRecord{
				title: t.Title, artist: t.ArtistNames(), art: t.Artwork,
				tracks: tracks[i : i+1 : i+1],
			})
		}
	}
	return records
}

// Share the artist page and its Show all playlist, including later pages.
// Top songs fill the wall while a longer list is loading or unavailable.
func (s *shell) wallArtistSongs(id string, loading func(string, string, bool, error) bool) []media.Track {
	page := s.artistDetails(id)
	var hits []media.Track
	if search := s.wall.artistSearch; search.source != "" && s.searchSourceEnabled(search.source) {
		if cached, ok := s.loads[search.key()].(*loaded[[]media.Track]); ok {
			hits = cached.value
			if s.set.HideExplicit {
				hits = media.WithoutExplicit(hits)
			}
		}
	}
	if loading("artist:"+id, s.wall.artist.Name, page.done, page.err) {
		return hits
	}
	a := s.shownArtist(page.value)
	if !s.searchSourceEnabled(a.Source) {
		return nil
	}
	tracks := a.TopTracks
	if len(tracks) == 0 {
		tracks = hits
	}
	switch {
	case a.SongsID != "":
		key := "playlist:" + a.SongsID
		list := s.playlistStart(a.SongsID)
		if loading(key, a.Name, list.done, list.err) {
			return tracks
		}
		read := s.readOn(key, list)
		loading(key, a.Name, !read.reading, read.err)
		if len(read.p.Tracks) > 0 {
			tracks = read.p.Tracks
		}
	case a.Source == media.SourceSpotify && len(a.Albums)+len(a.Singles) > 0:
		key := "wall-songs:" + id
		result := fetch(s, key, func(ctx context.Context) ([]media.Track, error) {
			return s.svc.Catalog.ArtistSongs(ctx, id, nil)
		})
		loading(key, a.Name, result.done, result.err)
		if len(result.value) > 0 {
			tracks = result.value
		}
	}
	if s.set.HideExplicit {
		return media.WithoutExplicit(tracks)
	}
	return tracks
}

func (s *shell) chooseWallArtist() {
	// Sources with only track credits need the songs in All results.
	s.searchPivot = 0
	if s.searchScope == youtubeScope {
		s.searchScope = allScope
	}
	s.open("/search")
	s.focusSearch()
}

type wallArtistChoice struct {
	name, folded string
	id           string
	source       media.Source
	tracks       []media.Track
	songs        int
}

// Count each recording once per credited artist across the library and queue.
func (s *shell) wallArtistChoices() []wallArtistChoice {
	lists, _, _ := s.wallLibrary("")
	var choices []wallArtistChoice
	names := make(map[string]int)
	type credit struct {
		artist int
		song   string
	}
	seen := make(map[credit]bool)
	add := func(t media.Track) {
		if t.IsEpisode() {
			return
		}
		for _, a := range t.Artists {
			name := strings.TrimSpace(a.Name)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			i, ok := names[key]
			if !ok {
				i = len(choices)
				names[key] = i
				choices = append(choices, wallArtistChoice{name: name, folded: fold(name)})
			}
			c := credit{i, t.ID}
			if t.ID != "" && seen[c] {
				continue
			}
			seen[c] = true
			choices[i].songs++
		}
	}
	for _, tracks := range lists {
		for _, t := range tracks {
			add(t)
		}
	}
	for _, it := range s.playback.Queue.Peek().Items {
		add(it.Track)
	}
	slices.SortFunc(choices, func(a, b wallArtistChoice) int {
		if a.songs != b.songs {
			return b.songs - a.songs
		}
		return strings.Compare(a.folded, b.folded)
	})
	return choices
}

func (s *shell) wallLibraryArtists() func() {
	library := ui.NewSignal(false)
	ui.Show(library, func() {
		artists := s.wallArtistChoices()
		s.dialog(library, dialogOptions{key: "wall-library", title: locales.RecordWallLibraryArtists(), width: 440}, func() {
			if len(artists) == 0 {
				s.hintText(locales.RecordWallNoArtist())
				return
			}
			row := max(float32(44), s.lk.bodySize()+20)
			ui.ScrollView().Style(style.Height(float32(min(len(artists), 7)) * row)).Children(func() {
				pageRows(len(artists), row, nil, func(i int) {
					a := artists[i]
					s.buttonBase().Label(a.name).Style(style.Height(row), style.Padding(0, 8), style.Hover(style.Background(s.lk.hover))).OnClick(func() {
						library.Set(false)
						s.openArtistWall(media.Ref{Name: a.name})
					}).Children(func() {
						ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
							ui.Text(a.name).Style(style.Grow(1), style.MinWidth(0), style.FontSize(s.lk.bodySize()), style.SingleLine(true))
							s.hintText(locales.LibraryTrackCount(a.songs))
						})
					})
				})
			})
		}, func() {
			s.dialogButton("wall-library-close", locales.TrackInfoClose(), false).OnClick(func() { library.Set(false) })
		})
	})
	return func() { library.Set(true) }
}

// A source that has no artist page can still identify an artist by the
// credits of its search hits. Keep the query in history, not the recordings.
type wallArtistSearch struct {
	source        media.Source
	query, artist string
}

func (search wallArtistSearch) key() string {
	return "plugin-wall-search:" + string(search.source) + "\x00" + search.query + "\x00" + search.artist
}

func (s *shell) wallSearchSongs(loading func(string, string, bool, error) bool) []media.Track {
	search := s.wall.artistSearch
	if !s.searchSourceEnabled(search.source) {
		return nil
	}
	result := fetch(s, search.key(), func(ctx context.Context) ([]media.Track, error) {
		r, err := s.svc.Catalog.RetrySource(ctx, search.query, search.source)
		return r.Tracks, err
	})
	loading(search.key(), s.wall.artist.Name, result.done, result.err)
	if s.set.HideExplicit {
		return media.WithoutExplicit(result.value)
	}
	return result.value
}

// Many plugins return only songs. Their artist links open the same catalog
// pages as the credits on a track, including an artist's full song list.
func (s *shell) wallSearchArtists(q string, r media.SearchResults) []wallArtistChoice {
	var choices []wallArtistChoice
	words := strings.Fields(fold(q))
	type identity struct {
		source   media.Source
		id, name string
	}
	seen := make(map[identity]int)
	add := func(src media.Source, ref media.Ref, track *media.Track) {
		name := strings.TrimSpace(ref.Name)
		if name == "" || !s.searchSourceEnabled(src) {
			return
		}
		if track != nil && !allIn(words, fold(name)) {
			return
		}
		if _, _, plugin := media.ParsePluginSource(src); plugin {
			entry, ok := s.a.PluginSources().Get(src)
			if !ok {
				return
			}
			if !entry.Artist {
				ref.ID = ""
			}
		}
		key := identity{source: src, id: ref.ID}
		if ref.ID == "" {
			key.name = strings.ToLower(name)
		}
		i, ok := seen[key]
		if !ok {
			i = len(choices)
			seen[key] = i
			choices = append(choices, wallArtistChoice{name: name, folded: fold(name), id: ref.ID, source: src})
		}
		if track != nil {
			choices[i].tracks = append(choices[i].tracks, *track)
		}
	}
	for _, a := range r.Artists {
		if a.ID != "" {
			add(a.Source, media.Ref{ID: a.ID, Name: a.Name}, nil)
		}
	}
	for i, t := range r.Tracks {
		if t.IsEpisode() || s.hides(t) {
			continue
		}
		for _, ref := range t.Artists {
			add(t.Source, ref, &r.Tracks[i])
		}
	}
	exact := fold(q)
	rank := func(a wallArtistChoice) int {
		n := 0
		if a.folded != exact {
			n += 2
		}
		if a.id == "" {
			n++
		}
		return n
	}
	slices.SortStableFunc(choices, func(a, b wallArtistChoice) int { return cmp.Compare(rank(a), rank(b)) })
	return choices
}

func (s *shell) selectWallArtist(q string, a wallArtistChoice) {
	ref := media.Ref{ID: a.id, Name: a.name}
	if a.source == "" || len(a.tracks) == 0 {
		s.openArtistWall(ref)
		return
	}
	key := a.id
	if key == "" {
		key = a.name
	}
	search := wallArtistSearch{source: a.source, query: q, artist: key}
	s.loads[search.key()] = &loaded[[]media.Track]{done: true, value: a.tracks}
	s.showArtistWall(ref, search)
}

func (s *shell) searchArtistWallButton(q string, r media.SearchResults) {
	artists := s.wallSearchArtists(q, r)
	if len(artists) == 0 {
		return
	}
	button := s.button("search-artist-wall", locales.RecordWallOpenArtist(), false).Style(style.Margin(0, 0, 12))
	if len(artists) == 1 || artists[0].folded == fold(q) && artists[1].folded != fold(q) {
		button.OnClick(func() { s.selectWallArtist(q, artists[0]) })
		return
	}
	button.PopoverMenuButton(func(m *ui.Menu) {
		for _, a := range artists {
			m.Item(a.name + " · " + s.searchScopeSourceLabel(a.source)).OnClick(func() { s.selectWallArtist(q, a) })
		}
	}, ui.PopoverMenuButtonOptions{})
}
