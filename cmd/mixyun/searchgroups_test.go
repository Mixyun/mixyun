package main

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestSearchRecordingGroupsHighConfidenceAndDistinctVersions(t *testing.T) {
	s := newTestShell(t)
	spStudio := media.Track{
		ID: "sp:1", Source: media.SourceSpotify, Title: "晴天",
		Artists: []media.Ref{{Name: "周杰伦"}}, Album: &media.Ref{Name: "叶惠美"},
		DurationMs: 269000, ISRC: "TWK97123456",
	}
	neRemaster := media.Track{
		ID: "jf:1", Source: media.SourceJellyfin, Title: "晴天 (Remastered 2025)",
		Artists:    []media.Ref{{Name: "周杰伦 (Jay Chou)"}},
		DurationMs: 269000,
	}
	ytAudio := media.Track{
		ID: "yt:1", Source: media.SourceYouTube, Title: "晴天",
		Artists:    []media.Ref{{Name: "周杰伦"}},
		DurationMs: 269000, ISRC: "TWK97123456",
	}
	ytVideo := media.Track{
		ID: "yt:2", Source: media.SourceYouTube, Title: "周杰伦 - 晴天 (Official Video)",
		Artists:    []media.Ref{{Name: "周杰伦"}},
		DurationMs: 270000, Video: true, VideoType: media.VideoOfficial, Plays: 1_200_000,
	}
	neLive := media.Track{
		ID: "jf:live", Source: media.SourceJellyfin, Title: "晴天 (Live)",
		Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 300000,
	}
	ytCover := media.Track{
		ID: "yt:cover", Source: media.SourceYouTube, Title: "晴天",
		Artists: []media.Ref{{Name: "翻唱歌手"}}, DurationMs: 270000,
	}
	spInst := media.Track{
		ID: "sp:inst", Source: media.SourceSpotify, Title: "晴天 (伴奏)",
		Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000,
	}
	neCover := media.Track{
		ID: "jf:cover2", Source: media.SourceJellyfin, Title: "晴天 (翻唱)",
		Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000,
	}

	res := app.SearchResponse{
		SpotifySignedIn: true,
		Spotify:         media.SearchResults{Tracks: []media.Track{spStudio, spInst}},
		Additional:      map[media.Source]media.SearchResults{media.SourceJellyfin: {Tracks: []media.Track{neRemaster, neLive, neCover}}},
		YouTube:         media.SearchResults{Tracks: []media.Track{ytAudio, ytCover}, Videos: []media.Track{ytVideo}},
	}
	res.Aggregated = aggregateSearchResponse(res)

	s.loads["search:晴天"] = &loaded[app.SearchResponse]{done: true, value: res}
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("晴天"))

	// Studio group across Spotify, Jellyfin, YouTube audio & official video collapses into 1 group (3 sources).
	if !tt.HasText("3 sources") {
		t.Fatalf("expected studio group with '3 sources', got: %q", tt.Texts())
	}
	// Distinct recordings (live, cover, instrumental) remain separate standalone rows.
	for _, want := range []string{"晴天 (Live)", "翻唱歌手", "晴天 (伴奏)", "晴天 (翻唱)"} {
		if !tt.HasText(want) {
			t.Fatalf("distinct recording %q missing from results: %q", want, tt.Texts())
		}
	}
	// Official video and Jellyfin remaster title stay hidden inside the Songs group until expanded.
	if tt.HasText("晴天 (Remastered 2025)") {
		t.Fatalf("collapsed group already rendered expanded variant rows: %q", tt.Texts())
	}

	// Expand the group to inspect available sources and version/variant details.
	click(t, s, tt, "3 sources")
	for _, want := range []string{
		"Spotify", "Jellyfin", "YouTube Music",
		"晴天 (Remastered 2025)", "周杰伦 - 晴天 (Official Video)",
		"Remaster · 2025", locales.SearchGroupOfficialVideo(), locales.SearchGroupSelected(),
		"1.2M views",
	} {
		if !tt.HasText(want) {
			t.Errorf("expanded group missing %q: %q", want, tt.Texts())
		}
	}

	// Collapse again.
	click(t, s, tt, "3 sources")
	if tt.HasText("晴天 (Remastered 2025)") || tt.HasText(locales.SearchGroupSelected()) {
		t.Fatalf("group did not collapse: %q", tt.Texts())
	}
}

