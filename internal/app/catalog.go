package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mixyun/mixyun/internal/core/catalog"
	"github.com/mixyun/mixyun/internal/core/lyricssources"
	"github.com/mixyun/mixyun/internal/localfiles"
	"github.com/mixyun/mixyun/internal/match"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/recommend"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/internal/spotify"
	"github.com/mixyun/mixyun/internal/youtube"
	"github.com/mixyun/mixyun/lyrics"
)

// shelfTimeout bounds how long the home page waits for each service.
const shelfTimeout = 15 * time.Second

var errSourceUnavailable = errors.New("source disabled")

// Catalog searches and browses every service.
type Catalog struct{ a *App }

// SearchResponse holds what each service found.
type SearchResponse struct {
	// A typeahead result can later serve a submitted search from the cache.
	preview    bool
	Additional map[media.Source]media.SearchResults `json:"additional,omitempty"`
	YouTube    media.SearchResults                  `json:"youtube"`
	Spotify    media.SearchResults                  `json:"spotify"`
	// SpotifySignedIn tells whether Spotify was searched.
	SpotifySignedIn bool `json:"spotifySignedIn"`
	// Errors are the services' errors, for those that failed.
	Errors []string `json:"errors"`
	// Aggregated merges the tracks of every service into logical songs,
	// keeping each platform's original entry and source.
	Aggregated []match.AggregatedTrack `json:"aggregated,omitempty"`
}

func emptyResults() media.SearchResults {
	return catalog.EmptyResults()
}

// Search searches YouTube Music, Spotify when the user signed in and the
// plugin sources, and keeps the query among the recent searches.
func (c *Catalog) Search(ctx context.Context, query string) (SearchResponse, error) {
	return c.SearchProgress(ctx, query, nil)
}

func (c *Catalog) SearchProgress(ctx context.Context, query string, publish func(catalog.SearchUpdate)) (SearchResponse, error) {
	res, err := c.SearchPreview(ctx, query, publish)
	if err == nil {
		c.CommitSearch(query, &res)
	}
	return res, err
}

// CommitSearch records a successful preview once the user submits it.
func (c *Catalog) CommitSearch(query string, res *SearchResponse) {
	if res.preview {
		c.a.library.AddSearch(query)
		res.preview = false
	}
}

// search searches YouTube Music, Spotify when the user signed in and the
// plugin sources: an AI assistant's searches aren't the user's own. It
// fails only when every service searched did.
func (c *Catalog) search(ctx context.Context, query string) (SearchResponse, error) {
	return c.SearchPreview(ctx, query, nil)
}

// SearchBuiltin searches only MixYun's own services. Plugin catalog bindings
// use it: a plugin source's search callback may itself call
// api.catalog.search, and searching every source there would recurse into
// that callback again. It does not add the query to the user's recent
// searches, which belong to a search the user asked for.
func (c *Catalog) SearchBuiltin(ctx context.Context, query string) (SearchResponse, error) {
	coreRes, err := catalog.SearchProgress(ctx, query, c.builtinSearchFuncs(), nil)
	return searchResponseOf(coreRes), err
}

// builtinSearchFuncs is the services MixYun provides itself, without the
// plugin sources that searchFuncs adds.
func (c *Catalog) builtinSearchFuncs() catalog.SearchFuncs {
	st := c.a.currentSettings()
	fn := catalog.SearchFuncs{Settings: st, SpotifySignedIn: st.MediaOn(media.SourceSpotify) && c.a.spotify.SignedIn()}
	providers := catalog.ProviderSearch{Registry: c.a.PluginSources()}
	if fn.Settings.MediaOn(media.SourceNavidrome) && c.a.navidromeAccount().SignedIn {
		fn.Register(media.SourceNavidrome, providers.Navidrome(c.a.navidrome))
	}
	if fn.Settings.MediaOn(media.SourceJellyfin) && c.a.jellyfinSearchReady() {
		fn.Register(media.SourceJellyfin, c.a.jellyfinSearch)
	}
	fn.Register(media.SourceYouTube, providers.Music(c.a.youtube))
	fn.Register(media.SourceSpotify, providers.Spotify(c.a.spotify, c.a.spotifyUserID))
	return fn
}

