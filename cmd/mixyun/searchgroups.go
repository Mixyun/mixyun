package main

import (
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// searchGroupConfidence is the minimum match score required to collapse a
// platform track into an expandable recording group. Lower-scoring matches
// stay as separate search rows so uncertain pairings are never hidden.
const searchGroupConfidence = 0.80

// searchGroupState tracks per-query UI state for expandable recording groups
// so progressive updates neither collapse open groups nor steal focus.
type searchGroupState struct {
	query    string
	order    string
	expanded map[string]bool
	picked   map[string]string
	primary  map[string]string
	rowKey   map[string]string
}

type searchSongGroup struct {
	key       string
	rep       media.Track
	version   match.VersionKind
	platforms []match.PlatformTrack
}

func (st *searchGroupState) prepare(q, order string) {
	if st.query != q {
		*st = searchGroupState{query: q, order: order}
		return
	}
	if st.order != order {
		st.order = order
		st.primary = nil
		st.rowKey = nil
	}
}

func trackIdentityKey(source media.Source, t media.Track) string {
	if t.ID != "" {
		return "id:" + t.ID
	}
	if source == "" {
		source = t.RecordingSource()
	}
	return "raw:" + string(source) + "\x00" + t.Title + "\x00" + t.ArtistNames() + "\x00" + strconv.Itoa(t.DurationMs)
}

func aggregateSearchResponse(r app.SearchResponse) []match.AggregatedTrack {
	bySource := map[media.Source]media.SearchResults{
		media.SourceYouTube: r.YouTube,
		media.SourceSpotify: r.Spotify,
	}
	for source, results := range r.Additional {
		bySource[source] = results
	}
	return match.AggregateMap(bySource)
}

func (s *shell) searchSourceEnabled(source media.Source) bool {
	if _, _, plugin := media.ParsePluginSource(source); plugin {
		return s.pluginSourceOn(source)
	}
	return s.sourceOn(source)
}

func (s *shell) filterAggregatedSources(in []match.AggregatedTrack) []match.AggregatedTrack {
	if len(in) == 0 {
		return nil
	}
	out := make([]match.AggregatedTrack, 0, len(in))
	for _, g := range in {
		var kept []match.PlatformTrack
		for _, p := range g.Platforms {
			if s.searchSourceEnabled(p.Source) {
				kept = append(kept, p)
			}
		}
		if len(kept) == 0 {
			continue
		}
		g.Platforms = kept
		out = append(out, g)
	}
	return out
}

func standaloneSongGroup(p match.PlatformTrack) searchSongGroup {
	v := match.ParseVersion(p.Track.Title)
	return searchSongGroup{
		key:       trackIdentityKey(p.Source, p.Track),
		rep:       p.Track,
		version:   v.Kind,
		platforms: []match.PlatformTrack{p},
	}
}

func representativePlatformTrack(g match.AggregatedTrack, platforms []match.PlatformTrack) media.Track {
	for _, p := range platforms {
		if !p.Track.Video && p.Track.Title == g.Title && p.Track.ISRC == g.ISRC {
			return p.Track
		}
	}
	for _, p := range platforms {
		if !p.Track.Video {
			return p.Track
		}
	}
	return platforms[0].Track
}

// searchGroupsCacheSlots bounds the distinct result orders kept at once: the
// search page may ask for the default order and a sorted/progressive order in
// the same frame, so a single slot would evict itself on every redraw.
const searchGroupsCacheSlots = 4

type searchGroupsCacheEntry struct {
	valid     bool
	signature uint64
	groups    []searchSongGroup
}

// searchGroupsCache keeps the groups searchSongGroups built for recent search
// results and settings, so redraws reuse them until the results change.
type searchGroupsCache struct {
	slots  [searchGroupsCacheSlots]searchGroupsCacheEntry
	next   int
	builds int
	reuses int
}

func (c *searchGroupsCache) get(signature uint64) ([]searchSongGroup, bool) {
	for i := range c.slots {
		entry := &c.slots[i]
		if entry.valid && entry.signature == signature {
			return entry.groups, true
		}
	}
	return nil, false
}

func (c *searchGroupsCache) put(signature uint64, groups []searchSongGroup) {
	c.slots[c.next%len(c.slots)] = searchGroupsCacheEntry{
		valid:     true,
		signature: signature,
		groups:    groups,
	}
	c.next = (c.next + 1) % len(c.slots)
}

type searchGroupHash uint64

const (
	fnvOffset64 = uint64(14695981039346656037)
	fnvPrime64  = uint64(1099511628211)
)

func (h *searchGroupHash) byteValue(b byte) {
	*h = searchGroupHash((uint64(*h) ^ uint64(b)) * fnvPrime64)
}

func (h *searchGroupHash) boolValue(b bool) {
	if b {
		h.byteValue(1)
	} else {
		h.byteValue(0)
	}
}

func (h *searchGroupHash) intValue(n int) {
	h.uintValue(uint64(n))
}

func (h *searchGroupHash) uintValue(n uint64) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], n)
	for _, x := range b {
		h.byteValue(x)
	}
}

