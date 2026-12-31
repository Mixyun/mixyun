package main

import (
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
	if loading("artist:"+id, s.wall.artist.Name, page.done, page.err) {
		return nil
	}
	a := s.shownArtist(page.value)
	if !s.searchSourceEnabled(a.Source) {
		return nil
	}
	tracks := a.TopTracks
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
	open  ui.Signal[bool]
	query ui.Signal[string]
}

func (s *shell) chooseWallArtist() {
	s.wallPicker.query.Set("")
	s.wallPicker.open.Set(true)
}

type wallArtistChoice struct {
	name, folded string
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

func (s *shell) wallArtistDialog() {
	picker := &s.wallPicker
	ui.Show(&picker.open, func() {
		artists := s.wallArtistChoices()
		selectName := func(name string) {
			picker.open.Set(false)
			s.openArtistWall(media.Ref{Name: name})
		}
		search := func() {
			q := strings.TrimSpace(picker.query.Peek())
			if q == "" {
				return
			}
			picker.open.Set(false)
			s.searchScope = allScope
			s.searchPivot = slices.Index(searchPivots, "artists")
			s.navigate(searchPath(q))
		}
		matches := ui.NewMemoFunc(func() []wallArtistChoice {
			words := strings.Fields(fold(picker.query.Get()))
			var results []wallArtistChoice
			for _, artist := range artists {
				if allIn(words, artist.folded) {
					results = append(results, artist)
				}
			}
			return results
		}, nil)
		s.dialog(&picker.open, dialogOptions{key: "wall-artist", title: locales.RecordWallChooseArtist(), width: 480}, func() {
			k := &s.lk
			ui.Row().Style(
				style.Height(40), style.Gap(8), style.Padding(0, 12), style.Radius(k.round(40)),
				style.Background(k.surface2), style.FocusWithin(style.BorderWidth(2), style.BorderColor(k.accent)),
			).Children(func() {
				ui.Icon(icon("search")).Style(style.FontSize(16), style.TextColor(k.muted))
				input := keyboard(ui.TextInputBase(&picker.query), fieldFind)
				prompt := locales.RecordWallFindArtist()
				input.Key("wall-artist-name").Label(prompt).Placeholder(prompt).AutoFocus().Style(
					style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize()),
				)
				input.OnSubmit(func() {
					found := matches.Get()
					if len(found) == 1 {
						selectName(found[0].name)
						return
					}
					search()
				})
			})
			ui.Dynamic(func() {
				found := matches.Get()
				if len(found) == 0 {
					s.hintText(locales.SearchNoSongs())
					return
				}
				row := max(float32(42), k.bodySize()+20)
				ui.ScrollView().Style(style.Height(float32(min(len(found), 8))*row), style.NoShrink(true)).Children(func() {
					pageRows(len(found), row, nil, func(i int) {
						artist := found[i]
						s.buttonBase().Label(artist.name).Style(
							style.Height(row), style.Justify(style.Start), style.Padding(0, 12),
							style.Radius(k.radiusSm), style.Hover(style.Background(k.hover)),
							style.Cursor(style.CursorPointer),
						).OnClick(func() { selectName(artist.name) }).Children(func() {
							ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(12)).Children(func() {
								ui.Text(artist.name).Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize()), style.MaxLines(1))
								ui.Text(locales.LibraryTrackCount(artist.songs)).Style(style.NoShrink(true), style.FontSize(k.smallSize()), style.TextColor(k.muted))
							})
						})
					})
				})
			})
		}, func() {
			s.dialogButton("wall-artist-cancel", locales.LibraryCancel(), false).OnClick(func() { picker.open.Set(false) })
			s.dialogButton("wall-artist-search", locales.RecordWallSearchArtist(), true).Disabled(func() bool {
				return strings.TrimSpace(picker.query.Get()) == ""
			}).OnClick(search)
		})
	})
}
