package main

import (
	"context"
	"testing"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

func TestBilibiliGroups(t *testing.T) {
	mine := media.Playlist{ID: "fav.42.1", Mine: true}
	series := media.Playlist{ID: "follow.42.1", Saved: true}
	saved := media.Playlist{ID: "saved.42.1", Saved: true}
	if len(bilibiliGroups(nil)) != 0 || len(bilibiliGroups([]media.Playlist{mine})) != 1 {
		t.Fatal("empty sections should be omitted")
	}
	groups := bilibiliGroups([]media.Playlist{series, mine, saved})
	if len(groups) != 2 || len(groups[0].lists) != 1 || groups[0].lists[0].ID != mine.ID ||
		len(groups[1].lists) != 2 || groups[1].lists[0].ID != series.ID || groups[1].lists[1].ID != saved.ID {
		t.Fatalf("unexpected order: %+v", groups)
	}
	if groups[0].key != string(bilibiliSource)+":personal-playlists" || groups[1].key != bilibiliGroups([]media.Playlist{saved})[0].key {
		t.Fatal("Home keys changed with the contents of the library")
	}
}

func TestBilibiliLibrarySections(t *testing.T) {
	for _, device := range []string{"desktop", "phone"} {
		t.Run(device, func(t *testing.T) {
			width := 1100
			if device == "phone" {
				width = 390
				asDevice(t, "android", width, 844)
			}
			s := newTestShell(t)
			lists := []media.Playlist{{ID: "follow.42.1", Title: "Concert", Saved: true}}
			for i := range 10 {
				lists = append(lists, media.Playlist{ID: "fav.42." + count(i+1), Title: "Folder " + count(i), Mine: true})
			}
			lists = append(lists, media.Playlist{ID: "saved.42.1", Title: "Interviews", Saved: true})
			remove, err := s.a.PluginSources().Register("bilibili", "Bilibili", "bilibili", "Bilibili", []string{"*.example.com"},
				func(context.Context, string) ([]media.Track, error) { return nil, nil },
				func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil },
				pluginsources.Options{
					Playlists: func(context.Context) ([]media.Playlist, error) { return lists, nil },
					Playlist:  func(context.Context, string) (media.Playlist, error) { return lists[0], nil },
				})
			if err != nil {
				t.Fatal(err)
			}
			defer remove()
			s.set.HomePivot = string(bilibiliSource)
			tt := testerOf(t, s, width, 2400)
			for _, path := range []string{"/", "/library/mixes", libraryPath(string(bilibiliSource))} {
				show(s, tt, path)
				waitText(t, s, tt, "Concert")
				for _, title := range []string{locales.LibraryBilibiliCreated(), locales.LibraryBilibiliSubscriptions()} {
					if !tt.HasText(s.lk.words(title)) || tt.HasText(locales.TilesScrollOn(title)) {
						t.Fatalf("%s: expected a vertical section for %q: %q", path, title, tt.Texts())
					}
				}
				first, ok1 := tt.Find("Folder 0")
				last, ok2 := tt.Find("Folder 9")
				sub, ok3 := tt.Find("Concert")
				if !ok1 || !ok2 || !ok3 || first.Y >= last.Y || last.Y >= sub.Y || !tt.HasText("Interviews") {
					t.Fatalf("%s: expected wrapped folders above subscriptions: %v %v %v", path, first, last, sub)
				}
			}
			if device == "desktop" {
				before, _ := tt.Find("Folder 9")
				tt.Resize(1600, 2400)
				tt.Frame()
				if after, ok := tt.Find("Folder 9"); !ok || after.Y >= before.Y {
					t.Fatalf("wider window did not fit more folders per row: %v -> %v", before, after)
				}
				click(t, s, tt, "Concert")
				if got := s.router.Location(); got != playlistPath(media.ID(bilibiliSource, lists[0].ID)) {
					t.Fatalf("opened %q", got)
				}
			}
			s.set.HomeShelves = []settings.HomeShelf{{Key: string(bilibiliSource) + ":personal-playlists", Hidden: true}}
			show(s, tt, "/")
			waitText(t, s, tt, "Concert")
			if tt.HasText("Folder 0") {
				t.Fatal("Home ignored the hidden folders section")
			}
		})
	}
}
