package match

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestNormalizeCrossLanguage(t *testing.T) {
	for in, want := range map[string]string{
		"Ｌｅｔ Ｉｔ Ｂｅ":              "let it be",
		"ＡＣ／ＤＣ":                  "ac dc",
		"小幸運":                    "小幸运",
		"殘響散歌":                   "残响散歌",
		"Beyoncé":                "beyonce",
		"Hello, World (feat. X)": "hello world feat x",
		"Jay Chou":               "jay chou",
		"米津玄師":                   "米津玄师",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	if got := canonicalArtistKey(normalize("Jay Chou")); got != canonicalArtistKey(normalize("周杰伦")) {
		t.Errorf("artist alias keys differ: %q vs %q", got, canonicalArtistKey(normalize("周杰伦")))
	}
	if got := titleKey(normalize("Zankyosanka")); got != titleKey(normalize("残響散歌")) {
		t.Errorf("title alias keys differ: %q vs %q", got, titleKey(normalize("残響散歌")))
	}
}

func TestParseVersionTable(t *testing.T) {
	for _, c := range []struct {
		title    string
		kind     VersionKind
		base     string
		identity string
		featured []string
		hasTag   VersionKind
	}{
		{"晴天 (Remastered 2025)", VersionRemaster, "晴天", "2025", nil, VersionRemaster},
		{"Song - 2011 Remaster", VersionRemaster, "Song", "2011", nil, VersionRemaster},
		{"Yellow (Live)", VersionLive, "Yellow", "", nil, VersionLive},
		{"消愁（現場版）", VersionLive, "消愁", "", nil, VersionLive},
		{"起风了 (伴奏)", VersionInstrumental, "起风了", "", nil, VersionInstrumental},
		{"夜に駆ける (インスト)", VersionInstrumental, "夜に駆ける", "", nil, VersionInstrumental},
		{"稻香 (翻唱)", VersionCover, "稻香", "", nil, VersionCover},
		{"Lemon (歌ってみた)", VersionCover, "Lemon", "", nil, VersionCover},
		{"Clarity (DJ Snake Remix)", VersionRemix, "Clarity", "snake", nil, VersionRemix},
		{"Clarity (Tiesto Remix)", VersionRemix, "Clarity", "tiesto", nil, VersionRemix},
		{"告白气球 (剪辑版)", VersionEdit, "告白气球", "", nil, VersionEdit},
		{"アイドル (Short Ver.)", VersionEdit, "アイドル", "short", nil, VersionEdit},
		{"Song (Radio Edit)", VersionEdit, "Song", "radio", nil, VersionEdit},
		{"One Kiss (Sped Up)", VersionSped, "One Kiss", "", nil, VersionSped},
		{"Shape of You vs. Cheap Thrills (Mashup)", VersionMashup, "Shape of You vs. Cheap Thrills", "", nil, VersionMashup},
		{"Song (Acoustic)", VersionAcoustic, "Song", "", nil, VersionAcoustic},
		{"演员 (DJ版)", VersionDJ, "演员", "", nil, VersionDJ},
		{"Get Lucky (feat. Pharrell Williams) - Remastered", VersionRemaster, "Get Lucky", "", []string{"Pharrell Williams"}, VersionRemaster},
		{"Stay (with Justin Bieber)", VersionOriginal, "Stay", "", []string{"Justin Bieber"}, ""},
		{"I Feel It Coming ft. Daft Punk (Official Video)", VersionOriginal, "I Feel It Coming", "", []string{"Daft Punk"}, ""},
		{"Live and Let Die", VersionOriginal, "Live and Let Die", "", nil, ""},
	} {
		v := ParseVersion(c.title)
		if v.Kind != c.kind || v.BaseTitle != c.base || v.Identity != c.identity || !reflect.DeepEqual(v.Featured, c.featured) {
			t.Errorf("ParseVersion(%q) = kind %q base %q identity %q featured %v; want kind %q base %q identity %q featured %v",
				c.title, v.Kind, v.BaseTitle, v.Identity, v.Featured, c.kind, c.base, c.identity, c.featured)
		}
		if c.hasTag != "" {
			found := false
			for _, tag := range v.Tags {
				if tag == c.hasTag {
					found = true
				}
			}
			if !found {
				t.Errorf("ParseVersion(%q) tags %v missing %q", c.title, v.Tags, c.hasTag)
			}
		}
	}
}

func TestCompareVersionsTable(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want Verdict
	}{
		{"Song", "Song", VerdictSame},
		{"Song", "Song (Remastered 2011)", VerdictSame},
		{"Song - 2011 Remaster", "Song (Remastered 2011)", VerdictSame},
		{"Song - 2011 Remaster", "Song (Remastered 2022)", VerdictUncertain},
		{"Song", "Song (Live)", VerdictDifferent},
		{"Song (Live)", "Song (Live)", VerdictSame},
		{"Song", "Song (伴奏)", VerdictDifferent},
		{"Song", "Song (Cover)", VerdictDifferent},
		{"Song", "Song (Acoustic)", VerdictDifferent},
		{"Song", "Song (Sped Up)", VerdictDifferent},
		{"Song", "Song (Radio Edit)", VerdictDifferent},
		{"Song (Radio Edit)", "Song (Radio Edit)", VerdictSame},
		{"Song (Radio Edit)", "Song (TV Size)", VerdictDifferent},
		{"Song (DJ Snake Remix)", "Song (DJ Snake Remix)", VerdictSame},
		{"Song (DJ Snake Remix)", "Song (Tiesto Remix)", VerdictDifferent},
		{"Song (Remix)", "Song (DJ Snake Remix)", VerdictUncertain},
		{"Song (Original)", "Song", VerdictSame},
	} {
		if got := MarkVerdict(c.a, c.b); got != c.want {
			t.Errorf("MarkVerdict(%q, %q) = %s, want %s", c.a, c.b, got, c.want)
		}
		if got := MarkVerdict(c.b, c.a); got != c.want {
			t.Errorf("MarkVerdict(%q, %q) = %s, want %s (reverse)", c.b, c.a, got, c.want)
		}
	}
}