func (c *Catalog) searchFuncs() catalog.SearchFuncs {
	fn := c.builtinSearchFuncs()
	// Plugin sources are searched through the same generic bridge as the
	// built-in services; each supplies its own results, and the bridge has
	// already validated them.
	for _, entry := range c.a.PluginSources().List() {
		source := entry.Source
		fn.Register(source, func(ctx context.Context, q string) (media.SearchResults, error) {
			results, err := c.a.PluginSources().SearchCatalog(ctx, source, q)
			out := emptyResults()
			out.Tracks, out.Playlists, out.NextTracks = results.Tracks, results.Playlists, results.NextTracks
			return out, err
		})
	}
	return fn
}

func (c *Catalog) RetrySource(ctx context.Context, query string, source media.Source) (media.SearchResults, error) {
	return c.searchFuncs().Retry(ctx, query, source)
}

// SearchPreview searches enabled sources as the user types, without adding
// intermediate queries to the user's search history.
func (c *Catalog) SearchPreview(ctx context.Context, query string, publish func(catalog.SearchUpdate)) (SearchResponse, error) {
	coreRes, err := catalog.SearchProgress(ctx, query, c.searchFuncs(), publish)
	res := searchResponseOf(coreRes)
	res.preview = err == nil
	return res, err
}

func searchResponseOf(coreRes catalog.SearchResponse) SearchResponse {
	bySource := map[media.Source]media.SearchResults{
		media.SourceYouTube:   coreRes.YouTube,
		media.SourceSpotify:   coreRes.Spotify,
		media.SourceFile:      coreRes.Local,
		media.SourceNavidrome: coreRes.Navidrome,
	}
	for source, results := range coreRes.Additional {
		bySource[source] = results
	}
	if nd := coreRes.Navidrome; len(nd.Tracks) > 0 || len(nd.Albums) > 0 || len(nd.Artists) > 0 {
		if coreRes.Additional == nil {
			coreRes.Additional = make(map[media.Source]media.SearchResults)
		}
		coreRes.Additional[media.SourceNavidrome] = coreRes.Navidrome
	}
	return SearchResponse{
		Additional:      coreRes.Additional,
		YouTube:         coreRes.YouTube,
		Spotify:         coreRes.Spotify,
		SpotifySignedIn: coreRes.SpotifySignedIn,
		Errors:          coreRes.Errors,
		Aggregated:      match.AggregateMap(bySource),
	}
}

// SearchYouTube searches YouTube itself, not its music catalog: the videos
// of the website, as tutorials, vlogs and live streams, which YouTube Music
// doesn't list. It is asked apart from Search, so that a slow or blocked
// youtube.com never holds up a search of the music catalog.
func (c *Catalog) SearchYouTube(ctx context.Context, query string) (media.SearchResults, error) {
	query = strings.TrimSpace(query)
	if query == "" || !c.sourceOn(settings.SourceYouTube) {
		return emptyResults(), nil
	}
	return (catalog.ProviderSearch{Registry: c.a.PluginSources()}).Videos(ctx, c.a.youtube, query)
}

// Suggestions returns what to suggest for what the user typed: the
// searches, songs, albums, artists and playlists of YouTube Music and the
// plugin sources that offer them in turn, or the recent searches while
// nothing is typed.
func (c *Catalog) Suggestions(ctx context.Context, input string) (media.Suggestions, error) {
	if strings.TrimSpace(input) == "" {
		return media.Suggestions{Searches: c.a.library.Searches()}, nil
	}
	config := c.a.currentSettings()
	var sources []suggestFunc
	if media.SourceYouTube.Info().Suggestions && config.MediaOn(media.SourceYouTube) {
		sources = append(sources, c.a.youtube.Suggestions)
	}
	for _, entry := range c.a.PluginSources().List() {
		if !entry.Suggestions {
			continue
		}
		source := entry.Source
		sources = append(sources, func(ctx context.Context, q string) (media.Suggestions, error) {
			return c.a.PluginSources().Suggestions(ctx, source, q)
		})
	}
	return runSuggestions(ctx, input, sources...)
}

type suggestFunc func(context.Context, string) (media.Suggestions, error)

func sourceSuggestions(ctx context.Context, input string, config settings.Settings, youtubeMusic suggestFunc) (media.Suggestions, error) {
	var sources []suggestFunc
	if media.SourceYouTube.Info().Suggestions && config.MediaOn(media.SourceYouTube) {
		sources = append(sources, youtubeMusic)
	}
	return runSuggestions(ctx, input, sources...)
}

