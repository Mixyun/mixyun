package recommend

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func ids(choices []Choice) []string {
	out := make([]string, len(choices))
	for i, c := range choices {
		out[i] = c.Track.ID
	}
	return out
}

func TestRankFamiliarPrefersKnownExplorePrefersNew(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	known := testTrack("ne:known", "Known", "Artist A", "pop")
	fresh := testTrack("ne:fresh", "Fresh", "Artist B", "jazz")
	p := NewProfile()
	if err := p.Record(known, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := p.Record(known, SignalComplete, at); err != nil {
			t.Fatal(err)
		}
	}
	candidates := []media.Track{fresh, known}
	opts := RankOptions{Now: at, Profile: p}

	familiar := Rank(candidates, withMode(opts, RoamFamiliar))
	if got := ids(familiar); len(got) != 2 || got[0] != "ne:known" {
		t.Fatalf("familiar order = %v, want known first", got)
	}
	if familiar[0].Tier != TierReplay || !familiar[0].Replay {
		t.Fatalf("known track tier = %q replay = %v", familiar[0].Tier, familiar[0].Replay)
	}

	explore := Rank(candidates, withMode(opts, RoamExplore))
	if got := ids(explore); len(got) != 2 || got[0] != "ne:fresh" {
		t.Fatalf("explore order = %v, want fresh first", got)
	}
	if explore[0].Tier != TierDiscovery || !explore[0].Discovery {
		t.Fatalf("fresh track tier = %q discovery = %v", explore[0].Tier, explore[0].Discovery)
	}
	if !strings.Contains(explore[0].Reason, "new") {
		t.Fatalf("fresh track reason = %q, want a discovery reason", explore[0].Reason)
	}
	if !strings.Contains(familiar[0].Reason, "replay") {
		t.Fatalf("known track reason = %q, want a replay reason", familiar[0].Reason)
	}
}

func withMode(opts RankOptions, mode RoamMode) RankOptions {
	opts.Mode = mode
	return opts
}

