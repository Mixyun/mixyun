package main

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/i18n"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/locales"
)

func TestHomeFeaturedTracks(t *testing.T) {
	for _, phone := range []bool{false, true} {
		t.Run(map[bool]string{false: "desktop", true: "phone"}[phone], func(t *testing.T) {
			width := 1280
			if phone {
				width = 390
				asDevice(t, "android", width, 1600)
			}
			s := newTestShell(t)
			reg := s.a.PluginSources()
			gate := make(chan struct{})
			var healthy, slow atomic.Int32
			for _, name := range []string{"slow", "working"} {
				remove, err := reg.Register(name, name, "src", name, []string{"example.org"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{Home: func(ctx context.Context) ([]pluginsources.HomeShelf, error) {
					if name == "slow" {
						if slow.Add(1) == 1 {
							select {
							case <-gate:
								return nil, errors.New("private failure")
							case <-ctx.Done():
								return nil, ctx.Err()
							}
						}
					} else {
						healthy.Add(1)
					}
					return []pluginsources.HomeShelf{{Key: app.HomeForYou, Title: name + " feed", Tracks: []media.Track{{ID: "song", Title: name + " pick", Artists: []media.Ref{{Name: name}}}}}}, nil
				}})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(remove)
			}
			tt := testerOf(t, s, width, 1600)
			defer tt.Close()
			show(s, tt, "/")
			waitText(t, s, tt, "working pick")
			title := locales.HomeFeaturedTracks()
			if phone {
				title = locales.HomePhoneForYou()
			}
			if tt.HasText("working feed") || !tt.HasText(title) {
				t.Fatalf("unexpected shelves %q", tt.Texts())
			}
			close(gate)
			until(t, s, tt, "failed provider", func() bool {
				l, _ := s.loads["plugin-home:"+string(media.PluginSource("slow", "src"))].(*loaded[[]media.Shelf])
				return l != nil && l.done && l.err != nil
			})
			if tt.HasText("private failure") || !tt.HasText("working pick") {
				t.Fatal(tt.Texts())
			}
			click(t, s, tt, s.lk.sentence(locales.WidgetsTryAgain()))
			waitText(t, s, tt, "slow pick")
			if healthy.Load() != 1 || slow.Load() != 2 || !tt.HasText("working pick") {
				t.Fatal(tt.Texts())
			}
			groups := s.homeGroups(nil, nil)
			src := media.PluginSource("working", "src")
			if got := placeKeys(homePlaces(nil, groups, src)); !slices.Equal(got, []string{string(src) + ":for-you"}) {
				t.Fatalf("source pivot: %q", got)
			}
			if got := placeKeys(homePlaces(nil, groups, media.SourceLocal)); slices.Contains(got, homeFeatured) {
				t.Fatalf("local pivot: %q", got)
			}
			if got := placeKeys(homePlaces(layoutOf("-"+homeFeatured), groups, "")); slices.Contains(got, homeFeatured) {
				t.Fatalf("hidden: %q", got)
			}
			was := i18n.Locale()
			i18n.SetLocaleFunc(func() string { return "zh-Hans" })
			t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
			show(s, tt, "/")
			filter, heading := "混合", "混云精选"
			if phone {
				filter, heading = "全部音源", "为你推荐"
			}
			if !tt.HasText(filter) || !tt.HasText(heading) {
				t.Fatalf("missing mixed Home labels: %q", tt.Texts())
			}
		})
	}
}