// runSuggestions asks every source at once and merges those that answered. It
// fails only when every source that was asked failed.
func runSuggestions(ctx context.Context, input string, sources ...suggestFunc) (media.Suggestions, error) {
	if len(sources) == 0 {
		return media.Suggestions{}, nil
	}
	results := make([]media.Suggestions, len(sources))
	errs := make([]error, len(sources))
	var wg sync.WaitGroup
	for i, ask := range sources {
		wg.Go(func() { results[i], errs[i] = ask(ctx, input) })
	}
	wg.Wait()
	lists := make([]media.Suggestions, 0, len(sources))
	var firstErr error
	for i := range sources {
		if errs[i] != nil {
			if firstErr == nil {
				firstErr = errs[i]
			}
			continue
		}
		lists = append(lists, results[i])
	}
	if len(lists) == 0 {
		return media.Suggestions{}, firstErr
	}
	return mergeSuggestions(lists...), nil
}

// mergeSuggestions takes the suggestions of each in turn, the first's
// leading, keeping one of the searches that differ only in case.
func mergeSuggestions(lists ...media.Suggestions) media.Suggestions {
	return catalog.MergeSuggestions(lists...)
}

// SpotifyHome returns Spotify's shelves of the home page, made of the
// user's library there, or none while they aren't signed in. The home
// page shows the user's own first, from LocalShelves, then these, then
// YouTube Music's.
func (c *Catalog) SpotifyHome(ctx context.Context) ([]media.Shelf, error) {
	if !c.sourceOn(settings.SourceSpotify) || !c.a.spotify.SignedIn() {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, shelfTimeout)
	defer cancel()
	me, err := c.a.spotifyProfile(ctx)
	if err != nil {
		return nil, err
	}
	var plan []spotify.HomeShelf
	if err := c.a.PluginSources().CallProvider(ctx, settings.SourceSpotify, "home", nil, &plan); err != nil {
		return nil, err
	}
	return c.a.spotify.HomeShelves(ctx, me.ID, plan)
}

// YouTubeHome returns YouTube Music's shelves of the home page: the
// user's own there once they signed in.
func (c *Catalog) YouTubeHome(ctx context.Context) ([]media.Shelf, error) {
	if !c.sourceOn(settings.SourceYouTubeMusic) {
		return nil, errSourceUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, shelfTimeout)
	defer cancel()
	var plan struct{ Pages int }
	if err := c.a.PluginSources().CallProvider(ctx, settings.SourceYouTubeMusic, "home", nil, &plan); err != nil {
		return nil, err
	}
	return c.a.youtube.HomePages(ctx, plan.Pages)
}

// LocalShelves returns the shelves of what the user played and made, as
// the library has them now: the home page shows them first. Their keys
// are "recent", "recommendations" and "mixes".
func (c *Catalog) LocalShelves() []media.Shelf {
	var shelves []media.Shelf
	if recent := c.a.library.RecentTracks(16); len(recent) > 0 {
		shelves = append(shelves, media.Shelf{Title: "Recently played", Source: media.SourceLocal, Items: shelfTrackItems(recent), Key: "recent"})
	}
	if recommended := c.dailyRecommendations(); len(recommended) > 0 {
		shelves = append(shelves, media.Shelf{
			Title: "MixYun Recommendations", Subtitle: "Based on your listening", Source: media.SourceLocal,
			Key: "recommendations", Items: shelfTrackItems(recommended),
		})
	}
	if playlists := c.a.library.Playlists(); len(playlists) > 0 {
		items := make([]media.Item, len(playlists))
		for i := range playlists {
			items[i] = media.Item{Kind: media.ItemPlaylist, Playlist: &playlists[i]}
		}
		shelves = append(shelves, media.Shelf{Title: "Your mixes", Source: media.SourceLocal, Items: items, Key: "mixes"})
	}
	return shelves
}

func shelfTrackItems(tracks []media.Track) []media.Item {
	items := make([]media.Item, len(tracks))
	for i := range tracks {
		items[i] = media.Item{Kind: media.ItemTrack, Track: &tracks[i]}
	}
	return items
}

