package pluginsources

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestCommentPages(t *testing.T) {
	reg := New()
	src := media.PluginSource("test", "reader")
	song := media.Track{ID: media.PluginSourceID("test", "reader", "one"), Source: src}
	calls := 0
	remove, err := reg.Register("test", "Test", "reader", "Reader", []string{"example.org"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (Audio, error) { return Audio{}, nil }, Options{
		Auth: AuthHooks{Status: func(context.Context) (AccountStatus, error) { return AccountStatus{}, nil }, SignOut: func(context.Context) error { return nil }},
		Comments: func(ctx context.Context, id, cursor string) (CommentPage, error) {
			calls++
			if cursor != "" {
				if err := reg.SignOut(ctx, src); err != nil {
					t.Fatal(err)
				}
			}
			rows := []Comment{{ID: "a", Text: strings.Repeat("x", 8193)}, {ID: "b", Text: "ok", Author: strings.Repeat("x", 513)}, {ID: strings.Repeat("x", 257), Text: "ignored"}}
			for i := range MaxComments + 1 {
				rows = append(rows, Comment{ID: strconv.Itoa(i), Text: "ok"})
			}
			return CommentPage{Items: rows, NextCursor: "private"}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	bad := song
	bad.Source = media.PluginSource("test", "elsewhere")
	if _, err := reg.TrackComments(t.Context(), bad); !errors.Is(err, media.ErrBadID) {
		t.Fatal(err)
	}
	first, err := reg.TrackComments(t.Context(), song)
	if err != nil || len(first.Items) != MaxComments || first.Items[0].ID != "0" || first.Next == nil {
		t.Fatalf("page: %d %v", len(first.Items), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := first.Next(ctx); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("canceled: %d calls %v", calls, err)
	}
	for range 2 {
		if _, err := first.Next(t.Context()); !errors.Is(err, ErrAccountChanged) || first.Current(reg) || calls != 2 {
			t.Fatalf("sign out: %d calls %v", calls, err)
		}
	}
}
