package recommend

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// RoamMode is how a roam weighs the songs the listener knows against the
// ones they have not heard.
type RoamMode uint8

const (
	// RoamBalanced mixes discoveries with familiar songs, two discoveries
	// per familiar song by default, adjusted for recent feedback.
	RoamBalanced RoamMode = iota
	// RoamFamiliar leads with songs the listener replays, saved or played.
	RoamFamiliar
	// RoamExplore leads with songs, artists and genres the listener has
	// not heard yet.
	RoamExplore
)

func (mode RoamMode) String() string {
	switch mode {
	case RoamFamiliar:
		return "familiar"
	case RoamExplore:
		return "explore"
	default:
		return "balanced"
	}
}

// ParseRoamMode reads "familiar", "balanced" or "explore". An unknown or
// empty value is not a mode.
func ParseRoamMode(name string) (RoamMode, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "familiar":
		return RoamFamiliar, true
	case "balanced":
		return RoamBalanced, true
	case "explore":
		return RoamExplore, true
	}
	return RoamBalanced, false
}

// RoamModeOf reads name, falling back to RoamBalanced.
func RoamModeOf(name string) RoamMode {
	if mode, ok := ParseRoamMode(name); ok {
		return mode
	}
	return RoamBalanced
}

// The tiers a recommendation can fall into: a song the listener replays or
// saved, one they merely played before, one they have never heard, one the
// last roam pushed, and one they skipped quickly.
const (
	TierReplay    = "replay"
	TierFamiliar  = "familiar"
	TierDiscovery = "discovery"
	TierRecent    = "recent"
	TierSkipped   = "skipped"
)

// Choice is one recommendation with the score that placed it, the tier it
// fell into, and a readable reason drawn from the signal, artist or genre
// that moved it.
type Choice struct {
	Track     media.Track `json:"track"`
	Score     float64     `json:"score"`
	Tier      string      `json:"tier"`
	Reason    string      `json:"reason"`
	Replay    bool        `json:"replay,omitempty"`
	Discovery bool        `json:"discovery,omitempty"`
}

// RankOptions is what a roam knows when it ranks its candidates.
type RankOptions struct {
	// Preferred breaks ties between equally accessible uploads of one recording.
	Preferred func(id string) bool
	Quality   map[string]int
	Access    map[string]string
	Mode      RoamMode
	Now       time.Time
	// Recent holds the keys of the songs the last roam pushed, oldest
	// first; they come last so a roam does not repeat itself.
	Recent []string
	// QueueTail is the actual last track before a refill, including user edits.
	QueueTail *media.Track
	// Played holds the keys of the songs the listener played before.
	Played map[string]bool
	// Personal uses library likes as read-only evidence even without learning.
	Personal     bool
	LibraryLikes []media.Track
	Playlists    [][]media.Track
	Listening    []Listening
	Disliked     []media.Track
	PlayCounts   map[string]int
	Limit        int
	// Profile is the long- and short-term taste; nil means none.
	Profile *Profile
	// Key names a song across uploads and versions; nil names it by ID.
	Key func(media.Track) string
}

type rankedItem struct {
	choice       Choice
	key          string
	recentAt     int
	order        int
	quickSkipped bool
	uncertain    bool
	preferred    bool
	quality      int
}

func defaultKey(track media.Track) string {
	if track.ID != "" {
		return track.ID
	}
	artist := ""
	if len(track.Artists) > 0 {
		artist = track.Artists[0].Name
	}
	return strings.ToLower(strings.TrimSpace(track.Title)) + "|" + strings.ToLower(strings.TrimSpace(artist))
}