func TestEvaluateDimensions(t *testing.T) {
	base := media.Track{
		ID: "sp:1", Source: media.SourceSpotify, Title: "Blinding Lights",
		Artists: []media.Ref{{Name: "The Weeknd"}}, DurationMs: 200040,
		Album: &media.Ref{Name: "After Hours"}, ISRC: "USUG11904206",
	}
	same := base
	same.ID = "yt:1"
	same.Source = media.SourceYouTube
	same.Title = "Blinding Lights (Official Video)"
	same.Video = true
	same.ISRC = "USUG11904206"

	a := Evaluate(base, same)
	if !a.Accepted() || a.Version != VerdictSame {
		t.Fatalf("same recording rejected: %+v", a)
	}
	if a.ISRC != 1 || a.Title != 1 || a.Artist != 1 || a.Duration != 1 || a.Album != 1 {
		t.Errorf("dimensions = %+v", a)
	}
	if len(a.Reasons) == 0 {
		t.Errorf("no reasons explaining an ISRC match")
	}

	// Different ISRC vetoes an otherwise perfect pair.
	otherISRC := same
	otherISRC.ISRC = "USUG11904207"
	a = Evaluate(base, otherISRC)
	if a.Version != VerdictDifferent || a.Accepted() || a.Score >= Threshold {
		t.Errorf("ISRC mismatch accepted: %+v", a)
	}
	if a.ISRC != 0 {
		t.Errorf("ISRC dimension = %v, want 0", a.ISRC)
	}

	// Album mismatch lowers the score but does not veto the same recording.
	otherAlbum := same
	otherAlbum.Album = &media.Ref{Name: "Starboy"}
	a = Evaluate(base, otherAlbum)
	if !a.Accepted() || a.Album >= 1 {
		t.Errorf("album mismatch should still accept with lower score: %+v", a)
	}

	// Duration bands tolerate a few seconds, reject a very different length.
	near := base
	near.Title = "Blinding Lights"
	near.Album = nil
	near.ISRC = ""
	near.DurationMs = 204000
	if a := Evaluate(base, near); a.Duration < 0.8 || !a.Accepted() {
		t.Errorf("4s duration difference not tolerated: %+v", a)
	}
	far := near
	far.DurationMs = 250000
	if a := Evaluate(base, far); a.Duration != 0 || a.Accepted() {
		t.Errorf("large duration difference accepted: %+v", a)
	}

	// Artist set matching: feature in title against artist list, alias, and
	// a different artist rejected.
	duet := media.Track{ID: "a", Title: "屋顶 (feat. 温岚)", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 325000}
	duet2 := media.Track{ID: "b", Title: "屋顶", Artists: []media.Ref{{Name: "周杰伦 (Jay Chou)"}, {Name: "温岚"}}, DurationMs: 325000}
	if a := Evaluate(duet, duet2); a.Artist != 1 || !a.Accepted() {
		t.Errorf("featured artist set mismatch: %+v", a)
	}
	cover := media.Track{ID: "c", Title: "屋顶", Artists: []media.Ref{{Name: "翻唱歌手"}}, DurationMs: 325000}
	if a := Evaluate(duet, cover); a.Accepted() || a.Version != VerdictDifferent {
		t.Errorf("another artist accepted: %+v", a)
	}
}

