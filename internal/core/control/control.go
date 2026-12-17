// Package control serves one-shot terminal requests in the process that owns
// the library. Only compact, public track fields cross the local connection.
package control

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/kugou"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

type Request struct {
	Index   int          `json:"index,omitempty"`
	To      int          `json:"to,omitempty"`
	UID     string       `json:"uid,omitempty"`
	ToUID   string       `json:"to_uid,omitempty"`
	Command string       `json:"command"`
	Query   string       `json:"query,omitempty"`
	ID      string       `json:"id,omitempty"`
	Source  media.Source `json:"source,omitempty"`
	Limit   int          `json:"limit,omitempty"`
	Offset  int          `json:"offset,omitempty"`
	Value   float64      `json:"value,omitempty"`
	// Part is the 1-based page a Bilibili multi-part video starts playing
	// from; 0 leaves the choice to the ID's CID, or the first page.
	Part int `json:"part,omitempty"`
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
	OK        bool           `json:"ok"`
	Error     string         `json:"error,omitempty"`
	Instance  string         `json:"instance,omitempty"`
	Status    *Status        `json:"status,omitempty"`
	Lyrics    *Lyric         `json:"lyrics,omitempty"`
	Playlists []Playlist     `json:"playlists,omitempty"`
	Playlist  *Playlist      `json:"playlist,omitempty"`
	Page      *Page          `json:"page,omitempty"`
	Tracks    []Track        `json:"tracks"`
	Sources   []Source       `json:"sources,omitempty"`
	Failed    []media.Source `json:"failed_sources,omitempty"`
}

type Service struct {
	Player        *player.Player
	Settings      func() settings.Settings
	Search        func(media.Source) catalog.SearchFuncs
	PluginSources *pluginsources.Registry
	Lookup        func(context.Context, media.Source, string) (media.Track, error)
	// Parts lists a Bilibili video's pages in page order. Nil leaves the
	// multi-part commands unavailable, as in a player without Bilibili.
	Parts  func(context.Context, media.Source, string) ([]media.Track, error)
	Lyrics func(context.Context, media.Track) (LyricSource, error)
	// Playlists lists the local library's playlists, without tracks, and
	// Playlist returns one of them with its tracks. They are the only
	// playlist source a terminal command may read: never a service's
	// private collection.
	Playlists func() []media.Playlist
	Playlist  func(string) (media.Playlist, error)
}

