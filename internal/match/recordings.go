package match

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Recordings assigns a shared ID to uploads within a ranking or queue.
// Index by canonical title and artist to avoid comparing a whole library
// pairwise, and to keep similarly spelled artists with distinct names apart.
type Recordings struct {
	byID   map[string]string
	groups map[string][]*media.Track
}

// Key returns the first matching track's ID. Keys are local to this index.
func (r *Recordings) Key(t media.Track) string {
	if key, ok := r.byID[t.ID]; ok {
		return key
	}
	if r.byID == nil {
		r.byID = make(map[string]string)
		r.groups = make(map[string][]*media.Track)
	}
	v := ParseVersion(titleWithoutArtist(t))
	title := titleKey(normalize(v.BaseTitle))
	isrc := normalizeISRC(t.ISRC)
	var buckets []string
	if isrc != "" {
		buckets = append(buckets, "isrc:"+isrc)
	}
	if title != "" {
		for _, artist := range t.Artists {
			for _, name := range artistNames(artist.Name) {
				key := title + "|" + canonicalArtistKey(name)
				if !slices.Contains(buckets, key) {
					buckets = append(buckets, key)
				}
			}
		}
		if len(t.Artists) == 0 {
			buckets = append(buckets, title+"|")
		}
	}
	for _, bucket := range buckets {
		for _, rep := range r.groups[bucket] {
			if !SameRecording(*rep, t) {
				continue
			}
			// Keep known codes even if the first upload had none. A third upload
			// with a conflicting code must not merge through that first upload.
			if isrc != "" && rep.ISRC == "" {
				rep.ISRC = t.ISRC
				r.groups["isrc:"+isrc] = append(r.groups["isrc:"+isrc], rep)
			}
			r.byID[t.ID] = rep.ID
			return rep.ID
		}
	}
	rep := &t
	for _, bucket := range buckets {
		r.groups[bucket] = append(r.groups[bucket], rep)
	}
	r.byID[t.ID] = t.ID
	return t.ID
}
