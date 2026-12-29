package pluginsources

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Metadata deliberately excludes playback URLs, identity and ownership.
type Metadata struct {
	ID          string   `json:"id"`
	Genre       string   `json:"genre"`
	Genres      []string `json:"genres"`
	Tags        []string `json:"tags"`
	Moods       []string `json:"moods"`
	Language    string   `json:"language"`
	ReleaseYear int      `json:"releaseYear"`
	ISRC        string   `json:"isrc"`
}

var recordingCode = regexp.MustCompile(`^[A-Z]{2}[A-Z0-9]{3}[0-9]{7}$`)

func metadataOf(t media.Track) Metadata {
	return Metadata{Genre: t.Genre, Genres: t.Genres, Tags: t.Tags, Moods: t.Moods, Language: t.Language, ReleaseYear: t.ReleaseYear, ISRC: t.ISRC}
}

func cleanLabels(labels []string) []string {
	var out []string
	for _, label := range labels {
		label = truncateUTF8(strings.TrimSpace(label), 100)
		if label != "" && !slices.Contains(out, label) {
			out = append(out, label)
		}
		if len(out) == 16 {
			break
		}
	}
	return out
}

func (m Metadata) apply(t *media.Track) {
	if t.Genre == "" {
		t.Genre = truncateUTF8(strings.TrimSpace(m.Genre), 200)
	}
	if len(t.Genres) == 0 {
		t.Genres = cleanLabels(m.Genres)
	}
	if t.Genre == "" && len(t.Genres) > 0 {
		t.Genre = t.Genres[0]
	}
	if len(t.Tags) == 0 {
		t.Tags = cleanLabels(m.Tags)
	}
	if len(t.Moods) == 0 {
		for _, key := range cleanLabels(m.Moods) {
			switch key {
			case "calm", "relaxed", "comforting", "romantic", "sweet", "upbeat", "energetic", "sad", "nostalgic", "longing", "lonely", "moving":
				t.Moods = append(t.Moods, key)
			}
		}
	}
	if t.Language == "" {
		t.Language = truncateUTF8(strings.TrimSpace(m.Language), 200)
	}
	if t.ReleaseYear == 0 && m.ReleaseYear >= 1000 && m.ReleaseYear <= 9999 {
		t.ReleaseYear = m.ReleaseYear
	}
	if t.ISRC == "" {
		code := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(m.ISRC), "-", ""))
		if recordingCode.MatchString(code) {
			t.ISRC = code
		}
	}
}

// Enrich fills gaps only for the supplied source. Use one batch or at most
// two single calls per round. Keep successful results until account change
// or unload. Preview can use the same cache without making any requests.
func (r *Registry) Enrich(ctx context.Context, source media.Source, tracks []media.Track, online bool) {
	r.mu.RLock()
	entry := r.bySource[source]
	if entry == nil || !entry.Metadata {
		r.mu.RUnlock()
		return
	}
	snapshot := pageTrail{revision: entry.accountRevision}
	limit := 2
	if entry.metadataBatch != nil {
		limit = 5
	}
	var ids []string
	for i, t := range tracks {
		src, id, err := media.ParseID(t.ID)
		if err != nil || src != source || t.RecordingSource() != source {
			continue
		}
		if m, ok := entry.details[id]; ok {
			m.apply(&tracks[i])
			continue
		}
		if online && len(ids) < limit && (t.Genre == "" || t.Language == "" || t.ReleaseYear == 0 || len(t.Moods) == 0) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	r.mu.RUnlock()
	if len(ids) == 0 || ctx.Err() != nil {
		return
	}
	var rows []Metadata
	var batchErr error
	if entry.metadataBatch != nil {
		defer entry.measure.start(OpMetadataBatch)(&batchErr)
		rows, batchErr = entry.metadataBatch(ctx, slices.Clone(ids))
		if batchErr != nil {
			return
		}
	} else {
		for _, id := range ids {
			if snapshot.check(ctx, r, entry) != nil {
				return
			}
			finish := entry.measure.start(OpMetadata)
			m, err := entry.metadata(ctx, id)
			if stale := snapshot.check(ctx, r, entry); stale != nil {
				finish(&stale)
				return
			}
			finish(&err)
			if err == nil {
				m.ID = id
				rows = append(rows, m)
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if batchErr = snapshot.checkLocked(ctx, r, entry); batchErr != nil {
		return
	}
	if entry.details == nil {
		entry.details = make(map[string]Metadata)
	}
	for _, row := range rows {
		if !slices.Contains(ids, row.ID) {
			continue
		}
		var t media.Track
		row.apply(&t)
		if len(entry.details) >= maxCachedTracks {
			for k := range entry.details {
				delete(entry.details, k)
				break
			}
		}
		entry.details[row.ID] = metadataOf(t)
	}
	for i, t := range tracks {
		src, id, err := media.ParseID(t.ID)
		if err == nil && src == source && t.RecordingSource() == source {
			entry.details[id].apply(&tracks[i])
		}
	}
}