func (h *searchGroupHash) stringValue(s string) {
	h.intValue(len(s))
	for i := 0; i < len(s); i++ {
		h.byteValue(s[i])
	}
}

func (h *searchGroupHash) refValue(r *media.Ref) {
	if r == nil {
		h.boolValue(false)
		return
	}
	h.boolValue(true)
	h.stringValue(r.ID)
	h.stringValue(r.Name)
}

func (h *searchGroupHash) trackValue(t media.Track) {
	h.stringValue(string(t.Source))
	h.stringValue(t.ID)
	h.stringValue(t.Title)
	h.intValue(len(t.Artists))
	for _, a := range t.Artists {
		h.stringValue(a.ID)
		h.stringValue(a.Name)
	}
	h.refValue(t.Album)
	h.intValue(t.DurationMs)
	h.intValue(len(t.Artwork))
	for _, img := range t.Artwork {
		h.stringValue(img.URL)
		h.intValue(img.Width)
		h.intValue(img.Height)
	}
	h.boolValue(t.Explicit)
	h.boolValue(t.Video)
	h.stringValue(t.VideoType)
	h.intValue(int(t.Plays))
	h.stringValue(t.URL)
	h.stringValue(t.ISRC)
	h.stringValue(t.EntryID)
	h.boolValue(t.Removable)
	h.stringValue(t.Genre)
	h.stringValue(t.Language)
}

func (s *shell) searchGroupsSignature(found app.SearchResponse, r media.SearchResults) uint64 {
	h := searchGroupHash(fnvOffset64)
	h.uintValue(s.a.RecordingRevision())
	h.boolValue(s.set.HideExplicit)
	h.intValue(len(found.Aggregated))
	for _, agg := range found.Aggregated {
		h.stringValue(agg.Key)
		h.stringValue(agg.Title)
		h.intValue(len(agg.Artists))
		for _, a := range agg.Artists {
			h.stringValue(a.ID)
			h.stringValue(a.Name)
		}
		h.refValue(agg.Album)
		h.intValue(agg.DurationMs)
		h.stringValue(agg.ISRC)
		h.stringValue(string(agg.Version))
		h.intValue(len(agg.Platforms))
		for _, p := range agg.Platforms {
			h.stringValue(string(p.Source))
			h.boolValue(s.searchSourceEnabled(p.Source))
			h.uintValue(math.Float64bits(p.Score))
			h.trackValue(p.Track)
		}
	}
	h.intValue(len(r.Tracks))
	for _, t := range r.Tracks {
		h.trackValue(t)
	}
	return uint64(h)
}

// searchSongGroups builds the ordered song rows/groups from Aggregated while
// preserving r.Tracks's relevance/progressive/sort order and keeping
// low-confidence matches or distinct recordings separate. The built groups
// are cached until the results or source settings change.
func (s *shell) searchSongGroups(found app.SearchResponse, r media.SearchResults) []searchSongGroup {
	sig := s.searchGroupsSignature(found, r)
	cache := &s.searchGroupsCache
	if groups, ok := cache.get(sig); ok {
		cache.reuses++
		return slices.Clone(groups)
	}
	groups := s.buildSearchSongGroups(found, r)
	cache.put(sig, groups)
	cache.builds++
	return slices.Clone(groups)
}

