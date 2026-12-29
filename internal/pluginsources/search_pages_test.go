package pluginsources

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestSearchPagesBoundAndAccount(t *testing.T) {
	r := New()
	src := media.PluginSource("test", "pages")
	calls := 0
	change := false
	remove, err := r.RegisterCatalog("test", "Test", "pages", "Pages", []string{"example.org"}, func(ctx context.Context, q, cursor string) (SearchPage, error) {
		calls++
		if change {
			if err := r.SignOut(ctx, src); err != nil {
				t.Fatal(err)
			}
		}
		id := strconv.Itoa(calls)
		return SearchPage{Tracks: []media.Track{{ID: id, Title: "result"}}, NextCursor: id}, nil
	}, func(context.Context, media.Track) (Audio, error) { return Audio{}, nil }, Options{Auth: AuthHooks{Status: func(context.Context) (AccountStatus, error) { return AccountStatus{}, nil }, SignOut: func(context.Context) error { return nil }}})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	page, err := r.SearchCatalog(t.Context(), src, "query")
	for err == nil && page.NextTracks != nil && calls <= maxSearchPages {
		page, err = page.NextTracks(t.Context())
	}
	if err != nil || page.NextTracks != nil || calls != maxSearchPages {
		t.Fatalf("%d pages, err %v", calls, err)
	}
	first, err := r.SearchCatalog(t.Context(), src, "query")
	if err != nil || first.NextTracks == nil {
		t.Fatal(err)
	}
	change = true
	if _, err := first.NextTracks(t.Context()); !errors.Is(err, ErrAccountChanged) {
		t.Fatalf("during sign out: %v", err)
	}
	if _, ok := r.LookupTrack(media.ID(src, strconv.Itoa(calls))); ok {
		t.Fatal("stale result cached")
	}
	if _, err := first.NextTracks(t.Context()); !errors.Is(err, ErrAccountChanged) || calls != maxSearchPages+2 {
		t.Fatalf("after sign out: %v (%d calls)", err, calls)
	}
}
