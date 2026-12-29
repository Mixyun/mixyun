// Package control serves terminal requests in the process that owns
// the library. Only compact, public track fields cross the local connection.
package control

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

type Request struct {
	IDs      *[]string    `json:"ids,omitempty"`
	Argument string       `json:"argument,omitempty"`
	Index    int          `json:"index,omitempty"`
	To       int          `json:"to,omitempty"`
	UID      string       `json:"uid,omitempty"`
	ToUID    string       `json:"to_uid,omitempty"`
	Command  string       `json:"command"`
	Query    string       `json:"query,omitempty"`
	ID       string       `json:"id,omitempty"`
	Source   media.Source `json:"source,omitempty"`
	Limit    int          `json:"limit,omitempty"`
	Offset   int          `json:"offset,omitempty"`
	Value    float64      `json:"value,omitempty"`
	// Track names the track a track-lyrics request asks about.
	Track *Track `json:"track,omitempty"`
}

type Track struct {
	UID      string       `json:"uid,omitempty"`
	ID       string       `json:"id"`
	Source   media.Source `json:"source"`
	Title    string       `json:"title"`
	Artist   string       `json:"artist"`
	Album    string       `json:"album,omitempty"`
	Duration int          `json:"duration_ms"`
}

func describe(t media.Track) Track {
	album := ""
	if t.Album != nil {
		album = t.Album.Name
	}
	return Track{ID: t.ID, Source: t.RecordingSource(), Title: t.Title, Artist: t.ArtistNames(), Album: album, Duration: t.DurationMs}
}

// Source describes an enabled, searchable music source.
type Source struct {
	ID            media.Source `json:"id"`
	Name          string       `json:"name"`
	Plugin        string       `json:"plugin,omitempty"`
	SelectQuality bool         `json:"select_quality,omitempty"`
	Lyrics        bool         `json:"lyrics,omitempty"`
	Album         bool         `json:"album,omitempty"`
	Artist        bool         `json:"artist,omitempty"`
	Playlist      bool         `json:"playlist,omitempty"`
	Radio         bool         `json:"radio,omitempty"`
	Suggestions   bool         `json:"suggestions,omitempty"`
}

type Status struct {
	Playing  bool   `json:"playing"`
	Loading  bool   `json:"loading"`
	Waiting  bool   `json:"waiting"`
	Track    *Track `json:"track"`
	Position int64  `json:"position_ms"`
	Duration int64  `json:"duration_ms"`
	Volume   int    `json:"volume"`
	Muted    bool   `json:"muted"`
	Index    int    `json:"index"`
	Total    int    `json:"total"`
	Error    string `json:"error,omitempty"`
}

// LyricSource is a track's lyrics and how far they shift against the audio,
// earlier above 0, in milliseconds.
type LyricSource struct {
	Lyrics lyrics.Lyrics
	// OffsetMs is how far the lyrics show moved from the song's time,
	// earlier above 0, in milliseconds, at the track's own speed: the
	// track's own timing and EveryMs.
	OffsetMs int
	// EveryMs is the part of OffsetMs that is the settings' timing of every
	// song, which is of the song's time and so moves with the speed the
	// track plays at, as the desktop's lyricsShift moves it.
	EveryMs int
}

// Lyric is the line of a track's lyrics at the position the player last
// reported, and the states in which there is no line.
type Lyric struct {
	State      string `json:"state"`
	TrackID    string `json:"track_id,omitempty"`
	Source     string `json:"source,omitempty"`
	Synced     bool   `json:"synced"`
	PositionMs int64  `json:"position_ms"`
	OffsetMs   int    `json:"offset_ms,omitempty"`
	Line       string `json:"line"`
	LineIndex  int    `json:"line_index"`
	LineTimeMs int    `json:"line_time_ms,omitempty"`
}

// The states of Lyric.State.
const (
	// LyricNoTrack is the state when no track is playing.
	LyricNoTrack = "no_track"
	// LyricSynced has timed lyrics; Line is the line sung at PositionMs.
	LyricSynced = "synced"
	// LyricUnsynced has lyrics without times: there is no current line.
	LyricUnsynced = "unsynced"
	// LyricInstrumental marks a track whose lyrics are instrumental.
	LyricInstrumental = "instrumental"
	// LyricNone marks a track with no lyrics.
	LyricNone = "none"
	// LyricTrackChanged means the track changed while its lyrics were asked
	// for: the answer is not the new track's, and Line is empty.
	LyricTrackChanged = "track_changed"
)

