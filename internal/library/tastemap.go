package library

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TasteRange selects the same rolling window as Stats (zero for all
// available plays), or a local calendar year as in Recap.
type TasteRange struct{ Days, Year int }

type tasteKey struct {
	TasteRange
	minute int64
	loc    *time.Location
}

// TasteMap ranks artists by plays. Links index Artists and run strongest
// first. Keep even the weaker pairs for the artist details and clustering.
type TasteMap struct {
	Artists []TasteArtist
	Links   []TasteLink
}

type TasteArtist struct {
	ArtistPlays
	Minutes int
	Group   int // zero-based, largest group first
	Artwork []media.Image
}

type TasteLink struct {
	A, B                  int
	Together, Consecutive int
}

// Weight gives a shared credit more influence than a transition in a queue.
func (e TasteLink) Weight() int { return 3*e.Together + e.Consecutive }

// TasteMap runs only for the stats view. Ordinary stats callers do not
// pay for constructing the graph or looking up its representative covers.
func (l *Library) TasteMap(r TasteRange) TasteMap {
	now, v := l.now(), l.plays.view()
	key := tasteKey{TasteRange: r, loc: now.Location()}
	if r.Days > 0 && r.Year == 0 {
		key.minute = now.Unix() / 60
	}
	m := memoized(&l.memo, l.stampOf(v), &l.memo.taste, key, func() TasteMap {
		from, until := int64(math.MinInt64), int64(math.MaxInt64)
		if r.Year != 0 {
			from = time.Date(r.Year, 1, 1, 0, 0, 0, 0, key.loc).Unix()
			until = time.Date(r.Year+1, 1, 1, 0, 0, 0, 0, key.loc).Unix()
		} else if r.Days > 0 {
			from = now.AddDate(0, 0, -r.Days).Unix()
		}
		graph, covers := countTaste(v, from, until)
		// completeTracks expects unique track IDs. A duet may supply both covers.
		var tracks []TrackPlays
		index := map[string]int{}
		for _, id := range covers {
			if _, ok := index[id]; !ok && id != "" {
				index[id] = len(tracks)
				tracks = append(tracks, TrackPlays{Track: media.Track{ID: id}})
			}
		}
		l.completeTracks(tracks)
		for i, id := range covers {
			if j, ok := index[id]; ok {
				graph.Artists[i].Artwork = tracks[j].Track.Artwork
			}
		}
		return graph
	})
	m.Artists = slices.Clone(m.Artists)
	for i := range m.Artists {
		m.Artists[i].Artwork = slices.Clone(m.Artists[i].Artwork)
	}
	m.Links = slices.Clone(m.Links)
	return m
}

func tasteCredit(a media.Ref) bool {
	name := strings.TrimSpace(a.Name)
	return name != "" && !strings.EqualFold(name, "Unknown artist") && (a.ID != "" || !strings.EqualFold(name, "Various artists"))
}

// countTaste first ranks by name, like tops, then builds pairs only among
// the top 60. Work on credits is per distinct logged track, not per play.
func countTaste(v playsView, from, until int64) (TasteMap, []string) {
	counts := make([]int, len(v.tracks))
	var order []int32
	for _, p := range slices.Backward(v.plays) {
		if p.at < from || p.at >= until || v.tracks[p.track].IsEpisode() {
			continue
		}
		if counts[p.track] == 0 {
			order = append(order, p.track)
		}
		counts[p.track]++
	}
	type total struct {
		ArtistPlays
		ms int64
	}
	sums := map[string]*total{}
	for _, i := range order {
		t, n := v.tracks[i], counts[i]
		seen := map[string]bool{}
		for _, a := range t.Artists {
			if !tasteCredit(a) {
				continue
			}
			s := sums[a.Name]
			if s == nil {
				s = &total{}
				sums[a.Name] = s
			}
			if s.Artist.ID == "" {
				s.Artist = a
			}
			if seen[a.Name] {
				continue
			}
			seen[a.Name] = true
			s.Plays += n
			s.ms += int64(max(0, t.DurationMs)) * int64(n)
		}
	}
	ranked := topOf(sums, 60, func(a, b *total) int {
		return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.Artist.Name, b.Artist.Name))
	})
	graph := TasteMap{Artists: make([]TasteArtist, len(ranked))}
	byName := map[string]int{}
	for i, s := range ranked {
		graph.Artists[i] = TasteArtist{ArtistPlays: s.ArtistPlays, Minutes: int(s.ms / 60000)}
		byName[s.Artist.Name] = i
	}
	pairs := map[[2]int]*TasteLink{}
	pair := func(i, j int) *TasteLink {
		key := [2]int{min(i, j), max(i, j)}
		if pairs[key] == nil {
			pairs[key] = &TasteLink{A: key[0], B: key[1]}
		}
		return pairs[key]
	}
	// Zero means the original first credit is absent or outside the map.
	first := make([]int, len(v.tracks))
	covers := make([]string, min(24, len(ranked)))
	tracks := make([]map[string]int, len(covers))
	for i := range tracks {
		tracks[i] = map[string]int{}
	}
	for _, i := range order {
		t, n := v.tracks[i], counts[i]
		var ids []int
		for j, a := range t.Artists {
			id, ok := byName[a.Name]
			if !ok || !tasteCredit(a) || slices.Contains(ids, id) {
				continue
			}
			if j == 0 {
				first[i] = id + 1
			}
			if id < len(covers) && t.ID != "" {
				m := tracks[id]
				m[t.ID] += n
				if best := covers[id]; m[t.ID] > m[best] || m[t.ID] == m[best] && t.ID < best {
					covers[id] = t.ID
				}
			}
			for _, other := range ids {
				pair(id, other).Together += n
			}
			ids = append(ids, id)
		}
	}
	// Compare original neighbours. Removing an episode or an unranked
	// artist before this pass would fabricate a transition across it.
	for i := 1; i < len(v.plays); i++ {
		prev, cur := v.plays[i-1], v.plays[i]
		a, b := first[prev.track], first[cur.track]
		if a == 0 || b == 0 || a == b || prev.at < from || cur.at >= until || cur.at < prev.at {
			continue
		}
		window := int64(max(0, v.tracks[prev.track].DurationMs)/1000) + 15*60
		if cur.at-prev.at <= window {
			pair(a-1, b-1).Consecutive++
		}
	}
	for _, e := range pairs {
		graph.Links = append(graph.Links, *e)
	}
	slices.SortFunc(graph.Links, func(a, b TasteLink) int { return cmp.Or(cmp.Compare(b.Weight(), a.Weight()), a.A-b.A, a.B-b.B) })
	graph.cluster()
	return graph, covers
}

