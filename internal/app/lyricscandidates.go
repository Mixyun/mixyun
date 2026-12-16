package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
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

// neteaseLyricsAnswer asks NetEase Cloud Music for the lyrics of the
// recording ne of track, with the raw answer that also says whether it has
// a translation or romanization.
func (c *Catalog) neteaseLyricsAnswer(ctx context.Context, track, ne media.Track) (lyrics.Lyrics, netease.SongLyrics, bool) {
	if c.a.netease == nil {
		return lyrics.Lyrics{}, netease.SongLyrics{}, false
	}
	_, native, err := media.ParseID(ne.ID)
	if err != nil {
		return lyrics.Lyrics{}, netease.SongLyrics{}, false
	}
	found, err := c.a.netease.Lyrics(ctx, native)
	if err != nil {
		log.Printf("mixmusic: the lyrics of %s, on NetEase Cloud Music: %v", track.ID, err)
		return lyrics.Lyrics{}, netease.SongLyrics{}, false
	}
	l, ok := lyricssources.ParseNetEase(found)
	if !ok {
		return lyrics.Lyrics{}, netease.SongLyrics{}, false
	}
	return l, found, true
}

// qqMusicLyricsAnswer asks QQ Music for its own lyrics of track's recording,
// with the raw answer that also says whether it has a translation.
func (c *Catalog) qqMusicLyricsAnswer(ctx context.Context, track media.Track) (lyrics.Lyrics, qqmusic.SongLyrics, bool, error) {
	customize := c.lyricsSettings().Customize
	l, found, ok, err := lyricssources.QQMusicLyricsOf(ctx, track, customize, c.qqMusicLyrics)
	return l, found, ok, err
}

// bestMatchedTrack returns the recording of candidates closest to track by
// match.Score, preferring the same version of the song over another one
// (live, remix, instrumental). A candidate must score at least 0.6 on its
// own identity; another version is still returned, so it appears in the
// candidate list for a confirmed manual pick.
func bestMatchedTrack(track media.Track, candidates []media.Track) (media.Track, bool) {
	bestScore := 0.0
	var best media.Track
	found := false
	tv := lyricssources.RecordingVersion(track.Title)
	for _, cand := range candidates {
		base := match.Score(track, cand)
		if base < 0.6 {
			continue
		}
		score := base
		cv := lyricssources.RecordingVersion(cand.Title)
		if tv != "" && cv != "" && tv != cv {
			score *= 0.25
		}
		if score > bestScore {
			best, bestScore, found = cand, score, true
		}
	}
	return best, found
}

// neteaseRecording returns the NetEase Cloud Music recording a track is
// matched to, or the best search result for a track of another source
// (as a local file) when NetEase Cloud Music is on.
func (c *Catalog) neteaseRecording(ctx context.Context, track media.Track, s settings.Settings) (media.Track, bool) {
	if !s.SourceOn(settings.SourceNetEase) || c.a.netease == nil {
		return media.Track{}, false
	}
	if ne, ok := c.neteaseMatch(track); ok {
		return ne, true
	}
	query := strings.TrimSpace(track.Title)
	if query == "" {
		return media.Track{}, false
	}
	if len(track.Artists) > 0 && track.Artists[0].Name != "" {
		query += " " + track.Artists[0].Name
	}
	tracks, err := c.a.netease.SearchSongs(ctx, query)
	if err != nil {
		log.Printf("mixmusic: matching %s on NetEase Cloud Music for lyrics: %v", track.ID, err)
		return media.Track{}, false
	}
	return bestMatchedTrack(track, tracks)
}

// qqMusicRecording returns the QQ Music recording a track is, or the best
// search result for a track of another source when QQ Music is on.
func (c *Catalog) qqMusicRecording(ctx context.Context, track media.Track, s settings.Settings) (media.Track, bool) {
	if !s.SourceOn(settings.SourceQQMusic) {
		return media.Track{}, false
	}
	if _, ok := lyricssources.QQMusicMID(track); ok {
		return track, true
	}
	if c.a.qq == nil {
		return media.Track{}, false
	}
	query := strings.TrimSpace(track.Title)
	if query == "" {
		return media.Track{}, false
	}
	if len(track.Artists) > 0 && track.Artists[0].Name != "" {
		query += " " + track.Artists[0].Name
	}
	songs, err := c.a.qq.Search(ctx, query, 10)
	if err != nil {
		log.Printf("mixmusic: matching %s on QQ Music for lyrics: %v", track.ID, err)
		return media.Track{}, false
	}
	var tracks []media.Track
	for _, song := range songs {
		if !qqmusic.ValidMID(song.MID) || strings.TrimSpace(song.Title) == "" {
			continue
		}
		t := media.Track{ID: media.ID(media.SourceQQMusic, song.MID), Source: media.SourceQQMusic,
			Title: song.Title, DurationMs: int(max(0, song.DurationMS))}
		for _, singer := range song.Singers {
			if singer != "" {
				t.Artists = append(t.Artists, media.Ref{Name: singer})
			}
		}
		tracks = append(tracks, t)
	}
	return bestMatchedTrack(track, tracks)
}

