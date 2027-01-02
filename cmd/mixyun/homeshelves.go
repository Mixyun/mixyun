package main

// Home's shelves, in groups that come at once, and the order Home shows
// them in: the user's arrangement first (homelayout.go), then the rest of
// each group in its own order.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

// readHomePlaylist and readHomeArtist read the playlist and the artist of
// a shelf the user added; tests answer for the services.
var (
	readHomePlaylist = func(s *shell, ctx context.Context, id string) (media.Playlist, error) {
		return s.svc.Catalog.PlaylistStart(ctx, id)
	}
	readHomeArtist = func(s *shell, ctx context.Context, id string) (media.Artist, error) {
		return s.svc.Catalog.Artist(ctx, id)
	}
)

// homeAddedItems is how many items a shelf the user added shows at most:
// a playlist's first tracks, an artist's newest releases.
const homeAddedItems = 40

// homeGroup is a group of Home's shelves that come at once: the user's
// own, a service's, or a shelf the user added, which comes on its own and
// shows only where they put it.
type homeGroup struct {
	// key is what it fetches: a refresh or try again asks for it again.
	key string
	// source is the pivot that keeps it, or "" for every pivot.
	source  media.Source
	done    bool
	err     error
	shelves []homeShelf
	// added is set for a shelf the user added, titled title.
	added bool
	title string
}

// homeShelf is a shelf of Home: its key, the key of its state in the
// window, and what it shows; or, as the new releases do, how it shows.
type homeShelf struct {
	key, ui, title string
	// source is the pivot that keeps it, or "" for every pivot: the new
	// releases keep each pivot's own.
	source  media.Source
	shelf   media.Shelf
	pending bool
	// build, if set, shows it, of the pivot's source, and returns how
	// many items it shows.
	build func(key string, source media.Source) int
}

// Resolve titles after reading the library cache or a saved layout.
func localShelfTitle(key, fallback string) string {
	switch key {
	case homeFeatured:
		return locales.HomeFeaturedTracks()
	case homeRecommendations:
		return locales.HomeRecommendations()
	case homeRecent:
		return locales.HomeEditRecent()
	case homeMixes:
		return locales.RailYourMixes()
	default:
		return fallback
	}
}

