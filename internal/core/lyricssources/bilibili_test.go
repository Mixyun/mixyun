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
		{"听完这首晴天，你还会想起那个她吗？", "晴天", ""},
		{"这首歌前奏一响，我的青春就回来了！晴天 周杰伦", "晴天 周杰伦", ""},
		{"【阿梓】2025.03.12 歌回切片 晴天 cover 周杰伦", "晴天 (Cover)", ""},
		{"【4K】周杰伦「七里香」", "七里香", "周杰伦"},
		{"歌名：晴天 歌手：周杰伦", "晴天", "周杰伦"},
		{"第12首 周杰伦丨七里香", "七里香", "周杰伦"},
		{"晴天（原唱：周杰伦）", "晴天", "周杰伦"},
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

func TestRankVideoSongs(t *testing.T) {
	songs := []media.Track{
		{Title: "晴天 (Live)", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000},
		{Title: "晴天", Artists: []media.Ref{{Name: "另一位"}}, DurationMs: 269000},
		{Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 200000},
		{Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 270000},
	}
	for _, tc := range []struct {
		title, artist string
		want          int
	}{
		{"晴天", "周杰倫", 3}, {"周杰伦", "晴天", 3}, {"晴天 周杰伦", "", 3},
		{"周杰伦晴天", "", 3}, {"周杰伦的晴天太好听了", "", 3},
		{"晴天 (Live)", "周杰伦", 0}, {"晴天 (Cover)", "周杰伦", -1},
		{"晴天", "不匹配", -1}, {"今天是个晴天", "", -1},
		{"晴天", "", -1}, {"晴天 现场版", "周杰伦", 0},
		{"周杰伦《晴天》《七里香》串烧", "", -1},
	} {
		got := RankVideoSongs(tc.title, tc.artist, 269000, songs)
		if tc.want < 0 && len(got) != 0 || tc.want >= 0 && (len(got) != 1 || got[0] != tc.want) {
			t.Errorf("%s %s: got %v, want %d", tc.title, tc.artist, got, tc.want)
		}
	}
}
