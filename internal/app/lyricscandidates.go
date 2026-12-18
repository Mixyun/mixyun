package app

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// Lyrics candidates and rematching. LyricsCandidates asks every available
// source for a track and lists what came back with the metadata a listener
// chooses by: source, language, translation/romanization availability,
// timeline, and the explainable match score of the recording it names.
// RematchLyrics re-ranks those candidates by the track's confirmed identity
// (title, artists, duration, version) and returns the best one. A saved
// preference (lyricspick.go) is used by Lyrics first and by translation.

// lyricsSettings returns the settings in force, or a new install's when a
// catalog was built without settings (as tests build them).
func (c *Catalog) lyricsSettings() settings.Settings {
	if c.a.settings == nil {
		return settings.Default()
	}
	return c.a.settings.Get()
}

// localLyricsCandidates returns the .lrc and tag candidates of a local
// track.
func (c *Catalog) localLyricsCandidates(track media.Track) []lyricssources.LocalCandidate {
	info := track.Source.Info()
	if !info.NativeLyrics || info.Playback != media.LocalFile || c.a.localFiles == nil {
		return nil
	}
	return lyricssources.LocalCandidates(c.lyricsFiles(track.ID))
}

// LyricsCandidates lists every lyrics candidate of track, best first:
// local .lrc and tag lyrics, a NAS .lrc, and every enabled native, plugin
// and legacy source. It doesn't change the lyrics that Lyrics would show.
func (c *Catalog) LyricsCandidates(ctx context.Context, track media.Track) ([]lyricssources.Candidate, error) {
	s := c.lyricsSettings()
	set := s.Lyrics
	var cands []lyricssources.Candidate

	for _, lc := range c.localLyricsCandidates(track) {
		cands = append(cands, lyricssources.NewCandidate(lc.Key, lc.Lyrics, lyricssources.CandidateInfo{}))
	}
	if l, ok := c.nasLyrics(ctx, track); ok {
		cands = append(cands, lyricssources.NewCandidate("nas", l, lyricssources.CandidateInfo{}))
	}
	q := lyricsQuery(track)
	q.VideoID = c.videoID(track)
	for _, ans := range lyricssources.Gather(ctx, track, q, set, c.lyricsBound(ctx)) {
		if ans.Err != nil {
			if !lyricsNone(ans.Err) && !errors.Is(ans.Err, lyrics.ErrNotFoundYet) {
				log.Printf("mixmusic: the lyrics of %s, on %s: %v", track.ID, ans.Key, ans.Err)
			}
			continue
		}
		cands = append(cands, lyricssources.NewCandidate(ans.Key, ans.Lyrics, lyricssources.CandidateInfo{}))
	}
	return lyricssources.RankCandidates(track, cands, set), nil
}

// RematchLyrics scores all available candidates of track against its
// confirmed identity (title, artists, duration and recording version) and
// returns the best one. A saved preference pins its source and allows
// another version when it was confirmed. It doesn't change the saved
// preference.
func (c *Catalog) RematchLyrics(ctx context.Context, track media.Track) (lyricssources.Candidate, error) {
	cands, err := c.LyricsCandidates(ctx, track)
	if err != nil {
		return lyricssources.Candidate{}, err
	}
	if len(cands) == 0 {
		return lyricssources.Candidate{}, lyricsError{"No lyrics found for this track.", lyrics.ErrNotFound}
	}
	pref := c.LyricsPreference(track)
	set := c.lyricsSettings().Lyrics
	pin := pref.SourceKey
	if pin == "" {
		pin = pref.SourceName
	}
	best, ok := lyricssources.ChooseCandidate(track, cands, set, pin,
		pref.VersionConfirmed || pref.RecordingVersion != "")
	if !ok {
		return lyricssources.Candidate{}, lyricsError{"No lyrics found for this track.", lyrics.ErrNotFound}
	}
	if best.Lyrics.Language == "" {
		best.Lyrics.Language = lyrics.GuessLanguage(best.Lyrics.Lines)
	}
	return best, nil
}

// lyricsSourceEnabled reports whether a source key is on in the lyrics
// settings; a key not named by the settings (a plugin's own) is on.
func lyricsSourceEnabled(set settings.Lyrics, key string) bool {
	for _, s := range set.SourceOrder() {
		if s.Key == key {
			return !s.Off
		}
	}
	return true
}

