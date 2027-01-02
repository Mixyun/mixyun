package lyrics

import (
	"strings"
	"time"
	"unicode/utf8"
)

const lineSingFallback = 6 * time.Second

// Quiet is a stretch without sung lyrics.
type Quiet struct {
	From, To time.Duration
}

var lyricCredits = []string{
	"作词", "作曲", "编曲", "制作", "监制", "混音", "录音", "母带", "和声",
	"吉他", "贝斯", "鼓", "键盘", "弦乐", "出品", "发行", "OP", "SP", "词", "曲",
	"Lyrics", "Music", "Composer", "Arranger", "Producer",
}

func isLyricCredit(text string) bool {
	colon := strings.IndexAny(text, ":：")
	if colon <= 0 || utf8.RuneCountInString(text[:colon]) > 12 {
		return false
	}
	head := strings.TrimSpace(text[:colon])
	for _, name := range lyricCredits {
		if head == name || utf8.RuneCountInString(name) > 1 && strings.HasPrefix(head, name) {
			return true
		}
	}
	return false
}

func lyricLineEnd(lines []Line, index int) time.Duration {
	line := lines[index]
	at := time.Duration(line.TimeMs) * time.Millisecond
	end := at
	for _, word := range line.Words {
		end = max(end, time.Duration(word.EndMs)*time.Millisecond)
	}
	if end > at || strings.TrimSpace(line.Text) == "" {
		return end
	}
	end = at + lineSingFallback
	if index+1 < len(lines) {
		end = min(end, time.Duration(lines[index+1].TimeMs)*time.Millisecond)
	}
	return max(at, end)
}

// Quiets returns the intro, gaps and outro of at least least without sung
// lyrics. Credits are ignored, and a line without word timings is assumed to
// last six seconds at most, up to the next line.
func Quiets(lines []Line, length, least time.Duration) []Quiet {
	var out []Quiet
	add := func(from, to time.Duration) {
		if to-from >= least {
			out = append(out, Quiet{From: from, To: to})
		}
	}
	at := time.Duration(0)
	sung := false
	for index, line := range lines {
		if isLyricCredit(line.Text) {
			continue
		}
		start := time.Duration(line.TimeMs) * time.Millisecond
		add(at, start)
		at = max(at, lyricLineEnd(lines, index))
		sung = true
	}
	if sung && length > 0 {
		add(at, length)
	}
	return out
}