func TestBestVerdictUncertainAndDifferentVersions(t *testing.T) {
	src := media.Track{ID: "sp:q", Source: media.SourceSpotify, Title: "Bohemian Rhapsody - 2011 Remaster", Artists: []media.Ref{{Name: "Queen"}}, DurationMs: 354000}
	uncertain := track("Bohemian Rhapsody (Remastered 2022)", "Queen", 359000, false)
	if _, v := BestVerdict(src, items(uncertain)); v != VerdictUncertain {
		t.Errorf("verdict = %s, want uncertain", v)
	}
	if _, ok := Best(src, items(uncertain)); ok {
		t.Error("Best accepted an uncertain remaster")
	}

	live := track("Yellow (Live)", "Coldplay", 266000, false)
	orig := media.Track{ID: "sp:y", Source: media.SourceSpotify, Title: "Yellow", Artists: []media.Ref{{Name: "Coldplay"}}, DurationMs: 266000}
	if _, v := BestVerdict(orig, items(live)); v != VerdictDifferent {
		t.Errorf("live take verdict = %s, want different", v)
	}
	if _, ok := Best(orig, items(live)); ok {
		t.Error("Best accepted a live take")
	}
	if s := Score(orig, live); s >= Threshold {
		t.Errorf("live take score = %.2f, want below threshold", s)
	}
}

type fixtureSide struct {
	Title      string   `json:"title"`
	Artists    []string `json:"artists"`
	Album      string   `json:"album"`
	DurationMs int      `json:"durationMs"`
	Video      bool     `json:"video"`
	ISRC       string   `json:"isrc"`
}

func (s fixtureSide) track(source media.Source, id string) media.Track {
	t := media.Track{ID: id, Source: source, Title: s.Title, DurationMs: s.DurationMs, Video: s.Video, ISRC: s.ISRC}
	for _, a := range s.Artists {
		t.Artists = append(t.Artists, media.Ref{Name: a})
	}
	if s.Album != "" {
		t.Album = &media.Ref{Name: s.Album}
	}
	return t
}

type fixturePair struct {
	ID        string      `json:"id"`
	Label     string      `json:"label"`
	Tags      []string    `json:"tags"`
	Source    fixtureSide `json:"source"`
	Candidate fixtureSide `json:"candidate"`
	Note      string      `json:"note"`
}