func (s *shell) buildSearchSongGroups(found app.SearchResponse, r media.SearchResults) []searchSongGroup {
	rankByKey := make(map[string]int, len(r.Tracks))
	for i, t := range r.Tracks {
		k := trackIdentityKey(t.RecordingSource(), t)
		if _, exists := rankByKey[k]; !exists {
			rankByKey[k] = i
		}
	}

	type rankedGroup struct {
		rank  int
		group searchSongGroup
	}
	var out []rankedGroup
	used := make(map[string]bool, len(r.Tracks))

	for _, agg := range found.Aggregated {
		var filtered []match.PlatformTrack
		seen := map[string]bool{}
		hasSong := false
		for _, p := range agg.Platforms {
			if !s.searchSourceEnabled(p.Source) || s.hides(p.Track) || s.a.RecordingChoice(p.Track.ID).Separate {
				continue
			}
			k := trackIdentityKey(p.Source, p.Track)
			if seen[k] {
				continue
			}
			seen[k] = true
			if _, ok := rankByKey[k]; ok {
				hasSong = true
			}
			filtered = append(filtered, p)
		}
		if !hasSong || len(filtered) == 0 {
			continue
		}

		repTrack := representativePlatformTrack(agg, filtered)
		var high, low []match.PlatformTrack
		for _, p := range filtered {
			if p.Score >= searchGroupConfidence && match.SameRecording(repTrack, p.Track) {
				high = append(high, p)
			} else {
				low = append(low, p)
			}
		}

		grouped := false
		if len(high) >= 2 {
			minRank := len(r.Tracks)
			for _, p := range high {
				if rank, ok := rankByKey[trackIdentityKey(p.Source, p.Track)]; ok && rank < minRank {
					minRank = rank
				}
			}
			if minRank < len(r.Tracks) {
				for _, p := range high {
					used[trackIdentityKey(p.Source, p.Track)] = true
				}
				out = append(out, rankedGroup{
					rank: minRank,
					group: searchSongGroup{
						key:       agg.Key,
						rep:       repTrack,
						version:   agg.Version,
						platforms: high,
					},
				})
				grouped = true
			}
		}
		if !grouped {
			low = append(high, low...)
		}

		for _, p := range low {
			k := trackIdentityKey(p.Source, p.Track)
			rank, ok := rankByKey[k]
			if !ok || used[k] {
				continue
			}
			used[k] = true
			out = append(out, rankedGroup{
				rank:  rank,
				group: standaloneSongGroup(p),
			})
		}
	}

	for i, t := range r.Tracks {
		k := trackIdentityKey(t.RecordingSource(), t)
		if used[k] {
			continue
		}
		used[k] = true
		out = append(out, rankedGroup{
			rank: i,
			group: standaloneSongGroup(match.PlatformTrack{
				Source: t.RecordingSource(),
				Track:  t,
				Score:  1,
			}),
		})
	}

	slices.SortStableFunc(out, func(a, b rankedGroup) int {
		return a.rank - b.rank
	})
	groups := make([]searchSongGroup, len(out))
	for i := range out {
		groups[i] = out[i].group
	}
	return groups
}

func (g searchSongGroup) containsTrackID(id string) bool {
	if id == "" {
		return false
	}
	for _, p := range g.platforms {
		if p.Track.ID == id {
			return true
		}
	}
	return false
}

func (target searchPlayTarget) keepGroupPosition(groups []searchSongGroup, pivot string) {
	if target.trackID == "" || target.pivot != pivot || target.index >= len(groups) {
		return
	}
	if groups[target.index].containsTrackID(target.trackID) {
		return
	}
	index := slices.IndexFunc(groups, func(g searchSongGroup) bool {
		return g.containsTrackID(target.trackID)
	})
	if index < 0 {
		return
	}
	group := groups[index]
	if index > target.index {
		copy(groups[target.index+1:index+1], groups[target.index:index])
	} else {
		copy(groups[index:target.index], groups[index+1:target.index+1])
	}
	groups[target.index] = group
}

