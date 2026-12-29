package main

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

func TestPluginPlaylistProgressAndRetry(t *testing.T) {
	s := newTestShell(t)
	var starts, reads atomic.Int32
	gate := make(chan struct{})
	remove, err := s.a.PluginSources().Register("paged", "Demo", "music", "Music", []string{"example.org"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
		pluginsources.Options{Playlist: func(context.Context, string) (media.Playlist, error) {
			return media.Playlist{}, errors.New("unexpected whole read")
		},
			PlaylistPage: func(ctx context.Context, id, cursor string) (pluginsources.PlaylistPage, error) {
				if cursor == "" {
					starts.Add(1)
					return pluginsources.PlaylistPage{Playlist: media.Playlist{ID: id, Title: "Large list", TrackCount: 2, Tracks: []media.Track{{ID: "a", Title: "Early row"}}}, NextCursor: "next"}, nil
				}
				if reads.Add(1) == 1 {
					select {
					case <-ctx.Done():
						return pluginsources.PlaylistPage{}, ctx.Err()
					case <-gate:
					}
					return pluginsources.PlaylistPage{}, errors.New("private failure")
				}
				return pluginsources.PlaylistPage{Playlist: media.Playlist{Tracks: []media.Track{{ID: "b", Title: "Later row"}}}}, nil
			}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(remove)
	id := media.PluginSourceID("paged", "music", "list")
	tt := tester(t, s)
	show(s, tt, playlistPath(id))
	waitText(t, s, tt, "Early row")
	if !tt.HasText("Loading tracks · 1 of 2") || tt.HasText("Later row") {
		t.Fatal(tt.Texts())
	}
	close(gate)
	waitText(t, s, tt, "try again")
	if strings.Contains(strings.Join(tt.Texts(), " "), "private failure") || !tt.HasText("Early row") {
		t.Fatal(tt.Texts())
	}
	click(t, s, tt, "try again")
	waitText(t, s, tt, "Later row")
	if starts.Load() != 1 || reads.Load() != 2 || !tt.HasText("Early row") {
		t.Fatal(tt.Texts())
	}
}