func loadFixture(t *testing.T) []fixturePair {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "real_style_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Pairs []fixturePair `json:"pairs"`
	}
	if err := json.Unmarshal(b, &set); err != nil {
		t.Fatalf("real_style_cases.json: %v", err)
	}
	return set.Pairs
}

func TestRealStyleCases(t *testing.T) {
	pairs := loadFixture(t)
	if len(pairs) < 25 {
		t.Fatalf("fixture has %d pairs, want at least 25", len(pairs))
	}
	seen := map[string]bool{}
	tags := map[string]bool{}
	for _, p := range pairs {
		if p.ID == "" || seen[p.ID] {
			t.Fatalf("duplicate or empty id %q", p.ID)
		}
		seen[p.ID] = true
		for _, tag := range p.Tags {
			tags[tag] = true
		}
		src := p.Source.track(media.SourceSpotify, "sp:"+p.ID)
		cand := p.Candidate.track(media.SourceYouTube, "yt:"+p.ID)
		a := Evaluate(src, cand)
		switch p.Label {
		case "same":
			if !a.Accepted() {
				t.Errorf("%s (%s): same recording rejected: score %.3f verdict %s reasons %v", p.ID, p.Note, a.Score, a.Version, a.Reasons)
			}
		case "different":
			if a.Accepted() || a.Version != VerdictDifferent {
				t.Errorf("%s (%s): different recording accepted: score %.3f verdict %s", p.ID, p.Note, a.Score, a.Version)
			}
		case "uncertain":
			if a.Accepted() || a.Version != VerdictUncertain {
				t.Errorf("%s (%s): uncertain recording got verdict %s score %.3f", p.ID, p.Note, a.Version, a.Score)
			}
		default:
			t.Errorf("%s: unknown label %q", p.ID, p.Label)
		}
	}
	for _, want := range []string{"zh", "ja", "en", "live", "cover", "instrumental", "remaster", "edit", "alias", "isrc"} {
		if !tags[want] {
			t.Errorf("fixture has no case tagged %q", want)
		}
	}
}

