package pluginsources

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestAccountIdentity(t *testing.T) {
	r := New()
	defer registerTest(t, r, nil, nil)()
	source := media.PluginSource("kugou", "kugou")
	e, _ := r.entry(source)
	profile := AccountStatus{SignedIn: true, ID: "0012", Name: "Same name"}
	e.auth.Status = func(context.Context) (AccountStatus, error) { return profile, nil }
	read := func() AccountStatus {
		t.Helper()
		s, err := r.Account(t.Context(), source)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := read()
	if first.ID != "0012" {
		t.Fatal("lost leading zeros")
	}
	data, err := json.Marshal(first)
	if err != nil || strings.Contains(string(data), first.ID) {
		t.Fatalf("status JSON: %s, %v", data, err)
	}
	rev := r.Revision()
	profile.Name = "Renamed"
	read()
	if r.Revision() != rev {
		t.Fatal("rename changed account")
	}
	e.liked = func(context.Context) ([]media.Track, error) {
		return []media.Track{{ID: "song", Title: "Private favorite"}}, nil
	}
	tracks, err := r.Liked(t.Context(), source)
	if err != nil || len(tracks) != 1 {
		t.Fatalf("liked: %v, %v", tracks, err)
	}
	profile.ID = "12"
	read()
	if r.Revision() == rev {
		t.Fatal("missed switch between accounts with the same name")
	}
	if _, ok := r.LookupTrack(tracks[0].ID); ok {
		t.Fatal("old favorite retained")
	}
	for _, id := range []string{"", " 12", "12\n", strings.Repeat("a", 257), "bad/id"} {
		profile.ID = id
		if got := read(); got.ID != "" || !got.SignedIn || got.Name != "Renamed" {
			t.Fatalf("legacy profile: %+v", got)
		}
	}
	profile.SignedIn = false
	profile.ID = "12"
	if got := read(); got != (AccountStatus{}) {
		t.Fatalf("signed out: %+v", got)
	}
}

func TestStaleAccountReads(t *testing.T) {
	for _, change := range []string{"signout", "reload", "switch"} {
		t.Run(change, func(t *testing.T) {
			r := New()
			remove := registerTest(t, r, nil, nil)
			defer remove()
			source := media.PluginSource("kugou", "kugou")
			e, _ := r.entry(source)
			id := "alice"
			e.auth.Status = func(context.Context) (AccountStatus, error) { return AccountStatus{SignedIn: true, ID: id}, nil }
			e.auth.SignOut = func(context.Context) error { return nil }
			if _, err := r.Account(t.Context(), source); err != nil {
				t.Fatal(err)
			}
			transition := func() {
				switch change {
				case "signout":
					if err := r.SignOut(t.Context(), source); err != nil {
						t.Fatal(err)
					}
				case "reload":
					remove()
					t.Cleanup(registerTest(t, r, nil, nil))
				case "switch":
					id = "bob"
					if _, err := r.Account(t.Context(), source); err != nil {
						t.Fatal(err)
					}
				}
			}
			e.liked = func(context.Context) ([]media.Track, error) {
				transition()
				return []media.Track{{ID: "song", Title: "Alice"}}, nil
			}
			if tracks, err := r.Liked(t.Context(), source); !errors.Is(err, ErrAccountChanged) || tracks != nil {
				t.Fatalf("stale favorites: %v, %v", tracks, err)
			}
			if _, ok := r.LookupTrack(media.ID(source, "song")); ok {
				t.Fatal("stale result cached")
			}
		})
	}
}

func TestAccountReadsAfterSignOut(t *testing.T) {
	r := New()
	defer registerTest(t, r, nil, nil)()
	source := media.PluginSource("kugou", "kugou")
	e, _ := r.entry(source)
	e.auth.SignOut = func(context.Context) error { return nil }
	logout := func() {
		if err := r.SignOut(t.Context(), source); err != nil {
			t.Fatal(err)
		}
	}
	e.auth.Status = func(context.Context) (AccountStatus, error) {
		logout()
		return AccountStatus{SignedIn: true, ID: "old"}, nil
	}
	e.playlists = func(context.Context) ([]media.Playlist, error) {
		logout()
		return []media.Playlist{{ID: "list", Title: "Old"}}, nil
	}
	e.home = func(context.Context) ([]HomeShelf, error) {
		logout()
		return []HomeShelf{{Key: "old", Title: "Old", Tracks: []media.Track{{ID: "song", Title: "Old"}}}}, nil
	}
	if s, err := r.Account(t.Context(), source); !errors.Is(err, ErrAccountChanged) || s.SignedIn {
		t.Fatalf("status: %+v, %v", s, err)
	}
	if p, err := r.PersonalPlaylists(t.Context(), source); !errors.Is(err, ErrAccountChanged) || p != nil {
		t.Fatalf("playlists: %+v, %v", p, err)
	}
	e.radio = func(context.Context, media.Track) ([]media.Track, error) {
		logout()
		return []media.Track{{ID: "song", Title: "Old"}}, nil
	}
	e.roam = func(context.Context, string) ([]media.Track, error) {
		logout()
		return []media.Track{{ID: "song", Title: "Old"}}, nil
	}
	if tracks, err := r.Radio(t.Context(), source, media.Track{}); !errors.Is(err, ErrAccountChanged) || tracks != nil {
		t.Fatalf("radio: %+v, %v", tracks, err)
	}
	if tracks, err := r.Roam(t.Context(), source, "liked"); !errors.Is(err, ErrAccountChanged) || tracks != nil {
		t.Fatalf("roam: %+v, %v", tracks, err)
	}
	if _, ok := r.LookupTrack(media.ID(source, "song")); ok {
		t.Error("cached stale radio or roam result")
	}
	if h, err := r.Home(t.Context(), source); !errors.Is(err, ErrAccountChanged) || h != nil {
		t.Fatalf("home: %+v, %v", h, err)
	}
}

func TestWholePlaylistInvalidation(t *testing.T) {
	for _, change := range []string{"switch", "signout", "reload", "disable", "cancel"} {
		t.Run(change, func(t *testing.T) {
			r := New()
			search := func(context.Context, string) ([]media.Track, error) {
				return []media.Track{{ID: "song", Title: "New"}}, nil
			}
			remove := registerTest(t, r, search, nil)
			defer remove()
			src := media.PluginSource("kugou", "kugou")
			e, _ := r.entry(src)
			id := "alice"
			e.auth.Status = func(context.Context) (AccountStatus, error) { return AccountStatus{SignedIn: true, ID: id}, nil }
			e.auth.SignOut = func(context.Context) error { return nil }
			if _, err := r.Account(t.Context(), src); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := ErrAccountChanged
			e.playlist = func(context.Context, string) (media.Playlist, error) {
				switch change {
				case "switch":
					id = "bob"
					if _, err := r.Account(t.Context(), src); err != nil {
						t.Fatal(err)
					}
				case "signout":
					if err := r.SignOut(t.Context(), src); err != nil {
						t.Fatal(err)
					}
				case "reload":
					remove()
					t.Cleanup(registerTest(t, r, search, nil))
				case "disable":
					remove()
				case "cancel":
					cancel()
					want = context.Canceled
				}
				if change != "disable" {
					if _, err := r.Search(t.Context(), src, "new"); err != nil {
						t.Fatal(err)
					}
				}
				return media.Playlist{ID: "list", Tracks: []media.Track{{ID: "song", Title: "Old"}}}, nil
			}
			if got, err := r.Playlist(ctx, src, "list"); !errors.Is(err, want) || len(got.Tracks) != 0 {
				t.Errorf("stale playlist: %v, %v", got.Tracks, err)
			}
			if got, ok := r.LookupTrack(media.ID(src, "song")); ok != (change != "disable") || ok && got.Title != "New" {
				t.Errorf("cache after invalidation: %v", got.Title)
			}
		})
	}
}

func TestOtherReadsAfterSignOut(t *testing.T) {
	r := New()
	defer registerTest(t, r, nil, nil)()
	src := media.PluginSource("kugou", "kugou")
	e, _ := r.entry(src)
	e.auth.SignOut = func(context.Context) error { return nil }
	logout := func() {
		if err := r.SignOut(t.Context(), src); err != nil {
			t.Fatal(err)
		}
	}
	songs := []media.Track{{ID: "song", Title: "Old"}}
	track := media.Track{ID: media.ID(src, "song"), Source: src}
	e.album = func(context.Context, string) (media.Album, error) {
		logout()
		return media.Album{ID: "a", Tracks: songs}, nil
	}
	e.artist = func(context.Context, string) (media.Artist, error) {
		logout()
		return media.Artist{ID: "a", TopTracks: songs}, nil
	}
	e.suggestions = func(context.Context, string) (media.Suggestions, error) {
		logout()
		return media.Suggestions{Items: []media.Item{{Kind: media.ItemTrack, Track: &songs[0]}}}, nil
	}
	e.lyrics = func(context.Context, media.Track) (lyrics.Lyrics, error) {
		logout()
		return lyrics.Lyrics{Source: "Old"}, nil
	}
	e.resolve = func(context.Context, media.Track) (Audio, error) {
		logout()
		return Audio{URL: "https://audio.kugou.com/old", MimeType: "audio/mpeg"}, nil
	}
	check := func(err error, stale bool) {
		t.Helper()
		_, cached := r.LookupTrack(track.ID)
		if !errors.Is(err, ErrAccountChanged) || stale || cached {
			t.Fatalf("err=%v stale=%t cached=%t", err, stale, cached)
		}
	}
	a, err := r.Album(t.Context(), src, "a")
	check(err, a.ID != "")
	b, err := r.Artist(t.Context(), src, "a")
	check(err, b.ID != "")
	s, err := r.Suggestions(t.Context(), src, "a")
	check(err, len(s.Items) > 0)
	l, _, err := r.Lyrics(t.Context(), track)
	check(err, l.Source != "")
	audio, err := r.Resolve(t.Context(), track)
	check(err, audio.URL != "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	e.playlist = func(context.Context, string) (media.Playlist, error) {
		t.Fatal("dispatched canceled request")
		return media.Playlist{}, nil
	}
	if _, err := r.Playlist(ctx, src, "list"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