// Rank scores, deduplicates, explains and spaces the candidates of a roam.
// Songs the profile dislikes are left out; another upload of a song the
// last roam pushed is the same song and does not lead again. The first
// artist of a track is kept apart from the one before it while possible.
func Rank(candidates []media.Track, opts RankOptions) []Choice {
	if len(candidates) == 0 {
		return nil
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	keyFn := opts.Key
	if keyFn == nil {
		keyFn = defaultKey
	}
	snap := opts.Profile.Snapshot(now)
	// A library like supplies a baseline for related discoveries. Explicit
	// learned feedback (especially negative feedback) takes precedence.
	liked := make(map[string]bool, len(opts.LibraryLikes))
	affinity := newMetadataAffinity(opts.LibraryLikes, snap)
	var moods moodAffinity
	if opts.Personal {
		moods = buildMoodAffinity(opts.LibraryLikes, candidates, snap, keyFn)
	}
	for _, t := range opts.LibraryLikes {
		liked[keyFn(t)] = true
		for _, artist := range t.Artists {
			if name := normalizeName(artist.Name); name != "" && !snap.HasArtist(name) {
				snap.artists[name] = 1
				snap.known["artist:"+name] = true
			}
		}
		if genre := normalizeName(t.Genre); genre != "" && !snap.HasGenre(genre) {
			snap.genres[genre] = 1
			snap.known["genre:"+genre] = true
		}
	}
	links := relatedArtists(opts, snap)
	// Recent listening is a cooldown signal as well as a taste signal. It
	// prevents a strong favourite from taking over a short personal batch.
	lastTrack := make(map[string]time.Time)
	lastArtist := make(map[string]time.Time)
	for _, play := range opts.Listening {
		key := keyFn(play.Track)
		if play.At.After(lastTrack[key]) {
			lastTrack[key] = play.At
		}
		artist := normalizeName(primaryArtist(play.Track))
		if artist != "" && play.At.After(lastArtist[artist]) {
			lastArtist[artist] = play.At
		}
	}
	pushedAt := make(map[string]int, len(opts.Recent))
	for index, key := range opts.Recent {
		pushedAt[key] = index + 1
	}

	// Apply signals to the recording before ranking its uploads. Keep the
	// individual scores for choosing between alternative uploads.
	feedback := make(map[string]TrackPreference)
	keys := make([]string, len(candidates))
	for i, track := range candidates {
		key := keyFn(track)
		keys[i] = key
		pref := snap.Track(track)
		if pref == (TrackPreference{}) {
			continue
		}
		shared := feedback[key]
		shared.Disliked = shared.Disliked || pref.Disliked
		shared.Favorite = shared.Favorite || pref.Favorite
		shared.Liked = shared.Liked || pref.Liked
		shared.Plays = max(shared.Plays, pref.Plays)
		shared.Skips = max(shared.Skips, pref.Skips)
		feedback[key] = shared
	}
	// When a small library has been exhausted, score it again in the new
	// mode so changing the slider still affects the next selection.
	if opts.Personal && !slices.ContainsFunc(keys, func(key string) bool { return !feedback[key].Disliked && pushedAt[key] == 0 }) {
		clear(pushedAt)
	}
	items := make([]rankedItem, 0, len(candidates))
	for order, track := range candidates {
		key := keys[order]
		access := opts.Access[track.ID]
		switch access {
		case "preview", "restricted", "unavailable":
			continue
		}
		tp := feedback[key]
		tp.Score = snap.Track(track).Score
		tp.Liked = tp.Liked || liked[key]
		if tp.Skips == 0 {
			tp.Plays = max(tp.Plays, opts.PlayCounts[key])
		}
		if tp.Disliked {
			continue
		}
		played := opts.Played[key] || tp.Plays > 0
		replay := tp.ReplayFavorite()
		discovery := tp.Discovery(played)
		quickSkipped := tp.Skips > tp.Plays
		artistName := primaryArtist(track)
		artistAff := snap.Artist(artistName)
		reasonTrack := track
		genreAff := snap.Genre(track.Genre)
		if opts.Personal {
			genreAff, reasonTrack.Genre = affinity.genre(track, snap)
		}
		knownArtist := snap.HasArtist(artistName)
		knownGenre := snap.HasGenre(track.Genre) || genreAff != 0

		score := rankScore(opts.Mode, tp.Score, artistAff, genreAff, played, replay, discovery, knownArtist, artistName != "")
		if access == "unknown" {
			score -= 0.75
		}
		if opts.Mode == RoamFamiliar {
			score += 0.25 * float64(min(tp.Plays, 8))
		}
		var moodScore float64
		if opts.Personal && discovery {
			moodScore = moods.score(track.Moods)
			score += affinity.additional(track) + moodScore
		}
		recentAt := pushedAt[key]
		if quickSkipped {
			score -= 5
		}
		if playedAt := lastTrack[key]; !playedAt.IsZero() && now.Sub(playedAt) < 30*time.Minute {
			score -= 4
		}
		if knownArtist {
			if playedAt := lastArtist[normalizeName(artistName)]; !playedAt.IsZero() && now.Sub(playedAt) < 6*time.Hour {
				score -= 1.5
			}
		}
		tier := TierDiscovery
		switch {
		case recentAt > 0:
			tier = TierRecent
		case quickSkipped:
			tier = TierSkipped
		case replay:
			tier = TierReplay
		case played:
			tier = TierFamiliar
		}
		reason := roamReason(opts.Mode, reasonTrack, tp, artistAff, genreAff, artistName, played, replay, discovery, knownArtist, knownGenre, recentAt, quickSkipped)
		if moodScore > 0 && !quickSkipped && recentAt == 0 && artistAff == 0 && genreAff == 0 {
			reason = "matches your preferred mood"
		}
		if link := links[normalizeName(artistName)]; discovery && !quickSkipped && recentAt == 0 && artistAff >= 0 && link.score > 0 {
			// Associations are weaker than direct feedback and cannot grow without bound.
			bonus := min(link.score, 1.5)
			if opts.Mode == RoamFamiliar {
				bonus *= 0.5
			}
			score += bonus
			if artistAff == 0 && genreAff <= 0 {
				reason = link.reason
			}
		}
		items = append(items, rankedItem{
			choice: Choice{
				Track: track, Score: score, Tier: tier, Reason: reason,
				Replay: replay, Discovery: discovery,
			},
			key: key, recentAt: recentAt, order: order, quickSkipped: quickSkipped, uncertain: access == "unknown",
			preferred: opts.Preferred != nil && opts.Preferred(track.ID), quality: opts.Quality[track.ID],
		})
	}
	if len(items) == 0 {
		return nil
	}
	items = dedupeRanked(items)
	ordered := orderRanked(items, opts, snap)
	if opts.Personal {
		return spacePersonalTracks(ordered, opts)
	}
	ordered = spaceRankedArtists(ordered)
	choices := make([]Choice, len(ordered))
	for index, item := range ordered {
		choices[index] = item.choice
	}
	return choices
}

func rankScore(mode RoamMode, trackAff, artistAff, genreAff float64, played, replay, discovery, knownArtist, hasArtist bool) float64 {
	tpPos, tpNeg := splitAffinity(trackAff)
	arPos, arNeg := splitAffinity(artistAff)
	grPos, grNeg := splitAffinity(genreAff)
	switch mode {
	case RoamFamiliar:
		score := 2*tpPos + 1.2*arPos + 0.8*grPos + 1.5*tpNeg + 1.2*arNeg + 0.8*grNeg
		if replay {
			score += 3
		}
		if played {
			score += 1.5
		}
		if discovery {
			score -= 1.5
		}
		return score
	case RoamExplore:
		// Explore within taste. Cap positive signals so one heavily played
		// artist cannot drown out a new artist in a preferred genre.
		score := 0.8*tpNeg + arNeg + 0.6*grNeg
		if discovery {
			score += 3 + min(arPos, 1.0) + 1.5*min(grPos, 1.0)
			if hasArtist && !knownArtist {
				score += 0.75
			}
		}
		if replay {
			score -= 2
		}
		if played {
			score -= 1.5
		}
		return score
	default:
		score := tpPos + 0.8*arPos + 0.6*grPos + tpNeg + 0.8*arNeg + 0.6*grNeg
		if discovery {
			score += 0.5
		}
		if replay {
			score += 0.5
		}
		return score
	}
}

func splitAffinity(value float64) (positive, negative float64) {
	if value > 0 {
		return value, 0
	}
	return 0, value
}

func roamReason(mode RoamMode, track media.Track, tp TrackPreference, artistAff, genreAff float64, artist string, played, replay, discovery, knownArtist, knownGenre bool, recentAt int, quickSkipped bool) string {
	switch {
	case recentAt > 0:
		return "pushed by the last roam"
	case quickSkipped:
		return "you skipped it quickly before"
	case tp.Favorite || (tp.Liked && tp.Plays >= 2):
		return "a favorite you replay"
	case tp.Liked:
		return "you liked this song"
	case tp.Plays >= 2:
		return "you replay this song"
	case artistAff > 0 && artist != "":
		return fmt.Sprintf("you like %s", artist)
	case genreAff > 0 && track.Genre != "":
		return fmt.Sprintf("you enjoy %s", track.Genre)
	case discovery:
		switch {
		case artist != "" && !knownArtist && track.Genre != "" && !knownGenre:
			return fmt.Sprintf("a new song and new genre by new artist %s", artist)
		case artist != "" && !knownArtist:
			return fmt.Sprintf("a new song by new artist %s", artist)
		case track.Genre != "" && !knownGenre:
			return fmt.Sprintf("a new song in new genre %s", track.Genre)
		default:
			return "a new song to discover"
		}
	case played || tp.Plays > 0:
		return "you played it before"
	case mode == RoamFamiliar:
		return "a familiar pick"
	case mode == RoamExplore:
		return "something new to explore"
	default:
		return "a balanced pick"
	}
}

func dedupeRanked(items []rankedItem) []rankedItem {
	seen := make(map[string]int, len(items))
	out := make([]rankedItem, 0, len(items))
	for _, item := range items {
		if at, ok := seen[item.key]; ok {
			prev := out[at]
			better := item.choice.Score > prev.choice.Score
			if item.quality > 0 && prev.quality > 0 && item.quality != prev.quality {
				better = item.quality > prev.quality
			}
			if item.preferred != prev.preferred {
				better = item.preferred
			}
			if item.uncertain != prev.uncertain {
				better = !item.uncertain
			}
			if better {
				out[at] = item
			}
			continue
		}
		seen[item.key] = len(out)
		out = append(out, item)
	}
	return out
}

func orderRanked(items []rankedItem, opts RankOptions, snap Snapshot) []rankedItem {
	allRecent := true
	for _, item := range items {
		if item.recentAt == 0 {
			allRecent = false
			break
		}
	}
	if allRecent {
		// A library smaller than the remembered window keeps the fresh
		// draw's order rather than freezing the previous roam's.
		return items
	}
	var normal, recent, skipped []rankedItem
	for _, item := range items {
		switch {
		case item.quickSkipped:
			skipped = append(skipped, item)
		case item.recentAt > 0:
			recent = append(recent, item)
		default:
			normal = append(normal, item)
		}
	}
	slices.SortStableFunc(normal, func(a, b rankedItem) int {
		if c := cmp.Compare(b.choice.Score, a.choice.Score); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})
	slices.SortStableFunc(recent, func(a, b rankedItem) int {
		if c := cmp.Compare(a.recentAt, b.recentAt); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})
	slices.SortStableFunc(skipped, func(a, b rankedItem) int {
		if c := cmp.Compare(b.choice.Score, a.choice.Score); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})

	var ordered []rankedItem
	if opts.Mode == RoamBalanced {
		var discoveries, familiar []rankedItem
		for _, item := range normal {
			if item.choice.Discovery {
				discoveries = append(discoveries, item)
			} else {
				familiar = append(familiar, item)
			}
		}
		if snap.Empty() && (!opts.Personal || len(opts.Played) == 0 && len(opts.LibraryLikes) == 0) {
			ordered = append(ordered, discoveries...)
			ordered = append(ordered, familiar...)
		} else {
			ordered = append(ordered, balanceRanked(discoveries, familiar, dynamicDiscoverySlots(opts, snap))...)
		}
	} else {
		ordered = append(ordered, normal...)
	}
	ordered = append(ordered, recent...)
	ordered = append(ordered, skipped...)
	return ordered
}

// balanceRanked alternates groups of discoveries with one familiar song.
func balanceRanked(discoveries, familiar []rankedItem, discoverySlots int) []rankedItem {
	discoverySlots = max(1, discoverySlots)
	out := make([]rankedItem, 0, len(discoveries)+len(familiar))
	next, known := 0, 0
	for next < len(discoveries) || known < len(familiar) {
		for range discoverySlots {
			if next < len(discoveries) {
				out = append(out, discoveries[next])
				next++
			}
		}
		if known < len(familiar) {
			out = append(out, familiar[known])
			known++
		}
	}
	return out
}

// dynamicDiscoverySlots keeps Balanced useful for both a settled listener and
// a listener actively looking for something new. Positive recent feedback
// narrows discovery; repeated quick skips widen it only modestly.
func dynamicDiscoverySlots(opts RankOptions, snap Snapshot) int {
	if len(opts.Listening) == 0 {
		return 2
	}
	positive, negative := 0, 0
	cutoff := snap.now.Add(-90 * time.Minute)
	for _, play := range opts.Listening {
		if play.At.Before(cutoff) {
			continue
		}
		pref := snap.Track(play.Track)
		if pref.Skips > pref.Plays {
			negative++
		} else if pref.Plays > 0 || snap.Artist(primaryArtist(play.Track)) > 0 {
			positive++
		}
	}
	if negative >= positive+2 {
		return 3
	}
	if positive >= negative+3 {
		return 1
	}
	return 2
}

type artistSource struct {
	artist string
	source media.Source
}

// Scores are descending within each kind of slot. Songs by the same artist
// on the same service get the same penalty, so only their first song can win.
// Each pool scans the ranking once, buffering at most 24 distinct pairs.
type personalPool struct {
	next   int
	groups map[artistSource][]int
}

func (p *personalPool) fill(items []rankedItem, discovery bool, remaining int) {
	const lookahead = 24
	for p.next < len(items) && len(p.groups) < lookahead {
		i := p.next
		item := &items[i]
		if item.quickSkipped || item.recentAt > 0 {
			break
		}
		p.next++
		if item.choice.Discovery != discovery {
			continue
		}
		track := item.choice.Track
		group := artistSource{personalArtistKey(track), track.RecordingSource()}
		// A limited preview or batch cannot consume more than this many
		// songs from one group, even in a single-artist library.
		if len(p.groups[group]) < remaining {
			p.groups[group] = append(p.groups[group], i)
		}
	}
}

// Prefer a different artist within one point of the best remaining song.
// Break ties by original rank so map iteration never decides the queue.
func (p *personalPool) pick(items []rankedItem, previous string, artists map[string]int, sources map[media.Source]int, artistPenalty float64) (Choice, artistSource) {
	first, alternative := len(items), len(items)
	for pair, group := range p.groups {
		first = min(first, group[0])
		if pair.artist != previous {
			alternative = min(alternative, group[0])
		}
	}
	minimum := items[first].choice.Score - 1
	canSwitch := alternative < len(items) && items[alternative].choice.Score >= minimum
	var best artistSource
	bestIndex := -1
	bestScore := 0.0
	for pair, group := range p.groups {
		i := group[0]
		score := items[i].choice.Score
		if score < minimum || canSwitch && pair.artist == previous {
			continue
		}
		score -= min(1.3, artistPenalty*float64(artists[pair.artist]))
		score -= 0.35 * float64(sources[pair.source])
		if bestIndex < 0 || score > bestScore || score == bestScore && i < bestIndex {
			best, bestIndex, bestScore = pair, i, score
		}
	}
	if rest := p.groups[best][1:]; len(rest) > 0 {
		p.groups[best] = rest
	} else {
		delete(p.groups, best)
	}
	return items[bestIndex].choice, best
}

func spacePersonalTracks(items []rankedItem, opts RankOptions) []Choice {
	limit := opts.Limit
	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}
	const sourceWindow = 4
	artistPenalty := 0.15
	if opts.Mode == RoamBalanced {
		artistPenalty = 0.35
	} else if opts.Mode == RoamExplore {
		artistPenalty = 0.65
	}
	artists := make(map[string]int)
	sources := make(map[media.Source]int)
	previous := ""
	if opts.QueueTail != nil {
		previous = personalArtistKey(*opts.QueueTail)
	}
	discoveries := personalPool{groups: make(map[artistSource][]int)}
	familiar := personalPool{groups: make(map[artistSource][]int)}
	choices := make([]Choice, limit)
	for i := range limit {
		slot := &items[i]
		// Recent and skipped recordings form a separate, ordered suffix.
		if slot.quickSkipped || slot.recentAt > 0 {
			choices[i] = slot.choice
			continue
		}
		pool := &familiar
		if slot.choice.Discovery {
			pool = &discoveries
		}
		pool.fill(items, slot.choice.Discovery, limit-i)
		pick, pair := pool.pick(items, previous, artists, sources, artistPenalty)
		choices[i] = pick
		previous = pair.artist
		artists[previous]++
		sources[pair.source]++
		if i >= sourceWindow {
			sources[choices[i-sourceWindow].Track.RecordingSource()]--
		}
	}
	return choices
}

