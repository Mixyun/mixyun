package match

// Cross-platform aggregation of search results: one logical song with its
// versions on every service that found it, keeping each platform's original
// track and source. Merging uses the same recording rules as scoring, so a
// live take, a cover or an instrumental is never folded into the studio
// recording, while aliases, script differences and featured-credit layouts
// are folded together.

import (
	"sort"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// SourceResults is one service's search results.
type SourceResults struct {
	Source  media.Source        `json:"source"`
	Results media.SearchResults `json:"results"`
}

// PlatformTrack is one platform's original entry in an aggregated song.
type PlatformTrack struct {
	Source media.Source `json:"source"`
	Track  media.Track  `json:"track"`
	// Score is how closely this entry matches the group's representative,
	// 0 to 1.
	Score float64 `json:"score"`
}

// AggregatedTrack is one logical song found by one or more services.
type AggregatedTrack struct {
	// Key is a deterministic identity of the logical song: canonical title,
	// artists, version kind, and the recording's ISRC or length bucket where
	// the title alone could name two recordings.
	Key        string          `json:"key"`
	Title      string          `json:"title"`
	Artists    []media.Ref     `json:"artists"`
	Album      *media.Ref      `json:"album,omitempty"`
	DurationMs int             `json:"durationMs"`
	ISRC       string          `json:"isrc,omitempty"`
	Version    VersionKind     `json:"version"`
	Platforms  []PlatformTrack `json:"platforms"`
}

// Aggregate merges search results across services into logical songs.
// Every original track and its source are kept in Platforms; the output
// order, representative choice and key are deterministic regardless of the
// order of the input.
func Aggregate(sources []SourceResults) []AggregatedTrack {
	type hit struct {
		source media.Source
		track  media.Track
	}
	var hits []hit
	seen := map[string]bool{}
	add := func(source media.Source, track media.Track) {
		key := string(source) + "\x00" + track.ID
		if track.ID == "" {
			key = string(source) + "\x00" + track.Title + "\x00" + track.ArtistNames() + "\x00" + strconv.Itoa(track.DurationMs)
		}
		if seen[key] {
			return
		}
		seen[key] = true
		hits = append(hits, hit{source: source, track: track})
	}
	for _, sr := range sources {
		for _, t := range sr.Results.Tracks {
			add(sr.Source, t)
		}
		for _, t := range sr.Results.Videos {
			add(sr.Source, t)
		}
	}
	// Best representatives first: audio tracks, with an ISRC and an album,
	// then a stable source and ID order.
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.track.Video != b.track.Video {
			return !a.track.Video
		}
		if (a.track.ISRC != "") != (b.track.ISRC != "") {
			return a.track.ISRC != ""
		}
		if (a.track.Album != nil) != (b.track.Album != nil) {
			return a.track.Album != nil
		}
		if (a.track.DurationMs > 0) != (b.track.DurationMs > 0) {
			return a.track.DurationMs > 0
		}
		if a.source != b.source {
			return a.source < b.source
		}
		if a.track.ID != b.track.ID {
			return a.track.ID < b.track.ID
		}
		if a.track.Title != b.track.Title {
			return a.track.Title < b.track.Title
		}
		if a.track.ArtistNames() != b.track.ArtistNames() {
			return a.track.ArtistNames() < b.track.ArtistNames()
		}
		return a.track.DurationMs < b.track.DurationMs
	})

	type group struct {
		rep   media.Track
		items []PlatformTrack
	}
	var groups []*group
	for _, h := range hits {
		var target *group
		for _, g := range groups {
			if SameRecording(g.rep, h.track) {
				target = g
				break
			}
		}
		if target == nil {
			target = &group{rep: h.track}
			groups = append(groups, target)
		}
		target.items = append(target.items, PlatformTrack{
			Source: h.source,
			Track:  h.track,
			Score:  Evaluate(target.rep, h.track).Score,
		})
	}

	out := make([]AggregatedTrack, 0, len(groups))
	for _, g := range groups {
		rep := g.rep
		v := ParseVersion(rep.Title)
		// Sort platforms by source then original ID for stable output.
		sort.SliceStable(g.items, func(i, j int) bool {
			if g.items[i].Source != g.items[j].Source {
				return g.items[i].Source < g.items[j].Source
			}
			return g.items[i].Track.ID < g.items[j].Track.ID
		})
		out = append(out, AggregatedTrack{
			Key:        aggregateKey(rep, v),
			Title:      rep.Title,
			Artists:    append([]media.Ref(nil), rep.Artists...),
			Album:      rep.Album,
			DurationMs: rep.DurationMs,
			ISRC:       rep.ISRC,
			Version:    v.Kind,
			Platforms:  g.items,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		if len(out[i].Platforms) == 0 || len(out[j].Platforms) == 0 {
			return len(out[i].Platforms) > len(out[j].Platforms)
		}
		return out[i].Platforms[0].Track.ID < out[j].Platforms[0].Track.ID
	})
	// Distinct edits can fall into the same ten-second bucket. Keep the
	// normal key stable unless two groups would share a UI expansion state.
	var lastKey string
	for i := range out {
		original := out[i].Key
		if original == lastKey {
			rep := out[i].Platforms[0]
			out[i].Key += "|upload:" + string(rep.Source) + ":" + rep.Track.ID + ":" + strconv.Itoa(rep.Track.DurationMs)
		}
		lastKey = original
	}
	return out
}

// AggregateMap aggregates results keyed by source, in deterministic source
// order.
func AggregateMap(results map[media.Source]media.SearchResults) []AggregatedTrack {
	sources := make([]media.Source, 0, len(results))
	for s := range results {
		sources = append(sources, s)
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i] < sources[j] })
	in := make([]SourceResults, 0, len(sources))
	for _, s := range sources {
		in = append(in, SourceResults{Source: s, Results: results[s]})
	}
	return Aggregate(in)
}

func aggregateKey(rep media.Track, v Version) string {
	title := titleKey(normalize(v.BaseTitle))
	if title == "" {
		title = normalize(rep.Title)
	}
	var artists []string
	for _, a := range rep.Artists {
		artists = append(artists, artistNames(a.Name)...)
	}
	artists = append(artists, identitiesNames(v.Featured)...)
	sort.Strings(artists)
	artists = dedupeSorted(artists)
	version := string(v.Kind)
	if version == "" {
		version = string(VersionOriginal)
	}
	if v.Identity != "" {
		version += ":" + v.Identity
	}
	key := title + "|" + strings.Join(artists, ",") + "|" + version
	// Recordings the title cannot tell apart get what does: an ISRC when
	// the representative has one, else its length in ten-second steps, which
	// keeps two takes of one title far apart in length on separate keys.
	if isrc := normalizeISRC(rep.ISRC); isrc != "" {
		return key + "|isrc:" + isrc
	}
	if take := albumTake(rep.Album); take != "" && v.IsOriginal() && !rep.Video {
		key += "|take:" + take
	}
	if rep.DurationMs > 0 {
		return key + "|dur:" + strconv.Itoa((rep.DurationMs+5000)/10000)
	}
	return key
}

func identitiesNames(featured []string) []string {
	var out []string
	for _, f := range featured {
		out = append(out, artistNames(f)...)
	}
	return out
}

func dedupeSorted(in []string) []string {
	out := in[:0]
	for _, s := range in {
		if len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}