type Response struct {
	Event     string                 `json:"event,omitempty"`
	Accounts  []Account              `json:"accounts,omitempty"`
	Liked     *bool                  `json:"liked,omitempty"`
	AutoPause *bool                  `json:"auto_pause,omitempty"`
	Quality   settings.Quality       `json:"quality,omitempty"`
	Output    *settings.OutputDevice `json:"output,omitempty"`
	Devices   []Device               `json:"devices,omitempty"`
	OK        bool                   `json:"ok"`
	Error     string                 `json:"error,omitempty"`
	Instance  string                 `json:"instance,omitempty"`
	Status    *Status                `json:"status,omitempty"`
	Lyrics    *Lyric                 `json:"lyrics,omitempty"`
	Playlists []Playlist             `json:"playlists,omitempty"`
	Playlist  *Playlist              `json:"playlist,omitempty"`
	Page      *Page                  `json:"page,omitempty"`
	Tracks    []Track                `json:"tracks"`
	Sources   []Source               `json:"sources,omitempty"`
	Failed    []media.Source         `json:"failed_sources,omitempty"`
	// TrackLyrics are the full lyrics of a track-lyrics request.
	TrackLyrics *lyrics.Lyrics `json:"track_lyrics,omitempty"`
}

type Service struct {
	BuiltinAccounts func() []Account
	Local           LocalLibrary
	AsSong          func(media.Track) media.Track
	Devices         func(context.Context) ([]Device, error)
	UpdateAudio     func(func(*settings.Settings)) error
	Player          *player.Player
	Settings        func() settings.Settings
	Search          func(media.Source) catalog.SearchFuncs
	PluginSources   *pluginsources.Registry
	Lookup          func(context.Context, media.Source, string) (media.Track, error)
	Lyrics          func(context.Context, media.Track) (LyricSource, error)
	// SyncPlugins runs before a command relies on plugin sources being
	// registered, so a cold-start process can load enabled plugins before
	// checking whether a plugin source is disabled.
	SyncPlugins func()
	// Playlists lists the local library's playlists, without tracks, and
	// Playlist returns one of them with its tracks. They are the only
	// playlist source a terminal command may read: never a service's
	// private collection.
	Playlists func() []media.Playlist
	Playlist  func(string) (media.Playlist, error)
}

