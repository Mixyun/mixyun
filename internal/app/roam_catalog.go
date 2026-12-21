package app

// The built-in multi-source roam: Mixyun owns the tags, styles and ranking,
// while every enabled playable source contributes candidates. Sources that
// fail or are unavailable are skipped; the local library and local files
// keep roam usable with no plugin installed.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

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

// Roam returns songs of tag to play shuffled, or after what the user liked
// for RoamLiked, ranked by the local taste profile and roam mode.
func (c *Catalog) Roam(ctx context.Context, tag string) ([]media.Track, error) {
	choices, err := c.RoamChoices(ctx, tag)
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
	tag = strings.TrimSpace(tag)
	tracks, err := c.roamCandidates(ctx, tag)
	if err != nil {
		return nil, err
	}
	if c.a.settings != nil {
		if c.a.settings.Get().HideExplicit {
			tracks = media.WithoutExplicit(tracks)
		}
		if c.a.settings.Get().SkipDisliked && c.a.library != nil {
			tracks = withoutDisliked(tracks, c.a.library.Disliked())
		}
	}
	return c.a.orderRoamChoices(ctx, tag, tracks)
}

const roamSourceTimeout = 8 * time.Second

// roamCandidateFetcher is one source of roam candidates. A fallback fetcher is
// only merged when no primary fetcher produced matching tracks, so unmatched
// local or NAS libraries do not flood an online genre roam.
type roamCandidateFetcher struct {
	name     string
	fallback bool
	fetch    func(ctx context.Context, tag string) ([]media.Track, error)
}

// roamCandidates asks every enabled source at once and merges what they
// answer. A failing source is skipped while another answers.
func (c *Catalog) roamCandidates(ctx context.Context, tag string) ([]media.Track, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil, nil
	}
	return collectRoamCandidates(ctx, tag, c.roamCandidateFetchers(tag)...)
}

func collectRoamCandidates(ctx context.Context, tag string, fetchers ...roamCandidateFetcher) ([]media.Track, error) {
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
	var tracks []media.Track
	var fallbackTracks []media.Track
	var firstErr error
	for i, source := range fetchers {
		if errs[i] != nil {
			if firstErr == nil {
				firstErr = errs[i]
			}
			continue
		}
		if source.fallback {
			fallbackTracks = append(fallbackTracks, results[i]...)
		} else {
			tracks = append(tracks, results[i]...)
		}
	}
	if len(tracks) > 0 {
		return tracks, nil
	}
	if len(fallbackTracks) > 0 {
		return fallbackTracks, nil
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
	var out []roamCandidateFetcher
	add := func(name string, fetch func(context.Context, string) ([]media.Track, error)) {
		out = append(out, roamCandidateFetcher{name: name, fetch: fetch})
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
		add("youtube", func(ctx context.Context, _ string) ([]media.Track, error) {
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
		add("spotify", func(ctx context.Context, _ string) ([]media.Track, error) {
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
		add("navidrome", func(ctx context.Context, _ string) ([]media.Track, error) {
			found, err := a.navidrome.SearchTracks(ctx, tag)
			return found.Tracks, err
		})
	}

	// Jellyfin, when a music library is selected.
	if tag != RoamLiked && a.jellyfinSearchReady() && a.roamMediaOn(media.SourceJellyfin) {
		add("jellyfin", func(ctx context.Context, _ string) ([]media.Track, error) {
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
		add("plugin:"+string(source), func(ctx context.Context, tag string) ([]media.Track, error) {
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

func (a *App) trackSourceEnabled(track media.Track) bool {
	src := track.RecordingSource()
	if src == "" {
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
			if a.trackSourceEnabled(track) {
				out = append(out, track)
			}
		}
		return out, nil
	}
	var pool []media.Track
	appendAllowed := func(tracks []media.Track) {
		for _, track := range tracks {
			if a.trackSourceEnabled(track) {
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
