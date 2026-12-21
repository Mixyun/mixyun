package app

// The built-in multi-source roam: Mixyun owns candidate selection and ranking,
// while every enabled playable source contributes candidates. Sources that
// fail or are unavailable are skipped; the local library and local files
// keep roam usable with no plugin installed.

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// RoamLiked is the tag that roams after what the user liked.
const RoamLiked = "liked"

// RoamTags are the built-in tags of the roam page, by era, language and
// genre.
var RoamTags = [3][]string{
	{"70后", "80后", "90后", "00后"},
	{"华语", "欧美", "日语", "韩语", "粤语"},
	{"流行", "摇滚", "民谣", "电子", "说唱", "R&B/Soul", "爵士", "古典", "轻音乐", "古风", "金属", "后摇"},
}

// RoamStyle is a node in the built-in genre directory. Its name doubles as
// the rom tag passed to the candidate sources.
type RoamStyle struct {
	ID       int64       `json:"tagId"`
	Name     string      `json:"tagName"`
	Children []RoamStyle `json:"childrenTags"`
}

// Tag returns the tag sent to candidate sources for this style.
func (s RoamStyle) Tag() string { return s.Name }

// ErrRoamStylesEmpty is returned when the built-in directory has no styles.
var ErrRoamStylesEmpty = errors.New("roam: empty genre directory")

var builtinRoamStyles = []RoamStyle{
	{ID: 1000, Name: "流行", Children: []RoamStyle{{ID: 1020, Name: "华语流行"}, {ID: 1021, Name: "欧美流行"}, {ID: 1022, Name: "日韩流行"}}},
	{ID: 2000, Name: "摇滚", Children: []RoamStyle{{ID: 2020, Name: "经典摇滚"}, {ID: 2021, Name: "独立摇滚"}, {ID: 2022, Name: "后摇"}}},
	{ID: 3000, Name: "民谣", Children: []RoamStyle{{ID: 3020, Name: "民谣"}, {ID: 3021, Name: "城市民谣"}}},
	{ID: 4000, Name: "电子", Children: []RoamStyle{{ID: 4020, Name: "电子"}, {ID: 4021, Name: "氛围电子"}}},
	{ID: 5000, Name: "说唱", Children: []RoamStyle{{ID: 5020, Name: "说唱"}}},
	{ID: 6000, Name: "R&B/Soul", Children: []RoamStyle{{ID: 6020, Name: "R&B/Soul"}}},
	{ID: 7000, Name: "爵士", Children: []RoamStyle{{ID: 7020, Name: "爵士"}}},
	{ID: 8000, Name: "古典", Children: []RoamStyle{{ID: 8020, Name: "古典"}}},
	{ID: 9000, Name: "古风", Children: []RoamStyle{{ID: 9020, Name: "古风"}}},
	{ID: 10000, Name: "轻音乐", Children: []RoamStyle{{ID: 10020, Name: "轻音乐"}}},
	{ID: 11000, Name: "金属", Children: []RoamStyle{{ID: 11020, Name: "金属"}}},
	{ID: 12000, Name: "后摇", Children: []RoamStyle{{ID: 12020, Name: "后摇"}}},
}

// RoamStyles lists the built-in genre directory, including subgenres.
func (c *Catalog) RoamStyles(ctx context.Context) ([]RoamStyle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(builtinRoamStyles) == 0 {
		return nil, ErrRoamStylesEmpty
	}
	return cloneRoamStyles(builtinRoamStyles), nil
}

func cloneRoamStyles(styles []RoamStyle) []RoamStyle {
	out := make([]RoamStyle, len(styles))
	for i, style := range styles {
		out[i] = style
		if len(style.Children) > 0 {
			out[i].Children = cloneRoamStyles(style.Children)
		}
	}
	return out
}

// RoamPersonal identifies the desktop mix. It never leaves the host as a query.
const RoamPersonal = "personal"

// RoamPreview ranks only indexed music, without recording a batch as played.
func (c *Catalog) RoamPreview(ctx context.Context) ([]recommend.Choice, error) {
	tracks, err := c.a.collectRoamCandidates(ctx, RoamPersonal, c.indexedRoamSources()...)
	if err != nil {
		return nil, err
	}
	return c.a.rankRoam(ctx, RoamPersonal, c.filterRoam(tracks, nil), nil, 10, false)
}