// dailyRecommendations builds a private, local shelf from the library's
// likes and listening history. It deliberately uses the same ranker as Roam
// so Home and autoplay learn the same taste, while remaining useful when the
// optional learning switch is off.
func (c *Catalog) dailyRecommendations() []media.Track {
	a := c.a
	if a == nil || a.library == nil {
		return nil
	}
	liked := a.library.Liked()
	history := a.library.History(1000)
	candidates := make([]media.Track, 0, len(liked)+len(history))
	candidates = append(candidates, liked...)
	listening := make([]recommend.Listening, 0, len(history))
	played := make(map[string]bool, len(history))
	for _, play := range history {
		candidates = append(candidates, play.Track)
		listening = append(listening, recommend.Listening{Track: play.Track, At: play.PlayedAt})
		played[play.Track.ID] = true
	}
	for _, tracks := range a.roamPlaylists() {
		candidates = append(candidates, tracks...)
	}
	candidates = c.filterRoam(candidates, nil)
	candidates = slices.DeleteFunc(candidates, func(t media.Track) bool { return !a.trackSourceEnabled(t) })
	choices := recommend.Rank(candidates, recommend.RankOptions{
		Mode:         a.RoamMode(),
		Now:          a.nowTime(),
		Personal:     true,
		Profile:      a.taste,
		LibraryLikes: liked,
		Played:       played,
		Listening:    listening,
		Disliked:     a.library.Disliked(),
		Limit:        40,
	})
	tracks := make([]media.Track, len(choices))
	for i, choice := range choices {
		tracks[i] = choice.Track
	}
	return tracks
}

// Album returns an album with its tracks.
func (c *Catalog) Album(ctx context.Context, id string) (media.Album, error) {
	source, native, err := media.ParseID(id)
	if err != nil {
		return media.Album{}, err
	}
	if !c.a.mediaOn(source) {
		return media.Album{}, errSourceUnavailable
	}
	if _, _, ok := media.ParsePluginSource(source); ok {
		return c.a.PluginSources().Album(ctx, source, native)
	}
	switch source {
	case media.SourceYouTube:
		return c.a.youtube.Album(ctx, native)
	case media.SourceNavidrome:
		return (catalog.ProviderSearch{Registry: c.a.PluginSources()}).NavidromeAlbum(ctx, c.a.navidrome, native)
	case media.SourceSpotify:
		a, err := c.a.spotify.Album(ctx, native)
		if err == nil {
			a.Saved = c.a.spotifyHas(ctx, spotify.URI("album", native))
		}
		return a, err
	case media.SourceFile:
		if a, ok := c.a.localFiles.Album(id); ok {
			return a, nil
		}
		return media.Album{}, errors.New("this album is no longer on this computer")
	}
	return media.Album{}, fmt.Errorf("no album %s", id)
}

// Artist returns an artist's page.
func (c *Catalog) Artist(ctx context.Context, id string) (media.Artist, error) {
	source, native, err := media.ParseID(id)
	if err != nil {
		return media.Artist{}, err
	}
	if !c.a.mediaOn(source) {
		return media.Artist{}, errSourceUnavailable
	}
	if _, _, ok := media.ParsePluginSource(source); ok {
		return c.a.PluginSources().Artist(ctx, source, native)
	}
	switch source {
	case media.SourceYouTube:
		return c.a.youtube.Artist(ctx, native)
	case media.SourceNavidrome:
		return (catalog.ProviderSearch{Registry: c.a.PluginSources()}).NavidromeArtist(ctx, c.a.navidrome, native)
	case media.SourceSpotify:
		a, err := c.a.spotify.Artist(ctx, native)
		if err == nil {
			a.Following = c.a.spotifyHas(ctx, spotify.URI("artist", native))
		}
		return a, err
	case media.SourceFile:
		if a, ok := c.a.localFiles.Artist(id); ok {
			return a, nil
		}
		return media.Artist{}, errors.New("this artist's music is no longer on this computer")
	}
	return media.Artist{}, fmt.Errorf("no artist %s", id)
}

// Playlist returns a playlist with its tracks, of any service or made in
// MixYun: all of them, up to media.MaxTracks, past which it's Cut. A page
// of them that still fails after a few tries fails it.
func (c *Catalog) Playlist(ctx context.Context, id string) (media.Playlist, error) {
	return c.a.wholePlaylist(ctx, id)
}

