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

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/kugou"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/lyrics"
)

// shelfTimeout bounds how long the home page waits for each service.
const shelfTimeout = 15 * time.Second

// Catalog searches and browses every service.
type Catalog struct{ a *App }

// SearchResponse holds what each service found.
type SearchResponse struct {
	Additional map[media.Source]media.SearchResults `json:"additional,omitempty"`
	YouTube    media.SearchResults                  `json:"youtube"`
	NetEase    media.SearchResults                  `json:"netease"`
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

// Search searches NetEase Cloud Music, and Spotify when the user signed in, and
// keeps the query among the recent searches.
func (c *Catalog) Search(ctx context.Context, query string) (SearchResponse, error) {
	return c.SearchProgress(ctx, query, nil)
}

func (c *Catalog) SearchProgress(ctx context.Context, query string, publish func(catalog.SearchUpdate)) (SearchResponse, error) {
	res, err := c.runSearch(ctx, query, publish)
	if query = strings.TrimSpace(query); err == nil && query != "" {
		c.a.library.AddSearch(query)
	}
	return res, err
}

// search searches NetEase Cloud Music and YouTube Music, and Spotify when
// the user signed in: an AI assistant's searches aren't the user's own. It
// fails only when every service searched did.
func (c *Catalog) search(ctx context.Context, query string) (SearchResponse, error) {
	return c.runSearch(ctx, query, nil)
}

// SearchBuiltin searches only Mixyun's own services. Plugin catalog bindings
// use it: a plugin source's search callback may itself call
// api.catalog.search, and searching every source there would recurse into
// that callback again. It does not add the query to the user's recent
// searches, which belong to a search the user asked for.
func (c *Catalog) SearchBuiltin(ctx context.Context, query string) (SearchResponse, error) {
	coreRes, err := catalog.SearchProgress(ctx, query, c.builtinSearchFuncs(), nil)
	return searchResponseOf(coreRes), err
}

// builtinSearchFuncs is the services Mixyun provides itself, without the
// plugin sources that searchFuncs adds.
func (c *Catalog) builtinSearchFuncs() catalog.SearchFuncs {
	fn := catalog.SearchFuncs{Settings: c.a.settings.Get(), SpotifySignedIn: c.a.spotify.SignedIn()}
	fn.Register(media.SourceNetEase, c.a.netease.Search)
	fn.Register(media.SourceBilibili, bilibili.Search)
	fn.Register(media.SourceQQMusic, qqmusic.Search)
	if c.a.jellyfinSearchReady() {
		fn.Register(media.SourceJellyfin, c.a.jellyfinSearch)
	}
	fn.Register(media.SourceKugou, kugou.Search)
	fn.Register(media.SourceYouTube, c.a.youtube.SearchAll)
	fn.Register(media.SourceSpotify, func(ctx context.Context, q string) (media.SearchResults, error) {
		return c.a.spotify.Search(ctx, q, c.a.spotifyUserID(ctx))
	})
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
			tracks, err := c.a.PluginSources().Search(ctx, source, q)
			out := emptyResults()
			out.Tracks = tracks
			return out, err
		})
	}
	return fn
}

func (c *Catalog) RetrySource(ctx context.Context, query string, source media.Source) (media.SearchResults, error) {
	return c.searchFuncs().Retry(ctx, query, source)
}

func (c *Catalog) runSearch(ctx context.Context, query string, publish func(catalog.SearchUpdate)) (SearchResponse, error) {
	coreRes, err := catalog.SearchProgress(ctx, query, c.searchFuncs(), publish)
	return searchResponseOf(coreRes), err
}

