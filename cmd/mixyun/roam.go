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
	n := 0
	if s.signedIn(media.SourceNetEase) {
		s.sectionTitle(c, locales.RoamForYou())
		ui.Grid(c.Key("roam-you")).Columns(s.moodColumns(c)).GapX(10).GapY(10).Margin(0, 0, 48).Children(func() {
			if name := locales.RoamLiked(); s.roamTile(c, "roam-liked", netease.RoamLiked, 3, name, locales.RoamStarting(name)) {
				s.roam(netease.RoamLiked, name)
			}
		})
	}
	for gi, tags := range netease.RoamTags {
		s.sectionTitle(c, titles[gi])
		ui.Grid(c.Key("roam-"+count(gi))).Columns(s.moodColumns(c)).GapX(10).GapY(10).Margin(0, 0, 48).Children(func() {
			for ti, tag := range tags {
				tone := n % 4
				n++
				if s.roamTile(c, "roam-"+count(gi)+"-"+count(ti), tag, tone, tag, locales.RoamStarting(tag)) {
					s.roam(tag, tag)
				}
			}
		})
	}
}

// roamTile is a card for a Roam tag backed by its softly blurred
// representative image and a directional dark scrim so the title stays
// readable in every theme.
func (s *shell) roamTile(c *ui.Context, key, tag string, tone int, title, label string) bool {
	k := &s.lk
	bmp := roamArtwork(tag, k.fx.phosphor)
	bg := k.tile(tone)
	if bmp != nil {
		bg = ui.Color{R: 16, G: 18, B: 22, A: 255}
	}
	t := s.buttonBase(c.Key(key)).Height(104).AlignItems(ui.Start).Justify(ui.Start).
		Background(bg).Radius(k.radius).Label(label).Cursor(ui.CursorPointer).Clip()
	if bmp != nil {
		if k.dark {
			t.Border(1, ui.RGBA(255, 255, 255, 0.12))
		} else {
			t.Border(1, ui.RGBA(0, 0, 0, 0.10))
		}
	}
	if k.moves() {
		s.pressMotion(t, 0.97)
	} else if t.Pressed() {
		t.Scale(0.97, 0.97)
	}
	hovered := hovers(c, t)
	t.Children(func() {
		if bmp != nil {
			ui.Image(c, bmp).Absolute().Top(0).Right(0).Bottom(0).Left(0).Fit(ui.Cover).PassThrough()
			// Darker on the top-left behind the title for contrast, lighter
			// toward the bottom-right so the representative image shows through.
			fromA, toA := float32(0.74), float32(0.26)
			if hovered {
				fromA, toA = 0.62, 0.16
			}
			ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, ui.LinearGradient{
					From:  ui.RGBA(8, 10, 14, fromA),
					To:    ui.RGBA(8, 10, 14, toA),
					Angle: 118,
				}, 0)
			})
		}
		ink := k.tileText
		weight := k.titleWeight()
		if bmp != nil {
			ink = ui.Color{R: 255, G: 255, B: 255, A: 255}
			if k.fx.phosphor {
				ink = k.text
			}
			weight = max(weight, 500)
		}
		// Absolute after the background layers so the title paints cleanly
		// above both the blurred artwork and the readability scrim.
		ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Padding(14).
			AlignItems(ui.Start).Justify(ui.Start).PassThrough().Children(func() {
			txt := ui.Text(c, k.words(title)).FontSize(k.size(1.375)).FontWeight(weight).
				Font(k.display).TextColor(ink).MaxLines(2)
			if bmp != nil {
				txt.TextShadow(0, 1, 4, ui.RGBA(0, 0, 0, 0.45))
			}
		})
	})
	return t.Clicked()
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
		s.p.PlayEndless(tracks, func(ctx context.Context) ([]media.Track, error) { return s.svc.Catalog.Roam(ctx, tag) })
	}
}