// playlist returns a playlist with its first page of tracks, which readOn
// reads on from.
func (a *App) playlist(ctx context.Context, id string) (media.Playlist, error) {
	source, native, err := media.ParseID(id)
	if err != nil {
		return media.Playlist{}, err
	}
	if !a.mediaOn(source) {
		return media.Playlist{}, errSourceUnavailable
	}
	if !source.Info().Playlists {
		return media.Playlist{}, fmt.Errorf("no playlist %s", id)
	}
	if _, _, ok := media.ParsePluginSource(source); ok {
		return a.PluginSources().PlaylistStart(ctx, source, native)
	}
	switch source {
	case media.SourceYouTube:
		p, err := a.youtube.Playlist(ctx, native)
		// YouTube Music shows a collaborator the page of a playlist they
		// collaborate on without its tools, as to anyone: it offers it to
		// add to, which tells.
		if err == nil && p.Collaborative && !p.Mine && !p.Editable {
			if targets, terr := a.youtube.PlaylistsToAddTo(ctx); terr == nil && targets[native] {
				p.Editable = true
			}
		}
		return p, err
	case media.SourceSpotify:
		p, err := a.spotify.Playlist(ctx, native, a.spotifyUserID(ctx))
		// One of others, whose tracks Spotify doesn't show apps, or one of
		// Spotify's own, which it shows nothing of, keeps the rest of its
		// page, Save among it.
		if (err == nil || errors.Is(err, spotify.ErrPlaylistUnavailable) || errors.Is(err, spotify.ErrPlaylistNotShown)) && !p.Editable {
			p.Saved = a.spotifyHas(ctx, spotify.URI("playlist", native))
		}
		return p, err
	case media.SourceJellyfin:
		return a.jellyfinPlaylist(ctx, native)
	case media.SourceLocal:
		return a.library.Playlist(native)
	}
	return media.Playlist{}, fmt.Errorf("no playlist %s", id)
}

// songWait is how long a radio waits for YouTube Music to find the song of
// a music video, before it goes on without it.
var songWait = 5 * time.Second

// relayTries is how many of the videos in the radio of an upload without
// a song are looked up for a song to carry on from.
const relayTries = 3

// Radio returns tracks like the one given, to play after it. Spotify
// tracks start the radio of their YouTube Music recording.
//
// YouTube Music makes the radio of a music video out of videos, so a video
// starts the radio of its song. An upload without a song, such as a
// cover, starts the radio of the first song its own radio suggests, or
// when it suggests none, of the song of one of its first videos. When
// there is no such song, or YouTube Music doesn't answer, the video's own
// radio stands. The song of the video that plays is left out, so that it
// isn't heard twice.
//
// While the settings skip the songs the user disliked, the radio leaves
// them out.
func (c *Catalog) Radio(ctx context.Context, track media.Track) ([]media.Track, error) {
	tracks, err := c.radioOf(ctx, track)
	// While the settings hide explicit content, the radio leaves out its
	// explicit songs and videos (#427).
	if err == nil && c.a.currentSettings().HideExplicit {
		tracks = media.WithoutExplicit(tracks)
	}
	if err != nil || !c.a.currentSettings().SkipDisliked {
		return tracks, err
	}
	return withoutDisliked(tracks, c.a.library.Disliked()), nil
}

// withoutDisliked leaves out of tracks the songs of disliked: the same
// uploads, and the other uploads of the same songs, which radios take for
// one song.
func withoutDisliked(tracks, disliked []media.Track) []media.Track {
	if len(disliked) == 0 {
		return tracks
	}
	ids := make(map[string]bool, len(disliked))
	songs := make(map[string]bool, len(disliked))
	for _, t := range disliked {
		ids[t.ID] = true
		songs[player.SongKey(t)] = true
	}
	out := make([]media.Track, 0, len(tracks))
	for _, t := range tracks {
		if !ids[t.ID] && !songs[player.SongKey(t)] {
			out = append(out, t)
		}
	}
	return out
}

// radioOf returns YouTube Music's radio of track, or of its recording
// there.
func (c *Catalog) radioOf(ctx context.Context, track media.Track) ([]media.Track, error) {
	if c.a.settings != nil && !c.a.currentSettings().TrackOn(pluginRecording(track)) {
		return nil, errSourceUnavailable
	}
	if src, _, err := media.ParseID(track.ID); err == nil && src.Info().Radio {
		if _, _, ok := media.ParsePluginSource(src); ok {
			return c.radio(ctx, track, []string{track.ID})
		}
	}
	if !c.sourceOn(settings.SourceYouTubeMusic) {
		return nil, errSourceUnavailable
	}
	seed, err := c.a.matcher.Match(ctx, track)
	if err != nil {
		return nil, err
	}
	skip := []string{track.ID, seed.ID}
	if seed.Video {
		song, err := c.songOf(ctx, seed)
		switch {
		case err == nil:
			tracks, err := c.radio(ctx, song, append(skip, song.ID))
			if err != nil || len(tracks) > 0 {
				return tracks, err
			}
		case errors.Is(err, match.ErrNoMatch):
			tracks, err := c.radio(ctx, seed, skip)
			if err != nil {
				return nil, err
			}
			return c.relay(ctx, tracks, skip), nil
		}
		// The song's radio is empty, or YouTube Music didn't find the
		// song in time: the video's own radio, as before.
	}
	return c.radio(ctx, seed, skip)
}

