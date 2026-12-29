package library

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/taste"
)

// TasteRange selects the same rolling window as Stats (zero for all
// available plays), or a local calendar year as in Recap.
type TasteRange struct{ Days, Year int }

type tasteKey struct {
	TasteRange
	minute int64
	loc    *time.Location
}

// TasteMap runs only for the stats view. Ordinary stats callers do not
// pay for constructing the graph or looking up its representative covers.
func (l *Library) TasteMap(r TasteRange) taste.Map {
	now, v := l.now(), l.plays.view()
	key := tasteKey{TasteRange: r, loc: now.Location()}
	if r.Days > 0 && r.Year == 0 {
		key.minute = now.Unix() / 60
	}
	m := memoized(&l.memo, l.stampOf(v), &l.memo.taste, key, func() taste.Map {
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
				graph.Artists[i].Cover = tracks[j].Track.Artwork
			}
		}
		return taste.Build(graph)
	})
	return m.Clone()
}

// countTaste first ranks by name, like tops, then builds pairs only among
// the top 60. Work on credits is per distinct logged track, not per play.
func countTaste(v playsView, from, until int64) (taste.Input, []string) {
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
			if taste.Excluded(a) {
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
	ranked := topOf(sums, taste.MaxStars, func(a, b *total) int {
		return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.Artist.Name, b.Artist.Name))
	})
	graph := taste.Input{Artists: make([]taste.Artist, len(ranked))}
	byName := map[string]int{}
	for i, s := range ranked {
		graph.Artists[i] = taste.Artist{Artist: s.Artist, Plays: s.Plays, Minutes: int(s.ms / 60000)}
		byName[s.Artist.Name] = i
	}
	pairs := map[[2]int]*taste.Bond{}
	pair := func(i, j int) *taste.Bond {
		key := [2]int{min(i, j), max(i, j)}
		if pairs[key] == nil {
			pairs[key] = &taste.Bond{A: key[0], B: key[1]}
		}
		return pairs[key]
	}
	// Zero means the original first credit is absent or outside the map.
	first := make([]int, len(v.tracks))
	covers := make([]string, min(taste.CoverStars, len(ranked)))
	tracks := make([]map[string]int, len(covers))
	for i := range tracks {
		tracks[i] = map[string]int{}
	}
	for _, i := range order {
		t, n := v.tracks[i], counts[i]
		var ids []int
		for j, a := range t.Artists {
			id, ok := byName[a.Name]
			if !ok || taste.Excluded(a) || slices.Contains(ids, id) {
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
		graph.Bonds = append(graph.Bonds, *e)
	}
	return graph, covers
}