func (c *Catalog) indexedRoamSources() []roamCandidateFetcher {
	sources := []roamCandidateFetcher{{name: "library", fetch: func(context.Context, string) ([]media.Track, error) {
		tracks, _ := c.a.localRoamCandidates(RoamPersonal)
		return tracks, nil
	}}}
	if c.a.roamSourceOn(settings.SourceNAS) && c.a.nasStore.secret != nil {
		sources = append(sources, roamCandidateFetcher{name: "nas", fetch: func(ctx context.Context, _ string) ([]media.Track, error) {
			lib, err := (&Accounts{c.a}).NASLibrary(ctx)
			if err != nil || lib == nil {
				return nil, err
			}
			return lib.Tracks, nil
		}})
	}
	return sources
}

// Choose one seed per enabled source from its own likes and recent plays.
// Sample without a fixed prefix so older likes also get a turn. Repeated
// appearances of a song in both lists give it an extra chance.
func (c *Catalog) personalSeeds() map[media.Source]media.Track {
	a := c.a
	if a.library == nil {
		return nil
	}
	pool := append(slices.Clone(a.library.Liked()), a.library.RecentTracks(100)...)
	pool = c.filterRoam(pool, nil)
	taste := a.taste.Snapshot(a.nowTime())
	seeds := make(map[media.Source]media.Track)
	counts := make(map[media.Source]int)
	for _, track := range pool {
		src := track.RecordingSource()
		if src == media.SourceFile || src == media.SourceNAS || !a.roamTrackAllowed(track) || len(track.Artists) == 0 || strings.TrimSpace(track.Artists[0].Name) == "" {
			continue
		}
		pref := taste.Track(track)
		if pref.Disliked || pref.Skips > pref.Plays || taste.Artist(track.Artists[0].Name) < 0 {
			continue
		}
		counts[src]++
		if rand.IntN(counts[src]) == 0 {
			seeds[src] = track
		}
	}
	return seeds
}

// Only ask a source about its own music. Prefer its related tracks, using
// artist search for sources without radio. Never send the profile to a source.
func (c *Catalog) personalRoamSources() []roamCandidateFetcher {
	a := c.a
	sources := c.indexedRoamSources()
	seeds := c.personalSeeds()
	add := func(src media.Source, likes bool, load func(context.Context) ([]media.Track, error)) {
		sources = append(sources, roamCandidateFetcher{name: string(src), likes: likes, fetch: func(ctx context.Context, _ string) ([]media.Track, error) { return load(ctx) }})
	}
	if a.youtube != nil && a.roamMediaOn(media.SourceYouTube) && a.youtube.SignedIn() {
		add(media.SourceYouTube, true, func(ctx context.Context) ([]media.Track, error) {
			liked, err := a.youtube.LikedSongs(ctx)
			return liked.Tracks, err
		})
	}
	if a.spotify != nil && a.roamMediaOn(media.SourceSpotify) && a.spotify.SignedIn() {
		add(media.SourceSpotify, true, func(ctx context.Context) ([]media.Track, error) {
			tracks, _, err := a.spotify.SavedTracks(ctx, 0)
			return tracks, err
		})
	}
	for _, src := range []media.Source{media.SourceYouTube, media.SourceSpotify, media.SourceNavidrome, media.SourceJellyfin} {
		seed, ok := seeds[src]
		if !ok {
			continue
		}
		switch src {
		case media.SourceYouTube:
			if a.youtube != nil {
				add(src, false, func(ctx context.Context) ([]media.Track, error) { return c.radio(ctx, seed, []string{seed.ID}) })
			}
		case media.SourceNavidrome:
			if a.navidrome != nil && a.navidromeAccount().SignedIn {
				add(src, false, func(ctx context.Context) ([]media.Track, error) {
					found, err := a.navidrome.SearchTracks(ctx, seed.Artists[0].Name)
					return found.Tracks, err
				})
			}
		case media.SourceSpotify, media.SourceJellyfin:
			if src == media.SourceSpotify && (a.spotify == nil || !a.spotify.SignedIn()) || src == media.SourceJellyfin && !a.jellyfinSearchReady() {
				continue
			}
			add(src, false, func(ctx context.Context) ([]media.Track, error) {
				found, err := c.RetrySource(ctx, seed.Artists[0].Name, src)
				return found.Tracks, err
			})
		}
	}
	for _, entry := range a.PluginSources().List() {
		src := entry.Source
		if !a.roamMediaOn(src) {
			continue
		}
		if entry.LibraryLiked {
			add(src, true, func(ctx context.Context) ([]media.Track, error) { return a.PluginSources().Liked(ctx, src) })
		}
		if seed, ok := seeds[src]; ok {
			add(src, false, func(ctx context.Context) ([]media.Track, error) {
				if entry.Radio {
					if tracks, err := a.PluginSources().Radio(ctx, src, seed); len(tracks) > 0 || ctx.Err() != nil {
						return tracks, err
					}
				}
				return a.PluginSources().Search(ctx, src, seed.Artists[0].Name)
			})
		}
	}
	return sources
}