// radio returns YouTube Music's radio of seed, without the tracks whose
// IDs are in skip.
func (c *Catalog) radio(ctx context.Context, seed media.Track, skip []string) ([]media.Track, error) {
	source, videoID, err := media.ParseID(seed.ID)
	if err != nil {
		return nil, err
	}
	if !source.Info().Radio {
		return nil, nil
	}
	var tracks []media.Track
	switch source {
	case media.SourceYouTube:
		tracks, err = c.a.youtube.Radio(ctx, videoID)
	default:
		if _, _, ok := media.ParsePluginSource(source); ok {
			tracks, err = c.a.PluginSources().Radio(ctx, source, seed)
		} else {
			return nil, nil
		}
	}
	if err != nil {
		return nil, err
	}
	out := make([]media.Track, 0, len(tracks))
	for _, t := range tracks {
		if !slices.Contains(skip, t.ID) {
			out = append(out, t)
		}
	}
	return out, nil
}

// relay carries on from tracks, the radio of an upload without a song,
// with a radio of songs: the radio of the first song in it, or when it
// has none, of the song of one of its first videos. It returns tracks
// when there is no such song, or that radio is empty, or YouTube Music
// doesn't answer.
func (c *Catalog) relay(ctx context.Context, tracks []media.Track, skip []string) []media.Track {
	if i := slices.IndexFunc(tracks, isSong); i >= 0 {
		if found, err := c.radio(ctx, tracks[i], skip); err == nil && len(found) > 0 {
			return found
		}
		return tracks
	}
	for _, v := range tracks[:min(len(tracks), relayTries)] {
		song, err := c.songOf(ctx, v)
		if errors.Is(err, match.ErrNoMatch) {
			continue
		}
		if err != nil {
			break // no more waits on a YouTube Music that doesn't answer
		}
		found, err := c.radio(ctx, song, skip)
		if err != nil {
			break
		}
		if len(found) > 0 {
			return found
		}
	}
	return tracks
}

// songOf returns the song of a music video, as Matcher.Song finds it,
// waiting at most songWait.
func (c *Catalog) songOf(ctx context.Context, video media.Track) (media.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, songWait)
	defer cancel()
	song, err := c.a.matcher.Song(ctx, video)
	if err != nil && !errors.Is(err, match.ErrNoMatch) && !errors.Is(err, context.Canceled) {
		log.Printf("mixyun: the song of %s: %v", video.ID, err)
	}
	return song, err
}

func isSong(t media.Track) bool { return !t.Video }

// videoNote is the note of the lyrics of a music video its song's
// synchronized lyrics don't keep time with, whichever lyrics show.
const videoNote = lyricssources.VideoNote

// timeSlack is how much longer or shorter than its song a music video may
// be for the song's synchronized lyrics to keep time with it: YouTube
// Music tells lengths in whole seconds.
const timeSlack = 3 * time.Second

// videoSong returns the song of a music video, for its lyrics, if YouTube
// Music has one.
func (c *Catalog) videoSong(ctx context.Context, video media.Track) (media.Track, bool) {
	if c.a.matcher == nil {
		return media.Track{}, false
	}
	song, err := c.songOf(ctx, video)
	return song, err == nil
}

// keepsTime reports whether lyrics timed for a song keep time with its
// music video: whether the video is as long as the song, give or take
// timeSlack. A longer video, as one that opens with a scene before the
// song, plays every line late. A length nobody tells is taken to fit.
func (c *Catalog) keepsTime(ctx context.Context, video, song media.Track) bool {
	length := time.Duration(video.DurationMs) * time.Millisecond
	if length <= 0 {
		length = c.videoLength(ctx, video)
	}
	if length <= 0 || song.DurationMs <= 0 {
		return true
	}
	off := length - time.Duration(song.DurationMs)*time.Millisecond
	return off.Abs() <= timeSlack
}

// videoLength returns the length of a YouTube video, as YouTube Music's
// radio of it, which starts with it, tells it; 0 when it doesn't, waiting
// at most songWait.
func (c *Catalog) videoLength(ctx context.Context, video media.Track) time.Duration {
	_, id, err := media.ParseID(video.ID)
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, songWait)
	defer cancel()
	tracks, err := c.a.youtube.Radio(ctx, id)
	if err != nil || len(tracks) == 0 || tracks[0].ID != video.ID {
		return 0
	}
	return time.Duration(tracks[0].DurationMs) * time.Millisecond
}

