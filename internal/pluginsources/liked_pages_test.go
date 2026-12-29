package pluginsources

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestLikedPageLimitsAndSwitch(t *testing.T) {
	r := New()
	src := media.PluginSource("liked", "limits")
	calls := 0
	swap := false
	opt := Options{Auth: AuthHooks{Status: func(context.Context) (AccountStatus, error) { return AccountStatus{}, nil }, SignOut: func(context.Context) error { return nil }},
		LikedPage: func(ctx context.Context, cursor string) (LikedPage, error) {
			calls++
			if swap {
				if err := r.SignOut(ctx, src); err != nil {
					t.Fatal(err)
				}
			}
			var rows []media.Track
			for i := range MaxLikedPage {
				rows = append(rows, media.Track{ID: strconv.Itoa(calls*MaxLikedPage + i), Title: "Song"})
			}
			return LikedPage{Tracks: rows, NextCursor: strconv.Itoa(calls)}, nil
		}}
	register := func() (func(), error) {
		return r.Register("liked", "Liked", "limits", "Limits", []string{"example.org"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (Audio, error) { return Audio{}, nil }, opt)
	}
	if remove, err := register(); err == nil {
		remove()
		t.Fatal("accepted a page reader without a full reader")
	}
	opt.Liked = func(context.Context) ([]media.Track, error) { return nil, nil }
	remove, err := register()
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	page, err := r.LikedFirst(t.Context(), src)
	count := len(page.Tracks)
	for err == nil && page.Next != nil && calls <= 50 {
		page, err = page.Next(t.Context())
		count += len(page.Tracks)
	}
	if err != nil || page.Next != nil || calls != 50 || count != 5000 {
		t.Fatalf("%d calls, %d rows, err %v", calls, count, err)
	}
	first, err := r.LikedFirst(t.Context(), src)
	if err != nil || first.Next == nil {
		t.Fatal(err)
	}
	swap = true
	for range 2 {
		if _, err := first.Next(t.Context()); !errors.Is(err, ErrAccountChanged) || first.Current(r) || calls != 52 {
			t.Fatalf("stale page: %d calls, %v", calls, err)
		}
	}
	if _, ok := r.LookupTrack(media.ID(src, "5200")); ok {
		t.Fatal("published a canceled account's page")
	}
}