func TestSearchRecordingGroupsLowConfidenceSeparate(t *testing.T) {
	s := newTestShell(t)
	spA := media.Track{ID: "sp:a", Source: media.SourceSpotify, Title: "Skyline", Artists: []media.Ref{{Name: "Ada Field"}}, DurationMs: 200000}
	neA := media.Track{ID: "jf:a", Source: media.SourceJellyfin, Title: "Skyline (Remastered)", Artists: []media.Ref{{Name: "Ada Field"}}, DurationMs: 200000}
	ytLow := media.Track{ID: "yt:low", Source: media.SourceYouTube, Title: "Skyline (Acoustic Bootleg)", Artists: []media.Ref{{Name: "Ada Field"}}, DurationMs: 215000}

	spB := media.Track{ID: "sp:b", Source: media.SourceSpotify, Title: "Harbour", Artists: []media.Ref{{Name: "Ada Field"}}, DurationMs: 180000}
	ytLowB := media.Track{ID: "yt:lowb", Source: media.SourceYouTube, Title: "Harbour (Demo)", Artists: []media.Ref{{Name: "Ada Field"}}, DurationMs: 196000}

	res := app.SearchResponse{
		SpotifySignedIn: true,
		Spotify:         media.SearchResults{Tracks: []media.Track{spA, spB}},
		Additional:      map[media.Source]media.SearchResults{media.SourceJellyfin: {Tracks: []media.Track{neA}}},
		YouTube:         media.SearchResults{Tracks: []media.Track{ytLow, ytLowB}},
		Aggregated: []match.AggregatedTrack{
			{
				Key: "skyline|ada field|original", Title: spA.Title, Artists: spA.Artists, Version: match.VersionOriginal,
				Platforms: []match.PlatformTrack{
					{Source: media.SourceJellyfin, Track: neA, Score: 0.96},
					{Source: media.SourceSpotify, Track: spA, Score: 1.0},
					{Source: media.SourceYouTube, Track: ytLow, Score: 0.72}, // below high-confidence threshold
				},
			},
			{
				Key: "harbour|ada field|original", Title: spB.Title, Artists: spB.Artists, Version: match.VersionOriginal,
				Platforms: []match.PlatformTrack{
					{Source: media.SourceSpotify, Track: spB, Score: 1.0},
					{Source: media.SourceYouTube, Track: ytLowB, Score: 0.65}, // only 1 high-confidence + 1 low-confidence
				},
			},
		},
	}

	s.loads["search:skyline"] = &loaded[app.SearchResponse]{done: true, value: res}
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("skyline"))

	// Group A groups only the 2 high-confidence sources; low-confidence ytLow stays visible separately!
	if !tt.HasText("2 sources") {
		t.Fatalf("expected high-confidence '2 sources' group, got: %q", tt.Texts())
	}
	if !tt.HasText("Skyline (Acoustic Bootleg)") {
		t.Fatalf("low-confidence match was hidden inside group instead of separate row: %q", tt.Texts())
	}
	// Group B had only 1 high-confidence + 1 low-confidence, so both render as standalone rows.
	if !tt.HasText("Harbour") || !tt.HasText("Harbour (Demo)") {
		t.Fatalf("low-confidence Harbour pair not shown separately: %q", tt.Texts())
	}
	// Compact rows display just the count. Count the actual buttons in both
	// layouts instead of counting a label and its optional visible copy.
	buttons := 0
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleButton && node.Name == locales.SearchGroupSources(2) {
			buttons++
		}
	}
	if buttons != 1 {
		t.Fatalf("expected exactly 1 expandable group, got %d in %q", buttons, tt.Texts())
	}
}

func TestNarrowSearchGroupTitle(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutBlend)
	st := s.svc.Preferences.Get()
	st.FontScale = 1.3
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt.Resize(780, 820)
	a := media.Track{ID: "sp:1", Source: media.SourceSpotify, Title: "Night Drive Through the City",
		Artists: []media.Ref{{Name: "The Midnight"}}, Album: &media.Ref{Name: "Endless Summer"},
		DurationMs: 240000, ISRC: "US1234500001", Plays: 11200000}
	b := a
	b.ID, b.Source = "yt:aaaaaaaaaaa", media.SourceYouTube
	r := app.SearchResponse{SpotifySignedIn: true, Spotify: media.SearchResults{Tracks: []media.Track{a}}, YouTube: media.SearchResults{Tracks: []media.Track{b}}}
	r.Aggregated = aggregateSearchResponse(r)
	s.loads["search:night drive"] = &loaded[app.SearchResponse]{done: true, value: r}
	show(s, tt, searchPath("night drive"))
	if title, ok := tt.Find(a.Title); !ok || title.W < 180 {
		t.Fatalf("source button and columns squeezed the title: %v", title)
	}
	click(t, s, tt, locales.SearchGroupSources(2))
	if _, ok := tt.Find(locales.SearchGroupPickLabel("Spotify", a.Title)); !ok {
		t.Fatal("compact source button did not reveal the Spotify version")
	}
}