// homeGroups returns Home's groups in their own order: the user's own
// shelves, then Spotify's and YouTube Music's, then those the user added
// in layout, which show only where they put them.
func (s *shell) homeGroups(layout []settings.HomeShelf, playlistSources []pluginsources.Entry) []*homeGroup {
	yours := &homeGroup{key: "home-yours", done: true}
	local := s.localShelves()
	for i, key := range shelfKeys(local) {
		if s.phone.on && key == homeRecent {
			continue
		}
		sh := local[i]
		sh.Title = localShelfTitle(key, sh.Title)
		yours.shelves = append(yours.shelves, homeShelf{key: key, ui: "home-yours-" + count(i), title: sh.Title, source: sh.Source, shelf: sh})
	}
	// The new releases of the artists followed show at once too, as the
	// last run found them, until this run's look comes.
	if len(s.newReleases()) > 0 {
		yours.shelves = append(yours.shelves, homeShelf{key: homeReleases, ui: "home-releases", title: locales.ShelvesNewReleases(), build: s.releasesShelf})
	}
	groups := []*homeGroup{yours}
	// Each service's shelves come on their own: one that fails leaves the
	// others, and keeps its own of before on a refresh. Each group keeps
	// keys of its own, which shelves coming or going in another don't
	// move.
	for _, sv := range []struct {
		source media.Source
		key    string
		get    func(ctx context.Context) ([]media.Shelf, error)
	}{
		{media.SourceSpotify, "home:spotify", s.svc.Catalog.SpotifyHome},
		{media.SourceYouTube, "home:youtube", s.svc.Catalog.YouTubeHome},
	} {
		if !s.sourceOn(sv.source) {
			continue // turned off: not even fetched
		}
		l := fetch(s, sv.key, sv.get)
		g := &homeGroup{key: sv.key, source: sv.source, done: l.done, err: l.err}
		for i, key := range shelfKeys(l.value) {
			sh := l.value[i]
			g.shelves = append(g.shelves, homeShelf{key: key, ui: sv.key + "-" + count(i), title: sh.Title, source: sh.Source, shelf: sh})
		}
		groups = append(groups, g)
	}
	var feeds [][]media.Track
	var version strings.Builder
	for _, entry := range s.a.PluginSources().List() {
		if !entry.Home || !s.sourceOn(entry.Source) {
			continue
		}
		key := "plugin-home:" + string(entry.Source)
		s.keepFresh(key, homeFresh)
		l := fetch(s, key, func(ctx context.Context) ([]media.Shelf, error) {
			return libraryRead(s.svc.Catalog.PluginHome(ctx, entry))
		})
		g := &homeGroup{key: key, source: entry.Source, done: l.done, err: l.err}
		for i, shelfKey := range shelfKeys(l.value) {
			sh := l.value[i]
			if sh.Key == app.HomeForYou {
				var tracks []media.Track
				for _, it := range sh.Items {
					if it.Track != nil {
						tracks = append(tracks, *it.Track)
					}
				}
				if len(tracks) > 0 {
					feeds = append(feeds, tracks)
					fmt.Fprintf(&version, "%s:%d;", entry.Source, l.at.UnixNano())
				}
			}
			g.shelves = append(g.shelves, homeShelf{key: shelfKey, ui: "home-" + shelfKey, title: sh.Title, source: sh.Source, shelf: sh})
		}
		groups = append(groups, g)
	}
	if len(feeds) > 0 {
		// Re-rank off the UI thread. Keep an explicit pending state until
		// ranking finishes so Home never briefly reports an empty library.
		fmt.Fprint(&version, s.svc.Collection.Version(), "/", s.svc.Roam.Version(), "/", s.svc.Roam.Mode(), "/", s.set.Quality, "/", s.a.RecordingRevision(), "/", s.a.PluginSources().Revision(), s.set.HideExplicit, s.set.SkipDisliked)
		const key = "plugin-home-recommendations"
		if v := version.String(); v != s.home.featuredVersion {
			s.home.featuredVersion = v
			delete(s.loads, key)
		}
		l := fetch(s, key, func(ctx context.Context) ([]media.Track, error) { return s.svc.Catalog.HomeRecommendations(ctx, feeds) })
		if len(l.value) > 0 || !l.done {
			sh := media.Shelf{Title: locales.HomeFeaturedTracks(), Key: app.HomeForYou}
			for i := range l.value {
				sh.Items = append(sh.Items, media.Item{Kind: media.ItemTrack, Track: &l.value[i]})
			}
			yours.shelves = append(yours.shelves, homeShelf{key: homeFeatured, ui: key, title: sh.Title, shelf: sh, pending: !l.done})
		}
	}
	// The editor and the page share this default order. Saved positions
	// and hidden shelves still take precedence in homePlaces.
	if s.phone.on {
		rank := func(sh homeShelf) int {
			switch sh.key {
			case homeFeatured:
				return 0
			case homeRecommendations:
				return 1
			default:
				return 2
			}
		}
		slices.SortStableFunc(yours.shelves, func(a, b homeShelf) int { return cmp.Compare(rank(a), rank(b)) })
	}
	for _, entry := range playlistSources {
		key, l := s.pluginPlaylists(entry.Source)
		g := &homeGroup{key: key, source: entry.Source, done: l.done, err: l.err}
		if entry.Source == bilibiliSource {
			for _, group := range bilibiliGroups(l.value) {
				g.shelves = append(g.shelves, homeShelf{key: group.key, ui: group.key, title: group.title, source: entry.Source,
					build: func(_ string, _ media.Source) int {
						s.bilibiliSection(group)
						return len(group.lists)
					}})
			}
		} else if len(l.value) > 0 {
			playlists := l.value[:min(len(l.value), homeAddedItems)]
			items := make([]media.Item, len(playlists))
			for i := range playlists {
				items[i] = media.Item{Kind: media.ItemPlaylist, Playlist: &playlists[i]}
			}
			title := locales.HomeSourcePlaylists(entry.Name)
			g.shelves = []homeShelf{{key: string(entry.Source) + ":personal-playlists", ui: key,
				title: title, source: entry.Source, shelf: media.Shelf{Title: title, Source: entry.Source, Items: items}}}
		}
		groups = append(groups, g)
	}
	for _, e := range layout {
		if !e.Hidden && addedKind(e.Key) && s.sourceOn(keySource(e.Key)) {
			groups = append(groups, s.addedGroup(e))
		}
	}
	return groups
}

