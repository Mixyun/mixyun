package lyricssources

import (
	"slices"
	"testing"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/lyrics"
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
		{"小幸运【主播Hazel】", "小幸运", ""},
		{"First Love 【歌手A】", "First Love", ""},
		{"合集 — P3 简单爱【阿梓】【高音质】", "简单爱", ""},
		{"【4K】周杰伦 - 七里香【频道】", "七里香", "周杰伦"},
		{"【Live】晴天【阿梓】", "晴天 (Live)", ""},
		{"晴天【现场版】", "晴天【现场版】", ""},
		{"晴天【伴奏】", "晴天【伴奏】", ""},
		{"晴天【Remix】", "晴天【Remix】", ""},
		{"晴天【粤语版】", "晴天【粤语版】", ""},
		{"晴天【翻唱】", "晴天【翻唱】", ""},
		{"晴天【Demo】", "晴天【Demo】", ""},
		{"晴天【串烧】", "晴天【串烧】", ""},
		{"晴天【高音质】【频道】", "晴天", ""},
		{"【频道】", "【频道】", ""},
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

func TestBiliTaggedRecording(t *testing.T) {
	track := media.Track{Source: media.PluginSource("bilibili", "bilibili"), Title: "小幸运【主播Hazel】", Artists: []media.Ref{{Name: "频道"}}, DurationMs: 259000}
	c := Candidate{Lyrics: lyrics.Lyrics{MatchedTitle: "小幸运", MatchedArtist: "田馥甄", MatchedDurationMs: 260000}}
	if score := ScoreCandidate(track, c); score.Verdict != VerdictSame {
		t.Errorf("score = %+v", score)
	}
	track.Source = media.SourceSpotify
	if q := Query(track); q.Title != track.Title || q.Artist != "频道" {
		t.Errorf("unrelated source changed: %+v", q)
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

func TestRankVideoLyricsTaggedClips(t *testing.T) {
	song := func(title, artist string, ms int) media.Track {
		return media.Track{Title: title, Artists: []media.Ref{{Name: artist}}, DurationMs: ms}
	}
	short := song("娃娃脸", "甲", 120000)
	full := song("娃娃脸", "乙", 199000)
	results := make([]media.Track, 23)
	results[0] = song("小幸运", "甲", 263820)
	results[12] = song("小幸运", "乙", 262813)
	results[22] = song("小幸运", "DJ某某", 260000)
	for _, tc := range []struct {
		title string
		ms    int
		songs []media.Track
		want  []int
		plain bool
	}{
		{"小幸运【频道】", 259000, results, []int{0}, false},
		{"演员【频道】", 246000, []media.Track{song("演员", "甲", 261000), {}, {}, {}, song("演员", "乙", 245000)}, []int{0}, true},
		{"娃娃脸【频道】", 120000, []media.Track{full, short}, []int{1}, false},
		{"娃娃脸【频道】", 120000, []media.Track{song("娃娃脸 (Live)", "甲", 120000), full}, []int{1}, true},
		{"娃娃脸【频道】", 120000, []media.Track{short, song("娃娃脸", "乙", 120000)}, nil, false},
		{"娃娃脸【频道】", 120000, []media.Track{song("娃娃脸", "甲", 22000), song("娃娃脸", "乙", 620000)}, nil, false},
		{"娃娃脸【频道】", 120000, []media.Track{song("娃娃脸的故事", "甲", 199000)}, nil, false},
		{"娃娃脸", 120000, []media.Track{full}, nil, false},
		{"甲 - 娃娃脸【频道】", 120000, []media.Track{full}, nil, false},
		{"娃娃脸【伴奏】【频道】", 120000, []media.Track{full}, nil, false},
		{"轨迹【频道】", 324000, []media.Track{song("軌跡", "甲", 310000), song("轨迹", "乙", 309000)}, []int{1}, true},
		{"枫【频道】", 120000, []media.Track{song("枫", "甲", 199000)}, nil, false},
	} {
		track := media.Track{Source: media.PluginSource("bilibili", "bilibili"), Title: tc.title, DurationMs: tc.ms}
		got, plain := RankVideoLyrics(track, Query(track), tc.songs)
		if !slices.Equal(got, tc.want) || plain != tc.plain {
			t.Errorf("%s: got %v (plain %v), want %v (plain %v)", tc.title, got, plain, tc.want, tc.plain)
		}
	}
}