// Propagate labels in a fixed order, least played first. In-place updates
// keep a two-artist component from swapping labels every round.
func (m TasteMap) cluster() {
	n := len(m.Artists)
	neighbors := make([][]TasteLink, n)
	for _, e := range m.Links {
		neighbors[e.A] = append(neighbors[e.A], e)
		neighbors[e.B] = append(neighbors[e.B], e)
	}
	for i := range m.Artists {
		m.Artists[i].Group = i
	}
	votes := make([]int, n)
	for range 12 {
		changed := false
		for i, artist := range slices.Backward(m.Artists) {
			clear(votes)
			best := artist.Group
			for _, e := range neighbors[i] {
				label := m.Artists[e.A+e.B-i].Group
				votes[label] += e.Weight()
				if votes[label] > votes[best] || votes[label] == votes[best] && m.Artists[label].Artist.Name < m.Artists[best].Artist.Name {
					best = label
				}
			}
			if best != artist.Group {
				m.Artists[i].Group = best
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	// Groups of equal size keep the order of their highest ranked member.
	var labels []int
	sizes := make([]int, n)
	for _, a := range m.Artists {
		if sizes[a.Group] == 0 {
			labels = append(labels, a.Group)
		}
		sizes[a.Group]++
	}
	slices.SortStableFunc(labels, func(a, b int) int { return sizes[b] - sizes[a] })
	for i := range m.Artists {
		m.Artists[i].Group = slices.Index(labels, m.Artists[i].Group)
	}
}
