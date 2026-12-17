package app

import (
	"context"
	"encoding/json"
	"log"
	"maps"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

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

// SetMode changes and persists the roam mode locally.
func (r *Roam) SetMode(mode recommend.RoamMode) error {
	if r.a.roamPrefs == nil {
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
			delete(p.Labels, id)
			return nil
		})
	}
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
	if r.a.taste != nil {
		if err := r.a.taste.Clear(); err != nil {
			return err
		}
	}
	if r.a.roamPrefs != nil {
		if err := r.a.roamPrefs.Update(func(p *roamPrefs) error {
			p.Labels = nil
			return nil
		}); err != nil {
			return err
		}
	}
	if p := r.a.goPlayer.Load(); p != nil {
		p.ClearLearning()
	}
	notify()
	return nil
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

func (a *App) recordTaste(track media.Track, signal recommend.Signal) {
	if a == nil || a.taste == nil || !a.RoamLearning() {
		return
	}
	if err := a.taste.Record(track, signal, a.nowTime()); err != nil {
		log.Printf("mixmusic: recording taste signal %s for %s: %v", signal, track.ID, err)
		return
	}
	a.saveTasteLabel(track)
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
	notify()
}

func (a *App) recordDislikeTaste(track media.Track, disliked bool) {
	if a == nil || a.taste == nil || !a.RoamLearning() {
		return
	}
	if err := a.taste.SetDisliked(track, disliked, a.nowTime()); err != nil {
		log.Printf("mixmusic: recording dislike (%v) for %s: %v", disliked, track.ID, err)
		return
	}
	if disliked {
		a.saveTasteLabel(track)
	}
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
	_ = a.roamPrefs.Update(func(p *roamPrefs) error {
		next := maps.Clone(p.Labels)
		if next == nil {
			next = make(map[string]string)
		}
		next[track.ID] = label
		p.Labels = next
		return nil
	})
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
	if a.RoamLearning() && a.settings != nil && a.settings.Get().Clean().SourceOn(settings.SourceNetEase) {
		p.SetLearning(true)
	}
}