// homePlace is a place on Home: a shelf, or a group that failed, which
// tells why, or one that still loads, which holds back those after it as
// they'd move once it came.
type homePlace struct {
	shelf *homeShelf
	group *homeGroup
}

// homePlaces returns what Home shows, of the pivot of source ("" for
// every one), in order: the shelves layout places, where it places them,
// then the others of each group, in their own order. A group that failed
// is told of once, at its first place; one that still loads ends them.
func homePlaces(layout []settings.HomeShelf, groups []*homeGroup, source media.Source) []homePlace {
	keeps := func(of media.Source) bool { return source == "" || of == "" || of == source }
	// Each source keeps its original feed. Mixed shows only MixYun Picks
	// in place of those feeds, and Yours shows neither.
	visible := func(sh *homeShelf) bool {
		if sh.key == homeFeatured {
			return source == ""
		}
		if _, _, plugin := media.ParsePluginSource(sh.source); plugin && sh.shelf.Key == app.HomeForYou {
			return source == sh.source
		}
		return keeps(sh.source)
	}
	byKey := map[string]*homeShelf{}
	for _, g := range groups {
		for i := range g.shelves {
			byKey[g.shelves[i].key] = &g.shelves[i]
		}
	}
	placed := make(map[string]bool, len(layout))
	for _, e := range layout {
		placed[e.Key] = true
	}
	var out []homePlace
	told := map[*homeGroup]bool{}
	// reach tells whether the shelves of g may show: once it came, and
	// whether it failed, which it tells of first.
	reach := func(g *homeGroup) bool {
		if !g.done {
			out = append(out, homePlace{group: g})
			if _, _, plugin := media.ParsePluginSource(g.source); plugin {
				return true
			}
			return false
		}
		if g.err != nil && !told[g] {
			told[g] = true
			out = append(out, homePlace{group: g})
		}
		return true
	}
	for _, e := range layout {
		g := groupOf(groups, e.Key)
		if e.Hidden || g == nil || !keeps(g.source) {
			continue
		}
		if !reach(g) {
			return out
		}
		if sh := byKey[e.Key]; sh != nil && visible(sh) {
			out = append(out, homePlace{shelf: sh})
		}
	}
	for _, g := range groups {
		if g.added || !keeps(g.source) {
			continue
		}
		if !reach(g) {
			return out
		}
		for i := range g.shelves {
			if sh := &g.shelves[i]; !placed[sh.key] && visible(sh) {
				out = append(out, homePlace{shelf: sh})
			}
		}
	}
	return out
}

// groupOf returns the group of groups the shelf of key comes in, or nil:
// the shelf the user added of key, or else the group of its source.
func groupOf(groups []*homeGroup, key string) *homeGroup {
	if addedKind(key) {
		for _, g := range groups {
			if g.added && g.key == key {
				return g
			}
		}
		return nil
	}
	source := keySource(key)
	_, _, plugin := media.ParsePluginSource(source)
	for _, g := range groups {
		switch {
		case g.added:
		case plugin:
			if g.source == source && strings.HasPrefix(g.key, "plugin-lists:") == strings.HasSuffix(key, ":personal-playlists") {
				return g
			}
		case source == media.SourceLocal && g.source == "", g.source == source:
			return g
		}
	}
	return nil
}