func TestSearchRecordingGroupsManualPickQualityAndPlaylistIntegrity(t *testing.T) {
	spTrack := media.Track{
		ID: "sp:song1", Source: media.SourceSpotify, Title: "Night Drive",
		Artists: []media.Ref{{Name: "The Midnight"}}, Album: &media.Ref{Name: "Endless Summer"},
		DurationMs: 240000, ISRC: "US1234500001",
	}
	neTrack := media.Track{
		ID: "jf:song1", Source: media.SourceJellyfin, Title: "Night Drive (Remastered)",
		Artists: []media.Ref{{Name: "The Midnight"}}, Album: &media.Ref{Name: "Endless Summer"},
		DurationMs: 240000,
	}
	ytTrack := media.Track{
		ID: "yt:aaaaaaaaaaa", Source: media.SourceYouTube, Title: "Night Drive",
		Artists: []media.Ref{{Name: "The Midnight"}}, Album: &media.Ref{Name: "Endless Summer"},
		DurationMs: 240000, ISRC: "US1234500001",
	}
	playlist := media.Playlist{
		ID: "yt:PL-orig-123", Source: media.SourceYouTube, Title: "Synthwave Mix",
	}

	// Seed YouTube track as downloaded offline so quality/availability indicator shows.
	s, _ := newKeptShell(t, ytTrack)
	res := app.SearchResponse{
		SpotifySignedIn: true,
		Spotify:         media.SearchResults{Tracks: []media.Track{spTrack}},
		Additional:      map[media.Source]media.SearchResults{media.SourceJellyfin: {Tracks: []media.Track{neTrack}}},
		YouTube: media.SearchResults{
			Tracks:    []media.Track{ytTrack},
			Playlists: []media.Playlist{playlist},
		},
	}
	res.Aggregated = aggregateSearchResponse(res)

	s.loads["search:night drive"] = &loaded[app.SearchResponse]{done: true, value: res}
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("night drive"))

	click(t, s, tt, "3 sources")
	if !tt.HasText(locales.SearchGroupOffline()) {
		t.Fatalf("expected offline availability badge for downloaded YouTube variant, got: %q", tt.Texts())
	}

	// Manually pick and play the Jellyfin remastered version.
	click(t, s, tt, locales.SearchGroupPickLabel("Jellyfin", neTrack.Title))
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && st.Playing && cur.Track.ID == neTrack.ID
	})
	cur, ok := s.p.State().Current()
	if !ok || cur.Track.ID != "jf:song1" || cur.Track.Source != media.SourceJellyfin {
		t.Fatalf("played %+v, want original unmutated Jellyfin track", cur.Track)
	}

	// Verify original playlist ID and cached response IDs were never mutated.
	cached := s.loads["search:night drive"].(*loaded[app.SearchResponse]).value
	if cached.YouTube.Playlists[0].ID != "yt:PL-orig-123" {
		t.Fatalf("playlist ID mutated to %q", cached.YouTube.Playlists[0].ID)
	}
	if cached.Spotify.Tracks[0].ID != "sp:song1" || cached.Additional[media.SourceJellyfin].Tracks[0].ID != "jf:song1" || cached.YouTube.Tracks[0].ID != "yt:aaaaaaaaaaa" {
		t.Fatalf("cached track IDs mutated: %+v", cached)
	}

	// Collapsing keeps the manually picked version on the group header.
	click(t, s, tt, "3 sources")
	if !tt.HasText("Night Drive (Remastered)") {
		t.Fatalf("group header did not reflect picked Jellyfin version after collapse: %q", tt.Texts())
	}
}

func TestSearchRecordingGroupsProgressivePreservesFocusAndExpanded(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1400)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	run := &interactiveSearch{
		query: "qingtian", location: searchPath("qingtian"),
		ctx: ctx, cancel: cancel, result: &loaded[app.SearchResponse]{},
		sources: []media.Source{media.SourceYouTube, media.SourceJellyfin, media.SourceSpotify, media.SourceJellyfin},
	}
	s.searchRun = run
	s.loads["search:qingtian"] = run.result

	// 1. YouTube arrives first (no ISRC yet).
	yt1 := media.Track{
		ID: "yt:1", Source: media.SourceYouTube, Title: "晴天",
		Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000,
	}
	ytLive := media.Track{
		ID: "yt:live", Source: media.SourceYouTube, Title: "晴天 (Live)",
		Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 300000,
	}
	run.accept(catalog.SearchUpdate{
		Source:  media.SourceYouTube,
		Results: media.SearchResults{Tracks: []media.Track{yt1, ytLive}},
	})
	show(s, tt, run.location)

	playLabel := locales.TracksPlay(yt1.Title)
	beforePlay, ok := tt.Find(playLabel)
	if !ok {
		t.Fatalf("missing initial play button: %q", tt.Texts())
	}
	tabTo(t, tt, playLabel, yt1.Title)

	// 2. Jellyfin arrives late with matching song: must NOT steal focus or shift Y.
	ne1 := media.Track{
		ID: "jf:1", Source: media.SourceJellyfin, Title: "晴天 (Remastered)",
		Artists: []media.Ref{{Name: "周杰伦 (Jay Chou)"}}, Album: &media.Ref{Name: "叶惠美"}, DurationMs: 269000,
	}
	run.accept(catalog.SearchUpdate{
		Source:  media.SourceJellyfin,
		Results: media.SearchResults{Tracks: []media.Track{ne1}},
	})
	tt.Frame()

	afterPlay, ok := tt.Find(playLabel)
	if !ok || math.Abs(float64(afterPlay.Y-beforePlay.Y)) > 0.001 {
		t.Fatalf("play button moved from %v to %v on late Jellyfin arrival", beforePlay, afterPlay)
	}
	if !tt.Focused(playLabel) || tt.Focused(yt1.Title) {
		t.Fatalf("late Jellyfin arrival stole keyboard focus from %q", playLabel)
	}
	if !tt.HasText("2 sources") {
		t.Fatalf("expected '2 sources' group pill after Jellyfin arrived: %q", tt.Texts())
	}

	// 3. Tab to "2 sources" and expand via keyboard Enter.
	tabTo(t, tt, "2 sources", "")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("晴天 (Remastered)") {
		t.Fatalf("group did not expand via keyboard: %q", tt.Texts())
	}
	if !tt.Focused("2 sources") {
		t.Fatalf("focus lost right after expanding via Enter; texts=%q", tt.Texts())
	}

	// 4. Spotify arrives late WITH an ISRC (changing AggregatedTrack.Key from |dur:27 to |isrc:...).
	// Group must stay expanded and keep focus!
	sp1 := media.Track{
		ID: "sp:1", Source: media.SourceSpotify, Title: "晴天",
		Artists: []media.Ref{{Name: "周杰伦"}}, Album: &media.Ref{Name: "叶惠美"},
		DurationMs: 269000, ISRC: "TWK97123456",
	}
	run.accept(catalog.SearchUpdate{
		Source:  media.SourceSpotify,
		Results: media.SearchResults{Tracks: []media.Track{sp1}},
	})
	tt.Frame()

	if !tt.HasText("3 sources") {
		t.Fatalf("expected '3 sources' after Spotify arrived: %q", tt.Texts())
	}
	if !tt.Focused("3 sources") {
		t.Fatalf("late Spotify arrival stole focus from expand button")
	}
	if !tt.HasText("晴天 (Remastered)") || !tt.HasText("Spotify") {
		t.Fatalf("expanded drawer collapsed when ISRC changed group key: %q", tt.Texts())
	}

	// 5. Manually pick Jellyfin variant, then another source arrives late to finish search:
	// manual selection and expanded state must remain intact.
	click(t, s, tt, locales.SearchGroupPickLabel("Jellyfin", ne1.Title))
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == ne1.ID
	})
	fileTrack := media.Track{
		ID: "file:1", Source: media.SourceFile, Title: "晴天",
		Artists: []media.Ref{{Name: "周杰伦"}}, DurationMs: 269000,
	}
	run.accept(catalog.SearchUpdate{
		Source:  media.SourceFile,
		Results: media.SearchResults{Tracks: []media.Track{fileTrack}},
	})
	run.result.value, run.result.done = run.partial, true
	tt.Frame()

	if !tt.HasText("4 sources") || !tt.HasText(locales.FormatThisComputer()) || !tt.HasText(locales.SearchGroupSelected()) {
		t.Fatalf("late source arrival broke expanded state or selection: %q", tt.Texts())
	}
}

