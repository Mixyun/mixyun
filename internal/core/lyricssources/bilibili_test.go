package lyricssources

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestBiliLyricsRecording(t *testing.T) {
	track := media.Track{ID: "pl:bilibili/bilibili:BV19P4y1P75w.42", Artists: []media.Ref{{Name: "搬运频道"}}, DurationMs: 269000}
	for _, tc := range []struct{ raw, title, artist string }{
		{"【4K】周杰伦《晴天》【高音质】", "晴天", "周杰伦"},
		{"【阿梓】《晴天》听一次就爱上", "晴天", ""},
		{"这首歌太好听了《晴天》", "晴天", ""},
		{"合集 — P12  周杰伦 - 七里香", "七里香", "周杰伦"},
		{"03. 周杰伦-稻香（歌词版）", "稻香", "周杰伦"},
		{"《晴天》 - 周杰伦", "晴天", "周杰伦"},
		{"【Live】周杰伦《晴天》", "晴天 (Live)", "周杰伦"},
		{"【Official Music Video】春日影(MyGO!!!!! ver.) / MyGO!!!!!【原创歌曲】", "春日影(MyGO!!!!! ver.)", "MyGO!!!!!"},
		{"晴天 (Remix)", "晴天 (Remix)", ""},
		{"2002", "2002", ""},
	} {
		track.Title = tc.raw
		q := Query(track)
		if q.Title != tc.title || q.Artist != tc.artist || q.Duration.Milliseconds() != int64(track.DurationMs) {
			t.Errorf("%q: got %+v", tc.raw, q)
		}
	}
	track.Title, track.URL = "周杰伦 — 晴天", "https://www.bilibili.com/video/BV19P4y1P75w/?p=2"
	match := ScoreCandidate(track, Candidate{Lyrics: lyrics.Lyrics{MatchedTitle: "晴天", MatchedArtist: "周杰伦", MatchedDurationMs: 269000}})
	if match.Verdict != VerdictSame {
		t.Fatalf("same recording: %+v", match)
	}
	track.ID = "pl:other/other:42"
	if q := Query(track); q.Artist != "搬运频道" || q.Title != track.Title {
		t.Fatalf("unrelated source changed: %+v", q)
	}
}
