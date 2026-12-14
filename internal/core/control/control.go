// Package control serves one-shot terminal requests in the process that owns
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
	"github.com/fzn0x/mixmusic/internal/settings"
)

type Request struct {
	Command string       `json:"command"`
	Query   string       `json:"query,omitempty"`
	ID      string       `json:"id,omitempty"`
	Source  media.Source `json:"source,omitempty"`
	Limit   int          `json:"limit,omitempty"`
	Value   float64      `json:"value,omitempty"`
}

type Track struct {
	ID       string       `json:"id"`
	Source   media.Source `json:"source"`
	Title    string       `json:"title"`
	Artist   string       `json:"artist"`
	Duration int          `json:"duration_ms"`
}

func describe(t media.Track) Track {
	return Track{t.ID, t.RecordingSource(), t.Title, t.ArtistNames(), t.DurationMs}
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
}

func (r Request) Validate() error {
	if r.ID != "" {
		if _, _, err := media.ParseID(r.ID); err != nil {
			return err
		}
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
	var selected *media.Track
	if r.Query != "" {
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
	}
	if r.ID != "" {
		source, id, err := media.ParseID(r.ID)
		if err != nil {
			return out, err
		}
		if !svc.Settings().MediaOn(source) {
			return out, errors.New("source disabled")
		}
		track, err := svc.Lookup(ctx, source, id)
		if err != nil || track.ID != r.ID || track.RecordingSource() != source {
			return out, errors.New("track unavailable or source disabled")
		}
		selected = &track
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	state := p.State()
	if selected == nil && state.Index < 0 && r.Command != "volume" && r.Command != "status" && r.Command != "queue" {
		return out, errors.New("nothing in queue")
	}
	switch r.Command {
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
			out.Tracks = append(out.Tracks, describe(item.Track))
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
		status.Track = &track
	}
	out.Status = status
	return out, nil
}
