package library

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/taste"
)

func TestTasteMapCredits(t *testing.T) {
	l := open(t)
	clockFrom(l, time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC))
	duet := tr("yt:duet", media.SourceYouTube, "A")
	duet.Artists = append(duet.Artists, media.Ref{Name: "B"}, media.Ref{Name: "A", ID: "yt:a"}, media.Ref{Name: "Unknown artist"}, media.Ref{Name: "Various Artists"}, media.Ref{Name: " "})
	b := tr("sp:b", media.SourceSpotify, "B")
	b.Artists[0].ID = "sp:b"
	for _, track := range []media.Track{duet, b, duet} {
		if err := l.RecordPlay(track); err != nil {
			t.Fatal(err)
		}
	}
	m := l.TasteMap(TasteRange{})
	if len(m.Stars) != 2 || m.Stars[0].Artist.ID != "sp:b" || m.Stars[1].Artist.ID != "yt:a" || m.Stars[0].Plays != 3 || m.Stars[1].Minutes != 6 {
		t.Fatalf("credits: %+v", m)
	}
	if len(m.Links) != 1 || m.Links[0].Bond != (taste.Bond{A: 0, B: 1, Together: 2, Consecutive: 2}) || m.Links[0].Weight() != 10 {
		t.Fatalf("links: %+v", m.Links)
	}
	for _, a := range m.Stars {
		if !reflect.DeepEqual(a.Cover, duet.Artwork) || a.Group != 0 {
			t.Fatalf("shared cover/group: %+v", a)
		}
	}
	m.Stars[0].Cover[0].URL = ""
	m.Stars[1].Plays = 100
	m.Links[0].Together = 123
	if got := l.TasteMap(TasteRange{}); got.Stars[0].Cover[0].URL == "" || got.Stars[1].Plays != 2 || got.Links[0].Together != 2 {
		t.Fatal("caller modified cache")
	}
	if err := l.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	if got := l.TasteMap(TasteRange{}); len(got.Stars)+len(got.Links) != 0 {
		t.Fatalf("stale after clear: %+v", got)
	}
}

func TestTasteMapAdjacency(t *testing.T) {
	a, b := tr("yt:a", media.SourceYouTube, "A"), tr("yt:b", media.SourceYouTube, "B")
	podcast := tr("yt:p", media.SourceYouTube, "Talk")
	podcast.Episode = &media.Episode{}
	missing := tr("yt:m", media.SourceYouTube, "Unknown artist")
	missing.Artists = append(missing.Artists, media.Ref{Name: "A"})
	v := playsView{tracks: []loggedTrack{{Track: a}, {Track: b}, {Track: podcast}, {Track: missing}}}
	for _, tc := range []struct {
		plays []loggedPlay
		want  int
	}{
		{[]loggedPlay{{at: 0}, {at: 1080, track: 1}}, 1},
		{[]loggedPlay{{at: 0}, {at: 1081, track: 1}}, 0},
		{[]loggedPlay{{at: 0}, {at: 1, track: 2}, {at: 2, track: 1}}, 0},
		{[]loggedPlay{{at: 0}, {at: 1, track: 3}, {at: 2, track: 1}}, 0},
		{[]loggedPlay{{at: 0}, {at: 1}, {at: 2, track: 1}}, 1},
		{[]loggedPlay{{at: -1}, {at: 1, track: 1}, {at: 2000}}, 0},
		{[]loggedPlay{{at: 0}, {at: 300, track: 1}, {at: 299}}, 1},
	} {
		v.plays = tc.plays
		in, _ := countTaste(v, 0, 3000)
		m := taste.Build(in)
		if len(m.Stars) != 2 || len(m.Links) != tc.want || tc.want == 1 && m.Links[0].Consecutive != 1 {
			t.Errorf("%v: %+v", tc.plays, m)
		}
	}
}

func TestTasteMapRanges(t *testing.T) {
	l := open(t)
	zone := time.FixedZone("UTC+8", 8*3600)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, zone)
	l.now = func() time.Time { return now }
	plays := []Play{{Track: tr("yt:a", media.SourceYouTube, "A"), PlayedAt: now.Add(-time.Second)}}
	for i := range maxHistory {
		plays = append(plays, Play{Track: tr("yt:b", media.SourceYouTube, "B"), PlayedAt: now.Add(time.Duration(i) * time.Second)})
	}
	withLog(t, l, plays)
	if m := l.TasteMap(TasteRange{}); len(m.Stars) != 2 || len(m.Links) != 1 || m.Stars[0].Plays != maxHistory {
		t.Fatalf("all time: %+v", m)
	}
	for y, name := range map[int]string{2025: "A", 2026: "B"} {
		m := l.TasteMap(TasteRange{Year: y})
		if len(m.Stars) != 1 || m.Stars[0].Artist.Name != name || len(m.Links) > 0 {
			t.Fatalf("%d: %+v", y, m)
		}
	}
	now = now.AddDate(0, 0, 7)
	week := TasteRange{Days: 7}
	if m := l.TasteMap(week); len(m.Stars) != 1 || m.Stars[0].Plays != maxHistory {
		t.Fatal(m)
	}
	now = now.AddDate(0, 0, 1)
	if len(l.TasteMap(week).Stars) != 0 {
		t.Fatal("stale rolling range")
	}
}

func TestTasteMapBoundedAndStable(t *testing.T) {
	var v playsView
	for i := range 65 {
		track := tr(fmt.Sprint(i), media.SourceFile, fmt.Sprintf("Artist %02d", i))
		if i%2 == 0 {
			track.Artists = append(track.Artists, media.Ref{Name: fmt.Sprintf("Artist %02d", i+1)})
		}
		v.tracks = append(v.tracks, loggedTrack{Track: track})
		v.plays = append(v.plays, loggedPlay{at: int64(i) * 3600, track: int32(i)})
	}
	in, art := countTaste(v, 0, 1<<40)
	m := taste.Build(in)
	if len(m.Stars) != 60 || len(art) != 24 || len(m.Links) != 28 || m.Stars[0].Group != 0 || m.Stars[1].Group != 1 {
		t.Fatalf("%d artists, %d covers, %d links; first %v", len(m.Stars), len(art), len(m.Links), m.Stars[:2])
	}
	for range 5 {
		if again, _ := countTaste(v, 0, 1<<40); !reflect.DeepEqual(m, taste.Build(again)) {
			t.Fatal("unstable ranking, groups or links")
		}
	}
}

func BenchmarkTasteMap(b *testing.B) {
	dir := logOfYears(b, 5, 55, 10000)
	l, err := Open(filepath.Join(dir, "library.json"))
	if err != nil {
		b.Fatal(err)
	}
	b.Run("Build", func(b *testing.B) {
		for b.Loop() {
			l.memo.taste = nil
			l.TasteMap(TasteRange{})
		}
	})
	b.Run("Cached", func(b *testing.B) {
		l.TasteMap(TasteRange{})
		for b.Loop() {
			l.TasteMap(TasteRange{})
		}
	})
}
