package main

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/core/catalog"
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

type wallArtistPicker struct {
	open    ui.Signal[bool]
	query   ui.Signal[string]
	scope   ui.Signal[int]
	initial []wallArtistChoice
}

func (s *shell) chooseWallArtist() {
	s.pickWallArtist("", nil)
}

type wallArtistChoice struct {
	name, folded string
	id           string
	source       media.Source
	art          []media.Image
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
	add := func(src media.Source, ref media.Ref, art []media.Image, track *media.Track) {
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
			choices = append(choices, wallArtistChoice{name: name, folded: fold(name), id: ref.ID, source: src, art: art})
		}
		if track != nil {
			choices[i].tracks = append(choices[i].tracks, *track)
		}
	}
	for _, a := range r.Artists {
		if a.ID != "" {
			add(a.Source, media.Ref{ID: a.ID, Name: a.Name}, a.Artwork, nil)
		}
	}
	for i, t := range r.Tracks {
		if t.IsEpisode() || s.hides(t) {
			continue
		}
		for _, ref := range t.Artists {
			add(t.Source, ref, t.Artwork, &r.Tracks[i])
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
	s.wallPicker.open.Set(false)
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
	s.button("search-artist-wall", locales.RecordWallOpenArtist(), false).Style(style.Margin(0, 0, 12)).OnClick(func() {
		if len(artists) == 1 || (artists[0].folded == fold(q) && artists[1].folded != fold(q)) {
			s.selectWallArtist(q, artists[0])
			return
		}
		s.pickWallArtist(q, artists)
	})
}

func (s *shell) pickWallArtist(q string, initial []wallArtistChoice) {
	p := &s.wallPicker
	p.query.Set(q)
	p.initial = initial
	p.scope.Set(0)
	p.open.Set(true)
}

type wallArtistResults struct {
	query   string
	artists []wallArtistChoice
	loading bool
	err     error
}

// Keep the results in the dialog. Closing it, switching tabs or editing
// the query cancels both the typing delay and the previous online search.
func (s *shell) wallArtistDialog() {
	p := &s.wallPicker
	ui.Show(&p.open, func() {
		initial, original := p.initial, p.query.Peek()
		p.initial = nil
		results := ui.NewSignalFunc(wallArtistResults{}, nil)
		var libraryArtists []wallArtistChoice
		submit := ui.NewSignal(0)
		c := ui.Current()
		ui.Dynamic(func() {
			q := strings.TrimSpace(p.query.Get())
			library := p.scope.Get() == 1
			request := submit.Get()
			if library {
				words := strings.Fields(fold(q))
				if libraryArtists == nil {
					libraryArtists = s.wallArtistChoices()
				}
				var choices []wallArtistChoice
				for _, a := range libraryArtists {
					if allIn(words, a.folded) {
						choices = append(choices, a)
					}
				}
				results.Set(wallArtistResults{query: q, artists: choices})
				return
			}
			if q == "" {
				results.Set(wallArtistResults{})
				return
			}
			if q == original && initial != nil && request == 0 {
				results.Set(wallArtistResults{query: q, artists: initial})
				return
			}
			results.Set(wallArtistResults{query: q, loading: true})
			ctx, cancel := context.WithCancel(context.Background())
			ui.OnCleanup(cancel)
			start := func() { s.findWallArtists(ctx, q, results) }
			if request > 0 {
				start()
			} else {
				ui.OnCleanup(c.After(350*time.Millisecond, start))
			}
		})
		s.dialog(&p.open, dialogOptions{key: "wall-artist", title: locales.RecordWallChooseArtist(), width: 480}, func() {
			k := &s.lk
			ui.Row().Style(
				style.Height(40), style.Gap(8), style.Padding(0, 12), style.Radius(k.round(40)),
				style.Background(k.surface2), style.FocusWithin(style.BorderWidth(2), style.BorderColor(k.accent)),
			).Children(func() {
				ui.Icon(icon("search")).Style(style.FontSize(16), style.TextColor(k.muted))
				prompt := locales.RecordWallFindArtist()
				input := keyboard(ui.TextInputBase(&p.query), fieldFind)
				input.Key("wall-artist-name").Label(prompt).Placeholder(prompt).AutoFocus().Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize()))
				input.OnChange(func() { submit.Set(0) })
				input.OnSubmit(func() {
					r := results.Peek()
					q := strings.TrimSpace(p.query.Peek())
					if q != r.query {
						return
					}
					if len(r.artists) == 1 && !r.loading {
						s.selectWallArtist(q, r.artists[0])
						return
					}
					if q != "" && len(r.artists) == 0 {
						submit.Set(submit.Peek() + 1)
					}
				})
			})
			s.chips([]string{locales.RecordWallSearchArtist(), locales.RailLibrary()}, nil, &p.scope)
			ui.Dynamic(func() {
				r := results.Get()
				q := r.query
				switch {
				case len(r.artists) > 0:
					s.wallArtistRows(q, r.artists)
				case r.loading:
					s.hintText(locales.WidgetsLoading())
				case r.err != nil:
					s.hintText(r.err.Error())
					s.dialogButton("retry-wall-artist", locales.WidgetsTryAgain(), false).OnClick(func() { submit.Set(submit.Peek() + 1) })
				case q != "" || p.scope.Get() == 1:
					s.hintText(locales.RecordWallNoArtist())
				default:
					s.hintText(locales.SearchIntro())
				}
			})
		}, func() {
			s.dialogButton("wall-artist-cancel", locales.LibraryCancel(), false).OnClick(func() { p.open.Set(false) })
		})
	})
}

