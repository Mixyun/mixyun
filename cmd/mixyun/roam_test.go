package main

import (
	"context"
	"image"
	"image/color"
	"image/draw"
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

// TestRoamArtCoverage checks that every Roam tag and RoamLiked has a
// bundled representative image that decodes, blurs, and caches cleanly.
func TestRoamArtCoverage(t *testing.T) {
	tags := []string{netease.RoamLiked}
	for _, group := range netease.RoamTags {
		tags = append(tags, group...)
	}
	for _, tag := range tags {
		bmp := roamArtwork(tag, false)
		if bmp == nil {
			t.Errorf("roamArtwork(%q, false) = nil", tag)
			continue
		}
		if w, h := bmp.Size(); w == 0 || h == 0 {
			t.Errorf("roamArtwork(%q, false) has empty size %dx%d", tag, w, h)
		}
		if roamArtwork(tag, false) != bmp {
			t.Errorf("roamArtwork(%q, false) did not reuse cached bitmap", tag)
		}
		phos := roamArtwork(tag, true)
		if phos == nil || phos == bmp {
			t.Errorf("roamArtwork(%q, true) did not return a separate phosphor bitmap", tag)
		}
	}
}

// TestBlurRoamArt checks that blurRoamArt softens sharp edges while keeping
// the borders fully opaque.
func TestBlurRoamArt(t *testing.T) {
	b := image.Rect(0, 0, 64, 36)
	src := image.NewRGBA(b)
	draw.Draw(src, image.Rect(0, 0, 32, 36), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(32, 0, 64, 36), image.NewUniform(color.RGBA{B: 255, A: 255}), image.Point{}, draw.Src)

	got := blurRoamArt(src, roamBlurSigma)
	if got.Bounds().Size() != b.Size() {
		t.Fatalf("blurred bounds = %v, want %v", got.Bounds(), b)
	}
	// Edge pixels stay opaque without dark/transparent halo bleed.
	if c := got.RGBAAt(0, 0); c.A != 255 || c.R < 240 {
		t.Errorf("left corner = %v, want opaque red", c)
	}
	if c := got.RGBAAt(63, 35); c.A != 255 || c.B < 240 {
		t.Errorf("right corner = %v, want opaque blue", c)
	}
	// Seam is smoothly blended between red and blue.
	if c := got.RGBAAt(32, 18); c.R < 60 || c.B < 60 || c.A != 255 {
		t.Errorf("blurred seam = %v, want blended opaque purple", c)
	}
}

// TestRoamCardRenderedArtworkAndContrast verifies that Roam tiles draw
// varied blurred imagery (not flat fills) while keeping the title region
// dark enough for readable white ink in both dark and light themes.
func TestRoamCardRenderedArtworkAndContrast(t *testing.T) {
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

			for _, label := range []string{"Roaming Your likes…", "Roaming 70后…", "Roaming 90后…", "Roaming 粤语…", "Roaming 摇滚…"} {
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("no tile labelled %q", label)
				}
				if r.W <= 24 || r.H <= 24 || r.Y < 0 || r.Y+r.H > float32(img.Bounds().Dy()) {
					t.Fatalf("%q outside the sampled viewport: %v in %v", label, r, img.Bounds())
				}
				// Sample across the right half (clear of title text) to confirm
				// the blurred photo varies rather than drawing a flat colour.
				colors := map[color.RGBA]struct{}{}
				for y := int(r.Y + 12); y < int(r.Y+r.H-12); y += 8 {
					for x := int(r.X + r.W*0.45); x < int(r.X+r.W-10); x += 8 {
						colors[img.RGBAAt(x, y)] = struct{}{}
					}
				}
				if len(colors) < 6 {
					t.Errorf("%q has only %d distinct colours on its right half; want blurred artwork", label, len(colors))
				}
				// Sample the bottom-left padding area under the title region to
				// verify white ink reads at >= 4.5:1 against the darkened scrim.
				sample := img.RGBAAt(int(r.X+14), int(r.Y+r.H-14))
				bg := color.NRGBA{R: sample.R, G: sample.G, B: sample.B, A: 255}
				if ratio := contrast(white, bg); ratio < 4.5 {
					t.Errorf("%q scrim sample %v gives %.2f:1 contrast with white ink, want >= 4.5:1", label, bg, ratio)
				}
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