func TestSearchRecordingGroupsDisabledSourceAndExplicitFilter(t *testing.T) {
	s := newTestShell(t)
	sp := media.Track{ID: "sp:1", Source: media.SourceSpotify, Title: "Echo", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000, Explicit: true}
	ne := media.Track{ID: "jf:1", Source: media.SourceJellyfin, Title: "Echo", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000}
	yt := media.Track{ID: "yt:1", Source: media.SourceYouTube, Title: "Echo", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000}
	res := app.SearchResponse{
		SpotifySignedIn: true,
		Spotify:         media.SearchResults{Tracks: []media.Track{sp}},
		Additional:      map[media.Source]media.SearchResults{media.SourceJellyfin: {Tracks: []media.Track{ne}}},
		YouTube:         media.SearchResults{Tracks: []media.Track{yt}},
	}
	res.Aggregated = aggregateSearchResponse(res)
	s.loads["search:echo"] = &loaded[app.SearchResponse]{done: true, value: res}

	// Turning off Spotify removes it from the group without mutating cached Aggregated.
	s.set.SourcesOff = append(slices.Clone(s.set.SourcesOff), settings.SourceSpotify)
	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("echo"))
	if !tt.HasText("2 sources") || tt.HasText("3 sources") {
		t.Fatalf("disabled Spotify still counted in group: %q", tt.Texts())
	}
	if len(res.Aggregated[0].Platforms) != 3 {
		t.Fatalf("cached Aggregated mutated: %+v", res.Aggregated[0].Platforms)
	}

	// Re-enable Spotify and enable HideExplicit: explicit Spotify track is excluded from group.
	s.set.SourcesOff = slices.DeleteFunc(s.set.SourcesOff, func(k string) bool { return k == settings.SourceSpotify })
	s.set.HideExplicit = true
	s.refreshPageView()
	tt.Frame()
	if !tt.HasText("2 sources") {
		t.Fatalf("explicit track not filtered from group: %q", tt.Texts())
	}
}

func TestSearchRecordingGroupsLocalQualityAndMissingAvailability(t *testing.T) {
	s, music := copiesShell(t)
	local := s.svc.LocalFiles.Search("Paper Kites", 10).Tracks
	if len(local) == 0 {
		t.Fatalf("expected scanned local track for Paper Kites")
	}
	localTrack := local[0]
	missingPath := filepath.Join(music, "Missing", "01.flac")
	missingTrack := media.Track{
		ID: localfiles.TrackID(missingPath), Source: media.SourceFile, Title: "Paper Kites",
		Artists: []media.Ref{{Name: "Ada Field"}}, DurationMs: localTrack.DurationMs,
	}
	ytTrack := media.Track{
		ID: "yt:kites-1", Source: media.SourceYouTube, Title: "Paper Kites",
		Artists: []media.Ref{{Name: "Ada Field"}}, DurationMs: localTrack.DurationMs,
	}
	_ = os.Remove(missingPath)

	res := app.SearchResponse{
		YouTube: media.SearchResults{Tracks: []media.Track{ytTrack}},
		Additional: map[media.Source]media.SearchResults{
			media.SourceFile: {Tracks: []media.Track{localTrack, missingTrack}},
		},
	}
	res.Aggregated = match.AggregateMap(map[media.Source]media.SearchResults{
		media.SourceYouTube: res.YouTube,
		media.SourceFile:    res.Additional[media.SourceFile],
	})
	s.loads["search:paper kites"] = &loaded[app.SearchResponse]{done: true, value: res}

	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("paper kites"))
	click(t, s, tt, "2 sources")
	if !tt.HasText("FLAC · 16-bit · 44.1 kHz") {
		t.Fatalf("expected FLAC quality indicator in expanded drawer: %q", tt.Texts())
	}
	if !tt.HasText(locales.TracksFileNotFound()) {
		t.Fatalf("expected missing file availability indicator in expanded drawer: %q", tt.Texts())
	}
}

