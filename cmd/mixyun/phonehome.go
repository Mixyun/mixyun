package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/locales"
)

// Keep the two personal shortcuts together even on a narrow display.
func (s *shell) phoneHomeMusic(last *media.Track, liked, mixes string) {
	tok := s.lk.tokens()
	ui.DynamicOn(s.phoneTrackKey, func(phoneTrackKey) {
		t := last
		if cur, ok := s.st.Current(); ok && !s.hides(cur.Track) {
			t = &cur.Track
		}
		if t != nil {
			s.phoneResumeCard(*t)
		}
	})
	ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.Gap(tok.Space2), style.Margin(0, 0, tok.Space4)).Children(func() {
		s.phoneMusicLink("tile-liked", locales.RailLikedSongs(), liked, solidIcons["heart"], "/library/liked")
		s.phoneMusicLink("tile-mixes", locales.RailYourMixes(), mixes, icon("queue"), "/library/mixes")
	})
}

func (s *shell) phoneResumeCard(t media.Track) {
	k := &s.lk
	tok := k.tokens()
	card := s.buttonBase().Key("tile-last").Label(locales.HomePlayAgain(t.Title)).Style(style.Radius(k.radius), style.Padding(tok.Space2), style.Gap(tok.Space3), style.Align(style.Center), style.Justify(style.Start), style.Margin(0, 0, tok.Space2), ui.GradientFill(ui.LinearGradient{From: k.surface.Mix(k.text, 0.045), To: k.surface, Angle: 112}))
	s.phone.pages.home = card
	s.pressMotion(card, 0.98)
	card.OnClick(func() {
		if cur, ok := s.st.Current(); ok && cur.Track.ID == t.ID {
			if !s.st.Playing && !s.st.Loading {
				s.p.Toggle()
			}
			s.phone.pages.fromHome = true
			s.openNowSheet()
			return
		}
		s.playTracks([]media.Track{t}, 0)
	})
	card.Children(func() {
		if len(t.Artwork) > 0 {
			s.phone.pages.homeCover = s.cover("last-art", t.Artwork, 56, false)
		} else {
			s.phone.pages.homeCover = ui.Icon(icon("disc")).Style(style.FontSize(44), style.TextColor(k.accent))
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(k.words(locales.HomeJumpBack())).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent), style.SingleLine(true))
			k.labelWeight(ui.Text(t.Title).Style(style.FontSize(k.size(1.12)), style.SingleLine(true)))
			ui.Text(names(t.Artists)).Style(style.TextColor(k.muted), style.FontSize(k.smallSize()), style.SingleLine(true))
		})
		s.phone.pages.homeToggle = ui.Box().Style(style.Width(38), style.Height(38), style.Radius(19), style.Background(k.accent), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() { ui.Icon(solidIcons["play"]).Style(style.TextColor(k.accentText), style.FontSize(22)) })
	})
}

func (s *shell) phoneMusicLink(key, title, caption string, glyph *ui.SVG, path string) {
	k := &s.lk
	b := s.buttonBase().Key(key).Label(title).Style(style.MinWidth(0), style.MinHeight(52), style.Padding(k.tokens().Space2), style.Radius(k.radii.item), style.Gap(8), style.Background(k.surface), style.Pressed(style.Background(k.press)), style.Align(style.Center), style.Justify(style.Start))
	s.pressMotion(b, 0.96)
	b.OnClick(func() { s.tick(feelSelection); s.navigate(path) })
	b.Children(func() {
		ui.Icon(glyph).Style(style.TextColor(k.text), style.FontSize(21), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			k.labelWeight(ui.Text(k.words(title)).Style(style.FontSize(k.bodySize()), style.MaxLines(2)))
			if caption != "" {
				ui.Text(caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			}
		})
	})
}

func (s *shell) phoneStartMusic(showPlugins bool) {
	s.sectionTitle(locales.HomeStartHere())
	s.listGroup(func() {
		s.listRow("home-accounts", locales.SettingsTabAccounts(), icon("user"), "/settings/accounts")
		if showPlugins {
			s.listRow("home-plugins", locales.PluginSettingsGetPlugins(), icon("disc"), "/marketplace/plugins")
		}
		if s.sourceOn(media.SourceFile) {
			s.listRow("home-local", locales.SourcesFiles(), icon("folder"), "/library/computer")
		}
	})
}