// addedGroup is the shelf the user added that e names, as it comes: a
// playlist's tracks, or a mix's, an artist's newest albums and singles,
// the tracks played most this month, or the downloads. A playlist's and
// an artist's are fetched by the keys of their pages, "playlist:" and
// "artist:" and their IDs, which their keys on Home are too.
func (s *shell) addedGroup(e settings.HomeShelf) *homeGroup {
	g := &homeGroup{key: e.Key, source: keySource(e.Key), done: true, added: true}
	title := e.Title
	var items []media.Item
	switch {
	case e.Key == homeTopMonth:
		title, items = locales.ShelvesTopMonth(), s.topMonthItems()
	case e.Key == homeDownloads:
		title, items = locales.ShelvesDownloads(), s.downloadedItems()
	case strings.HasPrefix(e.Key, homePlaylist):
		id := strings.TrimPrefix(e.Key, homePlaylist)
		if g.source == media.SourceLocal {
			var ok bool
			if title, items, ok = s.mixShelf(id); !ok {
				g.title = e.Title // a mix deleted since
				return g
			}
			break
		}
		l := fetch(s, e.Key, func(ctx context.Context) (media.Playlist, error) { return readHomePlaylist(s, ctx, id) })
		g.done, g.err = l.done, l.err
		if l.done && l.err == nil {
			title, items = l.value.Title, trackItems(l.value.Tracks)
		}
	case strings.HasPrefix(e.Key, homeArtist):
		id := strings.TrimPrefix(e.Key, homeArtist)
		l := fetch(s, e.Key, func(ctx context.Context) (media.Artist, error) { return readHomeArtist(s, ctx, id) })
		g.done, g.err = l.done, l.err
		if l.done && l.err == nil {
			title, items = locales.ShelvesNewFrom(l.value.Name), newestItems(l.value)
		}
	}
	g.title = title
	if len(items) > homeAddedItems {
		items = items[:homeAddedItems]
	}
	if len(items) > 0 {
		g.shelves = []homeShelf{{key: e.Key, ui: "home-added-" + e.Key, title: title, source: g.source,
			shelf: media.Shelf{Title: title, Source: g.source, Items: items}}}
	}
	return g
}

// trackItems are tracks as the items of a shelf.
func trackItems(tracks []media.Track) []media.Item {
	items := make([]media.Item, len(tracks))
	for i := range tracks {
		items[i] = media.Item{Kind: media.ItemTrack, Track: &tracks[i]}
	}
	return items
}

// newestItems are the albums and singles of the artist a, the newest
// first, as the years their service tells have them.
func newestItems(a media.Artist) []media.Item {
	albums := append(slices.Clone(a.Singles), a.Albums...)
	slices.SortStableFunc(albums, func(x, y media.Album) int { return cmp.Compare(y.Year, x.Year) })
	items := make([]media.Item, len(albums))
	for i := range albums {
		items[i] = media.Item{Kind: media.ItemAlbum, Album: &albums[i]}
	}
	return items
}

// homeMemo is the title and the items of a shelf made of what changes
// seldom, and whether they could be made: they're made again once their
// version changes, or an hour passed.
type homeMemo struct {
	version uint64
	at      time.Time
	title   string
	items   []media.Item
	ok      bool
}

// memo returns the memo of key, made again by build once version changed
// or an hour passed.
func (s *shell) memo(key string, version uint64, build func() homeMemo) homeMemo {
	if s.home.memos == nil {
		s.home.memos = map[string]*homeMemo{}
	}
	m := s.home.memos[key]
	if m == nil || m.version != version || time.Since(m.at) > time.Hour {
		made := build()
		made.version, made.at = version, time.Now()
		m = &made
		s.home.memos[key] = m
	}
	return *m
}

// topMonthItems are the tracks played most these 30 days, as the stats
// count them, the most first.
func (s *shell) topMonthItems() []media.Item {
	return s.memo(homeTopMonth, s.svc.Collection.Version(), func() homeMemo {
		var tracks []media.Track
		for _, tp := range s.svc.Collection.Stats(30).TopTracks {
			tracks = append(tracks, tp.Track)
		}
		return homeMemo{items: trackItems(tracks), ok: true}
	}).items
}

// downloadedItems are the tracks downloaded, the last first.
func (s *shell) downloadedItems() []media.Item {
	return s.memo(homeDownloads, s.kept.Version(), func() homeMemo {
		return homeMemo{items: trackItems(slices.Clone(s.kept.Tracks())), ok: true}
	}).items
}

// mixShelf returns the title and the tracks of the mix of id, as the
// library has them, and whether it still has it.
func (s *shell) mixShelf(id string) (string, []media.Item, bool) {
	m := s.memo(homePlaylist+id, s.svc.Collection.Version(), func() homeMemo {
		p, err := s.svc.Catalog.PlaylistStart(context.Background(), id)
		return homeMemo{title: p.Title, items: trackItems(p.Tracks), ok: err == nil}
	})
	return m.title, m.items, m.ok
}