func TestSearchRecordingGroupsPhoneAndMostPlayedProgressive(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true

	s := newTestShell(t)
	tt := testerOf(t, s, 360, 1400)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	run := &interactiveSearch{
		query: "kites", location: searchPath("kites"),
		ctx: ctx, cancel: cancel, result: &loaded[app.SearchResponse]{},
		sources: []media.Source{media.SourceJellyfin, media.SourceSpotify, media.SourceYouTube},
	}
	s.searchRun = run
	s.loads["search:kites"] = run.result
	s.searchSort = searchSorting{query: run.query, general: sortMostPlayed}

	ne1 := media.Track{ID: "jf:1", Source: media.SourceJellyfin, Title: "Early Song", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000}
	sp1 := media.Track{ID: "sp:1", Source: media.SourceSpotify, Title: "Early Song", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000}
	run.accept(catalog.SearchUpdate{Source: media.SourceJellyfin, Results: media.SearchResults{Tracks: []media.Track{ne1}}})
	run.accept(catalog.SearchUpdate{Source: media.SourceSpotify, Results: media.SearchResults{Tracks: []media.Track{sp1}}})
	show(s, tt, run.location)

	// Phone layout shows compact source count on the expand button and expands on tap.
	expandLabel := locales.SearchGroupSources(2)
	btn, ok := tt.Find(expandLabel)
	if !ok {
		t.Fatalf("missing group expand button on phone: %q", tt.Texts())
	}
	tabTo(t, tt, expandLabel, ne1.Title)

	// Late YouTube track with high plays arrives while expand button is focused:
	// keepGroupPosition prevents jumping above the focused group.
	ytPopular := media.Track{ID: "yt:pop", Source: media.SourceYouTube, Title: "Popular Song", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 210000, Plays: 5_000_000}
	run.accept(catalog.SearchUpdate{Source: media.SourceYouTube, Results: media.SearchResults{Tracks: []media.Track{ytPopular}}})
	run.result.value, run.result.done = run.partial, true
	tt.Frame()

	after, ok := tt.Find(expandLabel)
	if !ok || math.Abs(float64(after.Y-btn.Y)) > 0.001 {
		t.Fatalf("focused group moved from %v to %v on late Most played result", btn, after)
	}
	if !tt.Focused(expandLabel) {
		t.Fatal("late result stole focus from group expand button")
	}

	// Expanding on phone shows both sources and allows picking one.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("Spotify") || !tt.HasText("Jellyfin") {
		t.Fatalf("phone expanded drawer missing sources: %q", tt.Texts())
	}
}

func TestSearchSongGroupsSkipsVideoOnlyHighGroup(t *testing.T) {
	s := newTestShell(t)
	song := media.Track{
		ID: "yt:song", Source: media.SourceYouTube, Title: "Video Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000,
	}
	video1 := media.Track{
		ID: "yt:v1", Source: media.SourceYouTube, Title: "Video Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000, Video: true,
	}
	video2 := media.Track{
		ID: "yt:v2", Source: media.SourceYouTube, Title: "Video Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000, Video: true,
	}
	res := app.SearchResponse{
		YouTube: media.SearchResults{
			Tracks: []media.Track{song},
			Videos: []media.Track{video1, video2},
		},
		Aggregated: []match.AggregatedTrack{{
			Key: "video-song|band|original", Title: song.Title, Artists: song.Artists,
			DurationMs: song.DurationMs, Version: match.VersionOriginal,
			Platforms: []match.PlatformTrack{
				{Source: media.SourceYouTube, Track: song, Score: 0.4},
				{Source: media.SourceYouTube, Track: video1, Score: 1.0},
				{Source: media.SourceYouTube, Track: video2, Score: 1.0},
			},
		}},
	}
	r := media.SearchResults{Tracks: []media.Track{song}, Videos: []media.Track{video1, video2}}

	groups := s.searchSongGroups(res, r)
	if len(groups) != 1 {
		t.Fatalf("got %d groups, want only the standalone song: %+v", len(groups), groups)
	}
	g := groups[0]
	if g.key == "video-song|band|original" {
		t.Fatalf("pure video high group was emitted as a song group: %+v", g)
	}
	if g.rep.ID != "yt:song" || len(g.platforms) != 1 || g.platforms[0].Track.ID != "yt:song" {
		t.Fatalf("group = %+v, want standalone song yt:song", g)
	}
}