func (r Request) Validate() error {
	switch r.Command {
	case "bilibili-parts", "bilibili-queue", "bilibili-play":
		if r.ID == "" || r.Query != "" || r.Source != "" || r.Limit != 0 {
			return errors.New("expected one Bilibili video ID")
		}
		source, _, err := media.ParseID(r.ID)
		if err != nil || source != media.SourceBilibili {
			return media.ErrBadID
		}
		if r.Part < 0 {
			return errors.New("part must be 1 or more")
		}
		if r.Command != "bilibili-play" && r.Part != 0 {
			return errors.New("part is only for bilibili play")
		}
		return nil
	}
	if r.Command == "sources" {
		if r.ID != "" || r.Query != "" || r.Source != "" || r.Limit != 0 || r.Offset != 0 || r.Index != 0 || r.To != 0 || r.UID != "" || r.ToUID != "" || r.Value != 0 || r.Part != 0 {
			return errors.New("sources takes no arguments")
		}
		return nil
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

func (svc Service) search(ctx context.Context, r Request) ([]media.Track, []media.Source, error) {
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
	_, err := catalog.SearchProgress(ctx, r.Query, fn, func(u catalog.SearchUpdate) {
		if u.Err != nil {
			failed = append(failed, u.Source)
			return
		}
		found[u.Source] = slices.Concat(u.Results.Tracks, u.Results.Videos)
	})
	if err != nil {
		return nil, failed, errors.New("search failed")
	}
	var groups [][]media.Track
	for _, src := range sources {
		groups = append(groups, found[src])
	}
	limit := r.Limit
	if limit == 0 {
		limit = 10
	}
	return catalog.Interleave(limit, groups...), failed, nil
}

func (svc Service) execute(ctx context.Context, r Request) (Response, error) {
	out := Response{Tracks: []Track{}}
	if err := r.Validate(); err != nil {
		return out, err
	}
	if r.Command == "sources" {
		return svc.listSources()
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
	multiPart := r.Command == "bilibili-parts" || r.Command == "bilibili-queue" || r.Command == "bilibili-play"
	if multiPart {
		if svc.Settings != nil && !svc.Settings().MediaOn(media.SourceBilibili) {
			return out, errors.New("source disabled")
		}
		if svc.Parts == nil {
			return out, errors.New("bilibili parts unavailable")
		}
		_, native, _ := media.ParseID(r.ID)
		// What played before the pages were asked for: a play asked while
		// they are on their way, from the desktop or remote control, is
		// newer, and this one must not replace it.
		curUID := ""
		if r.Command == "bilibili-play" {
			if cur, ok := p.State().Current(); ok {
				curUID = cur.UID
			}
		}
		tracks, err := svc.Parts(ctx, media.SourceBilibili, native)
		if err != nil {
			return out, err
		}
		if r.Command == "bilibili-parts" {
			for _, track := range tracks {
				out.Tracks = append(out.Tracks, describe(track))
			}
			return out, nil
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if r.Command == "bilibili-queue" {
			p.Enqueue(tracks)
		} else {
			start, err := partStart(tracks, native, r.Part)
			if err != nil {
				return out, err
			}
			// The pages may have taken a moment: play them only while
			// the queue still holds the entry this play started from,
			// and in page order though shuffle would mix them.
			p.PlayTracksOrderedWhen(curUID, tracks, start)
		}
	}
	var selected *media.Track
	var searchedKugou *media.Track
	if !multiPart && r.Query != "" {
		tracks, failed, err := svc.search(ctx, r)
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
		// Check QQ Music and Kugou access before replacing the active
		// queue, including when an aggregate query picks one of their
		// results.
		if selected.RecordingSource() == media.SourceQQMusic || selected.RecordingSource() == media.SourceKugou {
			r.ID = selected.ID
		}
		if selected.RecordingSource() == media.SourceKugou {
			searchedKugou = selected
		}
	}
	if !multiPart && r.ID != "" {
		source, id, err := media.ParseID(r.ID)
		if err != nil {
			return out, err
		}
		if svc.sourceDisabled(source) {
			return out, errors.New("source disabled")
		}
		if source == media.SourceKugou && kugou.ValidHash(id) {
			// Kugou hashes name the same recording in either case; keep
			// the canonical uppercase ID for the strict identity check
			// and for the queue, without relaxing it for other sources.
			id = kugou.NormalizeHash(id)
			r.ID = media.ID(source, id)
		}
		track, err := svc.Lookup(ctx, source, id)
		if errors.Is(err, qqmusic.ErrRestricted) || errors.Is(err, qqmusic.ErrPreview) || errors.Is(err, qqmusic.ErrUnavailable) {
			return out, err
		}
		if errors.Is(err, kugou.ErrRestricted) || errors.Is(err, kugou.ErrUnavailable) || errors.Is(err, kugou.ErrUnverified) || errors.Is(err, kugou.ErrTransport) {
			return out, err
		}
		if errors.Is(err, pluginsources.ErrDisabled) {
			return out, errors.New("source disabled")
		}
		if err != nil || track.ID != r.ID || track.RecordingSource() != source {
			return out, errors.New("track unavailable or source disabled")
		}
		if source == media.SourceKugou && searchedKugou != nil {
			if err := kugou.MatchTrack(*searchedKugou, track); err != nil {
				return out, err
			}
			// Keep the search metadata (including its length) for playback,
			// so a shorter excerpt answering for the hash cannot replace it.
			selected = searchedKugou
		} else {
			selected = &track
		}
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	state := p.State()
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
		lv, snapshot, err := svc.lyricsView(ctx, p, state)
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
		out.Sources = append(out.Sources, describeSource(src, svc.PluginSources))
	}
	return out, nil
}

func describeSource(src media.Source, reg *pluginsources.Registry) Source {
	if plugin, _, ok := media.ParsePluginSource(src); ok {
		if reg != nil {
			if entry, exists := reg.Get(src); exists {
				return Source{
					ID:            src,
					Name:          entry.Name,
					Plugin:        plugin,
					SelectQuality: entry.SelectQuality,
					Lyrics:        entry.Lyrics,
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
	case media.SourceNetEase:
		return "NetEase Cloud Music"
	case media.SourceSpotify:
		return "Spotify"
	case media.SourceBilibili:
		return "Bilibili"
	case media.SourceQQMusic:
		return "QQ Music"
	case media.SourceKugou:
		return "Kugou Music"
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

func (svc Service) sourceDisabled(source media.Source) bool {
	if svc.Settings != nil && !svc.Settings().MediaOn(source) {
		return true
	}
	if _, _, ok := media.ParsePluginSource(source); ok && svc.PluginSources != nil {
		return !svc.PluginSources.Has(source)
	}
	return false
}

func (svc Service) trackSourceDisabled(t media.Track) bool {
	src := t.RecordingSource()
	if src == media.SourceBilibili {
		return svc.Settings != nil && !svc.Settings().MediaOn(media.SourceBilibili)
	}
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

// partStart is where a multi-part video starts: the page named by part,
// else the one its CID names, else the first.
func partStart(tracks []media.Track, native string, part int) (int, error) {
	if part > 0 {
		for i, t := range tracks {
			if trackPage(t) == part {
				return i, nil
			}
		}
		return 0, fmt.Errorf("part %d not found", part)
	}
	if i, err := bilibili.Start(tracks, native); err != nil {
		if errors.Is(err, bilibili.ErrPartUnavailable) {
			return 0, errors.New("part not found")
		}
		return 0, err
	} else {
		return i, nil
	}
}

func trackPage(t media.Track) int {
	u, err := url.Parse(t.URL)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(u.Query().Get("p"))
	return n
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