// neteaseCandidate builds the candidate of a NetEase Cloud Music recording.
func (c *Catalog) neteaseCandidate(ctx context.Context, track, ne media.Track) (lyricssources.Candidate, bool) {
	l, found, ok := c.neteaseLyricsAnswer(ctx, track, ne)
	if !ok {
		return lyricssources.Candidate{}, false
	}
	info := lyricssources.CandidateInfo{
		HasTranslation:  strings.TrimSpace(found.Translation) != "" || strings.TrimSpace(found.YRCTranslation) != "",
		HasRomanization: strings.TrimSpace(found.Roman) != "" || strings.TrimSpace(found.YRCRoman) != "",
		MatchedTitle:    ne.Title,
		MatchedDuration: ne.DurationMs,
		RecordingID:     ne.ID,
	}
	if len(ne.Artists) > 0 {
		info.MatchedArtist = ne.Artists[0].Name
	}
	return lyricssources.NewCandidate(settings.SourceNetEase, l, info), true
}

// qqMusicCandidate builds the candidate of a QQ Music recording.
func (c *Catalog) qqMusicCandidate(ctx context.Context, track, song media.Track) (lyricssources.Candidate, bool) {
	mid, ok := lyricssources.QQMusicMID(song)
	if !ok {
		return lyricssources.Candidate{}, false
	}
	found, err := c.qqMusicLyrics(ctx, mid)
	if err != nil {
		if !errors.Is(err, qqmusic.ErrNoLyrics) {
			log.Printf("mixmusic: the lyrics of %s, on QQ Music: %v", track.ID, err)
		}
		return lyricssources.Candidate{}, false
	}
	l, ok := lyricssources.ParseQQMusic(found)
	if !ok {
		return lyricssources.Candidate{}, false
	}
	info := lyricssources.CandidateInfo{
		HasTranslation:  strings.TrimSpace(found.Translation) != "",
		MatchedTitle:    song.Title,
		MatchedDuration: song.DurationMs,
		RecordingID:     song.ID,
	}
	if len(song.Artists) > 0 {
		info.MatchedArtist = song.Artists[0].Name
	}
	return lyricssources.NewCandidate(settings.SourceQQMusic, l, info), true
}

// LyricsCandidates lists every lyrics candidate of track, best first:
// local .lrc and tag lyrics, a NAS .lrc, QQ Music's and NetEase Cloud
// Music's own or matched recordings, and every enabled native, plugin and
// legacy source. It doesn't change the lyrics that Lyrics would show.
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
	if ne, ok := c.neteaseRecording(ctx, track, s); ok {
		if cand, ok := c.neteaseCandidate(ctx, track, ne); ok {
			cands = append(cands, cand)
		}
	}
	if qq, ok := c.qqMusicRecording(ctx, track, s); ok {
		if cand, ok := c.qqMusicCandidate(ctx, track, qq); ok {
			cands = append(cands, cand)
		}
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
	switch pref.SourceKey {
	case settings.SourceNetEase:
		if !s.SourceOn(settings.SourceNetEase) {
			return lyrics.Lyrics{}, false, nil
		}
		if ne, ok := c.recordingFromPreference(track, pref, media.SourceNetEase); ok {
			l, _, found := c.neteaseLyricsAnswer(ctx, track, ne)
			return l, found, nil
		}
		if ne, ok := c.neteaseRecording(ctx, track, s); ok {
			l, _, found := c.neteaseLyricsAnswer(ctx, track, ne)
			return l, found, nil
		}
		return lyrics.Lyrics{}, false, nil
	case settings.SourceQQMusic:
		if !s.SourceOn(settings.SourceQQMusic) {
			return lyrics.Lyrics{}, false, nil
		}
		qq, ok := c.recordingFromPreference(track, pref, media.SourceQQMusic)
		if !ok {
			qq, ok = c.qqMusicRecording(ctx, track, s)
		}
		if !ok {
			return lyrics.Lyrics{}, false, nil
		}
		mid, ok := lyricssources.QQMusicMID(qq)
		if !ok {
			return lyrics.Lyrics{}, false, nil
		}
		found, err := c.qqMusicLyrics(ctx, mid)
		if err != nil {
			if errors.Is(err, qqmusic.ErrNoLyrics) {
				return lyrics.Lyrics{}, false, nil
			}
			return lyrics.Lyrics{}, false, err
		}
		l, ok := lyricssources.ParseQQMusic(found)
		return l, ok, nil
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

// recordingFromPreference returns the recording a preference saved on
// source, when it named one.
func (c *Catalog) recordingFromPreference(track media.Track, pref LyricsPreference, source media.Source) (media.Track, bool) {
	if pref.RecordingID == "" {
		return media.Track{}, false
	}
	gotSource, _, err := media.ParseID(pref.RecordingID)
	if err != nil || gotSource != source {
		return media.Track{}, false
	}
	return media.Track{ID: pref.RecordingID, Source: source}, true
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
// answer now: local lyrics always, NetEase Cloud Music and QQ Music while
// their sources are on, and any other source while its lyrics switch is on
// and a provider answers for it.
func (c *Catalog) pickedSourceAvailable(ctx context.Context, s settings.Settings, pref LyricsPreference) bool {
	switch pref.SourceKey {
	case "lrc", "local", "nas":
		return true
	case "":
		// A preference saved by file name only, of a local .lrc.
		return pref.SourceName != ""
	case settings.SourceNetEase:
		return s.SourceOn(settings.SourceNetEase)
	case settings.SourceQQMusic:
		return s.SourceOn(settings.SourceQQMusic)
	}
	if !lyricsSourceEnabled(s.Lyrics, pref.SourceKey) {
		return false
	}
	return c.lyricsBound(ctx)[pref.SourceKey] != nil
}
