package main

import (
	"context"
	"image/color"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestRoamLearningControls(t *testing.T) {
	for _, width := range []int{360, 1280} {
		shell := newTestShell(t)
		window := testerOf(t, shell, width, 900)
		show(shell, window, "/roam")
		if window.HasText(locales.RoamClear()) || shell.p.State().Learning {
			t.Fatalf("%d: learning enabled before opt-in", width)
		}
		click(t, shell, window, locales.RoamLearn())
		shell.settle(t, func(state player.State) bool { return state.Learning })
		window.Frame()
		click(t, shell, window, locales.RoamClear())
		click(t, shell, window, locales.RoamLearn())
		shell.settle(t, func(state player.State) bool { return !state.Learning && state.LearnedPlays == 0 })
	}
}

// TestRoamPage shows the Roam page of the rail: a tile for each tag, by
// era, language and genre, and one for what the user liked once they
// signed in to NetEase Cloud Music.
func TestRoamPage(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/roam")
	for _, label := range []string{"Roaming 90后…", "Roaming 粤语…", "Roaming 摇滚…"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("no tile labelled %q", label)
		}
	}
	if _, ok := tt.Find("Roaming Your likes…"); ok {
		t.Error("signed out, a tile roams the likes")
	}
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{NetEase: app.NetEaseAccount{SignedIn: true}}}
	show(s, tt, "/roam")
	if _, ok := tt.Find("Roaming Your likes…"); !ok {
		t.Error("signed in, no tile roams the likes")
	}
}

func TestRoamArtCoverage(t *testing.T) {
	tags := []string{netease.RoamLiked}
	for _, group := range netease.RoamTags {
		tags = append(tags, group...)
	}
	for _, tag := range tags {
		accent := roamAccent(tag, false)
		if accent.A != 255 {
			t.Errorf("%q: representative image has no accent", tag)
		}
		if phosphor := roamAccent(tag, true); phosphor.A != 255 || phosphor.G <= phosphor.R || phosphor.G <= phosphor.B {
			t.Errorf("%q: expected opaque green phosphor accent, got %v", tag, phosphor)
		}
	}
}

func TestRoamCardRenderedColors(t *testing.T) {
	for _, tc := range []struct {
		theme  string
		layout settings.Layout
	}{
		{"material-dark", settings.LayoutExpressive},
		{"daylight", settings.LayoutTiles},
	} {
		t.Run(tc.theme, func(t *testing.T) {
			s := newTestShell(t)
			st := s.svc.Preferences.Get()
			st.FollowSystem, st.Theme, st.Layout, st.Panel = false, tc.theme, tc.layout, "none"
			if _, err := s.svc.Preferences.Set(st); err != nil {
				t.Fatal(err)
			}
			s.refresh()
			s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{NetEase: app.NetEaseAccount{SignedIn: true}}}
			// Include the genre row below the learning and directory controls.
			tt := testerOf(t, s, 1280, 1440)
			show(s, tt, "/roam")
			img := tt.Image()

			fills := map[color.RGBA]struct{}{}
			for _, tag := range []string{netease.RoamLiked, "70后", "90后", "粤语", "摇滚"} {
				name := tag
				if tag == netease.RoamLiked {
					name = locales.RoamLiked()
				}
				label := locales.RoamStarting(name)
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("no tile labelled %q", label)
				}
				if r.W <= 24 || r.H <= 24 || r.Y < 0 || r.Y+r.H > float32(img.Bounds().Dy()) {
					t.Fatalf("%q outside the sampled viewport: %v in %v", label, r, img.Bounds())
				}
				bg, ink := s.lk.roamTileColors(tag, false)
				want := color.RGBA{R: bg.R, G: bg.G, B: bg.B, A: bg.A}
				// Check both corners on the right, clear of the rounded edges and title.
				x := int(r.X + r.W - 12)
				for _, y := range []int{int(r.Y + 12), int(r.Y + r.H - 12)} {
					if got := img.RGBAAt(x, y); got != want {
						t.Errorf("%q at (%d, %d): got %v, want flat fill %v", label, x, y, got, want)
					}
				}
				fills[want] = struct{}{}
				if ratio := contrast(nrgba(ink), nrgba(bg)); ratio < 4.5 {
					t.Errorf("%q: title contrast %.2f:1, want at least 4.5:1", label, ratio)
				}
			}
			if len(fills) < 3 {
				t.Errorf("got %d distinct card fills, want at least 3", len(fills))
			}
		})
	}
}

func TestRoamLateFirstBatch(t *testing.T) {
	s := newTestShell(t)
	old := s.startRoamRequest()
	latest := s.startRoamRequest()
	if old.Err() != context.Canceled {
		t.Fatal("previous roam still running")
	}
	s.finishRoam(latest, "摇滚", "摇滚", testTracks[:1], nil)
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 })
	s.finishRoam(old, "民谣", "民谣", testTracks[2:3], nil)
	// Use a subsequent player command as a barrier for both results.
	s.p.SetLearning(true)
	s.settle(t, func(st player.State) bool { return st.Learning })
	if cur, ok := s.p.State().Current(); !ok || cur.Track.ID != testTracks[0].ID {
		t.Fatalf("late result replaced the selected track with %q", cur.Track.ID)
	}
}

func TestRoamFirstBatchNotices(t *testing.T) {
	for _, err := range []error{nil, context.DeadlineExceeded} {
		s := newTestShell(t)
		old := s.startRoamRequest()
		latest := s.startRoamRequest()
		before := len(s.notes)
		s.finishRoam(old, "摇滚", "摇滚", nil, err)
		if len(s.notes) != before || latest.Err() != nil {
			t.Fatal("stale response affected the new request")
		}
		s.finishRoam(latest, "摇滚", "摇滚", nil, err)
		if len(s.notes) != before+1 || s.roamContext != nil {
			t.Fatal("missing retry feedback or unfinished request")
		}
	}
}
