package control

import (
	"context"
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestLookupJellyfin(t *testing.T) {
	want := media.Track{ID: media.ID(media.SourceJellyfin, "srv-a.lib-shared.song1"), Source: media.SourceJellyfin, Title: "Blue in Green"}
	var asked string
	c := Clients{Jellyfin: func(_ context.Context, id string) (media.Track, error) {
		asked = id
		return want, nil
	}}
	got, err := c.Lookup(context.Background(), media.SourceJellyfin, "srv-a.lib-shared.song1")
	if err != nil || got.ID != want.ID || asked != "srv-a.lib-shared.song1" {
		t.Fatalf("Lookup = %+v, %v; asked %q", got, err, asked)
	}
	if _, err := (Clients{}).Lookup(context.Background(), media.SourceJellyfin, "srv-a.lib-shared.song1"); !errors.Is(err, media.ErrBadID) {
		t.Fatalf("Lookup without Jellyfin client = %v", err)
	}
}