// onlineLyrics returns the lyrics of a track from the sources of lyrics
// that are on, in the user's order (askLyrics), as Lyrics asks them.
func (c *Catalog) onlineLyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, error) {
	s := c.a.currentSettings()
	set := s.Lyrics
	// A nested lookup that left providers out must neither read nor write
	// the ordinary memo: its answer, or one cached before the exclusion,
	// would be served to a desktop lookup that asks every source.
	restricted := NativeOnlyLyrics(ctx)
	kept := track.ID + " " + lyricsSetup(set)
	if rev := c.a.lyricsPluginRevision(); rev > 0 {
		kept += fmt.Sprintf(" plugins=%d", rev)
	}
	if !restricted {
		if l, ok := c.a.lyricsMemo.get(kept); ok {
			return l, nil
		}
	}
	// A file of no artist, as a voice memo, is looked for nowhere.
	if localfiles.NoArtist(track) {
		return lyrics.Lyrics{}, lyricsError{"No lyrics found for this track.", lyrics.ErrNotFound}
	}
	q := lyricsQuery(track)
	q.VideoID = c.videoID(track)
	seen := c.a.lyricsTiming.version.Load()
	l, err := c.askLyrics(ctx, track, q, set)
	if err != nil {
		// A track LRCLIB was too busy to look everywhere for, or that a
		// source out of reach may have, reads the same, but the lyrics
		// panel offers to try again.
		if errors.Is(err, lyrics.ErrNotFound) || errors.Is(err, lyrics.ErrNotFoundYet) {
			return lyrics.Lyrics{}, lyricsError{"No lyrics found for this track.", err}
		}
		log.Printf("mixyun: the lyrics of %s: %v", track.ID, err)
		return lyrics.Lyrics{}, lyricsError{"Lyrics can't be loaded right now. Check your connection, or try again in a moment.", err}
	}
	// A source that named another version of the song, or matched weakly,
	// asks for a rematch across all candidates before the lyrics show.
	if !restricted {
		if cur := lyricssources.NewCandidate("", l, lyricssources.CandidateInfo{}).Scored(track); cur.NeedsRematch() {
			best, err := c.RematchLyrics(ctx, track)
			if err != nil {
				return lyrics.Lyrics{}, err
			}
			l = best.Lyrics
		}
	}
	if l.Language == "" {
		l.Language = lyrics.GuessLanguage(l.Lines)
	}
	// A music video's lyrics change once timed to it (lyricsvideo.go).
	if c.a.lyricsStay(track.ID, seen) && !restricted {
		c.a.lyricsMemo.put(kept, l)
	}
	return l, nil
}

// lrclibLookup asks an LRCLIB provider for a track's lyrics, whether the
// built-in client or a plugin registered under the lrclib source key.
// Unison looks a music video up by its own ID, but LRCLIB has the lyrics of
// its song, timed for it (#290): look the song up instead, and show synced
// lines timed to the video when their times can be matched. Both the legacy
// client and a plugin keep the same behavior this way.
func (c *Catalog) lrclibLookup(ctx context.Context, track media.Track, q lyrics.Query,
	query func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error)) (lyrics.Lyrics, error) {
	song, ofSong := media.Track{}, false
	if track.Video && q.VideoID != "" {
		if song, ofSong = c.videoSong(ctx, track); ofSong {
			q = lyricsQuery(song)
		}
	}
	l, err := query(ctx, track, q)
	if err == nil && l.Synced && ofSong {
		l = c.videoLyrics(ctx, track, song, l)
	}
	return l, err
}

// lrclibLyrics returns LRCLIB's built-in lyrics of a track, with the same
// video handling a plugin of that source gets.
func (c *Catalog) lrclibLyrics(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
	return c.lrclibLookup(ctx, track, q, func(ctx context.Context, _ media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
		return c.a.lyrics.Get(ctx, q)
	})
}

// videoID returns the ID of a track's recording on YouTube, to look its
// lyrics up by: its own, or that of the YouTube Music recording matched
// to it before; "" when there is none yet.
func (c *Catalog) videoID(t media.Track) string {
	yt, ok := t, t.Source == media.SourceYouTube
	if !ok && c.a.matcher != nil {
		yt, ok = c.a.matcher.Matched(t)
	}
	if !ok {
		return ""
	}
	if source, id, err := media.ParseID(yt.ID); err == nil && source == media.SourceYouTube {
		return id
	}
	return ""
}

