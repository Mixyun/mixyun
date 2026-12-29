package app

import (
	"cmp"
	"context"
	"encoding/json"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

// roamChoiceLimit bounds the recommendation reasons cached for display.
const roamChoiceLimit = 2048

// roamPrefs keeps the local roam mode, opt-in learning toggle, and cached
// display labels for tracks in the local taste profile. It lives in roam.json
// outside sync and backup sets so learning stays strictly on this device.
type roamPrefs struct {
	Mode     string            `json:"mode,omitempty"`
	Learning bool              `json:"learning,omitempty"`
	Labels   map[string]string `json:"labels,omitempty"`
}

// Roam manages local roam modes, listening learning, recommendation reasons,
// and local taste preferences.
type Roam struct{ a *App }

// RoamPreference is one entry in the local taste profile summary, enriched
// with a readable track label when known.
type RoamPreference struct {
	recommend.Preference
	Label string `json:"label,omitempty"`
}

// RoamExport is the local JSON export of the user's taste profile.
type RoamExport struct {
	ExportedAt  time.Time        `json:"exportedAt"`
	Mode        string           `json:"mode"`
	Learning    bool             `json:"learning"`
	Preferences []RoamPreference `json:"preferences"`
}

func (a *App) nowTime() time.Time {
	if a.clock != nil {
		return a.clock()
	}
	return time.Now()
}

// RoamMode returns the locally persisted roam exploration mode.
func (a *App) RoamMode() recommend.RoamMode {
	if a == nil || a.roamPrefs == nil {
		return recommend.RoamBalanced
	}
	return recommend.RoamModeOf(a.roamPrefs.Get().Mode)
}

// RoamLearning reports whether local taste learning is enabled (off by default).
func (a *App) RoamLearning() bool {
	if a == nil || a.roamPrefs == nil {
		return false
	}
	return a.roamPrefs.Get().Learning
}

// Mode returns the current roam mode.
func (r *Roam) Mode() recommend.RoamMode { return r.a.RoamMode() }

// Version counts changes to the local taste profile and labels, so views
// can cache summaries until something changes.
func (r *Roam) Version() uint64 {
	if r.a == nil {
		return 0
	}
	return r.a.roamVersion.Load()
}

func (a *App) bumpRoamVersion() {
	if a != nil {
		a.roamVersion.Add(1)
	}
}

// SetMode changes and persists the roam mode locally.
func (r *Roam) SetMode(mode recommend.RoamMode) error {
	if r.a == nil || r.a.roamPrefs == nil {
		return nil
	}
	err := r.a.roamPrefs.Update(func(p *roamPrefs) error {
		p.Mode = mode.String()
		return nil
	})
	if err == nil {
		notify()
	}
	return err
}

// Learning reports whether local taste learning is enabled.
func (r *Roam) Learning() bool { return r.a.RoamLearning() }

// SetLearning toggles local taste learning, persisting it locally and updating
// the active player. Turning learning off stops recording new signals without
// deleting the existing profile.
func (r *Roam) SetLearning(enabled bool) error {
	if r.a == nil {
		return nil
	}
	if r.a.roamPrefs != nil {
		if err := r.a.roamPrefs.Update(func(p *roamPrefs) error {
			p.Learning = enabled
			return nil
		}); err != nil {
			return err
		}
	}
	if p := r.a.goPlayer.Load(); p != nil {
		p.SetLearning(enabled)
	}
	notify()
	return nil
}

// Reason returns the last roam ranking choice (including reason and tier) for
// trackID, if any.
func (r *Roam) Reason(trackID string) (recommend.Choice, bool) {
	if r.a == nil || trackID == "" {
		return recommend.Choice{}, false
	}
	r.a.roamMu.Lock()
	defer r.a.roamMu.Unlock()
	c, ok := r.a.roamChoices[trackID]
	return c, ok
}

// RankChoices ranks candidates for tag using the current roam mode and local
// taste profile, caching each choice's reason for display.
func (r *Roam) RankChoices(ctx context.Context, tag string, candidates []media.Track) ([]recommend.Choice, error) {
	return r.a.orderRoamChoices(ctx, tag, candidates)
}

// Summary returns the learned local taste preferences, strongest first, with
// human-readable labels for known tracks.
func (r *Roam) Summary() []RoamPreference {
	if r.a == nil || r.a.taste == nil {
		return nil
	}
	raw := r.a.taste.Summary(r.a.nowTime())
	out := make([]RoamPreference, len(raw))
	for i, pref := range raw {
		item := RoamPreference{Preference: pref}
		if pref.Kind == "track" {
			item.Label = r.a.trackLabel(pref.Key)
		}
		out[i] = item
	}
	return out
}

// Counts returns how many tracks, artists, and genres are stored in the local
// taste profile.
func (r *Roam) Counts() (tracks, artists, genres int) {
	if r.a == nil || r.a.taste == nil {
		return 0, 0, 0
	}
	for _, pref := range r.a.taste.Summary(r.a.nowTime()) {
		switch pref.Kind {
		case "track":
			tracks++
		case "artist":
			artists++
		case "genre":
			genres++
		}
	}
	return tracks, artists, genres
}

// ForgetTrack removes a track and its share of artist/genre signals from the
// local taste profile.
func (r *Roam) ForgetTrack(id string) error {
	if r.a == nil || r.a.taste == nil {
		return nil
	}
	if err := r.a.taste.ForgetTrack(id); err != nil {
		return err
	}
	if r.a.roamPrefs != nil {
		_ = r.a.roamPrefs.Update(func(p *roamPrefs) error {
			if p.Labels == nil {
				return nil
			}
			next := maps.Clone(p.Labels)
			delete(next, id)
			p.Labels = next
			return nil
		})
	}
	r.a.roamMu.Lock()
	delete(r.a.roamChoices, id)
	r.a.roamMu.Unlock()
	r.a.bumpRoamVersion()
	notify()
	return nil
}

// ForgetArtist removes an artist's preference from the local taste profile.
func (r *Roam) ForgetArtist(name string) error {
	if r.a == nil || r.a.taste == nil {
		return nil
	}
	if err := r.a.taste.ForgetArtist(name); err != nil {
		return err
	}
	r.a.bumpRoamVersion()
	notify()
	return nil
}

// ForgetGenre removes a genre's preference from the local taste profile.
func (r *Roam) ForgetGenre(name string) error {
	if r.a == nil || r.a.taste == nil {
		return nil
	}
	if err := r.a.taste.ForgetGenre(name); err != nil {
		return err
	}
	r.a.bumpRoamVersion()
	notify()
	return nil
}

// ExportJSON formats the local taste profile and roam preferences as JSON.
func (r *Roam) ExportJSON() ([]byte, error) {
	doc := RoamExport{
		ExportedAt:  r.a.nowTime().UTC(),
		Mode:        r.Mode().String(),
		Learning:    r.Learning(),
		Preferences: r.Summary(),
	}
	if doc.Preferences == nil {
		doc.Preferences = []RoamPreference{}
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Export writes the local taste profile to path on disk.
func (r *Roam) Export(path string) error {
	data, err := r.ExportJSON()
	if err != nil {
		return err
	}
	return store.WriteFile(path, data)
}

// Clear forgets every learned preference in the local taste profile and clears
// session listening plays on the active player.
func (r *Roam) Clear() error {
	if r.a == nil {
		return nil
	}
	if r.a.taste != nil {
		if err := r.a.taste.Clear(); err != nil {
			return err
		}
	}
	var prefsErr error
	if r.a.roamPrefs != nil {
		prefsErr = r.a.roamPrefs.Update(func(p *roamPrefs) error {
			p.Labels = nil
			return nil
		})
	}
	if p := r.a.goPlayer.Load(); p != nil {
		p.ClearLearning()
	}
	r.a.clearRoamMemory()
	r.a.bumpRoamVersion()
	notify()
	return prefsErr
}

// clearRoamMemory forgets the session's pushed tracks and cached
// recommendation reasons, so nothing stale outlives the cleared profile.
func (a *App) clearRoamMemory() {
	a.roamMu.Lock()
	a.roamPushed = nil
	a.roamChoices = nil
	a.roamChoiceOrder = nil
	a.roamMu.Unlock()
}

// RecordListening ingests a finished player listening event into the local
// taste profile when learning is enabled. Playback errors, interrupted plays,
// remote skips, and late non-quick skips are explicitly ignored.
func (a *App) RecordListening(event recommend.Event) {
	if a == nil || a.taste == nil || !a.RoamLearning() {
		return
	}
	if event.Reason == recommend.PlaybackError || event.Reason == recommend.RemoteSkip || event.Reason == recommend.Interrupted {
		return
	}
	track := event.Track
	if track.ID == "" {
		track.ID = event.TrackID
	}
	if track.ID == "" && track.Title == "" {
		return
	}
	switch {
	case event.Finished():
		track = a.enrichTrackGenre(track)
		a.recordTaste(track, recommend.SignalComplete)
	case event.QuickSkip():
		track = a.enrichTrackGenre(track)
		a.recordTaste(track, recommend.SignalSkip)
	}
}

func (a *App) enrichTrackGenre(track media.Track) media.Track {
	if track.Genre != "" || a.library == nil || track.ID == "" {
		return track
	}
	for _, p := range a.library.History(0) {
		if p.Track.ID == track.ID && p.Track.Genre != "" {
			track.Genre = p.Track.Genre
			break
		}
	}
	return track
}

func (a *App) cachedTasteTrack(track media.Track) media.Track {
	src := track.RecordingSource()
	if _, _, plugin := media.ParsePluginSource(src); !plugin || len(track.Moods) > 0 {
		return track
	}
	tracks := []media.Track{track}
	a.PluginSources().Enrich(context.Background(), src, tracks, false)
	return tracks[0]
}

func (a *App) recordTaste(track media.Track, signal recommend.Signal) {
	if a == nil || a.taste == nil || !a.RoamLearning() {
		return
	}
	if err := a.taste.Record(a.cachedTasteTrack(track), signal, a.nowTime()); err != nil {
		log.Printf("mixmusic: recording taste signal %s for %s: %v", signal, track.ID, err)
		return
	}
	a.saveTasteLabel(track)
	a.bumpRoamVersion()
	notify()
}

func (a *App) undoTaste(track media.Track, signal recommend.Signal) {
	if a == nil || a.taste == nil || !a.RoamLearning() {
		return
	}
	if err := a.taste.Undo(track, signal, a.nowTime()); err != nil {
		log.Printf("mixmusic: undoing taste signal %s for %s: %v", signal, track.ID, err)
		return
	}
	a.bumpRoamVersion()
	notify()
}

func (a *App) recordDislikeTaste(track media.Track, disliked bool) {
	if a == nil || a.taste == nil || !a.RoamLearning() {
		return
	}
	if err := a.taste.SetDisliked(a.cachedTasteTrack(track), disliked, a.nowTime()); err != nil {
		log.Printf("mixmusic: recording dislike (%v) for %s: %v", disliked, track.ID, err)
		return
	}
	if disliked {
		a.saveTasteLabel(track)
	}
	a.bumpRoamVersion()
	notify()
}

func (a *App) saveTasteLabel(track media.Track) {
	if a.roamPrefs == nil || track.ID == "" || track.Title == "" {
		return
	}
	label := noteBody(track)
	if label == "" {
		return
	}
	if a.roamPrefs.Get().Labels[track.ID] == label {
		return
	}
	if err := a.roamPrefs.Update(func(p *roamPrefs) error {
		next := maps.Clone(p.Labels)
		if next == nil {
			next = make(map[string]string)
		}
		next[track.ID] = label
		p.Labels = next
		return nil
	}); err == nil {
		a.bumpRoamVersion()
	}
}

func (a *App) trackLabel(id string) string {
	if a.roamPrefs != nil {
		if label := a.roamPrefs.Get().Labels[id]; label != "" {
			return label
		}
	}
	a.roamMu.Lock()
	if c, ok := a.roamChoices[id]; ok && c.Track.Title != "" {
		a.roamMu.Unlock()
		return noteBody(c.Track)
	}
	a.roamMu.Unlock()
	if a.library != nil {
		for _, t := range a.library.Liked() {
			if t.ID == id && t.Title != "" {
				return noteBody(t)
			}
		}
		for _, t := range a.library.Disliked() {
			if t.ID == id && t.Title != "" {
				return noteBody(t)
			}
		}
		for _, p := range a.library.History(200) {
			if p.Track.ID == id && p.Track.Title != "" {
				return noteBody(p.Track)
			}
		}
	}
	return id
}

func (a *App) syncRoamPlayer(p *player.Player) {
	if a == nil || p == nil {
		return
	}
	p.SetLearning(a.RoamLearning())
}

// orderRoam orders a roam's candidates using orderRoamChoices.
func (a *App) orderRoam(ctx context.Context, tag string, candidates []media.Track) ([]media.Track, error) {
	choices, err := a.orderRoamChoices(ctx, tag, candidates)
	if err != nil {
		return nil, err
	}
	tracks := make([]media.Track, len(choices))
	for i, ch := range choices {
		tracks[i] = ch.Track
	}
	return tracks, nil
}

// orderRoamChoices ranks a roam's candidates according to the local taste
// profile, roam mode, play history, and previously pushed tracks for tag,
// keeping the head for the next roam and caching each choice's reason.
func (a *App) orderRoamChoices(ctx context.Context, tag string, candidates []media.Track) ([]recommend.Choice, error) {
	return a.rankRoam(ctx, tag, candidates, nil, nil, 0, true)
}

func (a *App) rankRoam(ctx context.Context, tag string, candidates, liked, queued []media.Track, limit int, remember bool) ([]recommend.Choice, error) {
	stale := a.roamSessionGuard()
	var recordings match.Recordings
	recordingKey := func(t media.Track) string {
		if a.RecordingChoice(t.ID).Separate {
			return "separate:" + t.ID
		}
		return recordings.Key(t)
	}
	var history map[string]bool
	var repeats map[string]int
	var listening []recommend.Listening
	var playlists [][]media.Track
	var disliked []media.Track
	if a.library != nil {
		if tag == RoamPersonal {
			liked = append(liked, a.library.Liked()...)
			repeats = make(map[string]int)
			playlists = a.roamPlaylists()
			disliked = a.library.Disliked()
		}
		learn := a.RoamLearning()
		history = make(map[string]bool)
		for _, play := range a.library.History(1000) {
			key := recordingKey(play.Track)
			history[key] = true
			if repeats != nil {
				repeats[key]++
				if learn {
					listening = append(listening, recommend.Listening{Track: play.Track, At: play.PlayedAt})
				}
			}
		}
	}
	if tag == RoamPersonal {
		candidates = slices.Clone(candidates)
		a.enrichPersonal(ctx, candidates, liked, remember)
		candidates = slices.DeleteFunc(candidates, func(t media.Track) bool { return stale(t) || !a.trackSourceEnabled(t) })
		liked = slices.DeleteFunc(liked, stale)
	}
	a.roamMu.Lock()
	previous := slices.Clone(a.roamPushed[tag])
	a.roamMu.Unlock()
	// A canceled request is a stale answer the user no longer waits for:
	// it must not replace what the tag remembered for the request that won.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	keys := make([]string, len(previous))
	for i, t := range previous {
		keys[i] = recordingKey(t)
	}
	opts := recommend.RankOptions{
		Mode:         a.RoamMode(),
		Now:          a.nowTime(),
		Recent:       keys,
		Played:       history,
		Personal:     tag == RoamPersonal,
		LibraryLikes: liked,
		PlayCounts:   repeats,
		Playlists:    playlists, Listening: listening, Disliked: disliked,
		Limit:     limit,
		Profile:   a.taste,
		Key:       recordingKey,
		Preferred: func(id string) bool { return a.RecordingChoice(id).Preferred },
	}
	candidates = roamSongCandidates(candidates)
	if opts.Personal {
		if a.settings != nil && a.streamQuality(a.currentSettings()) == settings.QualityBest {
			opts.Quality = a.PluginSources().RecentQuality(candidates)
		}
		if len(queued) > 0 {
			opts.QueueTail = &queued[len(queued)-1]
		}
		var preliminary []recommend.Choice
		if remember {
			// Check replacements before the final batch is truncated. A
			// restricted first choice must not promote an unchecked upload.
			probe := opts
			if probe.Limit > 0 {
				probe.Limit = max(probe.Limit, roamAccessBudget)
			}
			preliminary = recommend.Rank(candidates, probe)
		}
		opts.Access = a.roamAccess(ctx, candidates, preliminary, opts.Key, remember)
		candidates = slices.DeleteFunc(candidates, func(track media.Track) bool { return stale(track) || !a.trackSourceEnabled(track) })
		opts.LibraryLikes = slices.DeleteFunc(opts.LibraryLikes, stale)
	}
	a.roamMu.Lock()
	defer a.roamMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	recent := a.roamPushed[tag]
	opts.Recent = make([]string, len(recent))
	for i, t := range recent {
		opts.Recent[i] = opts.Key(t)
	}
	choices := recommend.Rank(candidates, opts)
	// An empty answer pushed nothing: keep what the tag pushed before, so a
	// blank or filtered-out response does not make its next roam repeat.
	if len(choices) == 0 {
		return choices, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit > 0 && len(choices) > limit {
		choices = choices[:limit]
	}
	if !remember {
		return choices, nil
	}
	// Move repeated recordings to the newest end without dropping earlier
	// short batches. Keep the metadata needed to match a different upload.
	head := choices[:min(roamRemembered, len(choices))]
	seen := make(map[string]bool, len(head))
	for _, ch := range head {
		seen[recordingKey(ch.Track)] = true
	}
	pushed := make([]media.Track, 0, roamRemembered)
	for i := len(recent) - 1; i >= 0 && len(pushed)+len(head) < roamRemembered; i-- {
		if !seen[opts.Recent[i]] {
			pushed = append(pushed, recent[i])
			seen[opts.Recent[i]] = true
		}
	}
	slices.Reverse(pushed)
	for _, ch := range head {
		track := ch.Track
		track.Artwork = nil
		track.URL = ""
		pushed = append(pushed, track)
	}
	if a.roamPushed == nil {
		a.roamPushed = make(map[string][]media.Track)
	}
	a.roamPushed[tag] = pushed
	a.rememberRoamChoicesLocked(choices)
	return choices, nil
}

// rememberRoamChoicesLocked caches the reasons of choices, evicting the oldest
// entries in FIFO order so the cache stays strictly within roamChoiceLimit and
// never drops reasons from the current batch.
func (a *App) rememberRoamChoicesLocked(choices []recommend.Choice) {
	if len(choices) > roamChoiceLimit {
		choices = choices[:roamChoiceLimit]
	}
	if len(choices) == 0 {
		return
	}
	if a.roamChoices == nil {
		a.roamChoices = make(map[string]recommend.Choice)
	}
	incoming := make(map[string]bool, len(choices))
	orderedIncoming := make([]string, 0, len(choices))
	for _, ch := range choices {
		id := ch.Track.ID
		if id == "" {
			continue
		}
		a.roamChoices[id] = ch
		if !incoming[id] {
			incoming[id] = true
			orderedIncoming = append(orderedIncoming, id)
		}
	}
	kept := a.roamChoiceOrder[:0]
	for _, id := range a.roamChoiceOrder {
		if incoming[id] {
			continue
		}
		if _, ok := a.roamChoices[id]; ok {
			kept = append(kept, id)
		}
	}
	kept = append(kept, orderedIncoming...)
	if excess := len(kept) - roamChoiceLimit; excess > 0 {
		for _, id := range kept[:excess] {
			delete(a.roamChoices, id)
		}
		kept = append(make([]string, 0, len(kept)-excess), kept[excess:]...)
	}
	a.roamChoiceOrder = kept
}

// Keep the last three batches per tag, including short batches.
const roamBatchSize = 20
const roamRemembered = 3 * roamBatchSize

func roamSongCandidates(candidates []media.Track) []media.Track {
	songs := make([]media.Track, 0, len(candidates))
	for _, t := range candidates {
		if !t.Video {
			songs = append(songs, t)
		}
	}
	if len(songs) > 0 {
		return songs
	}
	return candidates
}

// orderRoamBatch orders a roam's candidates: those recent does not hold
// first, those the user never played before those they played, and then
// those it holds, the least recent first. Artists spread as orderRoam does.
func orderRoamBatch(candidates []media.Track, recent []string, played func(media.Track) bool) []media.Track {
	tracks := player.RadioTracks(candidates, nil)
	pushedAt := make(map[string]int, len(recent))
	for index, key := range recent {
		pushedAt[key] = index + 1
	}
	rank := make(map[string]int, len(tracks))
	allPushed := len(tracks) > 0
	for _, track := range tracks {
		key := player.SongKey(track)
		switch {
		case pushedAt[key] > 0:
			rank[key] = 2*len(recent) + pushedAt[key]
		case played(track):
			allPushed = false
			rank[key] = len(recent) + 1
		default:
			allPushed = false
			rank[key] = 0
		}
	}
	// When every candidate was pushed last time, a small library has no
	// unpushed song to lead with. Keep the fresh draw's order there rather
	// than the previous roam's order, so it does not repeat the same start.
	if !allPushed {
		slices.SortStableFunc(tracks, func(x, y media.Track) int {
			return cmp.Compare(rank[player.SongKey(x)], rank[player.SongKey(y)])
		})
	}
	tiers := make([]int, len(tracks))
	for index, track := range tracks {
		r := rank[player.SongKey(track)]
		switch {
		case r == 0:
			tiers[index] = 0
		case r <= len(recent)+1:
			tiers[index] = 1
		default:
			tiers[index] = 2
		}
	}
	return spaceRoamArtists(tracks, tiers)
}

// orderRoam orders a roam's candidates: each song once, its artists apart.
func orderRoam(candidates []media.Track) []media.Track {
	return spaceRoamArtists(player.RadioTracks(candidates, nil), nil)
}

// spaceRoamArtists keeps the first artist of a track the one after it
// while it can, preferring the better freshness tier first, then songs of
// an artist it has played less, and songs of an artist with more left than
// others after. tiers is aligned to tracks; nil means one tier for all.
func spaceRoamArtists(tracks []media.Track, tiers []int) []media.Track {
	artists := make([]string, len(tracks))
	remaining := make(map[string]int)
	for index, track := range tracks {
		if len(track.Artists) > 0 {
			artist := track.Artists[0]
			artists[index] = cmp.Or(artist.ID, strings.ToLower(strings.TrimSpace(artist.Name)))
		}
		if artists[index] == "" {
			artists[index] = track.ID
		}
		remaining[artists[index]]++
	}
	played := make(map[string]int)
	previous := ""
	for position := range tracks {
		best, bestTier := -1, 0
		for index := position; index < len(tracks); index++ {
			artist := artists[index]
			if artist == previous {
				continue
			}
			// A strict majority is picked before any freshness or play
			// preference, so an artist cannot be left with consecutive
			// songs just to keep fresher songs first.
			if remaining[artist]*2 > len(tracks)-position {
				best = index
				break
			}
			tier := 0
			if tiers != nil {
				tier = tiers[index]
			}
			if best < 0 || tier < bestTier {
				best, bestTier = index, tier
				continue
			}
			if tier > bestTier {
				continue
			}
			if played[artist] < played[artists[best]] {
				best = index
			}
		}
		if best < 0 {
			break
		}
		track, artist := tracks[best], artists[best]
		copy(tracks[position+1:best+1], tracks[position:best])
		copy(artists[position+1:best+1], artists[position:best])
		if tiers != nil {
			copy(tiers[position+1:best+1], tiers[position:best])
		}
		tracks[position], artists[position] = track, artist
		played[artist]++
		remaining[artist]--
		previous = artist
	}
	return tracks
}
