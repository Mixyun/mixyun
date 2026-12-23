package app

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/mcp"
	"github.com/fzn0x/mixmusic/internal/media"
)

type assistantSource struct {
	control.Source
	Account  string `json:"account"`
	Search   bool   `json:"search"`
	Playback bool   `json:"playback"`
}

func (a *App) toolSources(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
	reg := a.PluginSources()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out := []assistantSource{}
	for _, id := range (&Catalog{a}).searchFuncs().Sources() {
		info := id.Info()
		s := assistantSource{Source: control.DescribeSource(id, reg), Search: true, Playback: info.Playback != media.NoPlayback}
		if s.Plugin == "" {
			s.SelectQuality, s.Lyrics, s.Radio = info.SelectQuality, info.NativeLyrics, info.Radio
			s.Suggestions, s.Playlist = info.Suggestions, info.Playlists
		}
		var signedIn bool
		switch id {
		case media.SourceYouTube:
			signedIn = a.youtube.SignedIn()
		case media.SourceSpotify:
			signedIn = a.spotify.SignedIn()
		case media.SourceJellyfin:
			signedIn = a.jellyfinAccount().SignedIn
		default:
			entry, ok := reg.Get(id)
			if !ok {
				continue
			}
			if !entry.Auth {
				s.Account = "not_applicable"
			} else if status, err := reg.Account(ctx, id); err == nil {
				signedIn = status.SignedIn
			} else {
				s.Account = "unknown"
			}
		}
		if s.Account == "" {
			s.Account = "signed_out"
			if signedIn {
				s.Account = "signed_in"
			}
		}
		out = append(out, s)
	}
	return jsonResult(map[string]any{"sources": out})
}

func (a *App) toolLyrics(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
	p, err := a.assistantPlayer()
	if err != nil {
		return mcp.Result{}, err
	}
	svc := control.Service{Lyrics: a.controlLyrics}
	line, state, err := svc.LyricsView(ctx, p, p.State())
	if err != nil {
		return mcp.Result{}, errors.New("lyrics unavailable")
	}
	// Local IDs may encode the full path to a file.
	if cur, ok := state.Current(); ok {
		switch cur.Track.RecordingSource() {
		case "", media.SourceFile, media.SourceNAS:
			line.TrackID = ""
		}
	}
	return jsonResult(line)
}