// lyricsQuery asks for a track: its title without what YouTube adds, as
// "(Official Video)", and its first artist.
func lyricsQuery(t media.Track) lyrics.Query {
	return lyricssources.Query(t)
}

// lyricsError is why a track's lyrics don't show, in the words the lyrics
// panel shows; what it wraps tells a track without lyrics from a failure
// worth trying again.
type lyricsError struct {
	text string
	err  error
}

func (e lyricsError) Error() string { return e.text }
func (e lyricsError) Unwrap() error { return e.err }

// youtubeLyrics returns YouTube Music's lyrics of a track, or of its
// recording there.
func (c *Catalog) youtubeLyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, error) {
	yt, err := c.youtubeRecording(ctx, track)
	if err != nil {
		return lyrics.Lyrics{}, err
	}
	_, videoID, err := media.ParseID(yt.ID)
	if err != nil {
		return lyrics.Lyrics{}, err
	}
	if yt.Source != media.SourceYouTube {
		return lyrics.Lyrics{}, lyrics.ErrNotFound
	}
	text, source, err := c.a.youtube.Lyrics(ctx, videoID)
	if err != nil {
		return lyrics.Lyrics{}, err
	}
	return lyrics.Plain(text, strings.TrimPrefix(source, "Source: ")), nil
}

// youtubeRecording returns the recording of a track on YouTube: the track
// itself, or the one matched to it there.
func (c *Catalog) youtubeRecording(ctx context.Context, track media.Track) (media.Track, error) {
	if !c.sourceOn(settings.SourceYouTubeMusic) {
		return media.Track{}, errSourceUnavailable
	}
	switch track.RecordingSource() {
	case media.SourceYouTube:
		track.Source = media.SourceYouTube
		return track, nil
	case media.SourceSpotify:
		return c.a.matcher.Match(ctx, track)
	default:
		// Other native streams (including Navidrome) aren't YouTube IDs.
		return media.Track{}, errNotAsked
	}
}

// Explore returns YouTube Music's new albums and singles, trending songs
// and new music videos.
func (c *Catalog) Explore(ctx context.Context) ([]media.Shelf, error) {
	if !c.sourceOn(settings.SourceYouTubeMusic) {
		return nil, errSourceUnavailable
	}
	return c.a.youtube.Explore(ctx)
}

// Charts returns YouTube Music's charts: top songs, videos and artists.
func (c *Catalog) Charts(ctx context.Context) ([]media.Shelf, error) {
	if !c.sourceOn(settings.SourceYouTubeMusic) {
		return nil, errSourceUnavailable
	}
	return c.a.youtube.Charts(ctx)
}

// Moods returns the moods and the genres to browse YouTube Music by.
func (c *Catalog) Moods(ctx context.Context) ([]youtube.MoodGroup, error) {
	if !c.sourceOn(settings.SourceYouTubeMusic) {
		return nil, errSourceUnavailable
	}
	return c.a.youtube.Moods(ctx)
}

// MoodPage is a mood or a genre, with its shelves of playlists.
type MoodPage struct {
	Title   string        `json:"title"`
	Shelves []media.Shelf `json:"shelves"`
}

// Mood returns the page of a mood or a genre, by the params of Moods.
func (c *Catalog) Mood(ctx context.Context, params string) (MoodPage, error) {
	if !c.sourceOn(settings.SourceYouTubeMusic) {
		return MoodPage{}, errSourceUnavailable
	}
	title, shelves, err := c.a.youtube.Mood(ctx, params)
	return MoodPage{Title: title, Shelves: shelves}, err
}

// Related returns what YouTube Music relates to a track: songs, playlists,
// other performances and similar artists. A Spotify track shows what
// relates to its recording on YouTube Music.
func (c *Catalog) Related(ctx context.Context, track media.Track) ([]media.Shelf, error) {
	if !c.sourceOn(settings.SourceYouTubeMusic) {
		return nil, errSourceUnavailable
	}
	seed, err := c.a.matcher.Match(ctx, track)
	if err != nil {
		return nil, err
	}
	if shelves, ok := c.a.related.get(seed.ID); ok {
		return shelves, nil
	}
	_, videoID, err := media.ParseID(seed.ID)
	if err != nil {
		return nil, err
	}
	shelves, err := c.a.youtube.Related(ctx, videoID)
	if err != nil {
		return nil, err
	}
	c.a.related.put(seed.ID, shelves)
	return shelves, nil
}

// sourceOn checks the current plugin inventory.
func (c *Catalog) sourceOn(key string) bool {
	return c.a.sourceOn(key)
}
