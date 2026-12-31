package lyricssources

import (
	"regexp"
	"strings"

	"github.com/mixyun/mixyun/internal/match"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/lyrics"
)

var (
	biliVersionTail = regexp.MustCompile(`(?i)\s*[-(（【\[]?\s*(?:live|现场版|翻唱|cover|伴奏|instrumental|remix|acoustic|demo)[)）】\]]?\s*$`)
	biliMedley      = regexp.MustCompile(`串烧|歌曲串联|混剪合集|》\s*[+、/&×]?\s*《`)
	biliDate        = regexp.MustCompile(`^(?:20\d\d[./年-]\d{1,2}[./月-]\d{1,2}日?|20\d{6})[\s:：|_-]+`)
	biliIntro       = regexp.MustCompile(`^(?:(?:直播|歌回|歌会)(?:切片|回放|录播)|听完这首(?:歌[：:])?|推荐一首|单曲循环|每日一歌|歌名|歌曲名)[\s:：|丨-]*`)
	biliCredit      = regexp.MustCompile(`(?i)^(.+?)\s*[(（]?\s*(?:原唱[:： ]+|\bcover[. :：]+|翻唱自[:： ]*)([^()（）]+)[)）]?$`)
	biliOtherQuotes = regexp.MustCompile(`^([^「」『』“”]*)[「『“]([^「」『』“”]+)[」』”]([^「」『』“”]*)$`)
	biliPunctuation = regexp.MustCompile(`[！!，,。？?；;]+`)
	biliNarration   = regexp.MustCompile(`前奏|青春|听完|这首|你还|想起|回忆|好听|耳机|循环|推荐|上头|泪目|那年|听哭`)
	biliExplicit    = regexp.MustCompile(`^(.+?)[\s|丨]+(?:歌手|演唱)[:：]\s*(.+)$`)
	biliComment     = regexp.MustCompile(`这首|一首|首歌|好听|循环|推荐|神曲|首发|单曲|经典|完整版|高音质|无损|治愈|演唱|带来|翻唱`)
	biliNumber      = regexp.MustCompile(`(?i)^(?:P\d{1,4}(?:[ .、:：_-]+|$)|第\d{1,3}首[ :：.、_-]*|\d{1,3}[.、_]|\d{2,3} +)\s*`)
	biliLabels      = regexp.MustCompile(`^(?:【[^】]+】\s*)+`)
	biliChannel     = regexp.MustCompile(`【([\p{L}\p{N}_·. -]{1,32})】$`)
	biliNoise       = regexp.MustCompile(`(?i)(?:\s*(?:[【(（\[]\s*)?(?:官方MV|Official (?:Music Video|MV)|MV|4K|Hi-?Res|无损音质|高音质|纯享版|歌词版|动态歌词|中日双语字幕|中文字幕|原创歌曲)(?:\s*[】)）\]])?)+$`)
	biliQuoted      = regexp.MustCompile(`^([^《》]*)《([^《》]+)》([^《》]*)$`)
	biliVersion     = regexp.MustCompile(`(?i)(?:\b(?:live|remix|cover|instrumental|ver\.)|现场版|伴奏|翻唱)`)
	biliVersionOnly = regexp.MustCompile(`(?i)^(?:live|remix|cover|instrumental|现场版|伴奏|翻唱)(?:\s|$)`)
	biliHan         = regexp.MustCompile(`\p{Han}`)
)

// Keep a single non-promotional clause only when the other clauses are
// recognisable commentary. Never split ordinary punctuation in song names.
func biliClause(s string) string {
	parts := biliPunctuation.Split(s, -1)
	var keep string
	comment := false
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if biliNarration.MatchString(part) {
			comment = true
			continue
		}
		if keep != "" {
			return s
		}
		keep = part
	}
	if comment && keep != "" {
		return keep
	}
	return s
}

// A trailing 【channel】 is common on clips from singing streams. It isn't
// a song credit. Keep version and medley labels, even alongside a channel.
func biliTitle(t media.Track) (title string, tagged bool) {
	s := strings.TrimSpace(t.Title)
	// Old queue entries combined the upload and part titles. New ones have a page URL.
	if strings.Contains(t.ID, ".") && !strings.Contains(t.URL, "?p=") {
		if _, part, ok := strings.Cut(s, " — "); ok {
			s = strings.TrimSpace(part)
		}
	}
	s = trimBiliNoise(s)
	if m := biliChannel.FindStringSubmatch(s); m != nil {
		label := strings.TrimSpace(m[1])
		base := strings.TrimSpace(strings.TrimSuffix(s, m[0]))
		if base != "" && !strings.HasSuffix(label, "版") && biliEdition(label) == VersionStudio && !biliVersion.MatchString(label) &&
			!biliMedley.MatchString(label) && match.ParseVersion(s).Label == "" {
			return base, true
		}
	}
	return s, false
}