func (s *shell) isSearchGroupExpanded(g searchSongGroup) bool {
	st := &s.searchGroups
	if st.expanded[g.key] {
		return true
	}
	for _, p := range g.platforms {
		if st.expanded[trackIdentityKey(p.Source, p.Track)] {
			return true
		}
	}
	return false
}

func (s *shell) toggleSearchGroup(g searchSongGroup) {
	st := &s.searchGroups
	if s.isSearchGroupExpanded(g) {
		delete(st.expanded, g.key)
		for _, p := range g.platforms {
			delete(st.expanded, trackIdentityKey(p.Source, p.Track))
		}
		return
	}
	if st.expanded == nil {
		st.expanded = map[string]bool{}
	}
	st.expanded[g.key] = true
	for _, p := range g.platforms {
		st.expanded[trackIdentityKey(p.Source, p.Track)] = true
	}
}

func (s *shell) pickSearchTrack(g searchSongGroup, chosen media.Track) {
	st := &s.searchGroups
	id := trackIdentityKey(chosen.RecordingSource(), chosen)
	if st.picked == nil {
		st.picked = map[string]string{}
	}
	if st.primary == nil {
		st.primary = map[string]string{}
	}
	st.picked[g.key] = id
	for _, p := range g.platforms {
		k := trackIdentityKey(p.Source, p.Track)
		st.picked[k] = id
		st.primary[k] = id
	}
}

func (s *shell) activeGroupTrack(g searchSongGroup, order string) media.Track {
	if len(g.platforms) == 0 {
		return g.rep
	}
	st := &s.searchGroups
	if st.primary == nil {
		st.primary = map[string]string{}
	}
	if len(g.platforms) == 1 {
		k := trackIdentityKey(g.platforms[0].Source, g.platforms[0].Track)
		if st.primary[k] == "" {
			st.primary[k] = k
		}
		return g.platforms[0].Track
	}

	setPrimary := func(chosen media.Track) media.Track {
		ck := trackIdentityKey(chosen.RecordingSource(), chosen)
		for _, p := range g.platforms {
			st.primary[trackIdentityKey(p.Source, p.Track)] = ck
		}
		return chosen
	}

	if cur, ok := s.st.Current(); ok && g.containsTrackID(cur.Track.ID) {
		for _, variant := range g.platforms {
			if variant.Track.ID == cur.Track.ID {
				return setPrimary(variant.Track)
			}
		}
	}

	pickedID := st.picked[g.key]
	if pickedID == "" {
		for _, p := range g.platforms {
			if id := st.picked[trackIdentityKey(p.Source, p.Track)]; id != "" {
				pickedID = id
				break
			}
		}
	}
	if pickedID != "" {
		for _, p := range g.platforms {
			if trackIdentityKey(p.Source, p.Track) == pickedID {
				return setPrimary(p.Track)
			}
		}
	}

	for _, p := range g.platforms {
		if s.a.RecordingChoice(p.Track.ID).Preferred && !s.missingFile(p.Track) {
			return setPrimary(p.Track)
		}
	}
	for _, p := range g.platforms {
		k := trackIdentityKey(p.Source, p.Track)
		if st.primary[k] == k {
			return setPrimary(p.Track)
		}
	}

	best := g.platforms[0]
	for _, p := range g.platforms[1:] {
		if order == sortMostPlayed {
			if p.Track.Plays != best.Track.Plays {
				if p.Track.Plays > best.Track.Plays {
					best = p
				}
				continue
			}
		}
		if p.Track.ID == g.rep.ID && best.Track.ID != g.rep.ID {
			best = p
			continue
		}
		if !p.Track.Video && best.Track.Video {
			best = p
			continue
		}
		if p.Track.Video == best.Track.Video && p.Score > best.Score {
			best = p
		}
	}
	return setPrimary(best.Track)
}