// lyricsCandidate fetches the lyrics of the source a preference picked for
// track. ok is false when that source is off, has no lyrics, or isn't
// available; the caller then falls back to the automatic lookup.
func (c *Catalog) lyricsCandidate(ctx context.Context, track media.Track, pref LyricsPreference) (lyrics.Lyrics, bool, error) {
	s := c.lyricsSettings()
	set := s.Lyrics
	// Local .lrc or tag lyrics, by key and (when given) file name.
	if pref.SourceKey == "lrc" || pref.SourceKey == "local" || (pref.SourceKey == "" && pref.SourceName != "") {
		for _, lc := range c.localLyricsCandidates(track) {
			if pref.SourceKey != "" && lc.Key != pref.SourceKey {
				continue
			}
			if pref.SourceName != "" && lc.Source != pref.SourceName {
				continue
			}
			return lc.Lyrics, true, nil
		}
	}
	if pref.SourceKey == "nas" {
		if l, ok := c.nasLyrics(ctx, track); ok && (pref.SourceName == "" || l.Source == pref.SourceName) {
			return l, true, nil
		}
	}
	if pref.SourceKey == "" {
		return lyrics.Lyrics{}, false, nil
	}
	if !lyricsSourceEnabled(set, pref.SourceKey) {
		return lyrics.Lyrics{}, false, nil
	}
	lookups := c.lyricsBound(ctx)
	ask := lookups[pref.SourceKey]
	if ask == nil {
		return lyrics.Lyrics{}, false, nil
	}
	q := lyricsQuery(track)
	q.VideoID = c.videoID(track)
	l, err := ask(ctx, track, q)
	if err != nil {
		if lyricsNone(err) {
			return lyrics.Lyrics{}, false, nil
		}
		return lyrics.Lyrics{}, false, err
	}
	if l.Language == "" {
		l.Language = lyrics.GuessLanguage(l.Lines)
	}
	return l, true, nil
}

// pickedLyrics returns the lyrics of the candidate the listener picked for
// track, if one is saved and still available. ok is false when there is no
// preference, its source is off or gone, or it couldn't be read, so Lyrics
// falls back to the automatic path.
func (c *Catalog) pickedLyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, bool, error) {
	pref := c.LyricsPreference(track)
	if pref.Empty() || (pref.SourceKey == "" && pref.SourceName == "") || NativeOnlyLyrics(ctx) {
		return lyrics.Lyrics{}, false, nil
	}
	// The picked source may have been switched off, or its plugin removed,
	// since the lyrics were kept: a kept entry must not serve what the
	// source may not answer now.
	if !c.pickedSourceAvailable(ctx, c.lyricsSettings(), pref) {
		return lyrics.Lyrics{}, false, nil
	}
	key := fmt.Sprintf("%s pick=%s|%s|%s|%t", track.ID, pref.SourceKey, pref.SourceName, pref.RecordingID, pref.VersionConfirmed)
	if c.a.lyricsMemo != nil {
		if l, ok := c.a.lyricsMemo.get(key); ok {
			return l, true, nil
		}
	}
	l, ok, err := c.lyricsCandidate(ctx, track, pref)
	if err != nil || !ok {
		if err != nil && !lyricsNone(err) {
			log.Printf("mixmusic: the picked lyrics of %s, on %s: %v", track.ID, pref.SourceKey, err)
		}
		return lyrics.Lyrics{}, false, err
	}
	if l.Language == "" {
		l.Language = lyrics.GuessLanguage(l.Lines)
	}
	if c.a.lyricsMemo != nil {
		c.a.lyricsMemo.put(key, l)
	}
	return l, true, nil
}

// pickedSourceAvailable reports whether the source a preference picked can
// answer now: local lyrics always, and any other source while its lyrics
// switch is on and a provider answers for it.
func (c *Catalog) pickedSourceAvailable(ctx context.Context, s settings.Settings, pref LyricsPreference) bool {
	switch pref.SourceKey {
	case "lrc", "local", "nas":
		return true
	case "":
		// A preference saved by file name only, of a local .lrc.
		return pref.SourceName != ""
	}
	if !lyricsSourceEnabled(s.Lyrics, pref.SourceKey) {
		return false
	}
	return c.lyricsBound(ctx)[pref.SourceKey] != nil
}