func (r Request) Validate() error {
	if r.IDs != nil || r.Command == "batch-add" || r.Command == "batch-next" {
		if (r.Command != "batch-add" && r.Command != "batch-next") || r != (Request{Command: r.Command, IDs: r.IDs}) || r.IDs == nil || len(*r.IDs) < 2 || len(*r.IDs) > 50 {
			return errors.New("expected 2 to 50 queue IDs")
		}
		for i, id := range *r.IDs {
			if _, _, err := media.ParseID(id); err != nil {
				return fmt.Errorf("track %d: %w", i+1, err)
			}
		}
		return nil
	}
	if ok, err := r.validateLibraryAudio(); ok || err != nil {
		return err
	}
	if r.Command == "track-lyrics" {
		if r.Track == nil {
			return errors.New("expected one track")
		}
		if r.ID != "" || r.Query != "" || r.Source != "" || r.Limit != 0 || r.Offset != 0 || r.Index != 0 || r.To != 0 || r.UID != "" || r.ToUID != "" || r.Value != 0 {
			return errors.New("unexpected arguments")
		}
		source, _, err := media.ParseID(r.Track.ID)
		if err != nil {
			return err
		}
		if r.Track.Source != "" && r.Track.Source != source {
			return errors.New("track source does not match its ID")
		}
		return nil
	}
	if r.Command == "plugin-playlist" {
		src, _, err := media.ParseID(r.ID)
		if _, _, ok := media.ParsePluginSource(src); err != nil || !ok || r != (Request{Command: r.Command, ID: r.ID}) {
			return errors.New("expected one plugin playlist ID")
		}
		return nil
	}
	if r.Command == "sources" || r.Command == "accounts" {
		if r.ID != "" || r.Query != "" || r.Source != "" || r.Limit != 0 || r.Offset != 0 || r.Index != 0 || r.To != 0 || r.UID != "" || r.ToUID != "" || r.Value != 0 || r.Track != nil {
			return fmt.Errorf("%s takes no arguments", r.Command)
		}
		return nil
	}
	if r.Track != nil {
		return errors.New("unexpected track")
	}
	if r.ID != "" && r.Command != "playlist" {
		if _, _, err := media.ParseID(r.ID); err != nil {
			return err
		}
	}
	if r.Command == "playlist" {
		if _, err := playlistKey(r.ID); err != nil {
			return err
		}
		if r.Query != "" || r.Source != "" || r.Index != 0 || r.To != 0 || r.UID != "" || r.ToUID != "" || r.Value != 0 {
			return errors.New("expected one local playlist ID")
		}
	}
	if r.Offset < 0 {
		return errors.New("offset must be non-negative")
	}
	if r.Offset != 0 && r.Command != "playlists" && r.Command != "playlist" {
		return errors.New("unexpected offset")
	}
	if r.Command == "queue-add" || r.Command == "queue-next" {
		if r.ID == "" || r.Query != "" || r.Source != "" || r.Limit != 0 {
			return errors.New("expected one track ID")
		}
		return nil
	}
	if r.ID != "" && r.Command != "playlist" && (r.Command != "play" || r.Query != "" || r.Source != "") {
		return errors.New("use play --id ID alone")
	}
	if r.Query != "" && r.Command != "play" && r.Command != "search" {
		return errors.New("unexpected query")
	}
	if r.Source != "" {
		_, _, isPlugin := media.ParsePluginSource(r.Source)
		if r.Query == "" || (!isPlugin && !r.Source.Info().Search) {
			return errors.New("provide a supported source and query")
		}
	}
	if r.Limit < 0 || r.Limit > 100 {
		return errors.New("limit must be 1 to 100")
	}
	if r.Limit != 0 && r.Command != "search" && r.Command != "playlists" && r.Command != "playlist" {
		return errors.New("search limit must be 1 to 100")
	}
	switch r.Command {
	case "queue-remove", "queue-move":
		if r.Index < 0 || r.To < 0 {
			return errors.New("queue indices must be non-negative")
		}
	case "status", "queue", "next", "previous", "pause", "play", "lyrics", "playlists", "playlist", "sources":
	case "search":
		if strings.TrimSpace(r.Query) == "" {
			return errors.New("provide a search query")
		}
	case "volume":
		if !(r.Value >= 0 && r.Value <= 100) {
			return errors.New("volume must be 0 to 100")
		}
	case "seek":
		if !(r.Value >= 0 && r.Value < float64(math.MaxInt64)/float64(time.Second)) {
			return errors.New("invalid seek position")
		}
	default:
		return fmt.Errorf("unknown command %q", r.Command)
	}
	return nil
}

func (svc Service) search(ctx context.Context, r Request, out *Response) ([]media.Track, []media.Source, error) {
	fn := svc.Search(r.Source)
	sources := fn.Sources()
	if len(sources) == 0 {
		if _, _, isPlugin := media.ParsePluginSource(r.Source); isPlugin {
			return nil, nil, errors.New("source disabled")
		}
		return nil, nil, errors.New("no enabled, connected search source")
	}
	found := make(map[media.Source][]media.Track)
	var failed []media.Source
	limit := r.Limit
	if limit == 0 {
		limit = 10
	}
	_, err := catalog.SearchProgress(ctx, r.Query, fn, func(u catalog.SearchUpdate) {
		if u.Err != nil {
			failed = append(failed, u.Source)
			return
		}
		found[u.Source] = slices.Concat(u.Results.Tracks, u.Results.Videos)
		// The TUI queries one provider at a time. Only advertise playlists
		// that the plugin-playlist command can open.
		if _, _, ok := media.ParsePluginSource(r.Source); ok && r.Command == "search" {
			for _, pl := range u.Results.Playlists[:min(limit, len(u.Results.Playlists))] {
				out.Playlists = append(out.Playlists, Playlist{ID: pl.ID, Title: pl.Title, TrackCount: pl.TrackCount})
			}
		}
	})
	if err != nil {
		return nil, failed, errors.New("search failed")
	}
	var groups [][]media.Track
	for _, src := range sources {
		groups = append(groups, found[src])
	}
	return catalog.Interleave(limit, groups...), failed, nil
}