func (s *shell) stableGroupKey(g searchSongGroup, active media.Track) string {
	st := &s.searchGroups
	if st.rowKey == nil {
		st.rowKey = map[string]string{}
	}
	found := ""
	for _, p := range g.platforms {
		if k := st.rowKey[trackIdentityKey(p.Source, p.Track)]; k != "" {
			found = k
			break
		}
	}
	if found == "" {
		found = trackIdentityKey(active.RecordingSource(), active)
	}
	for _, p := range g.platforms {
		st.rowKey[trackIdentityKey(p.Source, p.Track)] = found
	}
	return found
}

func (s *shell) primaryTracks(groups []searchSongGroup, order string) []media.Track {
	out := make([]media.Track, len(groups))
	for i, g := range groups {
		out[i] = s.activeGroupTrack(g, order)
	}
	return out
}

func uniqueGroupSources(platforms []match.PlatformTrack) []media.Source {
	var out []media.Source
	for _, p := range platforms {
		if !slices.Contains(out, p.Source) {
			out = append(out, p.Source)
		}
	}
	return out
}

func searchGroupVersionText(t media.Track) string {
	v := match.ParseVersion(t.Title)
	if v.Kind == "" || v.Kind == match.VersionOriginal {
		return ""
	}
	label := locales.SearchGroupVersion(string(v.Kind))
	if v.Identity != "" {
		return label + " · " + v.Identity
	}
	return label
}

func (g searchSongGroup) hasVariantTag() bool {
	for _, p := range g.platforms {
		v := match.ParseVersion(p.Track.Title)
		if (v.Kind != "" && v.Kind != match.VersionOriginal) || p.Track.Video {
			return true
		}
	}
	return false
}

func (s *shell) trackQualityIndicator(t media.Track) (text string, problem bool) {
	if t.Source == media.SourceFile {
		if s.missingFile(t) {
			return locales.TracksFileNotFound(), true
		}
		if s.svc.LocalFiles != nil {
			if song, ok := s.svc.LocalFiles.Song(t.ID); ok && len(song.Copies) > 0 {
				return copyFormat(song.Copies[0]), false
			}
		}
	}
	if s.kept != nil && s.kept.State(t.ID).Kind == downloads.Done {
		return locales.SearchGroupOffline(), false
	}
	return "", false
}

func (s *shell) searchBadge(text string, ink, border, bg style.Color) {
	// TODO(mygo 1.0): .FontSize(s.lk.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(s.lk.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(style.FontSize(s.lk.captionSize()), style.TextColor(ink), style.Padding(1, 5), style.Background(bg), style.BorderWidth(1), style.BorderColor(border), style.Radius(s.lk.radiusSm), style.SingleLine(true), style.NoShrink(true))
}