func (s *shell) findWallArtists(ctx context.Context, q string, results *ui.Signal[wallArtistResults]) {
	if l, ok := s.loads["search:"+q].(*loaded[app.SearchResponse]); ok && l.done && l.err == nil && !l.again {
		r := mergeResults(s.ofSourcesOn(l.value), allScope, s.pluginSearchSources()...)
		results.Set(wallArtistResults{query: q, artists: s.wallSearchArtists(q, s.shownResults(r))})
		return
	}
	go func() {
		var artists []wallArtistChoice
		_, err := s.svc.Catalog.SearchPreview(ctx, q, func(update catalog.SearchUpdate) {
			if update.Err != nil {
				return
			}
			s.postUI(func() {
				if ctx.Err() != nil {
					return
				}
				found := s.wallSearchArtists(q, s.shownResults(update.Results))
				if len(found) == 0 {
					return
				}
				artists = append(artists, found...)
				results.Set(wallArtistResults{query: q, artists: artists, loading: true})
			})
		})
		s.postUI(func() {
			if ctx.Err() == nil {
				results.Set(wallArtistResults{query: q, artists: artists, err: err})
			}
		})
	}()
}

func (s *shell) wallArtistRows(q string, artists []wallArtistChoice) {
	k := &s.lk
	row := max(float32(50), k.bodySize()+24)
	ui.ScrollView().Style(style.Height(float32(min(len(artists), 6))*row), style.NoShrink(true)).Children(func() {
		pageRows(len(artists), row, nil, func(i int) {
			a := artists[i]
			label := s.searchScopeSourceLabel(a.source)
			if a.source == "" {
				label = locales.LibraryTrackCount(a.songs)
			}
			s.buttonBase().Label(a.name).Style(
				style.Height(row), style.Justify(style.Start), style.Padding(0, 8),
				style.Radius(k.radiusSm), style.Hover(style.Background(k.hover)), style.Cursor(style.CursorPointer),
			).OnClick(func() { s.selectWallArtist(q, a) }).Children(func() {
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(12)).Children(func() {
					if len(a.art) > 0 {
						s.cover("wall-artist-"+count(i), a.art, 36, true)
					}
					ui.Text(a.name).Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize()), style.MaxLines(1))
					ui.Text(label).Style(style.NoShrink(true), style.FontSize(k.smallSize()), style.TextColor(k.muted))
					ui.Icon(icon("disc")).Style(style.FontSize(18), style.TextColor(k.muted))
				})
			})
		})
	})
}
