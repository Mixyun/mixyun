package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

func (s *shell) phoneHomeEditHeader(full []settings.HomeShelf, count int) {
	k := &s.lk
	done := func() { s.home.editing.Set(false) }
	ui.Row().Style(style.Align(style.Center), style.MinHeight(56)).OverlayShortcut(0, ui.KeyEscape, done).Children(func() {
		s.buttonBase().Label(locales.TopbarBack()).Style(style.Width(60), style.Height(44), style.Justify(style.Start)).OnClick(done).Children(func() {
			ui.Icon(phoneIcons["back"]).Style(style.FontSize(24), style.TextColor(k.text))
		})
		ui.Text(k.sentence(locales.HomeEditButton())).Style(style.FontSize(k.size(1.125)), style.FontWeight(700), style.Grow(1), style.MinWidth(0), style.TextAlign(style.Center))
		s.buttonBase().Label(locales.HomeEditDone()).Style(style.Width(60), style.Height(44), style.Justify(style.End)).OnClick(done).Children(func() {
			ui.Text(k.sentence(locales.HomeEditDone())).Style(style.FontSize(k.bodySize()), style.TextColor(k.accent), style.FontWeight(600))
		})
	})
	ui.Row().Style(style.Align(style.Center), style.MarginTop(8)).Children(func() {
		ui.Text(locales.HomePhoneContent()).Style(style.FontSize(k.size(1.15)), style.FontWeight(700), style.Grow(1), style.MinWidth(0))
		add := s.buttonBase().Key("home-add").Label(locales.HomeEditAddShelf()).Style(style.MinWidth(44), style.Height(44), style.Gap(6), style.Radius(22), style.Pressed(style.Background(k.press)))
		add.Children(func() {
			ui.Icon(phoneIcons["plus"]).Style(style.FontSize(21), style.TextColor(k.accent))
			if count == 0 {
				ui.Text(k.sentence(locales.HomeEditAddShelf())).Style(style.FontSize(k.bodySize()), style.TextColor(k.accent))
			}
		})
		add.PopoverMenuButton(func(m *ui.Menu) { s.addShelfMenu(m, full) }, s.phoneMenuOptions(add))
	})
	if count > 1 {
		ui.Text(locales.HomePhoneDrag()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MarginBottom(6))
	}
}

func (s *shell) phoneHomeShelf(e settings.HomeShelf, full []settings.HomeShelf) {
	k := &s.lk
	source := keySource(e.Key)
	glyph := "disc"
	switch e.Key {
	case homeRecommendations, homeFeatured:
		glyph = "playing"
	case homeMixes:
		glyph = "mixes"
	case homeDownloads:
		glyph = "download"
	case homeTopMonth:
		glyph = "stats"
	}
	ui.Icon(phoneIcons[glyph]).Style(style.Width(34), style.FontSize(21), style.TextColor(k.muted), style.NoShrink(true))
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2), style.Padding(0, 8, 0, 0)).Children(func() {
		ui.Text(e.Title).Style(style.FontSize(k.bodySize()), style.MaxLines(2))
		if source != media.SourceLocal {
			ui.Text(homeSourceLabel(source)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
		}
	})
	if addedKind(e.Key) && !e.Hidden {
		s.buttonBase().Label(locales.HomeEditRemove(e.Title)).Style(style.Width(44), style.Height(44)).OnClick(func() { s.setHomeShelves(withoutShelf(full, e.Key)) }).Children(func() {
			ui.Icon(phoneIcons["close"]).Style(style.FontSize(18), style.TextColor(k.muted))
		})
	} else {
		visible := ui.NewSignal(!e.Hidden)
		label := locales.HomeEditHide(e.Title)
		if e.Hidden {
			label = locales.HomeEditShowTitle(e.Title)
		}
		s.switchOf(visible).Label(label).OnChange(func() { s.setHomeShelves(withHidden(full, e.Key, !visible.Peek())) })
	}
	ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Left(34), style.Bottom(0), style.Right(0), style.Height(1), style.Background(k.border))
}