func searchResponseOf(coreRes catalog.SearchResponse) SearchResponse {
	bySource := map[media.Source]media.SearchResults{
		media.SourceYouTube:   coreRes.YouTube,
		media.SourceNetEase:   coreRes.NetEase,
		media.SourceSpotify:   coreRes.Spotify,
		media.SourceFile:      coreRes.Local,
		media.SourceNavidrome: coreRes.Navidrome,
	}
	for source, results := range coreRes.Additional {
		bySource[source] = results
	}
	return SearchResponse{
		Additional:      coreRes.Additional,
		YouTube:         coreRes.YouTube,
		NetEase:         coreRes.NetEase,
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
	if query == "" {
		return emptyResults(), nil
	}
	return c.a.youtube.SearchWeb(ctx, query)
}

// BilibiliParts lists a Bilibili video's pages in page order, by its BV ID:
// a search of the ID lists them too, and a track's menu plays them from the
// page chosen on through the whole video. The pages keep their CIDs, so a
// reordered upload plays the same recordings.
func (c *Catalog) BilibiliParts(ctx context.Context, id string) ([]media.Track, error) {
	if !c.a.settings.Get().MediaOn(media.SourceBilibili) {
		return nil, errors.New("Bilibili is turned off")
	}
	return bilibili.Parts(ctx, id)
}

// Suggestions returns what to suggest for what the user typed: the
// searches, songs, albums, artists and playlists of NetEase Cloud Music and
// YouTube Music in turn, NetEase's first, or the recent searches while
// nothing is typed.
func (c *Catalog) Suggestions(ctx context.Context, input string) (media.Suggestions, error) {
	if strings.TrimSpace(input) == "" {
		return media.Suggestions{Searches: c.a.library.Searches()}, nil
	}
	return sourceSuggestions(ctx, input, c.a.settings.Get(), c.a.netease.Suggestions, c.a.youtube.Suggestions)
}

type suggestFunc func(context.Context, string) (media.Suggestions, error)

func sourceSuggestions(ctx context.Context, input string, config settings.Settings, netease, youtubeMusic suggestFunc) (media.Suggestions, error) {
	useNetEase := media.SourceNetEase.Info().Suggestions && config.MediaOn(media.SourceNetEase)
	useYouTube := media.SourceYouTube.Info().Suggestions && config.MediaOn(media.SourceYouTube)
	switch {
	case !useNetEase && !useYouTube:
		return media.Suggestions{}, nil
	case !useNetEase:
		return youtubeMusic(ctx, input)
	case !useYouTube:
		return netease(ctx, input)
	}
	var (
		wg           sync.WaitGroup
		ne, yt       media.Suggestions
		neErr, ytErr error
	)
	wg.Go(func() { ne, neErr = netease(ctx, input) })
	wg.Go(func() { yt, ytErr = youtubeMusic(ctx, input) })
	wg.Wait()
	if neErr != nil && ytErr != nil {
		return media.Suggestions{}, neErr
	}
	return mergeSuggestions(ne, yt), nil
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
	if !c.a.spotify.SignedIn() {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, shelfTimeout)
	defer cancel()
	me, err := c.a.spotifyProfile(ctx)
	if err != nil {
		return nil, err
	}
	return c.a.spotify.Home(ctx, me.ID)
}

// NetEaseHome returns NetEase Cloud Music's shelves of the home page: the
// user's daily songs, recommended playlists and own playlists once they
// signed in, and the charts.
func (c *Catalog) NetEaseHome(ctx context.Context) ([]media.Shelf, error) {
	ctx, cancel := context.WithTimeout(ctx, shelfTimeout)
	defer cancel()
	return c.a.netease.Home(ctx, c.a.neteaseUserID(ctx))
}

// YouTubeHome returns YouTube Music's shelves of the home page: the
// user's own there once they signed in.
func (c *Catalog) YouTubeHome(ctx context.Context) ([]media.Shelf, error) {
	ctx, cancel := context.WithTimeout(ctx, shelfTimeout)
	defer cancel()
	return c.a.youtube.Home(ctx)
}

// LocalShelves returns the shelves of what the user played and made, as
// the library has them now: the home page shows them first. Their keys
// are "recent" and "mixes".
func (c *Catalog) LocalShelves() []media.Shelf {
	var shelves []media.Shelf
	if recent := c.a.library.RecentTracks(16); len(recent) > 0 {
		items := make([]media.Item, len(recent))
		for i := range recent {
			items[i] = media.Item{Kind: media.ItemTrack, Track: &recent[i]}
		}
		shelves = append(shelves, media.Shelf{Title: "Recently played", Source: media.SourceLocal, Items: items, Key: "recent"})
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

// Album returns an album with its tracks.
func (c *Catalog) Album(ctx context.Context, id string) (media.Album, error) {
	source, native, err := media.ParseID(id)
	if err != nil {
		return media.Album{}, err
	}
	switch source {
	case media.SourceYouTube:
		return c.a.youtube.Album(ctx, native)
	case media.SourceNetEase:
		return c.a.netease.Album(ctx, native)
	case media.SourceNavidrome:
		return c.a.navidrome.Album(ctx, native)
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
	switch source {
	case media.SourceYouTube:
		return c.a.youtube.Artist(ctx, native)
	case media.SourceNetEase:
		return c.a.netease.Artist(ctx, native)
	case media.SourceNavidrome:
		return c.a.navidrome.Artist(ctx, native)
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
// MixMusic: all of them, up to media.MaxTracks, past which it's Cut. A page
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
	if !source.Info().Playlists {
		return media.Playlist{}, fmt.Errorf("no playlist %s", id)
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
	case media.SourceNetEase:
		return a.netease.Playlist(ctx, native, a.neteaseUserID(ctx))
	case media.SourceBilibili:
		return a.biliPage(ctx, native, 1)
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
	if err == nil && c.a.settings.Get().HideExplicit {
		tracks = media.WithoutExplicit(tracks)
	}
	if err != nil || !c.a.settings.Get().SkipDisliked {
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
	var radio func(context.Context, string) ([]media.Track, error)
	switch source {
	case media.SourceNetEase:
		radio = c.a.netease.Similar
	case media.SourceYouTube:
		radio = c.a.youtube.Radio
	default:
		return nil, nil
	}
	tracks, err := radio(ctx, videoID)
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
		log.Printf("mixmusic: the song of %s: %v", video.ID, err)
	}
	return song, err
}

func isSong(t media.Track) bool { return !t.Video }

// videoNote is the note of the lyrics of a music video its song's
// synchronized lyrics don't keep time with, whichever lyrics show.
const videoNote = "Not synced: the song's synced lyrics don't match this video."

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
	s := c.a.settings.Get()
	set := s.Lyrics
	// A nested lookup that left providers out must neither read nor write
	// the ordinary memo: its answer, or one cached before the exclusion,
	// would be served to a desktop lookup that asks every source.
	restricted := NativeOnlyLyrics(ctx)
	kept := track.ID + " " + lyricsSetup(set)
	if rev := c.a.lyricsPluginRevision(); rev > 0 {
		kept += fmt.Sprintf(" plugins=%d", rev)
	}
	// Whether QQ Music is on is part of the key of the lyrics of its own
	// tracks: switched off, they read what the other sources have.
	if _, ok := lyricssources.QQMusicMID(track); ok {
		kept += fmt.Sprintf(" qq=%t", s.SourceOn(media.QQMusicSetting))
	}
	// Whether NetEase Cloud Music is on, and which recording of it a track
	// is matched to, are part of the key of its own lyrics: switched off,
	// they read what the other sources have, and ask it nothing; matched
	// anew to another recording, they aren't the ones kept for this one.
	// The match and the source's switch are taken once, for the key and for
	// the answer kept under it.
	neTrack, neMatched := c.neteaseMatch(track)
	neOn := neMatched && s.SourceOn(media.NetEaseSetting)
	if neMatched {
		kept += fmt.Sprintf(" ne=%t ne_id=%s", neOn, neTrack.ID)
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
	// QQ Music's own lyrics come first for its recordings: they are of
	// that recording, not of a match elsewhere.
	l, ok, err := lyricssources.QQMusicLyrics(ctx, track, s.Customize, c.qqMusicLyrics)
	if err != nil && !errors.Is(err, qqmusic.ErrNoLyrics) {
		log.Printf("mixmusic: the lyrics of %s, on QQ Music: %v", track.ID, err)
	}
	if ok {
		if !restricted {
			c.a.lyricsMemo.put(kept, l)
		}
		return l, nil
	}
	// NetEase Cloud Music's own come first, of its songs and of the
	// tracks matched to one. Kept under the key they are read with.
	if neOn {
		if l, ok := c.neteaseLyricsOf(ctx, track, neTrack); ok {
			if !restricted {
				c.a.lyricsMemo.put(kept, l)
			}
			return l, nil
		}
	}
	q := lyricsQuery(track)
	q.VideoID = c.videoID(track)
	seen := c.a.lyricsTiming.version.Load()
	l, err = c.askLyrics(ctx, track, q, set)
	if err != nil {
		// A track LRCLIB was too busy to look everywhere for, or that a
		// source out of reach may have, reads the same, but the lyrics
		// panel offers to try again.
		if errors.Is(err, lyrics.ErrNotFound) || errors.Is(err, lyrics.ErrNotFoundYet) {
			return lyrics.Lyrics{}, lyricsError{"No lyrics found for this track.", err}
		}
		log.Printf("mixmusic: the lyrics of %s: %v", track.ID, err)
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

// qqMusic returns the client of QQ Music, made at its first use for the
// apps that tests build by hand.
func (c *Catalog) qqMusic() *qqmusic.Client {
	c.a.qqOnce.Do(func() {
		if c.a.qq == nil {
			c.a.qq = qqmusic.New()
		}
	})
	return c.a.qq
}

// qqMusicLyrics returns QQ Music's answer for the lyrics of the recording a
// MID names, asking it once: a song's lyrics and their translation, when it
// has one, come in one answer, which the lyrics and their translation both
// read. Failures aren't kept, and one MID's answer is never another's.
func (c *Catalog) qqMusicLyrics(ctx context.Context, mid string) (qqmusic.SongLyrics, error) {
	if m := c.a.qqLyricsMemo; m != nil {
		if found, ok := m.get(mid); ok {
			return found, nil
		}
	}
	found, err := c.qqMusic().Lyrics(ctx, mid)
	if err != nil {
		return qqmusic.SongLyrics{}, err
	}
	if m := c.a.qqLyricsMemo; m != nil {
		m.put(mid, found)
	}
	return found, nil
}

// qqMusicTranslation returns QQ Music's own translation of its lyrics l of a
// track, line by line for the lines it translates, when QQ Music wrote it in
// the language to. None for lyrics of elsewhere, another language, or a song
// it has no translation of. QQ Music's romanization comes encrypted, so the
// lines stay without one.
func (c *Catalog) qqMusicTranslation(ctx context.Context, track media.Track, l lyrics.Lyrics, to string) (lyrics.Translation, bool) {
	if l.Source != lyricssources.QQMusicSource {
		return lyrics.Translation{}, false
	}
	return c.qqMusicTranslationAny(ctx, track, l, to)
}

// qqMusicTranslationAny aligns QQ Music's own translation of a recording to
// the lyrics l, whatever source l came from: the translation is timed to
// the same recording, so another source's lines of it can carry it.
func (c *Catalog) qqMusicTranslationAny(ctx context.Context, track media.Track, l lyrics.Lyrics, to string) (lyrics.Translation, bool) {
	if c.a.settings == nil || !c.a.settings.Get().Customize.SourceOn(media.QQMusicSetting) {
		return lyrics.Translation{}, false
	}
	mid, ok := lyricssources.QQMusicMID(track)
	if !ok {
		pref := c.LyricsPreference(track)
		qq, found := c.recordingFromPreference(track, pref, media.SourceQQMusic)
		if !found {
			qq, found = c.qqMusicRecording(ctx, track, c.lyricsSettings())
		}
		if !found {
			return lyrics.Translation{}, false
		}
		mid, ok = lyricssources.QQMusicMID(qq)
	}
	if !ok {
		return lyrics.Translation{}, false
	}
	found, err := c.qqMusicLyrics(ctx, mid)
	if err != nil {
		log.Printf("mixmusic: the translation of the lyrics of %s, on QQ Music: %v", track.ID, err)
		return lyrics.Translation{}, false
	}
	return lyricssources.AlignQQMusicTranslation(found, l, to)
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
	if track.Source == media.SourceYouTube {
		return track, nil
	}
	return c.a.matcher.Match(ctx, track)
}

// Explore returns YouTube Music's new albums and singles, trending songs
// and new music videos.
func (c *Catalog) Explore(ctx context.Context) ([]media.Shelf, error) {
	return c.a.youtube.Explore(ctx)
}

// Charts returns YouTube Music's charts: top songs, videos and artists.
func (c *Catalog) Charts(ctx context.Context) ([]media.Shelf, error) {
	return c.a.youtube.Charts(ctx)
}

// Moods returns the moods and the genres to browse YouTube Music by.
func (c *Catalog) Moods(ctx context.Context) ([]youtube.MoodGroup, error) {
	return c.a.youtube.Moods(ctx)
}

// MoodPage is a mood or a genre, with its shelves of playlists.
type MoodPage struct {
	Title   string        `json:"title"`
	Shelves []media.Shelf `json:"shelves"`
}

// Mood returns the page of a mood or a genre, by the params of Moods.
func (c *Catalog) Mood(ctx context.Context, params string) (MoodPage, error) {
	title, shelves, err := c.a.youtube.Mood(ctx, params)
	return MoodPage{Title: title, Shelves: shelves}, err
}

// Related returns what YouTube Music relates to a track: songs, playlists,
// other performances and similar artists. A Spotify track shows what
// relates to its recording on YouTube Music.
func (c *Catalog) Related(ctx context.Context, track media.Track) ([]media.Shelf, error) {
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

// neteaseLyrics returns NetEase Cloud Music's synchronized lyrics of a
// track, if it has them: of the track itself, or of its match there.
func (c *Catalog) neteaseLyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, bool) {
	if !c.sourceOn(settings.SourceNetEase) {
		return lyrics.Lyrics{}, false
	}
	ne, ok := c.neteaseMatch(track)
	if !ok {
		return lyrics.Lyrics{}, false
	}
	return c.neteaseLyricsOf(ctx, track, ne)
}

// neteaseLyricsOf asks NetEase Cloud Music for the lyrics of the recording
// ne of track, as the match was taken once for the key the answer is kept
// under.
func (c *Catalog) neteaseLyricsOf(ctx context.Context, track, ne media.Track) (lyrics.Lyrics, bool) {
	l, _, ok := c.neteaseLyricsAnswer(ctx, track, ne)
	return l, ok
}

// sourceOn reports whether the user left a source on, as the settings say: a
// catalog built without settings, as tests build them, has every source on.
func (c *Catalog) sourceOn(key string) bool {
	return c.a.settings == nil || c.a.settings.Get().SourceOn(key)
}

// neteaseMatch is the NetEase Cloud Music recording a track is, or is
// matched to: its own lyrics are of that recording.
func (c *Catalog) neteaseMatch(track media.Track) (media.Track, bool) {
	ne, ok := c.a.matcher.Matched(track)
	return ne, ok && ne.Source == media.SourceNetEase
}

// neteaseLyricsSource names NetEase Cloud Music as the source of lyrics.
const neteaseLyricsSource = lyricssources.NetEaseSource

// neteaseTranslation returns NetEase Cloud Music's own translation of
// its lyrics l of a track into Chinese, the one language it has them in,
// with their words in Latin letters where it has those: its listeners
// wrote them for the song, line by line. None for lyrics of elsewhere,
// another language, or a song it has no translation of.
func (c *Catalog) neteaseTranslation(ctx context.Context, track media.Track, l lyrics.Lyrics, to string) (lyrics.Translation, bool) {
	if l.Source != neteaseLyricsSource {
		return lyrics.Translation{}, false
	}
	return c.neteaseTranslationAny(ctx, track, l, to)
}

// neteaseTranslationAny aligns NetEase Cloud Music's own translation of a
// recording to lyrics l of another source, when NetEase has the recording.
func (c *Catalog) neteaseTranslationAny(ctx context.Context, track media.Track, l lyrics.Lyrics, to string) (lyrics.Translation, bool) {
	if to != "zh" || !c.sourceOn(settings.SourceNetEase) || c.a.netease == nil {
		return lyrics.Translation{}, false
	}
	ne, ok := c.recordingFromPreference(track, c.LyricsPreference(track), media.SourceNetEase)
	if !ok {
		ne, ok = c.neteaseMatch(track)
	}
	if !ok {
		ne, ok = c.neteaseRecording(ctx, track, c.lyricsSettings())
	}
	if !ok {
		return lyrics.Translation{}, false
	}
	_, native, err := media.ParseID(ne.ID)
	if err != nil {
		return lyrics.Translation{}, false
	}
	found, err := c.a.netease.Lyrics(ctx, native)
	if err != nil {
		return lyrics.Translation{}, false
	}
	tr, _ := lyricssources.AlignNetEaseTranslation(found, l, to)
	some := false
	for _, line := range tr.Lines {
		if line.Text != "" {
			some = true
			break
		}
	}
	return tr, some
}
