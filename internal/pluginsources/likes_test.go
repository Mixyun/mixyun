package pluginsources

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestLikeConsent(t *testing.T) {
	for _, change := range []string{"revoke", "switch", "expired", "reauthorize", "reload", "signout", "during status", "no identity", "status error", "cancel"} {
		t.Run(change, func(t *testing.T) {
			r := New()
			remove := registerTest(t, r, nil, nil)
			defer remove()
			src := media.PluginSource("kugou", "kugou")
			e, _ := r.entry(src)
			track := media.Track{Source: src, ID: media.ID(src, "001")}
			ctx := t.Context()
			profile := AccountStatus{SignedIn: true, ID: "a"}
			writes := 0
			e.auth.Status = func(context.Context) (AccountStatus, error) { return profile, nil }
			e.auth.SignOut = func(context.Context) error { return nil }
			e.setLiked = func(context.Context, string, bool, string) error { writes++; return nil }
			if err := r.SetLiked(ctx, nil, track, true); !errors.Is(err, ErrLikeConsent) {
				t.Fatal(err)
			}
			if change == "no identity" {
				profile.ID = ""
			}
			shown, err := r.Account(ctx, src)
			if err != nil {
				t.Fatal(err)
			}
			grant, err := r.AllowLikes(src, shown)
			if change == "no identity" {
				if !errors.Is(err, ErrLikeConsent) || grant != nil {
					t.Fatal("granted without identity")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := r.SetLiked(ctx, grant, media.Track{Source: src, ID: "yt:other"}, true); !errors.Is(err, media.ErrBadID) {
				t.Fatal(err)
			}
			switch change {
			case "revoke":
				r.RevokeLikes(src)
			case "switch":
				profile.ID = "b"
			case "expired":
				profile.SignedIn = false
			case "reauthorize":
				if _, err = r.AllowLikes(src, shown); err != nil {
					t.Fatal(err)
				}
			case "reload":
				remove()
				t.Cleanup(registerTest(t, r, nil, nil))
			case "signout":
				if err = r.SignOut(ctx, src); err != nil {
					t.Fatal(err)
				}
				if _, err = r.Account(ctx, src); err != nil {
					t.Fatal(err)
				}
				if _, err = r.AllowLikes(src, shown); !errors.Is(err, ErrAccountChanged) {
					t.Fatalf("stale approval: %v", err)
				}
			case "during status":
				e.auth.Status = func(context.Context) (AccountStatus, error) { r.RevokeLikes(src); return profile, nil }
			case "status error":
				e.auth.Status = func(context.Context) (AccountStatus, error) { return AccountStatus{}, errors.New("offline") }
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if err = r.SetLiked(ctx, grant, track, true); err == nil || writes != 0 {
				t.Fatalf("writes=%d err=%v", writes, err)
			}
		})
	}
}

func TestRevokeLikeInFlight(t *testing.T) {
	r := New()
	defer registerTest(t, r, nil, nil)()
	src := media.PluginSource("kugou", "kugou")
	e, _ := r.entry(src)
	e.auth.Status = func(context.Context) (AccountStatus, error) { return AccountStatus{SignedIn: true, ID: "a"}, nil }
	started := make(chan struct{})
	done := make(chan error, 1)
	e.setLiked = func(ctx context.Context, _ string, _ bool, _ string) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	shown, err := r.Account(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	g, err := r.AllowLikes(src, shown)
	if err != nil {
		t.Fatal(err)
	}
	go func() { done <- r.SetLiked(ctx, g, media.Track{Source: src, ID: media.ID(src, "song")}, false) }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("never started: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	r.RevokeLikes(src)
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