// Roam returns songs of tag to play shuffled, or after what the user liked
// for RoamLiked, ranked by the local taste profile and roam mode.
func (c *Catalog) Roam(ctx context.Context, tag string) ([]media.Track, error) {
	return c.RoamBatch(ctx, tag, nil)
}

// RoamBatch excludes earlier queue entries before limiting the result. With
// autoplay disabled the initial queue must hold the whole selection.
func (c *Catalog) RoamBatch(ctx context.Context, tag string, queued []media.Track) ([]media.Track, error) {
	limit := 0
	if c.a.settings == nil || c.a.settings.Get().Autoplay {
		limit = roamBatchSize
	}
	choices, err := c.roamChoices(ctx, tag, queued, limit)
	if err != nil {
		return nil, err
	}
	tracks := make([]media.Track, len(choices))
	for i, ch := range choices {
		tracks[i] = ch.Track
	}
	return tracks, nil
}

// RoamChoices collects candidates from every enabled playable source and
// returns them ranked with their mode score, tier, and readable reason.
func (c *Catalog) RoamChoices(ctx context.Context, tag string) ([]recommend.Choice, error) {
	return c.roamChoices(ctx, tag, nil, 0)
}

func (c *Catalog) roamChoices(ctx context.Context, tag string, queued []media.Track, limit int) ([]recommend.Choice, error) {
	tag = strings.TrimSpace(tag)
	var likes []media.Track
	tracks, err := c.roamCandidates(ctx, tag, &likes)
	if err != nil {
		return nil, err
	}
	return c.a.rankRoam(ctx, tag, c.filterRoam(tracks, queued), likes, limit, true)
}

func (c *Catalog) filterRoam(tracks, queued []media.Track) []media.Track {
	var excluded match.Recordings
	seen := make(map[string]bool, len(queued))
	for _, track := range queued {
		seen[excluded.Key(track)] = true
	}
	if c.a.settings != nil {
		set := c.a.settings.Get()
		if set.HideExplicit {
			tracks = media.WithoutExplicit(tracks)
		}
		if set.SkipDisliked && c.a.library != nil {
			for _, track := range c.a.library.Disliked() {
				seen[excluded.Key(track)] = true
			}
		}
	}
	if len(seen) > 0 {
		tracks = slices.DeleteFunc(tracks, func(t media.Track) bool { return seen[excluded.Key(t)] })
	}
	return tracks
}

const roamSourceTimeout = 8 * time.Second

// roamCandidateFetcher is one source of roam candidates. A fallback fetcher is
// only merged when no primary fetcher produced matching tracks, so unmatched
// local or NAS libraries do not flood an online genre roam.
type roamCandidateFetcher struct {
	name     string
	likes    bool
	fallback bool
	search   bool
	fetch    func(ctx context.Context, tag string) ([]media.Track, error)
}

// roamCandidates asks every enabled source at once and merges what they
// answer. A failing source is skipped while another answers.
func (c *Catalog) roamCandidates(ctx context.Context, tag string, likes *[]media.Track) ([]media.Track, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil, nil
	}
	return c.a.collectRoamPool(ctx, tag, likes, c.roamCandidateFetchers(tag))
}

func (a *App) collectRoamCandidates(ctx context.Context, tag string, fetchers ...roamCandidateFetcher) ([]media.Track, error) {
	return a.collectRoamPool(ctx, tag, nil, fetchers)
}