func trimBiliNoise(s string) string {
	if clean := strings.TrimSpace(biliNoise.ReplaceAllString(s, "")); clean != "" {
		return clean
	}
	return s
}

// The uploader is a channel. Only use a singer credited in the upload or
// part title, and leave the original track intact for display and playback.
func lyricsRecording(t media.Track) media.Track {
	if t.RecordingSource() != media.PluginSource("bilibili", "bilibili") {
		return t
	}
	t.Artists = nil
	s, _ := biliTitle(t)
	s = biliDate.ReplaceAllString(s, "")
	s = biliNumber.ReplaceAllString(s, "")
	labels := biliLabels.FindString(s)
	if rest := strings.TrimSpace(s[len(labels):]); rest != "" {
		s = rest
	}
	s = biliDate.ReplaceAllString(s, "")
	s = biliIntro.ReplaceAllString(s, "")
	s = biliNumber.ReplaceAllString(s, "")
	if !strings.ContainsAny(s, "《「『“") {
		s = biliClause(s)
	}
	s = trimBiliNoise(s)
	var singer string
	if m := biliCredit.FindStringSubmatch(s); m != nil {
		s = strings.TrimSpace(m[1])
		if quoted := biliQuoteParts(s); quoted != nil {
			s = quoted[2]
		}
		if strings.Contains(m[0][len(m[1]):], "原唱") {
			singer = m[2]
		} else {
			s += " (Cover)"
		}
	} else if m := biliExplicit.FindStringSubmatch(s); m != nil {
		s, singer = strings.Trim(m[1], " 《》"), m[2]
	} else if m := biliQuoteParts(s); m != nil {
		s = m[2]
		prefix := strings.Trim(m[1], " -—:：|丨")
		if len([]rune(prefix)) <= 24 && !strings.ContainsAny(prefix, "，。！【】()（）") && !biliVersion.MatchString(prefix) && !biliComment.MatchString(prefix) {
			singer = prefix
		}
		if suffix := strings.TrimSpace(m[3]); biliVersion.MatchString(suffix) {
			s += " " + suffix
		} else if prefix == "" && strings.HasPrefix(suffix, "-") {
			singer = strings.TrimSpace(strings.TrimLeft(suffix, "-"))
		}
	} else if song, artist, ok := strings.Cut(s, " / "); ok && strings.Contains(strings.ToLower(labels), "official") {
		s, singer = song, artist
	} else {
		for _, sep := range []string{" - ", " — ", "－", "丨", "|", " – ", "-"} {
			artist, song, ok := strings.Cut(s, sep)
			if !ok || artist == "" || song == "" || biliVersionOnly.MatchString(strings.TrimSpace(song)) {
				continue
			}
			if sep == "-" && !biliHan.MatchString(s) {
				continue
			}
			s, singer = song, artist
			break
		}
	}
	if biliVersion.MatchString(labels) && !biliVersion.MatchString(s) {
		for _, label := range strings.Split(labels, "】") {
			if version := strings.Trim(label, " 【"); biliVersionOnly.MatchString(version) {
				s += " (" + version + ")"
			}
		}
	}
	if title := strings.TrimSpace(s); title != "" {
		t.Title = title
	}
	if name := strings.TrimSpace(singer); name != "" {
		t.Artists = []media.Ref{{Name: name}}
	}
	return t
}

func biliQuoteParts(s string) []string {
	if m := biliQuoted.FindStringSubmatch(s); m != nil {
		return m
	}
	return biliOtherQuotes.FindStringSubmatch(s)
}

func biliKey(text string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' {
			return -1
		}
		if r >= 'ァ' && r <= 'ヶ' {
			return r - 96
		}
		return r
	}, match.Normalize(text))
}

func biliEdition(title string) string {
	if strings.Contains(title, "现场版") {
		return VersionLive
	}
	if strings.Contains(title, "翻唱") {
		return VersionCover
	}
	return RecordingVersion(title)
}

func biliSongKey(title, edition string) string {
	if edition != VersionStudio {
		if base := biliVersionTail.ReplaceAllString(title, ""); base != "" {
			title = base
		}
	}
	return biliKey(title)
}

// IsTaggedClip reports whether a Bilibili upload has only a channel label
// for a credit. Explicit singers and versions require a recording match.
func IsTaggedClip(track media.Track, q lyrics.Query) bool {
	if track.RecordingSource() != media.PluginSource("bilibili", "bilibili") {
		return false
	}
	_, tagged := biliTitle(track)
	return tagged && q.Artist == "" && biliEdition(q.Title) == VersionStudio && track.DurationMs >= 60_000 &&
		len([]rune(biliKey(q.Title))) >= 2 && !biliMedley.MatchString(q.Title)
}

