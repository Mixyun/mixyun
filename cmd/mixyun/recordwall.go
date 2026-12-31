package main

import (
	"cmp"
	"context"
	"image/color"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/artwork"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/locales"
)

// Retain only the camera and preferences across navigation, never an
// account's tracks or the decoded artwork.
type wallView struct {
	source, order string
	mosaic        bool
	release       string
	artist        media.Ref
	artistSearch  wallArtistSearch
	seed          uint64
	camera        wallCamera
}

type wallRecord struct {
	title, artist string
	art           []media.Image
	tracks        []media.Track
	uid           string
	playlist      *media.Playlist
	release       *media.Album
}

// An album ID takes precedence even on compilations. Without one, keep
// artists and sources separate. Untagged tracks have their own sleeves.
type wallAlbum struct {
	source            media.Source
	id, title, artist string
}

func wallAlbums(lists [][]media.Track) []wallRecord {
	var records []wallRecord
	seen := make(map[string]bool)
	albums := make(map[wallAlbum]int)
	for _, tracks := range lists {
		for i, t := range tracks {
			if t.ID != "" && seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			title := t.Title
			if a := t.Album; a != nil && !t.IsEpisode() && (a.ID != "" || strings.TrimSpace(a.Name) != "") {
				key := wallAlbum{source: t.Source, id: a.ID}
				if a.ID == "" {
					key.title, key.artist = fold(strings.TrimSpace(a.Name)), fold(t.ArtistNames())
				}
				if at, ok := albums[key]; ok {
					r := &records[at]
					r.tracks = append(r.tracks, t)
					if len(r.art) == 0 {
						r.art = t.Artwork
					}
					continue
				}
				albums[key] = len(records)
				if a.Name != "" {
					title = a.Name
				}
			}
			// Appends to a group must never write into the library's backing slice.
			records = append(records, wallRecord{title: title, artist: t.ArtistNames(), art: t.Artwork, tracks: tracks[i : i+1 : i+1]})
		}
	}
	return records
}

func (r wallRecord) current(it player.Item) bool {
	if r.release != nil {
		return it.Track.Album != nil && it.Track.Album.ID == r.release.ID
	}
	if r.uid != "" {
		return r.uid == it.UID
	}
	return slices.ContainsFunc(r.tracks, func(t media.Track) bool { return t.ID == it.Track.ID })
}

func (r wallRecord) playable() bool {
	return r.playlist == nil || !tracksHidden(*r.playlist)
}

func (r wallRecord) play(s *shell) {
	switch {
	case r.release != nil:
		s.playAlbum(r.release.ID)
	case r.uid != "":
		if it, ok := s.p.State().Current(); ok && it.UID == r.uid {
			s.p.Toggle()
		} else {
			s.p.PlayEntry(r.uid)
		}
	case r.playlist != nil:
		if r.playable() {
			s.playPlaylist(r.playlist.ID)
		}
	default:
		s.playTracks(r.tracks, 0)
	}
}

func (r wallRecord) menu(s *shell, m *ui.Menu) {
	switch {
	case r.release != nil:
		s.albumTileMenu(m, *r.release)
	case r.playlist != nil:
		s.playlistMenu(*r.playlist, nil)(m)
	case len(r.tracks) > 1:
		m.Item(locales.PlayerPlay()).OnClick(func() { r.play(s) })
		s.collectionMenu(r.title, r.tracks, "", r.tracks[0].Source, "")(m)
	default:
		s.trackMenuForEntry(m, r.tracks[0], r.uid)
	}
}

type wallNotice struct {
	label  string
	action func()
}

// Share Library's first page and pagination. On an infinite surface the
// user requests subsequent pages explicitly from the tools menu.
func (s *shell) wallLibrary(source string) (lists [][]media.Track, mixes []media.Playlist, notices []wallNotice) {
	loading := func(key, name string, done bool, err error) bool {
		if err != nil {
			notices = append(notices, wallNotice{name + " · " + err.Error() + " · " + locales.WidgetsTryAgain(), func() { s.forget(key) }})
		} else if !done {
			notices = append(notices, wallNotice{name + " · " + locales.WidgetsLoading(), nil})
		}
		return err != nil || !done
	}
	if source == "artist" {
		switch {
		case s.wall.artist.ID != "":
			tracks := s.wallArtistSongs(s.wall.artist.ID, loading)
			return [][]media.Track{tracks}, nil, notices
		case s.wall.artistSearch.source != "":
			tracks := s.wallSearchSongs(loading)
			return [][]media.Track{tracks}, nil, notices
		default:
			// A name selected from the library includes all of its sources.
			source = ""
		}
	}
	if source == "" || source == "liked" || source == "mixes" {
		liked, playlists := s.librarySources(s.pluginLibraryEntries())
		entries := liked
		if source == "mixes" {
			mixes = s.svc.Collection.Playlists()
			entries = playlists
		} else {
			lists = append(lists, s.svc.Collection.Liked())
		}
		for _, e := range entries {
			if a := e.account; a != nil && loading(pluginAccountLoad+string(e.Source), e.Name, a.done, a.err) {
				continue
			}
			if source == "mixes" {
				key, l := s.pluginPlaylists(e.Source)
				if !loading(key, e.Name, l.done, l.err) {
					mixes = append(mixes, l.value...)
				}
				continue
			}
			key, l := s.pluginLiked(e.Source)
			if loading(key, e.Name, l.done, l.err) {
				continue
			}
			lists = append(lists, l.value.Tracks)
			if l.value.Next != nil && !loading(key, e.Name, !l.pending && s.likedRequests[key] == nil, nil) {
				label := locales.SearchMoreSongs(e.Name)
				if l.value.failure != nil {
					label = locales.SearchMoreRetry(e.Name)
				}
				notices = append(notices, wallNotice{label, func() { s.nextLiked(key, e.Source, l) }})
			}
		}
	}
	if source == "" || source == "history" {
		recent := s.svc.Collection.History(300)
		tracks := make([]media.Track, len(recent))
		for i, p := range recent {
			tracks[i] = p.Track
		}
		lists = append(lists, tracks)
	}
	if (source == "" || source == "computer") && s.sourceOn(media.SourceFile) {
		s.watchLocalFiles()
		lists = append(lists, s.svc.LocalFiles.Tracks())
	}
	return lists, mixes, notices
}