func (s *shell) searchGroupList(key string, groups []searchSongGroup, tracks []media.Track, order string, o trackListOptions) {
	if len(groups) == 0 {
		empty := o.empty
		if empty == "" {
			empty = locales.TracksEmpty()
		}
		s.emptyLine(empty)
		return
	}
	cur, hasCur := s.st.Current()
	list := ui.Column().Key(key)
	s.pickList(list, key, tracks)

	variantH := s.searchVariantHeight()
	heights := make([]float32, len(groups))
	for i, g := range groups {
		h := s.lk.row
		if len(g.platforms) > 1 && s.isSearchGroupExpanded(g) {
			n := float32(len(g.platforms))
			h += 22 + n*variantH + max(n-1, 0)*4
		}
		heights[i] = h
	}
	from, to, before, after := s.nearVariableRows(key, list, heights)

	list.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if before > 0 {
			// TODO(mygo 1.0): .Height(before) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(before))
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := from; i < to; i++ {
			g := groups[i]
			active := tracks[i]
			uiKey := s.stableGroupKey(g, active)
			rowOpts := o
			rowOpts.rowKey = func(int, media.Track) string { return uiKey }
			if len(g.platforms) == 1 {
				ui.Column().Key(key + "-wrap-" + uiKey).Children(func() {
					s.trackRow(key, i, active, tracks, hasCur && cur.Track.ID == active.ID, rowOpts)
				})
				continue
			}

			expanded := s.isSearchGroupExpanded(g)
			current := hasCur && (cur.Track.ID == active.ID || g.containsTrackID(cur.Track.ID))
			rowOpts.titleBadge = func(_ int, t media.Track, ink, sub style.Color) {
				if s.phone.on || s.catalogWidth() < s.lk.size(43) {
					return
				}
				if ver := searchGroupVersionText(t); ver != "" {
					s.searchBadge(ver, sub, s.lk.border, style.Color{})
				}
				if t.Video {
					label := locales.SearchGroupVideo()
					if t.VideoType == media.VideoOfficial {
						label = locales.SearchGroupOfficialVideo()
					}
					s.searchBadge(label, sub, s.lk.border, style.Color{})
				}
				if qText, isProb := s.trackQualityIndicator(t); qText != "" {
					qInk := sub
					if isProb {
						qInk = s.lk.danger
					}
					s.searchBadge(qText, qInk, qInk.Alpha(0.45), style.Color{})
				}
			}
			rowOpts.sourceSlot = func(idx int, t media.Track, rowCurrent bool) {
				s.groupSourcesButton(key, idx, uiKey, g, t, expanded, rowCurrent, o.activePlay)
			}

			ui.Column().Key(key + "-wrap-" + uiKey).Children(func() {
				s.trackRow(key, i, active, tracks, current, rowOpts)
				if expanded {
					s.searchGroupVariants(key, i, uiKey, g, active, tracks, o)
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if after > 0 {
			// TODO(mygo 1.0): .Height(after) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(after))
		}
	})
}

func (s *shell) nearVariableRows(key string, e ui.Element, heights []float32) (from, to int, before, after float32) {
	c := ui.Current()
	var total float32
	for _, h := range heights {
		total += h
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, winH := c.Size()
	previous, known := s.listTops[key]
	top := s.followMoves(key, e)
	margin := winH
	if known && total > winH && e.Bounds().H > 0 {
		travel := float32(math.Abs(float64(top - previous)))
		margin = min(winH, max(3*s.lk.row, 2*travel))
	}
	yMin, yMax := -margin-top, winH+margin-top
	var y float32
	for i, h := range heights {
		if y+h > yMin {
			from = i
			before = y
			break
		}
		y += h
		if i == len(heights)-1 {
			return len(heights), len(heights), total, 0
		}
	}
	to = from
	for i := from; i < len(heights); i++ {
		if y >= yMax {
			break
		}
		y += heights[i]
		to = i + 1
	}
	after = max(total-y, 0)
	return from, to, before, after
}

func (s *shell) groupSourcesButton(key string, i int, uiKey string, g searchSongGroup, active media.Track, expanded, current bool, activePlay *searchPlayTarget) {
	k := &s.lk
	unique := uniqueGroupSources(g.platforms)
	label := locales.SearchGroupSources(len(unique))
	if len(unique) <= 1 {
		label = locales.VersionsCount(len(g.platforms))
	}
	height := max(float32(26), k.captionSize()+12)
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.round(height)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	btn := s.buttonBase().
		Style(style.Height(height), style.Padding(0, 8), style.Gap(5), style.Radius(k.round(height)), style.Cursor(style.CursorPointer), style.NoShrink(true)).Tooltip(label).
		Label(label).Expanded(expanded)
	ink := k.muted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case current && k.tonal:
		ink = k.selectedText
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Background(k.selectedSub.Alpha(0.18)).Border(1, k.selectedSub.Alpha(0.4))
	case current:
		ink = k.accentText
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Background(k.accentText.Alpha(0.16)).Border(1, k.accentText.Alpha(0.35))
	case expanded:
		ink = k.accent
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Background(k.accent.Alpha(0.14)).Border(1, k.accent.Alpha(0.45))
	case btn.Hovered():
		ink = k.text
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Background(k.hover).Border(1, k.outline)
	default:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Background(k.surface2).Border(1, k.border)
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if activePlay != nil && (btn.Pressed() || btn.FocusVisible()) {
		*activePlay = searchPlayTarget{trackID: active.ID, index: i, pivot: searchPivots[s.searchPivot]}
	}
	btn.OnClick(func() {
		s.toggleSearchGroup(g)
	})
	btn.Children(func() {
		text := label
		if !s.phone.on && s.catalogWidth() < k.size(43) {
			s.sourceMark(active.Source, current)
			text = count(len(g.platforms))
		} else {
			for _, src := range unique[:min(len(unique), 4)] {
				s.sourceMark(src, current)
			}
			if s.phone.on {
				text = count(len(g.platforms))
			}
		}
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(k.captionSize()), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
		chevron := "chevronRight"
		if expanded {
			chevron = "chevronDown"
		}
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon(chevron)).Style(style.FontSize(13), style.TextColor(ink), style.NoShrink(true))
	})
}

// searchVariantKey names a variant row and its controls: a track with an ID
// keeps using it, while an empty ID uses its variant index so two variants
// never share a control key.
func searchVariantKey(index int, source media.Source, t media.Track) string {
	if t.ID != "" {
		return t.ID
	}
	return "v" + count(index)
}

// Keep the virtual list's scroll offsets in sync with the two lines of metadata.
func (s *shell) searchVariantHeight() float32 {
	if s.phone.on {
		return 54
	}
	return max(52, 20+2.5*s.lk.smallSize())
}

func (s *shell) searchGroupVariants(key string, i int, uiKey string, g searchSongGroup, active media.Track, tracks []media.Track, o trackListOptions) {
	k := &s.lk
	cur, hasCur := s.st.Current()
	leftPad := float32(48)
	compact := !s.phone.on && s.catalogWidth() < k.size(43)
	if compact {
		leftPad = 0
	} else if s.phone.on {
		leftPad = 16
	}
	showOriginalTag := g.hasVariantTag()
	currentGroup := hasCur && g.containsTrackID(cur.Track.ID)
	// TODO(mygo 1.0): .Background(k.surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key(key+"-drawer-"+uiKey).
		Style(style.Margin(2, 8, 8, leftPad), style.Padding(6, 6), style.Gap(4), style.Background(k.surface), style.BorderWidth(1), style.BorderColor(k.border), style.Radius(k.radiusSm)).
		Children(func() {
			for vi, p := range g.platforms {
				t := p.Track
				variantKey := searchVariantKey(vi, p.Source, t)
				srcLabel := s.searchScopeSourceLabel(p.Source)
				isPlaying := hasCur && cur.Track.ID == t.ID
				isSelected := t.ID == active.ID
				ink, sub := k.text, k.muted
				if s.a.IsDisliked(t.ID) || s.missingFile(t) || s.hides(t) {
					ink = k.muted
				}
				// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				row := ui.Row().Key(key+"-variant-"+variantKey).Style(style.Padding(2, 4), style.Gap(6), style.Radius(k.radiusSm), style.Align(style.Center))
				if !s.phone.on {
					// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
					row.Height(s.searchVariantHeight())
				}
				switch {
				case isPlaying:
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(k.selected)
					ink, sub = k.selectedText, k.selectedSub
				case isSelected:
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(k.accent.Alpha(0.12))
				}
				menu := func(m *ui.Menu) {
					s.recordingMenu(m, g, t)
					s.trackMenu(m, t)
					if o.menu != nil {
						o.menu(m, i, t)
					}
				}
				row.ContextMenu(menu)
				hovered := hovers(row)
				row.Children(func() {
					// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
					// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					pickBtn := s.buttonBase().
						Style(style.Grow(1), style.MinWidth(0), style.Padding(6, 8), style.Gap(10), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(locales.SearchGroupPickLabel(srcLabel, t.Title))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if !isPlaying && pickBtn.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						pickBtn.Background(k.hover)
					}
					// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
					if o.activePlay != nil && (pickBtn.Pressed() || pickBtn.FocusVisible()) {
						*o.activePlay = searchPlayTarget{trackID: active.ID, index: i, pivot: searchPivots[s.searchPivot]}
					}
					pickBtn.OnClick(func() {
						s.pickSearchTrack(g, t)
						if isPlaying {
							s.p.Toggle()
						} else {
							playList := slices.Clone(tracks)
							playList[i] = t
							s.playTracks(playList, i)
						}
					})
					pickBtn.Children(func() {
						s.sourceMark(p.Source, isPlaying)
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if !compact {
							// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .MaxWidth(k.size(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(srcLabel).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(ink), style.SingleLine(true), style.MaxWidth(k.size(10)), style.NoShrink(true)).Tooltip(srcLabel)
						}
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
							ui.Row().Style(style.Gap(6), style.MinWidth(0), style.Align(style.Center)).Children(func() {
								// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(t.Title).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0)).Tooltip(t.Title)
								s.explicitMark(t, sub)
								if ver := searchGroupVersionText(t); ver != "" {
									s.searchBadge(ver, sub, k.border, style.Color{})
								} else if showOriginalTag && !t.Video {
									s.searchBadge(locales.SearchGroupVersion(string(match.VersionOriginal)), sub, k.border, style.Color{})
								}
								if t.Video {
									vLabel := locales.SearchGroupVideo()
									if t.VideoType == media.VideoOfficial {
										vLabel = locales.SearchGroupOfficialVideo()
									}
									s.searchBadge(vLabel, sub, k.border, style.Color{})
								}
								if s.a.RecordingChoice(t.ID).Preferred {
									s.searchBadge(locales.SearchGroupPreferred(), sub, k.border, style.Color{})
								} else if isSelected {
									selInk, selBorder := k.accent, k.accent.Alpha(0.5)
									if isPlaying && !k.tonal {
										selInk, selBorder = k.accentText, k.accentText.Alpha(0.6)
									}
									s.searchBadge(locales.SearchGroupSelected(), selInk, selBorder, style.Color{})
								}
							})
							var meta []string
							if compact {
								meta = append(meta, srcLabel)
							}
							qText, isProb := s.trackQualityIndicator(t)
							if isPlaying && s.st.Source != nil {
								if line := s.currentQuality(t); line != "" {
									qText, isProb = line, false
								}
							}
							if qText == "" {
								qText = locales.SearchGroupQualityUnknown()
							}
							if !isProb {
								meta = append(meta, qText)
							}
							if t.Album != nil && t.Album.Name != "" && !s.phone.on {
								meta = append(meta, t.Album.Name)
							}
							if plays := playsLabel(t); plays != "" {
								meta = append(meta, plays)
							}
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if len(meta) > 0 || isProb {
								ui.Row().Style(style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
									if len(meta) > 0 {
										line := strings.Join(meta, " · ")
										// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(line).Style(style.FontSize(k.captionSize()), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0)).Tooltip(line)
									}
									if isProb {
										// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(qText).Style(style.FontSize(k.captionSize()), style.TextColor(k.danger), style.SingleLine(true), style.NoShrink(true))
									}
								})
							}
						})
						if t.DurationMs > 0 {
							// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(clockLength(ms(t.DurationMs))).Style(style.FontSize(k.captionSize()), style.TextColor(sub), style.FontFeatures("tnum"), style.NoShrink(true))
						}
					})
					if currentGroup && s.st.CanSwitchSource(t) && !s.missingFile(t) && !s.hides(t) {
						s.button(key+"-variant-switch-"+variantKey, locales.SearchGroupSwitch(), false).Style(style.Height(30), style.Padding(0, 10, 0, 10)).OnClick(func() {
							s.p.SwitchSource(cur.UID, cur.Track.ID, t, locales.SearchGroupSwitchFailed())
						})
					}
					s.downloadMark(key+"-variant-dl-"+variantKey, t, isPlaying)
					switch {
					case s.a.IsDisliked(t.ID):
						s.dislikeButton(key+"-variant-dislike-"+variantKey, t, 14)
					case hovered || s.a.IsLiked(t.ID):
						s.likeButton(key+"-variant-like-"+variantKey, t, 14)
					}
					more := s.iconButton(key+"-variant-more-"+variantKey, "more", locales.TracksMoreFor(t.Title), false, 16).Menu(menu)
					if !hovered && !more.FocusVisible() && !onPhone {
						// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
						more.Style(ui.LiveOpacity(0))
					}
				})
			}
		})
}