func TestRankBalancedAlternatesDiscoveriesAndFamiliar(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	p := NewProfile()
	known := testTrack("ne:known", "Known", "Artist K", "pop")
	if err := p.Record(known, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	candidates := []media.Track{
		testTrack("ne:d1", "D1", "Artist D1", "jazz"),
		testTrack("ne:d2", "D2", "Artist D2", "jazz"),
		testTrack("ne:d3", "D3", "Artist D3", "jazz"),
		testTrack("ne:d4", "D4", "Artist D4", "jazz"),
		known,
	}
	got := ids(Rank(candidates, RankOptions{Mode: RoamBalanced, Now: at, Profile: p}))
	if len(got) != 5 {
		t.Fatalf("got %v, want 5 choices", got)
	}
	// Two discoveries, then the familiar song, then the rest.
	if got[2] != "ne:known" {
		t.Fatalf("balanced order = %v, want the familiar song third", got)
	}
	for _, id := range []string{got[0], got[1], got[3], got[4]} {
		if id == "ne:known" {
			t.Fatalf("balanced order = %v repeats the familiar song", got)
		}
	}
}

func TestRankLeavesOutDislikedTracks(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	bad := testTrack("ne:bad", "Bad", "Artist A", "pop")
	good := testTrack("ne:good", "Good", "Artist B", "pop")
	p := NewProfile()
	if err := p.Record(bad, SignalDislike, at); err != nil {
		t.Fatal(err)
	}
	got := ids(Rank([]media.Track{bad, good}, RankOptions{Now: at, Profile: p}))
	if len(got) != 1 || got[0] != "ne:good" {
		t.Fatalf("got %v, want only the good track", got)
	}
}

func TestRankDedupesByKeyKeepingBestScore(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	p := NewProfile()
	// Two uploads of the same song: the liked one should win.
	first := testTrack("ne:1", "Song", "Artist", "pop")
	second := testTrack("ne:2", "Song", "Artist", "pop")
	if err := p.Record(second, SignalFavorite, at); err != nil {
		t.Fatal(err)
	}
	opts := RankOptions{
		Mode: RoamFamiliar, Now: at, Profile: p,
		Key: func(media.Track) string { return "same-song" },
	}
	got := Rank([]media.Track{first, second}, opts)
	if len(got) != 1 || got[0].Track.ID != "ne:2" {
		t.Fatalf("got %v, want the higher-scored upload kept", ids(got))
	}
}

func TestRankRecentComesLastUnlessAllRecent(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a := testTrack("ne:a", "A", "Artist A", "pop")
	b := testTrack("ne:b", "B", "Artist B", "pop")
	c := testTrack("ne:c", "C", "Artist C", "pop")

	got := ids(Rank([]media.Track{a, b, c}, RankOptions{
		Mode: RoamFamiliar, Now: at, Recent: []string{"ne:a"},
	}))
	if len(got) != 3 || got[2] != "ne:a" {
		t.Fatalf("got %v, want the recent song last", got)
	}

	// A library no bigger than what the last roam pushed keeps its fresh
	// draw order rather than freezing the previous one.
	all := ids(Rank([]media.Track{a, b, c}, RankOptions{
		Mode: RoamFamiliar, Now: at, Recent: []string{"ne:a", "ne:b", "ne:c"},
	}))
	if len(all) != 3 || all[0] != "ne:a" || all[1] != "ne:b" || all[2] != "ne:c" {
		t.Fatalf("all-recent order = %v, want input order", all)
	}
}

func TestRankQuickSkippedComesAfterFreshPicks(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	skipped := testTrack("ne:skip", "Skipped", "Artist A", "pop")
	fresh := testTrack("ne:fresh", "Fresh", "Artist B", "pop")
	p := NewProfile()
	for range 2 {
		if err := p.Record(skipped, SignalSkip, at); err != nil {
			t.Fatal(err)
		}
	}
	got := Rank([]media.Track{skipped, fresh}, RankOptions{Mode: RoamFamiliar, Now: at, Profile: p})
	if len(got) != 2 || got[1].Track.ID != "ne:skip" {
		t.Fatalf("order = %v, want the skipped song last", ids(got))
	}
	if got[1].Tier != TierSkipped {
		t.Fatalf("tier = %q, want %q", got[1].Tier, TierSkipped)
	}
	if !strings.Contains(got[1].Reason, "skipped") {
		t.Fatalf("reason = %q, want a skip reason", got[1].Reason)
	}
}

func TestRankSpacesArtistsApart(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	same := func(id, artist string) media.Track {
		return media.Track{ID: id, Title: id, Artists: []media.Ref{{Name: artist}}}
	}
	got := ids(Rank([]media.Track{
		same("ne:1", "X"), same("ne:2", "X"), same("ne:3", "Y"),
	}, RankOptions{Now: at}))
	if len(got) != 3 {
		t.Fatalf("got %v, want 3", got)
	}
	if got[1] == "ne:2" || got[0] == got[2] {
		t.Fatalf("order = %v, want the two songs of X apart", got)
	}
}

func TestRankReasonsExplainTheSignal(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	p := NewProfile()
	liked := testTrack("ne:liked", "Liked", "Artist A", "pop")
	played := testTrack("ne:played", "Played", "Artist B", "rock")
	if err := p.Record(liked, SignalLike, at); err != nil {
		t.Fatal(err)
	}
	if err := p.Record(played, SignalComplete, at); err != nil {
		t.Fatal(err)
	}
	for _, c := range Rank([]media.Track{liked, played}, RankOptions{Now: at, Profile: p}) {
		switch c.Track.ID {
		case "ne:liked":
			if c.Reason != "you liked this song" {
				t.Fatalf("liked reason = %q", c.Reason)
			}
		case "ne:played":
			// The artist's positive signal explains a played song before
			// the bare play count does.
			if c.Reason != "you like Artist B" {
				t.Fatalf("played reason = %q", c.Reason)
			}
		default:
			t.Fatalf("unexpected choice %q", c.Track.ID)
		}
	}
	if err := p.ForgetArtist("Artist B"); err != nil {
		t.Fatal(err)
	}
	if err := p.ForgetGenre("rock"); err != nil {
		t.Fatal(err)
	}
	got := Rank([]media.Track{played}, RankOptions{Now: at, Profile: p})
	if len(got) != 1 || got[0].Reason != "you played it before" {
		t.Fatalf("played-only reason = %+v, want the play reason", got)
	}

	// An artist the listener likes explains a new song by them.
	if err := p.Record(testTrack("ne:other", "Other", "Artist A", "pop"), SignalFavorite, at); err != nil {
		t.Fatal(err)
	}
	another := testTrack("ne:new", "New", "Artist A", "pop")
	artistReason := Rank([]media.Track{another}, RankOptions{Now: at, Profile: p})
	if len(artistReason) != 1 || artistReason[0].Reason != "you like Artist A" {
		t.Fatalf("reason = %+v, want artist reason", artistReason)
	}
}

func TestRoamModeParsing(t *testing.T) {
	cases := []struct {
		name string
		mode RoamMode
		ok   bool
	}{
		{"familiar", RoamFamiliar, true},
		{"balanced", RoamBalanced, true},
		{"explore", RoamExplore, true},
		{"", RoamBalanced, false},
		{"unknown", RoamBalanced, false},
	}
	for _, c := range cases {
		got, ok := ParseRoamMode(c.name)
		if ok != c.ok || got != c.mode {
			t.Errorf("ParseRoamMode(%q) = %v, %v; want %v, %v", c.name, got, ok, c.mode, c.ok)
		}
	}
	if RoamFamiliar.String() != "familiar" || RoamExplore.String() != "explore" {
		t.Errorf("mode names = %q, %q", RoamFamiliar, RoamExplore)
	}
	if RoamModeOf("explore") != RoamExplore || RoamModeOf("nope") != RoamBalanced {
		t.Error("RoamModeOf does not fall back to balanced")
	}
}

func TestRankEmptyAndNilProfile(t *testing.T) {
	if got := Rank(nil, RankOptions{}); got != nil {
		t.Fatalf("Rank(nil) = %v", got)
	}
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	got := Rank([]media.Track{testTrack("ne:1", "One", "A", "pop")}, RankOptions{Now: at})
	if len(got) != 1 {
		t.Fatalf("Rank with nil profile = %v", ids(got))
	}
}

func TestRankPersonalModesAfterSmallLibraryExhausted(t *testing.T) {
	liked := testTrack("file:liked", "Old", "Known", "rock")
	near := testTrack("file:near", "Near", "New", "rock")
	far := testTrack("file:far", "Far", "Other", "jazz")
	tracks := []media.Track{far, liked, near}
	opts := RankOptions{Personal: true, LibraryLikes: []media.Track{liked}, Recent: []string{far.ID, liked.ID, near.ID}}
	for mode, want := range map[RoamMode][]string{
		RoamFamiliar: {liked.ID, near.ID, far.ID},
		RoamBalanced: {near.ID, far.ID, liked.ID},
		RoamExplore:  {near.ID, far.ID, liked.ID},
	} {
		got := Rank(tracks, withMode(opts, mode))
		if !slices.Equal(ids(got), want) {
			t.Errorf("%v: got %v, want %v", mode, ids(got), want)
		}
	}
}

func TestRankPersonalFeedbackFollowsRecording(t *testing.T) {
	original := testTrack("file:old", "Song", "Artist", "rock")
	copyTrack := original
	copyTrack.ID = "yt:copy"
	fresh := testTrack("file:new", "Fresh", "Other", "jazz")
	p := NewProfile()
	opts := RankOptions{Personal: true, Mode: RoamExplore, Profile: p, Key: func(t media.Track) string { return t.Title }}
	tracks := []media.Track{copyTrack, original, fresh}
	for _, signal := range []Signal{SignalSkip, SignalDislike} {
		if err := p.Record(original, signal, time.Now()); err != nil {
			t.Fatal(err)
		}
		got := Rank(tracks, opts)
		if len(got) == 0 || got[0].Track.ID != fresh.ID {
			t.Fatalf("%v: %v", signal, ids(got))
		}
		if signal == SignalSkip && (len(got) != 2 || got[1].Tier != TierSkipped) {
			t.Fatalf("skip: %+v", got)
		}
		if signal == SignalDislike && len(got) != 1 {
			t.Fatalf("dislike: %v", ids(got))
		}
	}
}

func TestRankPersonalWithoutGenre(t *testing.T) {
	seed := testTrack("file:seed", "Seed", "Anchor", "")
	other := testTrack("file:other", "Other", "Nearby", "")
	fresh := testTrack("file:fresh", "Fresh", "Nearby", "")
	random := testTrack("file:random", "Random", "Unknown", "")
	pool := []media.Track{random, fresh, seed}
	opts := RankOptions{Personal: true, Mode: RoamExplore, LibraryLikes: []media.Track{seed}, Playlists: [][]media.Track{{seed, other, other}}}
	got := Rank(pool, opts)
	if got[0].Track.ID != fresh.ID || got[0].Reason != "shares a playlist with Anchor" || got[0].Score-got[1].Score != 1 {
		t.Fatalf("playlist: %+v", got)
	}
	opts.Playlists = nil
	now := time.Now()
	opts.Listening = []Listening{{seed, now}, {other, now.Add(-time.Minute)}, {seed, now.Add(-2 * time.Minute)}}
	if got := Rank(pool, opts); got[0].Track.ID != random.ID {
		t.Fatalf("single session: %v", ids(got))
	}
	opts.Listening = append(opts.Listening, Listening{other, now.Add(-time.Hour)}, Listening{seed, now.Add(-time.Hour - time.Minute)})
	if got := Rank(pool, opts); got[0].Track.ID != fresh.ID || got[0].Reason != "you often listen to this artist alongside Anchor" {
		t.Fatalf("repeated pair: %+v", got)
	}
	opts.Disliked = []media.Track{other}
	if got := Rank(pool, opts); got[0].Track.ID != random.ID {
		t.Fatalf("disliked link: %v", ids(got))
	}
}

func TestRankPersonalMetadataAcrossSources(t *testing.T) {
	likes := []media.Track{testTrack("file:a", "A", "A", "摇滚-日系摇滚"), testTrack("file:b", "B", "B", ""), testTrack("file:c", "C", "C", "")}
	for i := range likes {
		likes[i].Language = "日语"
		likes[i].ReleaseYear = 2023
	}
	unknown := testTrack("file:x", "X", "X", "")
	lang := testTrack("file:y", "Y", "Y", "")
	lang.Language = "ja"
	genre := testTrack("file:z", "Z", "Z", "Alternative")
	genre.Genres = []string{"Alternative", "Rock"}
	got := Rank([]media.Track{unknown, lang, genre}, RankOptions{Personal: true, LibraryLikes: likes, Mode: RoamExplore})
	if !slices.Equal(ids(got), []string{genre.ID, lang.ID, unknown.ID}) || got[0].Reason != "you enjoy Rock" {
		t.Fatalf("metadata order: %+v", got)
	}
}

func TestRankRecordingAccess(t *testing.T) {
	songs := []media.Track{{ID: "preview"}, {ID: "restricted"}, {ID: "vip"}, {ID: "unavailable"}, {ID: "unknown"}, {ID: "free"}}
	opts := RankOptions{Personal: true, Access: map[string]string{}}
	for _, song := range songs {
		opts.Access[song.ID] = song.ID
	}
	opts.Key = func(t media.Track) string {
		if t.ID == "free" {
			return "other"
		}
		return "same"
	}
	choices := Rank(songs, opts)
	if len(choices) != 2 || choices[0].Track.ID != "vip" || choices[1].Track.ID != "free" || choices[0].Score != choices[1].Score {
		t.Fatalf("access: %+v", choices)
	}
}

func TestRankPersonalSourceSpacingPreservesModeSlots(t *testing.T) {
	liked := testTrack("file:like", "Liked", "Band", "")
	tracks := []media.Track{
		testTrack("file:one", "One", "Band", ""),
		testTrack("file:two", "Two", "Band", ""),
		testTrack("file:three", "Three", "Band", ""),
		testTrack("pl:demo/music:four", "Four", "Band", ""),
		liked,
	}
	opts := RankOptions{Personal: true, LibraryLikes: []media.Track{liked}, Limit: 3}
	got := Rank(tracks, opts)
	if !slices.Equal(ids(got), []string{tracks[0].ID, tracks[3].ID, liked.ID}) {
		t.Fatalf("balanced mix: %v", ids(got))
	}
	opts.Access = map[string]string{tracks[3].ID: "restricted"}
	if got := Rank(tracks, opts); !slices.Equal(ids(got), []string{tracks[0].ID, tracks[1].ID, liked.ID}) {
		t.Fatalf("single available source: %v", ids(got))
	}
}

func TestRankPersonalArtistAcrossServiceIDs(t *testing.T) {
	first := testTrack("file:one", "One", "Band", "")
	second := testTrack("pl:demo/music:two", "Two", "BAND", "")
	first.Artists[0].ID = "local-band"
	second.Artists[0].ID = "remote-band"
	other := testTrack("file:three", "Three", "Other", "")
	got := Rank([]media.Track{first, second, other}, RankOptions{Personal: true, Mode: RoamExplore})
	if !slices.Equal(ids(got), []string{first.ID, other.ID, second.ID}) {
		t.Fatalf("cross-source artist spacing: %v", ids(got))
	}
}