func TestSearchSongGroupsCacheReusesAndInvalidates(t *testing.T) {
	s := newTestShell(t)
	sp := media.Track{
		ID: "sp:1", Source: media.SourceSpotify, Title: "Cache Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000,
	}
	yt := media.Track{
		ID: "yt:1", Source: media.SourceYouTube, Title: "Cache Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000,
	}
	res := app.SearchResponse{
		SpotifySignedIn: true,
		Spotify:         media.SearchResults{Tracks: []media.Track{sp}},
		YouTube:         media.SearchResults{Tracks: []media.Track{yt}},
	}
	res.Aggregated = aggregateSearchResponse(res)
	r := media.SearchResults{Tracks: []media.Track{sp, yt}}

	s.searchGroupsCache = searchGroupsCache{}
	first := s.searchSongGroups(res, r)
	if s.searchGroupsCache.builds != 1 || s.searchGroupsCache.reuses != 0 {
		t.Fatalf("cache after first build = %+v, want 1 build 0 reuses", s.searchGroupsCache)
	}
	second := s.searchSongGroups(res, r)
	if s.searchGroupsCache.builds != 1 || s.searchGroupsCache.reuses != 1 {
		t.Fatalf("cache after second call = %+v, want 1 build 1 reuse", s.searchGroupsCache)
	}
	if len(first) != len(second) || len(first) == 0 || first[0].key != second[0].key {
		t.Fatalf("cached groups differ: first=%+v second=%+v", first, second)
	}

	// Source settings changing the grouped platforms must invalidate the cache.
	s.set.SourcesOff = append(slices.Clone(s.set.SourcesOff), settings.SourceSpotify)
	s.searchSongGroups(res, r)
	if s.searchGroupsCache.builds != 2 {
		t.Fatalf("cache after disabling Spotify = %+v, want rebuild", s.searchGroupsCache)
	}

	// New search results must invalidate it too.
	yt2 := media.Track{
		ID: "yt:2", Source: media.SourceYouTube, Title: "Other Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 180000,
	}
	res2 := app.SearchResponse{YouTube: media.SearchResults{Tracks: []media.Track{yt2}}}
	res2.Aggregated = aggregateSearchResponse(res2)
	s.searchSongGroups(res2, media.SearchResults{Tracks: []media.Track{yt2}})
	if s.searchGroupsCache.builds != 3 {
		t.Fatalf("cache after results change = %+v, want rebuild", s.searchGroupsCache)
	}
}

func TestSearchPageBuildsGroupsOncePerResults(t *testing.T) {
	s := newTestShell(t)
	sp := media.Track{
		ID: "sp:1", Source: media.SourceSpotify, Title: "Cache Page",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000,
	}
	yt := media.Track{
		ID: "yt:1", Source: media.SourceYouTube, Title: "Cache Page",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000,
	}
	res := app.SearchResponse{
		SpotifySignedIn: true,
		Spotify:         media.SearchResults{Tracks: []media.Track{sp}},
		YouTube:         media.SearchResults{Tracks: []media.Track{yt}},
	}
	res.Aggregated = aggregateSearchResponse(res)
	s.loads["search:cache page"] = &loaded[app.SearchResponse]{done: true, value: res}
	s.searchGroupsCache = searchGroupsCache{}

	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("cache page"))
	if s.searchGroupsCache.builds != 1 {
		t.Fatalf("search page built groups %d times in a frame, want once", s.searchGroupsCache.builds)
	}
	if s.searchGroupsCache.reuses == 0 {
		t.Fatalf("search page did not reuse its frame's groups: %+v", s.searchGroupsCache)
	}
	before := s.searchGroupsCache.builds
	tt.Frame()
	if s.searchGroupsCache.builds != before {
		t.Fatalf("redraw rebuilt groups from %d to %d", before, s.searchGroupsCache.builds)
	}
}

func TestSearchSongGroupsCacheKeepsMultipleOrderings(t *testing.T) {
	s := newTestShell(t)
	sp := media.Track{
		ID: "sp:1", Source: media.SourceSpotify, Title: "Order Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000,
	}
	quiet := media.Track{
		ID: "yt:quiet", Source: media.SourceYouTube, Title: "Order Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000, Plays: 1200,
	}
	loud := media.Track{
		ID: "yt:loud", Source: media.SourceYouTube, Title: "Order Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000, Plays: 5_000_000,
	}
	res := app.SearchResponse{
		SpotifySignedIn: true,
		Spotify:         media.SearchResults{Tracks: []media.Track{sp}},
		YouTube:         media.SearchResults{Tracks: []media.Track{quiet, loud}},
	}
	res.Aggregated = aggregateSearchResponse(res)
	rBest := media.SearchResults{Tracks: []media.Track{sp, quiet, loud}}
	rPlayed := media.SearchResults{Tracks: []media.Track{loud, quiet, sp}}

	s.searchGroupsCache = searchGroupsCache{}
	s.searchSongGroups(res, rBest)
	s.searchSongGroups(res, rPlayed)
	if s.searchGroupsCache.builds != 2 {
		t.Fatalf("cache after two orders = %+v, want 2 builds", s.searchGroupsCache)
	}
	s.searchSongGroups(res, rBest)
	s.searchSongGroups(res, rPlayed)
	if s.searchGroupsCache.builds != 2 || s.searchGroupsCache.reuses != 2 {
		t.Fatalf("cache after reusing two orders = %+v, want 2 builds and 2 reuses", s.searchGroupsCache)
	}
}

