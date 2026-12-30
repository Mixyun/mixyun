package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/locales"
)

func registerLikedPages(t *testing.T, s *shell, id string, read pluginsources.LikedPageFunc) media.Source {
	t.Helper()
	remove, err := s.a.PluginSources().Register(id, id, "src", id, []string{"example.org"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
		pluginsources.Options{Liked: func(context.Context) ([]media.Track, error) { t.Error("loaded the whole library"); return nil, nil }, LikedPage: read})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(remove)
	return media.PluginSource(id, "src")
}

func TestLikedPagesInLibrary(t *testing.T) {
	s := newTestShell(t)
	var first, next atomic.Int32
	src := registerLikedPages(t, s, "online", func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
		a := media.Track{ID: "a", Title: "First remote"}
		if cursor == "" {
			first.Add(1)
			return pluginsources.LikedPage{Tracks: []media.Track{a}, NextCursor: "next"}, nil
		}
		if next.Add(1) == 1 {
			return pluginsources.LikedPage{}, errors.New("secret failure")
		}
		return pluginsources.LikedPage{Tracks: []media.Track{a, {ID: "b", Title: "Second remote"}}}, nil
	})
	local := testTracks[0]
	if err := s.svc.Collection.SetLiked(t.Context(), local, true); err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 1280, 1200)
	show(s, tt, "/library/liked")
	waitText(t, s, tt, "First remote")
	if first.Load() != 1 || !tt.HasText(local.Title) {
		t.Fatal(tt.Texts())
	}
	waitText(t, s, tt, locales.PluginDiagnosticsReason("PLUGIN_ERROR"))
	if !tt.HasText("First remote") || tt.HasText("secret failure") {
		t.Fatal(tt.Texts())
	}
	click(t, s, tt, s.lk.sentence(locales.SearchMoreRetry("online")))
	waitText(t, s, tt, "Second remote")
	if len(s.tools["liked"].view.tracks) != 3 || tt.HasText(s.lk.sentence(locales.SearchMoreRetry("online"))) || s.a.IsLiked(media.ID(src, "b")) {
		t.Fatal(tt.Texts())
	}
	show(s, tt, libraryPath(string(src)))
	waitText(t, s, tt, "Second remote")
	if first.Load() != 1 || next.Load() != 2 {
		t.Fatalf("cache missed: %d %d", first.Load(), next.Load())
	}
}

func TestLikedPagesCancel(t *testing.T) {
	for _, action := range []string{"leave", "refresh"} {
		t.Run(action, func(t *testing.T) {
			s := newTestShell(t)
			var first, next atomic.Int32
			canceled := make(chan struct{}, 2)
			src := registerLikedPages(t, s, "demo", func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
				if cursor == "" {
					title := "Before"
					if first.Add(1) > 1 {
						title = "Updated"
					}
					return pluginsources.LikedPage{Tracks: likedTestRows(title, 30), NextCursor: "more"}, nil
				}
				next.Add(1)
				<-ctx.Done()
				canceled <- struct{}{}
				return pluginsources.LikedPage{Tracks: []media.Track{{ID: "late", Title: "Late"}}}, nil
			})
			tt := tester(t, s)
			show(s, tt, "/library/liked")
			waitText(t, s, tt, "Before")
			click(t, s, tt, "shuffle")
			key, l := s.pluginLiked(src)
			s.nextLiked(key, src, l)
			until(t, s, tt, "next page requested", func() bool { return next.Load() > 0 })
			if action == "leave" {
				show(s, tt, "/library/history")
			} else {
				pressRefresh(t, tt)
				waitText(t, s, tt, "Updated")
			}
			until(t, s, tt, "canceled", func() bool { return len(canceled) == 1 && len(s.likedRequests) == 0 })
			if action == "leave" {
				show(s, tt, "/library/liked")
				waitText(t, s, tt, "Before")
			}
			if tt.HasText("Late") || next.Load() != 1 || s.likedAction != nil {
				t.Fatal(tt.Texts())
			}
		})
	}
}

func TestLikedPagesPhoneAndConcurrentSources(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	release := make(chan struct{})
	for _, name := range []string{"alpha", "beta"} {
		registerLikedPages(t, s, name, func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
			if cursor == "" {
				return pluginsources.LikedPage{Tracks: []media.Track{{ID: "1", Title: name + " first"}}, NextCursor: "more"}, nil
			}
			if name == "alpha" {
				select {
				case <-ctx.Done():
					return pluginsources.LikedPage{}, ctx.Err()
				case <-release:
				}
			}
			return pluginsources.LikedPage{Tracks: []media.Track{{ID: "2", Title: name + " second"}}}, nil
		})
	}
	tt := testerOf(t, s, 360, 800)
	tapTab(s, tt, 360, 800, 0, 2)
	waitText(t, s, tt, "beta second")
	close(release)
	waitText(t, s, tt, "alpha second")
	if len(s.tools["liked"].view.tracks) != 4 || !tt.HasText("beta second") {
		t.Fatal(tt.Texts())
	}
}

func likedTestRows(title string, n int) []media.Track {
	rows := make([]media.Track, n)
	for i := range rows {
		rows[i] = media.Track{ID: title + count(i), Title: title + count(i)}
	}
	rows[0].Title = title
	return rows
}