// RankVideoLyrics keeps a single timing policy for the whole shortlist:
// providers may try a second index without reporting which one succeeded.
func RankVideoLyrics(track media.Track, q lyrics.Query, songs []media.Track) (indexes []int, plain bool) {
	if !IsTaggedClip(track, q) {
		return RankVideoSongs(q.Title, q.Artist, track.DurationMs, songs), false
	}
	// Without a singer credit, require the literal name (e.g. 轨迹 vs
	// 軌跡). The latter can be a different song in another language.
	title, duration := q.Title, track.DurationMs
	var fallback []int
	best, second := -1, -1
	bestCost, secondCost := 0, 0
	for i, song := range songs[:min(len(songs), 15)] {
		if !strings.EqualFold(strings.TrimSpace(song.Title), title) || song.DurationMs <= 0 {
			continue
		}
		delta := max(duration, song.DurationMs) - min(duration, song.DurationMs)
		if delta > 10_000 {
			// Skip short snippets and compilations. A video excerpt may
			// be as short as half the song; a longer video is less likely.
			if len(fallback) == 2 || song.DurationMs < duration-duration/6 || song.DurationMs/2 > duration {
				continue
			}
			if len(fallback) == 0 || biliKey(song.ArtistNames()) == biliKey(songs[fallback[0]].ArtistNames()) {
				fallback = append(fallback, i)
			}
			continue
		}
		// Prefer prominent results over near ties in length: a same-name
		// song further down the list may be a different composition.
		cost := delta + i*500
		if best < 0 || cost < bestCost {
			second, secondCost = best, bestCost
			best, bestCost = i, cost
		} else if second < 0 || cost < secondCost {
			second, secondCost = i, cost
		}
	}
	// A late hit on length alone is weaker evidence than the top song
	// for a stream excerpt. In that case only offer the words.
	if best < 0 || (best >= 4 && len(fallback) > 0 && fallback[0] == 0) {
		return fallback, len(fallback) > 0
	}
	return videoShortlist(songs, best, second, secondCost-bestCost, false), false
}

// RankVideoSongs returns indexes into one provider's search results. Use
// only the current part's query: the parent upload may name unrelated songs.
func RankVideoSongs(title, artist string, duration int, songs []media.Track) []int {
	edition := biliEdition(title)
	want, credit := biliSongKey(title, edition), biliKey(artist)
	if want == "" || biliMedley.MatchString(title) {
		return nil
	}
	best, second := -1, -1
	bestScore, secondScore := 0, 0
	for i, song := range songs[:min(len(songs), 50)] {
		key := biliSongKey(song.Title, edition)
		if key == "" || biliEdition(song.Title) != edition {
			continue
		}
		delta := 0
		if duration > 0 {
			if song.DurationMs <= 0 {
				continue
			}
			delta = max(duration, song.DurationMs) - min(duration, song.DurationMs)
			if delta > 10000 {
				continue
			}
		}
		// Explicit title and singer, reversed credits, or an unseparated
		// title/artist pair are stronger evidence than a substring alone.
		score := 0
		if key == want && credit == "" {
			score = 80
		}
		for _, ref := range song.Artists {
			name := biliKey(ref.Name)
			if name == "" {
				continue
			}
			switch {
			case key == want && name == credit:
				score = 110
			case key == credit && name == want:
				score = max(score, 105)
			case credit == "" && (key+name == want || name+key == want):
				score = max(score, 100)
			case credit == "" && duration > 0 && delta <= 3000 && len([]rune(key)) >= 2 && len([]rune(name)) >= 2 && strings.Contains(want, name) && strings.Contains(strings.ReplaceAll(want, name, ""), key):
				score = max(score, 70)
			}
		}
		if score == 0 {
			continue
		}
		score = score*1000 - delta
		if score > bestScore {
			second, secondScore = best, bestScore
			best, bestScore = i, score
		} else if score > secondScore {
			second, secondScore = i, score
		}
	}
	if best < 0 {
		return nil
	}
	return videoShortlist(songs, best, second, bestScore-secondScore, credit != "")
}

func videoShortlist(songs []media.Track, best, second, gap int, credited bool) []int {
	if second < 0 {
		return []int{best}
	}
	if biliKey(songs[best].Title) != biliKey(songs[second].Title) || !credited && biliKey(songs[best].ArtistNames()) != biliKey(songs[second].ArtistNames()) {
		if gap < 1500 {
			return nil
		}
		return []int{best}
	}
	return []int{best, second}
}