func TestSearchPageSortMostPlayedCachesBothOrders(t *testing.T) {
	s := newTestShell(t)
	sp := media.Track{
		ID: "sp:1", Source: media.SourceSpotify, Title: "Sort Cache Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000,
	}
	quiet := media.Track{
		ID: "yt:quiet", Source: media.SourceYouTube, Title: "Sort Cache Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000, Plays: 1200,
	}
	loud := media.Track{
		ID: "yt:loud", Source: media.SourceYouTube, Title: "Sort Cache Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000, Plays: 5_000_000,
	}
	res := app.SearchResponse{
		SpotifySignedIn: true,
		Spotify:         media.SearchResults{Tracks: []media.Track{sp}},
		YouTube:         media.SearchResults{Tracks: []media.Track{quiet, loud}},
	}
	res.Aggregated = aggregateSearchResponse(res)
	s.loads["search:sort cache"] = &loaded[app.SearchResponse]{done: true, value: res}
	s.searchSort = searchSorting{query: "sort cache", general: sortMostPlayed}
	s.searchGroupsCache = searchGroupsCache{}

	tt := testerOf(t, s, 1280, 1800)
	show(s, tt, searchPath("sort cache"))
	builds := s.searchGroupsCache.builds
	if builds == 0 || builds > 2 {
		t.Fatalf("first frame built groups %d times, want 1 or 2", builds)
	}
	tt.Frame()
	if s.searchGroupsCache.builds != builds {
		t.Fatalf("redraw with Most played rebuilt groups from %d to %d", builds, s.searchGroupsCache.builds)
	}
}

func TestSearchVariantKeyEmptyIDsDoNotCollide(t *testing.T) {
	a := media.Track{Source: media.SourceYouTube, Title: "No ID", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000}
	b := media.Track{Source: media.SourceYouTube, Title: "No ID", Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000}
	if searchVariantKey(0, media.SourceYouTube, a) == searchVariantKey(1, media.SourceYouTube, b) {
		t.Fatalf("empty-ID variants share a key: %q", searchVariantKey(0, media.SourceYouTube, a))
	}
	withID := media.Track{ID: "yt:1", Source: media.SourceYouTube, Title: "Has ID"}
	if got := searchVariantKey(3, media.SourceYouTube, withID); got != "yt:1" {
		t.Fatalf("key for track with ID = %q, want yt:1", got)
	}
}

func TestSearchGroupVariantsEmptyTrackIDsRenderWithoutKeyConflict(t *testing.T) {
	s := newTestShell(t)
	t1 := media.Track{
		ID: "", Source: media.SourceYouTube, Title: "No ID Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000,
	}
	t2 := media.Track{
		ID: "", Source: media.SourceJellyfin, Title: "No ID Song",
		Artists: []media.Ref{{Name: "Band"}}, DurationMs: 200000,
	}
	res := app.SearchResponse{
		YouTube:    media.SearchResults{Tracks: []media.Track{t1}},
		Additional: map[media.Source]media.SearchResults{media.SourceJellyfin: {Tracks: []media.Track{t2}}},
		Aggregated: []match.AggregatedTrack{{
			Key: "no-id|band|original", Title: t1.Title, Artists: t1.Artists,
			DurationMs: t1.DurationMs, Version: match.VersionOriginal,
			Platforms: []match.PlatformTrack{
				{Source: media.SourceYouTube, Track: t1, Score: 1.0},
				{Source: media.SourceJellyfin, Track: t2, Score: 1.0},
			},
		}},
	}
	s.loads["search:noid"] = &loaded[app.SearchResponse]{done: true, value: res}

	tt := testerOf(t, s, 1280, 1400)
	show(s, tt, searchPath("noid"))
	if !tt.HasText("2 sources") {
		t.Fatalf("empty-ID group did not render as expandable: %q", tt.Texts())
	}
	click(t, s, tt, "2 sources")
	for _, want := range []string{
		locales.SearchGroupPickLabel("YouTube Music", t1.Title),
		locales.SearchGroupPickLabel("Jellyfin", t2.Title),
	} {
		if !tt.HasText(want) {
			t.Fatalf("expanded empty-ID group missing %q: %q", want, tt.Texts())
		}
	}
	click(t, s, tt, locales.SearchGroupPickLabel("Jellyfin", t2.Title))
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.Source == media.SourceJellyfin && cur.Track.Title == t2.Title
	})
}