func (s *shell) recordWall() {
	w := &s.wall
	if w.camera.step == 0 {
		w.camera.step = wallDefaultStep
		w.camera.reset()
	}
	if w.source == "computer" && !s.sourceOn(media.SourceFile) {
		w.source = ""
	}
	source := w.source
	lists, mixes, notices := s.wallLibrary(source)
	if source == "mixes" {
		var records []wallRecord
		for i, p := range mixes {
			records = append(records, wallRecord{title: p.Title, artist: locales.LibraryTrackCount(p.TrackCount), art: p.Artwork, playlist: &mixes[i]})
		}
		s.wallCanvas(records, notices)
		return
	}
	if source == "artist" && w.artist.ID == "" && w.artistSearch.source != "" {
		s.wallCanvas(wallSongs(lists, w.artist.Name), notices)
		return
	}
	if source == "artist" && w.artist.ID != "" {
		s.wallCanvas(wallSongs(lists, ""), notices)
		return
	}
	if source != "" && source != "queue" && source != "artist" {
		s.wallCanvas(wallAlbums(lists), notices)
		return
	}
	// Rebuild on edits, not on ticks or changes of the playing index.
	ui.DynamicOn(func() *player.Item { return s.queueViewKey().head }, func(_ *player.Item) {
		q := s.playback.Queue.Peek().Items
		if source == "queue" {
			var records []wallRecord
			for _, it := range q {
				t := it.Track
				records = append(records, wallRecord{title: t.Title, artist: t.ArtistNames(), art: t.Artwork, uid: it.UID, tracks: []media.Track{t}})
			}
			s.wallCanvas(records, notices)
			return
		}
		tracks := make([]media.Track, len(q))
		for i, it := range q {
			tracks[i] = it.Track
		}
		all := append(lists, tracks)
		if source == "artist" {
			s.wallCanvas(wallSongs(all, w.artist.Name), notices)
			return
		}
		s.wallCanvas(wallAlbums(all), notices)
	})
}

// Decode only cached or local covers in the background. Publish one order
// per request so individual network completions cannot move a clicked tile.
func (s *shell) sortWallColors(records []wallRecord, publish func([]wallRecord)) {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	src := keptArt{s.localArt, tasteCache{s.svc.System.Artwork()}}
	px := bucket(s.artPixels(3*s.wall.camera.step - wallGap))
	go func() {
		type sample struct {
			index int
			rank  float64
		}
		samples := make([]sample, len(records))
		colors := map[string]float64{"": 400}
		for i, r := range records {
			if ctx.Err() != nil {
				return
			}
			url := artworkURL(r.art, px)
			if _, ok := colors[url]; !ok {
				colors[url] = 400
				if img, err := src.Image(ctx, url); err == nil {
					h, sat, l := rgbToHSL(color.NRGBA(artwork.Pick(img)))
					if sat < 0.15 {
						h = 360 + l
					}
					colors[url] = h
				}
			}
			samples[i] = sample{i, colors[url]}
		}
		slices.SortStableFunc(samples, func(a, b sample) int { return cmp.Compare(a.rank, b.rank) })
		sorted := make([]wallRecord, len(records))
		for i, item := range samples {
			sorted[i] = records[item.index]
		}
		if ctx.Err() != nil {
			return
		}
		s.postUI(func() {
			if ctx.Err() == nil {
				publish(sorted)
			}
		})
	}()
}

func (s *shell) wallCanvas(records []wallRecord, notices []wallNotice) {
	w := &s.wall
	var artist media.Artist
	if w.source == "artist" && w.artist.ID != "" && (!w.mosaic || len(records) == 0) {
		artist = s.wallArtistInfo()
		records = w.artistRecords(artist, records)
	}
	canvas := ui.Box().Key("record-wall").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Background(s.lk.bg))
	canvas.Children(func() {
		if len(records) == 0 {
			s.emptyWall(notices)
			s.wallTools(nil, notices)
			return
		}
		if w.order == "shuffle" && w.source != "queue" {
			rand.New(rand.NewPCG(w.seed, 1)).Shuffle(len(records), func(i, j int) { records[i], records[j] = records[j], records[i] })
		}
		show := func(items []wallRecord) {
			if w.mosaic {
				s.wallGrid(items, notices)
			} else {
				s.wallShelves(items, notices, artist)
			}
		}
		if w.order == "color" && w.source != "queue" {
			sorted := ui.NewSignalFunc(records, nil)
			s.sortWallColors(records, func(rs []wallRecord) { sorted.Set(rs) })
			ui.Dynamic(func() { show(sorted.Get()) })
		} else {
			show(records)
		}
	})
}
