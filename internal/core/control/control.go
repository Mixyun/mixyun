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

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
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
	Duration int          `json:"duration_ms"`
}

func describe(t media.Track) Track {
	return Track{ID: t.ID, Source: t.RecordingSource(), Title: t.Title, Artist: t.ArtistNames(), Duration: t.DurationMs}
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

type Response struct {
	OK       bool           `json:"ok"`
	Error    string         `json:"error,omitempty"`
	Instance string         `json:"instance,omitempty"`
	Status   *Status        `json:"status,omitempty"`
	Tracks   []Track        `json:"tracks"`
	Failed   []media.Source `json:"failed_sources,omitempty"`
}

type Service struct {
	Player   *player.Player
	Settings func() settings.Settings
	Search   func(media.Source) catalog.SearchFuncs
	Lookup   func(context.Context, media.Source, string) (media.Track, error)
	// Parts lists a Bilibili video's pages in page order. Nil leaves the
	// multi-part commands unavailable, as in a player without Bilibili.
	Parts func(context.Context, media.Source, string) ([]media.Track, error)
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
	if r.ID != "" {
		if _, _, err := media.ParseID(r.ID); err != nil {
			return err
		}
	}
	if r.Command == "queue-add" || r.Command == "queue-next" {
		if r.ID == "" || r.Query != "" || r.Source != "" || r.Limit != 0 {
			return errors.New("expected one track ID")
		}
		return nil
	}
	if r.ID != "" && (r.Command != "play" || r.Query != "" || r.Source != "") {
		return errors.New("use play --id ID alone")
	}
	if r.Query != "" && r.Command != "play" && r.Command != "search" {
		return errors.New("unexpected query")
	}
	if r.Source != "" && (r.Query == "" || !r.Source.Info().Search) {
		return errors.New("provide a supported source and query")
	}
	if r.Limit < 0 || r.Limit > 100 || (r.Limit != 0 && r.Command != "search") {
		return errors.New("search limit must be 1 to 100")
	}
	switch r.Command {
	case "queue-remove", "queue-move":
		if r.Index < 0 || r.To < 0 {
			return errors.New("queue indices must be non-negative")
		}
	case "status", "queue", "next", "previous", "pause", "play":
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
			// the queue still holds the entry this play started from.
			p.PlayTracksWhen(curUID, tracks, start)
		}
	}
	var selected *media.Track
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
		// Check QQ Music access before replacing the active queue, including
		// when an aggregate query picks a QQ Music result.
		if selected.RecordingSource() == media.SourceQQMusic {
			r.ID = selected.ID
		}
	}
	if !multiPart && r.ID != "" {
		source, id, err := media.ParseID(r.ID)
		if err != nil {
			return out, err
		}
		if !svc.Settings().MediaOn(source) {
			return out, errors.New("source disabled")
		}
		track, err := svc.Lookup(ctx, source, id)
		if errors.Is(err, qqmusic.ErrRestricted) || errors.Is(err, qqmusic.ErrPreview) || errors.Is(err, qqmusic.ErrUnavailable) {
			return out, err
		}
		if err != nil || track.ID != r.ID || track.RecordingSource() != source {
			return out, errors.New("track unavailable or source disabled")
		}
		selected = &track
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
		p.Next()
	case "previous":
		p.Previous()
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
	}
	if r.Command != "queue" && r.Command != "status" {
		if err := p.WaitPending(ctx); err != nil {
			return out, err
		}
		state = p.State()
	}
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
	out.Status = status
	return out, nil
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
	if _, cid, ok := strings.Cut(native, "."); ok && cid != "" {
		want := media.ID(media.SourceBilibili, native)
		for i, t := range tracks {
			if t.ID == want {
				return i, nil
			}
		}
		return 0, errors.New("part not found")
	}
	return 0, nil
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
