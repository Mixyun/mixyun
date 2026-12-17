package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/locales"
)

// roamPage shows NetEase's tags by era, language and genre; a tag plays
// its songs, shuffled. Signed in, a tile before them roams after what
// the user liked.
func (s *shell) roamPage(c *ui.Context) {
	s.pageScroll(c, func() {
		s.pageHeader(c, locales.RoamTitle(), nil, nil)
		compact := s.paneWidth(c) < 720
		browse := func() {
			if s.button(c, "roam-styles", locales.RoamStyles(), false).Clicked() {
				s.navigate("/roam/styles")
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(12).Margin(0, 0, 16).Children(func() {
			learning := s.st.Learning
			label := locales.RoamLearn()
			if s.switchOf(c.Key("roam-learn"), &learning).Label(label).Changed() {
				s.p.SetLearning(learning)
			}
			ui.Text(c, label).Grow(1).MinWidth(0).TextColor(s.lk.text)
			if !compact {
				browse()
			}
		})
		if compact {
			ui.Row(c).Margin(0, 0, 16).Children(browse)
		}
		if s.st.Learning || s.st.LearnedPlays > 0 {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Margin(0, 0, 16).Children(func() {
				ui.Text(c, locales.RoamLocal()+" · "+count(s.st.LearnedPlays)).Grow(1).MinWidth(0).TextColor(s.lk.muted)
				if s.button(c, "roam-clear", locales.RoamClear(), false).Clicked() {
					s.p.ClearLearning()
				}
			})
		}
		s.roamTags(c)
	})
}

func (s *shell) roamTags(c *ui.Context) {
	titles := [3]string{locales.RoamByEra(), locales.RoamByLanguage(), locales.RoamByGenre()}
	if s.signedIn(media.SourceNetEase) {
		s.sectionTitle(c, locales.RoamForYou())
		ui.Grid(c.Key("roam-you")).Columns(s.moodColumns(c)).GapX(10).GapY(10).Margin(0, 0, 48).Children(func() {
			if name := locales.RoamLiked(); s.roamTile(c, "roam-liked", netease.RoamLiked, name, locales.RoamStarting(name)) {
				s.roam(netease.RoamLiked, name)
			}
		})
	}
	for gi, tags := range netease.RoamTags {
		s.sectionTitle(c, titles[gi])
		ui.Grid(c.Key("roam-"+count(gi))).Columns(s.moodColumns(c)).GapX(10).GapY(10).Margin(0, 0, 48).Children(func() {
			for ti, tag := range tags {
				if s.roamTile(c, "roam-"+count(gi)+"-"+count(ti), tag, tag, locales.RoamStarting(tag)) {
					s.roam(tag, tag)
				}
			}
		})
	}
}

func (s *shell) roamTile(c *ui.Context, key, tag, title, label string) bool {
	k := &s.lk
	t := s.buttonBase(c.Key(key)).Height(104).Padding(14).AlignItems(ui.Start).Justify(ui.Start).
		Radius(k.radius).Label(label).Cursor(ui.CursorPointer).Clip()
	if k.moves() {
		s.pressMotion(t, 0.97)
	} else if t.Pressed() {
		t.Scale(0.97, 0.97)
	}
	bg, ink := k.roamTileColors(tag, hovers(c, t))
	t.Background(bg).Children(func() {
		ui.Text(c, k.words(title)).FontSize(k.size(1.375)).FontWeight(max(k.titleWeight(), 500)).
			Font(k.display).TextColor(ink).MaxLines(2)
	})
	return t.Clicked()
}

func (k *look) roamTileColors(tag string, hovered bool) (bg, ink ui.Color) {
	accent := roamAccent(tag, k.fx.phosphor)
	if accent.A == 0 {
		accent = k.accent
	}
	strength := 0.29
	if hovered {
		strength = 0.39
	}
	bg = mixUI(k.bg, accent, strength)
	return bg, col(readableAt(nrgba(k.text), nrgba(bg), 4.5))
}

// roam plays the songs of a tag, shuffled; name is the tag as its tile
// names it.
func (s *shell) roam(tag, name string) {
	s.notes = append(s.notes, notice(locales.RoamStarting(name)))
	ctx := s.startRoamRequest()
	go func() {
		tracks, err := s.svc.Catalog.Roam(ctx, tag)
		s.update(func() { s.finishRoam(ctx, tag, name, tracks, err) })
	}()
}

func (s *shell) startRoamRequest() context.Context {
	s.stopRoamRequest()
	s.roamContext, s.cancelRoam = context.WithTimeout(context.Background(), time.Minute)
	return s.roamContext
}

func (s *shell) stopRoamRequest() {
	if s.cancelRoam != nil {
		s.cancelRoam()
		s.roamContext, s.cancelRoam = nil, nil
	}
}

func (s *shell) finishRoam(ctx context.Context, tag, name string, tracks []media.Track, err error) {
	// A response may already be waiting on the UI thread when another tile wins.
	if ctx != s.roamContext {
		return
	}
	s.stopRoamRequest()
	switch {
	case err != nil:
		s.notes = append(s.notes, noticeOf(err))
	case len(tracks) == 0:
		s.notes = append(s.notes, notice(locales.RoamNothing(name)))
	default:
		s.playEndless(tracks, func(ctx context.Context) ([]media.Track, error) { return s.svc.Catalog.Roam(ctx, tag) })
	}
}
