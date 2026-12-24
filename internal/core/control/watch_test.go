package control

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestWatchQueueBatch(t *testing.T) {
	svc, p := lyricService(t, lyricTrack("sp:1"), 0, nil)
	svc.Settings = nil
	svc.Lookup = func(_ context.Context, src media.Source, id string) (media.Track, error) {
		if id == "9" {
			return lyricTrack("sp:8"), nil
		}
		return lyricTrack("sp:" + id), nil
	}
	dir := t.TempDir()
	stop, err := Listen(dir, "daemon", svc)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	events := make(chan Response, 4)
	done := make(chan error, 1)
	go func() {
		done <- Watch(ctx, dir, func(out Response) error {
			select {
			case events <- out:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	expect := func(event string, total int) {
		t.Helper()
		for {
			select {
			case out := <-events:
				if out.Instance != "daemon" || out.Event != event || out.Status == nil {
					t.Fatalf("unexpected event %+v", out)
				}
				if out.Status.Total == total {
					return
				}
			case err := <-done:
				t.Fatalf("watch ended: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	expect("snapshot", 1)
	batch := func(cmd string, ids ...string) Response {
		t.Helper()
		out, err := Call(ctx, dir, Request{Command: cmd, IDs: &ids})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := batch("batch-add", "sp:2", "sp:9"); out.OK || !strings.Contains(out.Error, "track 2") || len(p.State().Queue) != 1 {
		t.Fatalf("partial batch: %+v", out)
	}
	if out := batch("batch-add", "sp:2", "sp:3"); !out.OK {
		t.Fatal(out.Error)
	}
	expect("change", 3)
	if out := batch("batch-next", "sp:4", "sp:5", "sp:4"); !out.OK {
		t.Fatal(out.Error)
	}
	expect("change", 6)
	q := p.State().Queue
	for i, id := range []string{"sp:1", "sp:4", "sp:5", "sp:4", "sp:2", "sp:3"} {
		if q[i].Track.ID != id {
			t.Fatalf("index %d: %s", i, q[i].Track.ID)
		}
	}
	if q[1].UID == q[3].UID {
		t.Fatal("repeated tracks share UID")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not cancel")
	}
}

func TestWatchReservesCommandSlots(t *testing.T) {
	svc, _ := lyricService(t, media.Track{}, 0, nil)
	dir := t.TempDir()
	stop, err := Listen(dir, "daemon", svc)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ready := make(chan struct{}, 4)
	done := make(chan error, 4)
	for range 4 {
		go func() {
			done <- Watch(ctx, dir, func(out Response) error {
				if out.Event == "snapshot" {
					ready <- struct{}{}
				}
				return nil
			})
		}()
		select {
		case <-ready:
		case err := <-done:
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	err = Watch(ctx, dir, func(Response) error { return errors.New("unexpected fifth subscription") })
	if err == nil || err.Error() != "too many watchers" {
		t.Fatalf("limit: %v", err)
	}
	if res, err := Call(ctx, dir, Request{Command: "status"}); err != nil || !res.OK {
		t.Fatalf("status blocked: %+v %v", res, err)
	}
	stop()
	for range 4 {
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatal("watch remained after shutdown")
		}
	}
}

func TestBatchLimit(t *testing.T) {
	ids := make([]string, 50)
	for i := range ids {
		ids[i] = "sp:1"
	}
	r := Request{Command: "batch-add", IDs: &ids}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	ids = append(ids, "sp:2")
	if r.Validate() == nil {
		t.Fatal("oversized batch accepted")
	}
	ids = ids[:2]
	r.Command = "play"
	if r.Validate() == nil {
		t.Fatal("batch accepted for play")
	}
}