func (a *App) collectRoamPool(ctx context.Context, tag string, likes *[]media.Track, fetchers []roamCandidateFetcher) ([]media.Track, error) {
	if len(fetchers) == 0 {
		return nil, nil
	}
	results := make([][]media.Track, len(fetchers))
	errs := make([]error, len(fetchers))
	var wg sync.WaitGroup
	for i, source := range fetchers {
		wg.Go(func() {
			callCtx, cancel := context.WithTimeout(ctx, roamSourceTimeout)
			defer cancel()
			results[i], errs[i] = source.fetch(callCtx, tag)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var direct, searches, fallback [][]media.Track
	var firstErr error
	total := 0
	for i, source := range fetchers {
		if errs[i] != nil {
			if firstErr == nil {
				firstErr = errs[i]
			}
			continue
		}
		// Recheck after all requests finish. A source may have been disabled
		// while another was still loading.
		var tracks []media.Track
		for _, track := range results[i] {
			if a.roamTrackAllowed(track) {
				tracks = append(tracks, track)
			}
		}
		if len(tracks) == 0 {
			continue
		}
		if source.likes && likes != nil {
			*likes = append(*likes, tracks...)
		}
		total += len(tracks)
		switch {
		case source.fallback:
			fallback = append(fallback, tracks)
		case source.search:
			searches = append(searches, tracks)
		default:
			direct = append(direct, tracks)
		}
	}
	if tag == RoamPersonal && len(direct) > 0 {
		return interleave(total, direct...), nil
	}
	if len(direct)+len(searches) > 0 {
		// A genre feed or a tagged library is a stronger signal than a keyword
		// hit. Give feeds two positions per search result before taste ranking.
		feed := interleave(total, direct...)
		hits := interleave(total, searches...)
		tracks := make([]media.Track, 0, len(feed)+len(hits))
		for len(feed) > 0 && len(hits) > 0 {
			n := min(2, len(feed))
			tracks = append(tracks, feed[:n]...)
			tracks = append(tracks, hits[0])
			feed, hits = feed[n:], hits[1:]
		}
		tracks = append(tracks, feed...)
		return append(tracks, hits...), nil
	}
	if len(fallback) > 0 {
		return interleave(total, fallback...), nil
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return nil, nil
}

func (c *Catalog) roamCandidateFetchers(tag string) []roamCandidateFetcher {
	a := c.a
	if a == nil {
		return nil
	}
	if tag == RoamPersonal {
		return c.personalRoamSources()
	}
	var out []roamCandidateFetcher
	add := func(name string, fetch func(context.Context, string) ([]media.Track, error)) {
		out = append(out, roamCandidateFetcher{name: name, fetch: fetch})
	}
	addSearch := func(name string, fetch func(context.Context, string) ([]media.Track, error)) {
		out = append(out, roamCandidateFetcher{name: name, search: tag != RoamLiked, fetch: fetch})
	}
	addFallback := func(name string, fetch func(context.Context, string) ([]media.Track, error)) {
		out = append(out, roamCandidateFetcher{name: name, fallback: true, fetch: fetch})
	}

	// Local library and files: tag-matched tracks always join primary results,
	// while unmatched local tracks serve only as a fallback when no source
	// matched tag (so offline/local-only libraries stay roamable without
	// flooding online genre roams).
	add("local", func(context.Context, string) ([]media.Track, error) {
		matched, _ := a.localRoamCandidates(tag)
		return matched, nil
	})
	if tag != RoamLiked {
		addFallback("local-fallback", func(context.Context, string) ([]media.Track, error) {
			_, fallback := a.localRoamCandidates(tag)
			return fallback, nil
		})
	}

	// WebDAV / NAS, from the cached index, when connected and enabled.
	if tag != RoamLiked && a.roamSourceOn(settings.SourceNAS) && a.nasStore.secret != nil {
		add("nas", func(ctx context.Context, _ string) ([]media.Track, error) {
			lib, err := (&Accounts{a}).NASLibrary(ctx)
			if err != nil || lib == nil {
				return nil, err
			}
			matched, _ := selectRoamTagCandidates(lib.Tracks, tag, 200)
			return matched, nil
		})
		addFallback("nas-fallback", func(ctx context.Context, _ string) ([]media.Track, error) {
			lib, err := (&Accounts{a}).NASLibrary(ctx)
			if err != nil || lib == nil {
				return nil, err
			}
			_, fallback := selectRoamTagCandidates(lib.Tracks, tag, 200)
			return fallback, nil
		})
	}

	// YouTube Music.
	if a.youtube != nil && a.roamMediaOn(media.SourceYouTube) && (tag != RoamLiked || a.youtube.SignedIn()) {
		addSearch("youtube", func(ctx context.Context, _ string) ([]media.Track, error) {
			if tag == RoamLiked {
				liked, err := a.youtube.LikedSongs(ctx)
				return liked.Tracks, err
			}
			found, err := a.youtube.SearchAll(ctx, tag)
			if err != nil {
				return nil, err
			}
			if len(found.Tracks) > 0 {
				return found.Tracks, nil
			}
			return found.Videos, nil
		})
	}

	// Spotify, when signed in.
	if a.spotify != nil && a.roamMediaOn(media.SourceSpotify) && a.spotify.SignedIn() {
		addSearch("spotify", func(ctx context.Context, _ string) ([]media.Track, error) {
			if tag == RoamLiked {
				tracks, _, err := a.spotify.SavedTracks(ctx, 0)
				return tracks, err
			}
			found, err := a.spotify.Search(ctx, tag, "")
			return found.Tracks, err
		})
	}

	// Navidrome, when connected.
	if tag != RoamLiked && a.navidrome != nil && a.navidromeAccount().SignedIn {
		addSearch("navidrome", func(ctx context.Context, _ string) ([]media.Track, error) {
			found, err := a.navidrome.SearchTracks(ctx, tag)
			return found.Tracks, err
		})
	}

	// Jellyfin, when a music library is selected.
	if tag != RoamLiked && a.jellyfinSearchReady() && a.roamMediaOn(media.SourceJellyfin) {
		addSearch("jellyfin", func(ctx context.Context, _ string) ([]media.Track, error) {
			found, err := a.jellyfinSearch(ctx, tag)
			return found.Tracks, err
		})
	}

	// Enabled plugin sources: use their roam capability when they supply
	// one (stage 2), otherwise their existing search.
	for _, entry := range a.PluginSources().List() {
		source := entry.Source
		if !a.roamMediaOn(source) {
			continue
		}
		if entry.Roam {
			add("plugin:"+string(source), func(ctx context.Context, tag string) ([]media.Track, error) {
				return a.PluginSources().Roam(ctx, source, tag)
			})
			continue
		}
		if tag == RoamLiked {
			if entry.LibraryLiked {
				add("plugin:"+string(source), func(ctx context.Context, _ string) ([]media.Track, error) {
					return a.PluginSources().Liked(ctx, source)
				})
			}
			continue
		}
		addSearch("plugin:"+string(source), func(ctx context.Context, tag string) ([]media.Track, error) {
			return a.PluginSources().Search(ctx, source, tag)
		})
	}
	return out
}

func (a *App) roamSourceOn(key string) bool {
	return a.settings == nil || a.settings.Get().SourceOn(key)
}

func (a *App) roamMediaOn(source media.Source) bool {
	return a.settings == nil || a.settings.Get().MediaOn(source)
}

func (a *App) roamTrackAllowed(track media.Track) bool {
	src := track.RecordingSource()
	if src == "" || track.ID == "" {
		return false
	}
	if !a.roamMediaOn(src) {
		return false
	}
	if _, _, isPlugin := media.ParsePluginSource(src); isPlugin {
		return a.PluginSources().Has(src)
	}
	return true
}

// localRoamCandidates offers the local library, its liked and played
// tracks, playlists, and the indexed files on this computer. It returns the
// tag-matched tracks first, and an unmatched fallback slice when none matched.
func (a *App) localRoamCandidates(tag string) (matched, fallback []media.Track) {
	if tag == RoamLiked {
		if a.library == nil {
			return nil, nil
		}
		liked := a.library.Liked()
		out := make([]media.Track, 0, len(liked))
		for _, track := range liked {
			if a.roamTrackAllowed(track) {
				out = append(out, track)
			}
		}
		return out, nil
	}
	var pool []media.Track
	appendAllowed := func(tracks []media.Track) {
		for _, track := range tracks {
			if a.roamTrackAllowed(track) {
				pool = append(pool, track)
			}
		}
	}
	if a.library != nil {
		appendAllowed(a.library.Liked())
		appendAllowed(a.library.RecentTracks(200))
		for _, playlist := range a.library.Playlists() {
			source, native, err := media.ParseID(playlist.ID)
			if err != nil || source != media.SourceLocal {
				continue
			}
			full, err := a.library.Playlist(native)
			if err == nil {
				appendAllowed(full.Tracks)
			}
		}
	}
	if a.localFiles != nil && a.roamSourceOn(settings.SourceFiles) {
		appendAllowed(a.localFiles.Tracks())
	}
	if tag == RoamPersonal {
		return pool, nil
	}
	return selectRoamTagCandidates(pool, tag, 200)
}

// selectRoamTagCandidates splits pool into tracks matching tag and (when none
// matched) an unmatched fallback pool capped to limit.
func selectRoamTagCandidates(pool []media.Track, tag string, limit int) (matched, fallback []media.Track) {
	seen := make(map[string]bool, len(pool))
	unique := make([]media.Track, 0, len(pool))
	for _, track := range pool {
		if track.ID == "" || seen[track.ID] {
			continue
		}
		seen[track.ID] = true
		unique = append(unique, track)
	}
	matched = make([]media.Track, 0, len(unique))
	for _, track := range unique {
		if roamTrackMatchesTag(track, tag) {
			matched = append(matched, track)
		}
	}
	if len(matched) > 0 {
		if limit > 0 && len(matched) > limit {
			matched = matched[:limit]
		}
		return matched, nil
	}
	if limit > 0 && len(unique) > limit {
		unique = unique[:limit]
	}
	return nil, unique
}

func roamTrackMatchesTag(track media.Track, tag string) bool {
	var parts []string
	parts = append(parts, track.Title, track.Genre, track.Language)
	if track.Album != nil {
		parts = append(parts, track.Album.Name)
	}
	for _, artist := range track.Artists {
		parts = append(parts, artist.Name)
	}
	haystack := strings.ToLower(strings.Join(parts, " "))
	for _, term := range roamTagTerms(tag) {
		if term != "" && strings.Contains(haystack, term) {
			return true
		}
	}
	return false
}

var roamTagSynonyms = map[string][]string{
	"70后":      {"70后", "70s", "1970", "怀旧", "老歌"},
	"80后":      {"80后", "80s", "1980", "怀旧", "经典"},
	"90后":      {"90后", "90s", "1990"},
	"00后":      {"00后", "00s", "2000"},
	"华语":       {"华语", "国语", "中文", "mandarin", "chinese"},
	"欧美":       {"欧美", "western", "english", "英语"},
	"日语":       {"日语", "japanese", "jpop", "j-pop"},
	"韩语":       {"韩语", "korean", "kpop", "k-pop"},
	"粤语":       {"粤语", "cantonese"},
	"流行":       {"流行", "pop"},
	"摇滚":       {"摇滚", "rock"},
	"民谣":       {"民谣", "folk"},
	"电子":       {"电子", "electronic", "edm", "electronic dance"},
	"说唱":       {"说唱", "rap", "hip-hop", "hiphop"},
	"R&B/Soul": {"r&b", "soul", "rnb"},
	"爵士":       {"爵士", "jazz"},
	"古典":       {"古典", "classical"},
	"轻音乐":      {"轻音乐", "easy listening", "instrumental", "light music"},
	"古风":       {"古风", "gufeng", "chinese traditional"},
	"金属":       {"金属", "metal"},
	"后摇":       {"后摇", "post-rock", "postrock"},
	"经典摇滚":     {"经典摇滚", "classic rock"},
	"独立摇滚":     {"独立摇滚", "indie rock"},
	"氛围电子":     {"氛围电子", "ambient"},
	"城市民谣":     {"城市民谣", "city folk"},
	"华语流行":     {"华语", "流行", "mandopop", "chinese pop"},
	"欧美流行":     {"欧美", "流行", "western pop", "pop"},
	"日韩流行":     {"日语", "韩语", "jpop", "kpop"},
}

func roamTagTerms(tag string) []string {
	normalized := strings.ToLower(strings.TrimSpace(tag))
	if normalized == "" {
		return nil
	}
	terms := []string{normalized}
	if synonyms, ok := roamTagSynonyms[tag]; ok {
		for _, term := range synonyms {
			terms = append(terms, strings.ToLower(term))
		}
		return terms
	}
	// A composite tag such as a subgenre matches any known component.
	for key, synonyms := range roamTagSynonyms {
		if strings.Contains(normalized, strings.ToLower(key)) {
			for _, term := range synonyms {
				terms = append(terms, strings.ToLower(term))
			}
		}
	}
	return terms
}