func (svc Service) syncPlugins() {
	if svc.SyncPlugins != nil {
		svc.SyncPlugins()
	}
}

func (svc Service) execute(ctx context.Context, r Request) (Response, error) {
	out := Response{Tracks: []Track{}}
	if err := r.Validate(); err != nil {
		return out, err
	}
	if r.Command == "track-lyrics" {
		return svc.trackLyrics(ctx, r.Track)
	}
	switch r.Command {
	case "accounts", "plugin-playlist", "sources", "search", "play", "queue-add", "queue-next", "batch-add", "batch-next", "next", "previous", "seek", "like", "unlike", "liked", "playlist-add":
		svc.syncPlugins()
	}
	if r.Command == "sources" {
		return svc.listSources()
	}
	switch r.Command {
	case "accounts":
		if svc.BuiltinAccounts != nil {
			out.Accounts = svc.BuiltinAccounts()
		}
		out.Accounts = append(out.Accounts, PluginAccounts(ctx, svc.PluginSources)...)
		return out, nil
	case "plugin-playlist":
		src, native, _ := media.ParseID(r.ID)
		if svc.PluginSources == nil || svc.sourceDisabled(src) {
			return out, errors.New("source disabled")
		}
		pl, err := svc.PluginSources.Playlist(ctx, src, native)
		if err != nil {
			return out, errors.New("plugin playlist unavailable")
		}
		for _, t := range pl.Tracks {
			out.Tracks = append(out.Tracks, describe(t))
		}
		return out, nil
	case "auto-pause", "quality", "devices", "device":
		return svc.audioSettings(ctx, r)
	case "playlist-create":
		return svc.editLocal(r, media.Track{})
	}
	// Browsing local playlists reads the library only: it neither needs a
	// player nor touches one, so the queue and its progress stay as they
	// were.
	if r.Command == "playlists" || r.Command == "playlist" {
		return svc.browse(r)
	}
	p := svc.Player
	if p == nil {
		return out, errors.New("player is starting")
	}
	var selected *media.Track
	if r.Query != "" {
		tracks, failed, err := svc.search(ctx, r, &out)
		out.Failed = failed
		if err != nil {
			return out, err
		}
		if r.Command == "search" {
			for _, track := range tracks {
				out.Tracks = append(out.Tracks, describe(track))
			}
			return out, nil
		}
		if len(tracks) == 0 {
			return out, errors.New("no matching track")
		}
		selected = &tracks[0]
	}
	var batch []media.Track
	if r.IDs != nil {
		for i, id := range *r.IDs {
			if err := ctx.Err(); err != nil {
				return out, err
			}
			track, err := svc.resolveTrack(ctx, id)
			if err != nil {
				return out, fmt.Errorf("track %d: %w", i+1, err)
			}
			batch = append(batch, track)
		}
		for _, track := range batch {
			if svc.sourceDisabled(track.RecordingSource()) {
				return out, errors.New("source disabled")
			}
		}
	} else if r.ID != "" {
		track, err := svc.resolveTrack(ctx, r.ID)
		if err != nil {
			return out, err
		}
		selected = &track
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	state := p.State()
	switch r.Command {
	case "like", "unlike", "liked", "playlist-add":
		if selected == nil {
			cur, ok := state.Current()
			if !ok || cur.Track.ID == "" {
				return out, errors.New("no current track")
			}
			selected = &cur.Track
		}
		return svc.editLocal(r, *selected)
	}
	if state.Index < 0 && selected == nil {
		switch r.Command {
		case "play":
			if len(state.Queue) == 0 {
				return out, errors.New("nothing in queue")
			}
		case "pause", "next", "previous", "seek":
			return out, errors.New("no current track")
		}
	}
	if err := refuseDisabledPlay(svc, r, state, selected); err != nil {
		return out, err
	}
	switch r.Command {
	case "batch-add":
		p.Enqueue(batch)
	case "batch-next":
		p.PlayNext(batch)
	case "queue-add":
		p.Enqueue([]media.Track{*selected})
	case "queue-next":
		p.PlayNext([]media.Track{*selected})
	case "queue-remove", "queue-move":
		uid, err := queueEntry(state, r.Index, r.UID)
		if err != nil {
			return out, err
		}
		var to string
		if r.Command == "queue-move" {
			to, err = queueEntry(state, r.To, r.ToUID)
			if err != nil {
				return out, err
			}
		}
		if err := p.EditUpcoming(ctx, uid, to); err != nil {
			return out, err
		}
	case "play":
		if selected != nil {
			p.PlayTracks([]media.Track{*selected}, 0)
		} else {
			p.Play()
		}
	case "pause":
		if state.Loading {
			return out, errors.New("cannot pause while loading")
		}
		changed := make(chan struct{}, 1)
		unsubscribe := p.Subscribe(func(player.Event) {
			select {
			case changed <- struct{}{}:
			default:
			}
		})
		defer unsubscribe()
		p.Pause()
		// The audio engine publishes pause asynchronously, after the player's task.
		wait, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		for p.State().Playing {
			select {
			case <-changed:
			case <-wait.Done():
				return out, errors.New("pause was not confirmed")
			}
		}
	case "next":
		if !p.NextWhen(func(it player.Item) bool {
			return !svc.trackSourceDisabled(it.Track)
		}) {
			return out, errors.New("source disabled")
		}
	case "previous":
		if !p.PreviousWhen(func(it player.Item) bool {
			return !svc.trackSourceDisabled(it.Track)
		}) {
			return out, errors.New("source disabled")
		}
	case "volume":
		p.SetVolume(r.Value / 100)
	case "seek":
		if state.Live || state.Loading {
			return out, errors.New("current track cannot seek")
		}
		p.Seek(time.Duration(r.Value * float64(time.Second)))
	case "queue":
		for _, item := range state.Queue {
			track := describe(item.Track)
			track.UID = item.UID
			out.Tracks = append(out.Tracks, track)
		}
	case "lyrics":
		lv, snapshot, err := svc.LyricsView(ctx, p, state)
		if err != nil {
			return out, err
		}
		// The status is of the same snapshot the line was chosen in.
		out.Lyrics, state = lv, snapshot
	}
	if r.Command != "queue" && r.Command != "status" && r.Command != "lyrics" {
		if err := p.WaitPending(ctx); err != nil {
			return out, err
		}
		state = p.State()
	}
	out.Status = statusOf(state)
	return out, nil
}

func (svc Service) resolveTrack(ctx context.Context, key string) (media.Track, error) {
	source, id, err := media.ParseID(key)
	if err != nil {
		return media.Track{}, err
	}
	if svc.sourceDisabled(source) {
		return media.Track{}, errors.New("source disabled")
	}
	if svc.Lookup == nil {
		return media.Track{}, errors.New("track lookup unavailable")
	}
	track, err := svc.Lookup(ctx, source, id)
	if errors.Is(err, pluginsources.ErrDisabled) {
		return media.Track{}, errors.New("source disabled")
	}
	if err != nil || track.ID != key || track.RecordingSource() != source {
		return media.Track{}, errors.New("track unavailable or source disabled")
	}
	return track, nil
}

// statusOf describes a player state without changing it.
func statusOf(state player.State) *Status {
	status := &Status{
		Playing: state.Playing, Loading: state.Loading, Waiting: state.Waiting,
		Position: state.Position.Milliseconds(), Duration: state.Duration.Milliseconds(),
		Volume: int(math.Round(state.Volume * 100)), Muted: state.Muted,
		Index: state.Index, Total: len(state.Queue), Error: state.Error,
	}
	if cur, ok := state.Current(); ok {
		track := describe(cur.Track)
		track.UID = cur.UID
		status.Track = &track
	}
	return status
}

func (svc Service) listSources() (Response, error) {
	out := Response{Tracks: []Track{}, Sources: []Source{}}
	if svc.Search == nil {
		return out, errors.New("search unavailable")
	}
	for _, src := range svc.Search("").Sources() {
		out.Sources = append(out.Sources, DescribeSource(src, svc.PluginSources))
	}
	return out, nil
}

// DescribeSource returns the public capabilities of a search provider.
func DescribeSource(src media.Source, reg *pluginsources.Registry) Source {
	if plugin, _, ok := media.ParsePluginSource(src); ok {
		if reg != nil {
			if entry, exists := reg.Get(src); exists {
				return Source{
					ID:            src,
					Name:          entry.Name,
					Plugin:        plugin,
					SelectQuality: entry.SelectQuality,
					Lyrics:        entry.Lyrics,
					Album:         entry.Album,
					Artist:        entry.Artist,
					Playlist:      entry.Playlist,
					Radio:         entry.Radio,
					Suggestions:   entry.Suggestions,
				}
			}
		}
		info := src.Info()
		name := info.Name
		if name == "" {
			name = string(src)
		}
		return Source{
			ID:            src,
			Name:          name,
			Plugin:        plugin,
			SelectQuality: info.SelectQuality,
			Lyrics:        info.NativeLyrics,
		}
	}
	return Source{ID: src, Name: builtinSourceName(src)}
}

func builtinSourceName(src media.Source) string {
	switch src {
	case media.SourceYouTube:
		return "YouTube Music"
	case media.SourceSpotify:
		return "Spotify"
	case media.SourceNavidrome:
		return "Navidrome"
	case media.SourceJellyfin:
		return "Jellyfin"
	case media.SourceFile:
		return "Local"
	default:
		return string(src)
	}
}

func (svc Service) trackLyrics(ctx context.Context, t *Track) (Response, error) {
	out := Response{Tracks: []Track{}}
	if t == nil {
		return out, errors.New("missing track")
	}
	if svc.Lyrics == nil {
		return out, errors.New("lyrics unavailable")
	}
	source, _, err := media.ParseID(t.ID)
	if err != nil {
		return out, err
	}
	track := media.Track{ID: t.ID, Source: source, Title: t.Title, DurationMs: t.Duration}
	if t.Artist != "" {
		track.Artists = []media.Ref{{Name: t.Artist}}
	}
	if t.Album != "" {
		track.Album = &media.Ref{Name: t.Album}
	}
	src, err := svc.Lyrics(ctx, track)
	if err != nil {
		return out, err
	}
	l := src.Lyrics
	out.TrackLyrics = &l
	return out, nil
}

func (svc Service) sourceDisabled(source media.Source) bool {
	if svc.Settings != nil && !svc.Settings().MediaOn(source) {
		return true
	}
	if _, _, ok := media.ParsePluginSource(source); ok && svc.PluginSources != nil {
		return !svc.PluginSources.Has(source)
	}
	return false
}

func InstalledAccounts(st settings.Settings, accounts []Account) []Account {
	return slices.DeleteFunc(accounts, func(a Account) bool { return !st.MediaOn(media.Source(a.ID)) })
}

func (svc Service) trackSourceDisabled(t media.Track) bool {
	if svc.Settings != nil && !svc.Settings().TrackOn(t) {
		return true
	}
	src := t.RecordingSource()
	if _, _, ok := media.ParsePluginSource(src); ok && svc.PluginSources != nil {
		return !svc.PluginSources.Has(src)
	}
	return false
}

// refuseDisabledPlay keeps play and seek from loading audio of a source
// the user turned off, as a restored queue's current page may be after a
// restart: resuming it or seeking a track that isn't loaded yet asks the
// source to play it. Next and Previous check their actual target on the
// player goroutine in the move's own task.
func refuseDisabledPlay(svc Service, r Request, state player.State, selected *media.Track) error {
	switch r.Command {
	case "play":
		if selected == nil {
			if cur, ok := state.Current(); ok && svc.trackSourceDisabled(cur.Track) {
				return errors.New("source disabled")
			}
		}
	case "seek":
		if state.Source == nil {
			if cur, ok := state.Current(); ok && svc.trackSourceDisabled(cur.Track) {
				return errors.New("source disabled")
			}
		}
	}
	return nil
}

func queueEntry(state player.State, index int, uid string) (string, error) {
	if uid != "" {
		return uid, nil
	}
	if index <= state.Index || index >= len(state.Queue) {
		return "", errors.New("choose an upcoming queue index (zero-based)")
	}
	return state.Queue[index].UID, nil
}