func TestAggregateAcrossPlatforms(t *testing.T) {
	spotify := media.SearchResults{Tracks: []media.Track{
		{ID: "sp:1", Source: media.SourceSpotify, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}, Album: &media.Ref{Name: "叶惠美"}, DurationMs: 269000, ISRC: "TWK97123456"},
		{ID: "sp:2", Source: media.SourceSpotify, Title: "晴天 (Live)", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 300000},
		{ID: "sp:3", Source: media.SourceSpotify, Title: "晴天 (伴奏)", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000},
	}}
	third := media.SearchResults{Tracks: []media.Track{
		{ID: media.PluginSourceID("test", "ne", "1"), Source: media.PluginSource("test", "ne"), Title: "晴天 (Remastered)", Artists: []media.Ref{{Name: "周杰伦 (Jay Chou)"}}, DurationMs: 269000},
		{ID: media.PluginSourceID("test", "ne", "2"), Source: media.PluginSource("test", "ne"), Title: "晴天", Artists: []media.Ref{{Name: "翻唱歌手"}}, DurationMs: 270000},
	}}
	youtube := media.SearchResults{
		Tracks: []media.Track{
			{ID: "yt:1", Source: media.SourceYouTube, Title: "晴天", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000, ISRC: "TWK97123456"},
		},
		Videos: []media.Track{
			{ID: "yt:2", Source: media.SourceYouTube, Title: "周杰伦 - 晴天 (Official Video)", Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 270000, Video: true},
		},
	}
	got := Aggregate([]SourceResults{
		{Source: media.SourceSpotify, Results: spotify},
		{Source: media.PluginSource("test", "ne"), Results: third},
		{Source: media.SourceYouTube, Results: youtube},
	})
	// The studio recording has Spotify, the third source, YouTube track and video.
	var studio *AggregatedTrack
	for i := range got {
		if got[i].Version == VersionOriginal && len(got[i].Platforms) > 1 {
			studio = &got[i]
		}
	}
	if studio == nil {
		t.Fatalf("no merged studio entry in %+v", got)
	}
	if len(studio.Platforms) != 4 {
		t.Errorf("studio entry has %d platforms, want 4: %+v", len(studio.Platforms), studio.Platforms)
	}
	sources := map[media.Source]bool{}
	ids := map[string]bool{}
	for _, p := range studio.Platforms {
		sources[p.Source] = true
		ids[p.Track.ID] = true
		if p.Track.Title == "" || p.Score <= 0 {
			t.Errorf("platform lost original entry: %+v", p)
		}
	}
	for _, s := range []media.Source{media.SourceSpotify, media.PluginSource("test", "ne"), media.SourceYouTube} {
		if !sources[s] {
			t.Errorf("merged entry lost source %s", s)
		}
	}
	for _, id := range []string{"sp:1", media.PluginSourceID("test", "ne", "1"), "yt:1", "yt:2"} {
		if !ids[id] {
			t.Errorf("merged entry lost original track %s", id)
		}
	}
	// Live, instrumental and cover are separate entries.
	for _, want := range []VersionKind{VersionLive, VersionInstrumental} {
		found := false
		for _, g := range got {
			if g.Version == want {
				found = true
				if len(g.Platforms) != 1 {
					t.Errorf("%s merged with another recording: %+v", want, g)
				}
			}
		}
		if !found {
			t.Errorf("no separate %s entry", want)
		}
	}
	coverFound := false
	for _, g := range got {
		for _, p := range g.Platforms {
			if p.Track.ID == media.PluginSourceID("test", "ne", "2") {
				coverFound = true
				if len(g.Platforms) != 1 {
					t.Errorf("cover merged into another entry: %+v", g)
				}
			}
		}
	}
	if !coverFound {
		t.Error("cover entry missing")
	}
}

func TestAggregateDeterministic(t *testing.T) {
	a := media.SearchResults{Tracks: []media.Track{
		{ID: "sp:1", Source: media.SourceSpotify, Title: "One More Time", Artists: []media.Ref{{Name: "Daft Punk"}}, DurationMs: 320000},
		{ID: "sp:2", Source: media.SourceSpotify, Title: "Harder Better Faster Stronger", Artists: []media.Ref{{Name: "Daft Punk"}}, DurationMs: 224000},
	}}
	b := media.SearchResults{Tracks: []media.Track{
		{ID: media.PluginSourceID("test", "ne", "1"), Source: media.PluginSource("test", "ne"), Title: "One More Time - Remastered", Artists: []media.Ref{{Name: "Daft Punk"}}, DurationMs: 321000},
	}}
	first := Aggregate([]SourceResults{{Source: media.SourceSpotify, Results: a}, {Source: media.PluginSource("test", "ne"), Results: b}})
	second := Aggregate([]SourceResults{{Source: media.PluginSource("test", "ne"), Results: b}, {Source: media.SourceSpotify, Results: a}})
	if !reflect.DeepEqual(first, second) {
		t.Errorf("aggregation depends on input order:\n%+v\n%+v", first, second)
	}
	m := AggregateMap(map[media.Source]media.SearchResults{media.SourceSpotify: a, media.PluginSource("test", "ne"): b})
	if !reflect.DeepEqual(first, m) {
		t.Errorf("AggregateMap differs from Aggregate:\n%+v\n%+v", first, m)
	}
	if len(first) != 2 {
		t.Errorf("got %d entries, want 2", len(first))
	}
	for _, g := range first {
		if g.Title == "One More Time" && len(g.Platforms) != 2 {
			t.Errorf("remaster did not merge: %+v", g)
		}
	}
}