// Artist IDs are local to each service; match names across sources here.
func personalArtistKey(track media.Track) string {
	if name := normalizeName(primaryArtist(track)); name != "" {
		return name
	}
	return firstArtistKey(track, defaultKey(track))
}

// spaceRankedArtists keeps the first artist of a song apart from the one
// before it while it can, pulling forward an artist with a strict majority
// before any other when one remains.
func spaceRankedArtists(items []rankedItem) []rankedItem {
	if len(items) < 2 {
		return items
	}
	out := slices.Clone(items)
	artists := make([]string, len(out))
	remaining := make(map[string]int)
	for index, item := range out {
		artists[index] = firstArtistKey(item.choice.Track, item.key)
		remaining[artists[index]]++
	}
	previous := ""
	for position := range out {
		slots := len(out) - position
		majority := ""
		for artist, count := range remaining {
			if artist != previous && count*2 > slots {
				majority = artist
				break
			}
		}
		best := -1
		for index := position; index < len(out); index++ {
			if artists[index] == previous {
				continue
			}
			if majority != "" && artists[index] != majority {
				continue
			}
			best = index
			break
		}
		if best < 0 {
			for index := position; index < len(out); index++ {
				if artists[index] != previous {
					best = index
					break
				}
			}
		}
		if best < 0 {
			best = position
		}
		if best != position {
			item := out[best]
			artist := artists[best]
			copy(out[position+1:best+1], out[position:best])
			copy(artists[position+1:best+1], artists[position:best])
			out[position] = item
			artists[position] = artist
		}
		remaining[artists[position]]--
		previous = artists[position]
	}
	return out
}

func firstArtistKey(track media.Track, fallback string) string {
	if len(track.Artists) > 0 {
		artist := track.Artists[0]
		if artist.ID != "" {
			return "id:" + artist.ID
		}
		if name := normalizeName(artist.Name); name != "" {
			return "name:" + name
		}
	}
	return "track:" + fallback
}