func TestLikedPagesScrollAndSearch(t *testing.T) {
	for _, tab := range []string{"liked", "source"} {
		for _, mode := range []string{"scroll", "search", "many matches"} {
			t.Run(tab+"/"+mode, func(t *testing.T) {
				s := newTestShell(t)
				var calls atomic.Int32
				src := registerLikedPages(t, s, "online", func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
					calls.Add(1)
					switch cursor {
					case "":
						return pluginsources.LikedPage{Tracks: likedTestRows("PageOne", 100), NextCursor: "second"}, nil
					case "second":
						return pluginsources.LikedPage{Tracks: likedTestRows("PageTwo", 100), NextCursor: "third"}, nil
					default:
						return pluginsources.LikedPage{Tracks: likedTestRows("PageThree", 1)}, nil
					}
				})
				tt := tester(t, s)
				path, key := "/library/liked", "liked"
				if tab == "source" {
					path, key = libraryPath(string(src)), "plugin-liked:"+string(src)
				}
				show(s, tt, path)
				waitText(t, s, tt, "PageOne")
				tt.Frame()
				if calls.Load() != 1 || len(s.likedRequests) != 0 || tt.HasText("More likes from online · 100 loaded") {
					t.Fatalf("unexpected initial load: %d calls; %v", calls.Load(), tt.Texts())
				}
				if mode == "many matches" {
					click(t, s, tt, "Search this list")
					tt.Type("page")
					waitText(t, s, tt, "201 of 201")
				} else if mode == "search" {
					click(t, s, tt, "Search this list")
					tt.Type("pagethree")
					waitText(t, s, tt, "PageThree")
					if !tt.HasText("1 of 201") {
						t.Fatal(tt.Texts())
					}
				} else {
					scrollBy(tt, 800)
					if calls.Load() != 1 || len(s.likedRequests) != 0 {
						t.Fatal("loaded before reaching the end")
					}
					scrollBy(tt, 10000)
					until(t, s, tt, "second page", func() bool { return len(s.tools[key].of) == 200 })
					tt.Frame()
					if calls.Load() != 2 || len(s.likedRequests) != 0 || s.pageY() < 1000 {
						t.Fatalf("calls=%d position=%g", calls.Load(), s.pageY())
					}
					scrollBy(tt, 10000)
					until(t, s, tt, "last page", func() bool { return len(s.tools[key].of) == 201 })
				}
				if calls.Load() != 3 {
					t.Fatalf("got %d calls", calls.Load())
				}
			})
		}
	}
}

func TestLikedPagesWholeCollection(t *testing.T) {
	for _, button := range []string{"play", "shuffle", "download", "Shuffle Liked songs"} {
		t.Run(button, func(t *testing.T) {
			s := likedShell(t, 101)
			var calls atomic.Int32
			release := make(chan struct{})
			registerLikedPages(t, s, "online", func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
				calls.Add(1)
				switch cursor {
				case "":
					return pluginsources.LikedPage{Tracks: likedTestRows("First", 30), NextCursor: "second"}, nil
				case "second":
					return pluginsources.LikedPage{Tracks: likedTestRows("Second", 30), NextCursor: "third"}, nil
				default:
					select {
					case <-ctx.Done():
						return pluginsources.LikedPage{}, ctx.Err()
					case <-release:
					}
					return pluginsources.LikedPage{Tracks: likedTestRows("Last", 1)}, nil
				}
			})
			tt := tester(t, s)
			show(s, tt, "/library/liked")
			until(t, s, tt, "initial tracks", func() bool { return len(s.tools["liked"].of) == 131 })
			if button == "Shuffle Liked songs" {
				scrollBy(tt, 800)
			}
			click(t, s, tt, button)
			until(t, s, tt, "last page requested", func() bool { return calls.Load() == 3 })
			if s.asking != nil || len(s.p.State().Queue) != 0 {
				t.Fatal("used an incomplete list")
			}
			close(release)
			until(t, s, tt, "whole collection", func() bool { return len(s.tools["liked"].of) == 162 && s.likedAction == nil })
			if button == "download" {
				if s.asking == nil || s.asking.title != locales.DownloadsConfirmTitle(101) {
					t.Fatalf("download prompt: %+v", s.asking)
				}
			} else {
				s.settle(t, func(st player.State) bool {
					return st.Playing && st.Shuffle == (button != "play") && len(st.Queue) == 162
				})
			}
		})
	}
}

func TestLikedPagesFailedAction(t *testing.T) {
	s := newTestShell(t)
	var attempts atomic.Int32
	registerLikedPages(t, s, "demo", func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
		if cursor == "" {
			return pluginsources.LikedPage{Tracks: likedTestRows("First", 40), NextCursor: "more"}, nil
		}
		if attempts.Add(1) == 1 {
			return pluginsources.LikedPage{}, errors.New("private detail")
		}
		return pluginsources.LikedPage{Tracks: likedTestRows("Last", 1)}, nil
	})
	tt := tester(t, s)
	show(s, tt, "/library/liked")
	waitText(t, s, tt, "First")
	click(t, s, tt, "shuffle")
	retry := s.lk.sentence(locales.SearchMoreRetry("demo"))
	waitText(t, s, tt, retry)
	tt.Frame()
	if len(s.p.State().Queue) != 0 || s.likedAction != nil || attempts.Load() != 1 || tt.HasText("private detail") {
		t.Fatal("failed load must stop and wait for an explicit retry")
	}
	scrollBy(tt, 10000)
	last, ok := tt.Find("First39")
	button, found := tt.Find(retry)
	if !ok || !found || button.Y < last.Y+last.H {
		t.Fatalf("last row %v, retry %v", last, button)
	}
	click(t, s, tt, retry)
	waitText(t, s, tt, "Last")
	if attempts.Load() != 2 || len(s.p.State().Queue) != 0 {
		t.Fatal("retry unexpectedly changed playback")
	}
}
