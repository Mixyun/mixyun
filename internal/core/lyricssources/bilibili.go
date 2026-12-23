package lyricssources

import (
	"regexp"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

var (
	biliComment     = regexp.MustCompile(`这首|一首|首歌|好听|循环|推荐|神曲|首发|单曲|经典|完整版|高音质|无损|治愈|演唱|带来|翻唱`)
	biliNumber      = regexp.MustCompile(`(?i)^(?:P\d{1,4}(?:[ .、:：_-]+|$)|\d{1,3}[.、_]|\d{2,3} +)\s*`)
	biliLabels      = regexp.MustCompile(`^(?:【[^】]+】\s*)+`)
	biliNoise       = regexp.MustCompile(`(?i)(?:\s*(?:[【(（\[]\s*)?(?:官方MV|Official (?:Music Video|MV)|MV|4K|Hi-?Res|无损音质|高音质|纯享版|歌词版|动态歌词|中日双语字幕|中文字幕|原创歌曲)(?:\s*[】)）\]])?)+$`)
	biliQuoted      = regexp.MustCompile(`^([^《》]*)《([^《》]+)》([^《》]*)$`)
	biliVersion     = regexp.MustCompile(`(?i)(?:\b(?:live|remix|cover|instrumental|ver\.)|现场版|伴奏|翻唱)`)
	biliVersionOnly = regexp.MustCompile(`(?i)^(?:live|remix|cover|instrumental|现场版|伴奏|翻唱)(?:\s|$)`)
	biliHan         = regexp.MustCompile(`\p{Han}`)
)

// The uploader is a channel. Only use a singer credited in the upload or
// part title, and leave the original track intact for display and playback.
func lyricsRecording(t media.Track) media.Track {
	if t.Source != media.PluginSource("bilibili", "bilibili") && !strings.HasPrefix(t.ID, "pl:bilibili/bilibili:") {
		return t
	}
	t.Artists = nil
	s := strings.TrimSpace(t.Title)
	// Old queue entries combined the upload and part titles. New ones have a page URL.
	if strings.Contains(t.ID, ".") && !strings.Contains(t.URL, "?p=") {
		if _, part, ok := strings.Cut(s, " — "); ok {
			s = strings.TrimSpace(part)
		}
	}
	s = biliNumber.ReplaceAllString(s, "")
	labels := biliLabels.FindString(s)
	if rest := strings.TrimSpace(s[len(labels):]); rest != "" {
		s = rest
	}
	s = biliNumber.ReplaceAllString(s, "")
	if clean := strings.TrimSpace(biliNoise.ReplaceAllString(s, "")); clean != "" {
		s = clean
	}
	var singer string
	if m := biliQuoted.FindStringSubmatch(s); m != nil {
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
		for _, sep := range []string{" - ", " — ", "－", "-"} {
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