func TestSearchRecordingGroupsSwitchSource(t *testing.T) {
	s := newTestShell(t)
	original := testTrack("yt:song", "Night Drive", "The Midnight", "Endless Summer", media.SourceYouTube)
	alt := original
	alt.ID, alt.Source = "jf:song", media.SourceJellyfin
	res := app.SearchResponse{YouTube: media.SearchResults{Tracks: []media.Track{original}}, Additional: map[media.Source]media.SearchResults{media.SourceJellyfin: {Tracks: []media.Track{alt}}}}
	res.Aggregated = aggregateSearchResponse(res)
	s.loads["search:night drive"] = &loaded[app.SearchResponse]{done: true, value: res}
	s.p.PlayTracks([]media.Track{original, testTrack("yt:next", "Next", "Artist", "Album", media.SourceYouTube)}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	s.p.Seek(25 * time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 25*time.Second })
	before := s.p.State()
	tt := testerOf(t, s, 1280, 1000)
	show(s, tt, searchPath("night drive"))
	click(t, s, tt, "2 sources")
	click(t, s, tt, locales.SearchGroupSwitch())
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == alt.ID && st.Playing && !st.Loading
	})
	st := s.p.State()
	if len(st.Queue) != 2 || st.Queue[0].UID != before.Queue[0].UID || st.Queue[1].UID != before.Queue[1].UID || st.Position < 25*time.Second {
		t.Fatalf("switch changed queue or lost progress: %+v", st)
	}
}

func TestRecordingChoiceAcrossSearchAndRestart(t *testing.T) {
	dir := t.TempDir()
	original := testTrack("yt:original", "Night Drive", "The Midnight", "Endless Summer", media.SourceYouTube)
	alt := original
	alt.ID, alt.Source = "jf:alternate", media.SourceJellyfin
	results := app.SearchResponse{YouTube: media.SearchResults{Tracks: []media.Track{original}}, Additional: map[media.Source]media.SearchResults{media.SourceJellyfin: {Tracks: []media.Track{alt}}}}
	results.Aggregated = aggregateSearchResponse(results)
	open := func(t *testing.T) *shell { return newTestShellOf(t, func(o *app.Options) { o.DataDir = dir }) }
	t.Run("choose", func(t *testing.T) {
		s := open(t)
		s.loads["search:night drive"] = &loaded[app.SearchResponse]{done: true, value: results}
		tt := testerOf(t, s, 1280, 1000)
		show(s, tt, searchPath("night drive"))
		click(t, s, tt, "2 sources")
		if !tt.HasText(locales.SearchGroupQualityUnknown()) {
			t.Fatal("unverified stream quality missing")
		}
		if err := tt.RightClick(locales.SearchGroupPickLabel("Jellyfin", alt.Title)); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(locales.SearchGroupPrefer()); err != nil {
			t.Fatalf("%v menu %v", err, tt.Menu())
		}
		tt.CloseMenu()
		s.drain()
		tt.Frame()
		if !s.a.RecordingChoice(alt.ID).Preferred {
			t.Fatal("menu did not save preferred version")
		}
		if err := tt.RightClick(locales.SearchGroupPickLabel("Jellyfin", alt.Title)); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(locales.SearchGroupSeparate()); err != nil {
			t.Fatal(err)
		}
		tt.CloseMenu()
		s.drain()
		tt.Frame()
		if !s.a.RecordingChoice(alt.ID).Separate || tt.HasText("2 sources") {
			t.Fatal("split left stale search group")
		}
		s.separateRecording(alt.ID, false)
	})
	t.Run("split", func(t *testing.T) {
		s := open(t)
		tracks := media.SearchResults{Tracks: []media.Track{original, alt}}
		groups := s.searchSongGroups(results, tracks)
		if len(groups) != 1 || s.activeGroupTrack(groups[0], "").ID != alt.ID {
			t.Fatal("lost preferred version after restart")
		}
		s.separateRecording(alt.ID, true)
		if len(s.searchSongGroups(results, tracks)) != 2 {
			t.Fatal("cached group survived correction")
		}
		s.notes[len(s.notes)-1].Undo()
		if len(s.searchSongGroups(results, tracks)) != 1 || !s.a.RecordingChoice(alt.ID).Preferred {
			t.Fatal("undo lost group or preference")
		}
	})
}

func TestExpandedSearchScroll(t *testing.T) {
	s := newTestShell(t)
	tracks := longPlaylist(s, "yt:PLsearch", "Search", 300).Tracks
	groups := make([]searchSongGroup, len(tracks))
	for i, tr := range tracks {
		groups[i] = searchSongGroup{key: tr.ID, rep: tr, platforms: []match.PlatformTrack{{Source: tr.Source, Track: tr}}}
	}
	other := tracks[0]
	other.Source, other.ID = media.SourceJellyfin, "jf:other"
	groups[0].platforms = append(groups[0].platforms, match.PlatformTrack{Source: other.Source, Track: other})
	s.searchGroups.expanded = map[string]bool{groups[0].key: true}
	sc := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(sc).Children(func() {
			s.searchGroupList("songs", groups, tracks, "", trackListOptions{})
		})
	}, 1280, 820)
	defer tt.Close()
	tt.Advance(time.Second)
	if !tt.HasText(locales.SearchGroupPickLabel("Jellyfin", other.Title)) {
		t.Fatal("the first result did not expand")
	}
	end := sc.MaxY()
	sc.ScrollTo(0, end)
	tt.Advance(time.Second)
	last, ok := tt.Find(tracks[len(tracks)-1].Title)
	if !ok || last.Y < 820-s.lk.row || last.Y >= 820 || abs32(sc.MaxY()-end) > 1 {
		t.Fatalf("last song at %v, page end changed from %g to %g", last, end, sc.MaxY())
	}
}
