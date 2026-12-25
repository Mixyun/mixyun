package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/locales"
)

var roamModes = [3]recommend.RoamMode{
	recommend.RoamFamiliar,
	recommend.RoamBalanced,
	recommend.RoamExplore,
}

func roamModeIndex(mode recommend.RoamMode) int {
	for i, m := range roamModes {
		if m == mode {
			return i
		}
	}
	return 1
}

func roamModeDesc(mode recommend.RoamMode) string {
	switch mode {
	case recommend.RoamFamiliar:
		return locales.RoamModeFamiliarDesc()
	case recommend.RoamExplore:
		return locales.RoamModeExploreDesc()
	default:
		return locales.RoamModeBalancedDesc()
	}
}

// roamProfile returns the cached local taste summary and counts, rebuilt
// only when the app's roam profile version changes rather than on every
// frame of the roam page and preferences dialog.
func (s *shell) roamProfile() ([]app.RoamPreference, int, int, int) {
	version := s.svc.Roam.Version()
	if s.roamProfileReady && s.roamProfileVersion == version {
		return s.roamProfileItems, s.roamProfileTracks, s.roamProfileArtists, s.roamProfileGenres
	}
	items := s.svc.Roam.Summary()
	tracks, artists, genres := 0, 0, 0
	for _, item := range items {
		switch item.Kind {
		case "track":
			tracks++
		case "artist":
			artists++
		case "genre":
			genres++
		}
	}
	s.roamProfileItems = items
	s.roamProfileTracks, s.roamProfileArtists, s.roamProfileGenres = tracks, artists, genres
	s.roamProfileVersion = version
	s.roamProfileReady = true
	return items, tracks, artists, genres
}

func (s *shell) roamModeSlider() {
	c := ui.Current()
	k := &s.lk
	labels := []string{locales.RoamModeFamiliar(), locales.RoamModeBalanced(), locales.RoamModeExplore()}
	selected := roamModeIndex(s.svc.Roam.Mode())
	value := float64(selected)
	const radius = 14
	tok := k.tokens()
	// TODO(mygo 1.0): .Gap(tok.Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Key("roam-control").Style(style.Align(style.Center), style.Wrap(true), style.Gap(tok.Space3)).Margin(0, 0, tok.Space5).Children(func() {
		// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep value in a *ui.Signal and pass it
		// TODO(mygo 1.0): .Width(min(156, s.discoveryWidth())) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		slider := ui.SliderBase(&value, 0, 2, ui.SliderOptions{Step: 1}).Key("roam-mode").Style(style.Width(min(156, s.discoveryWidth())), style.Height(36), style.Padding(0, radius, 0, radius), style.Cursor(style.CursorPointer)).Label(locales.RoamModeLabel())
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if slider.Changed() {
			selected = int(value)
			s.setRoamMode(roamModes[selected])
		}
		desc := roamModeDesc(roamModes[selected])
		slider.Tooltip(desc)
		// TODO(mygo 1.0): .FontSize(tok.TypeBody) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(labels[selected]).Style(style.FontSize(tok.TypeBody), style.FontWeight(600), style.TextColor(k.accent))
		// TODO(mygo 1.0): .FontSize(tok.TypeSmall) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(desc).Style(style.FontSize(tok.TypeSmall), style.TextColor(k.muted), style.MinWidth(0))
		rtl := c.Direction() == ui.RightToLeft
		slider.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + r.H/2
			track := ui.Rect{X: r.X + 2, Y: y - 12, W: r.W - 4, H: 24}
			p.Fill(track, mixUI(k.bg, k.text, 0.22), 12)
			step := (r.W - 2*radius) / 2
			filled := track
			filled.W = 24 + float32(selected)*step
			if rtl {
				filled.X += track.W - filled.W
			}
			p.Fill(filled, k.accent, 12)
			for i := range labels {
				pos := i
				if rtl {
					pos = 2 - i
				}
				x := r.X + radius + step*float32(pos)
				if i == selected {
					p.Fill(ui.Rect{X: x - radius, Y: y - radius + 1, W: 28, H: 28}, style.RGBA(0, 0, 0, 0.14), radius)
					p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: 28, H: 28}, style.RGB(255, 255, 255), radius)
				} else {
					ink := k.muted
					if i < selected {
						ink = k.accentText
					}
					p.Fill(ui.Rect{X: x - 2, Y: y - 2, W: 4, H: 4}, ink, 2)
				}
			}
		})
	})
}

func (s *shell) roamPage() {
	k := &s.lk
	s.pageScroll(func() {
		s.discoveryHeader(locales.RoamTitle(), func() {
			label := locales.RoamStart()
			if s.st.Roaming {
				label = locales.RoamRestart()
			}
			if s.roamContext != nil {
				label = locales.RoamStarting()
			}
			s.button("roam-start", label, true).Disabled(s.roamContext != nil).OnClick(func() {
				s.startPersonalRoam()
			})
			// TODO(mygo 1.0): this handler changes s.roamPrefsOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("roam-prefs", locales.RoamPreferences(), false).OnClick(func() {
				s.roamPrefsOpen = true
			})
		})
		s.roamModeSlider()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.st.Roaming {
			if s.set.Autoplay {
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Text(locales.RoamNextBatch()).Style(style.TextColor(k.muted), style.FontSize(k.smallSize())).Margin(0, 0, 12)
			}
			s.roamNowCard()
			s.roamUpcoming()
		} else {
			s.roamPreview()
		}
	})
}

func (s *shell) roamPreview() {
	version := fmt.Sprint(s.svc.Roam.Mode(), "/", s.svc.Roam.Version(), "/", s.svc.Collection.Version(), "/", s.svc.LocalFiles.Version(), "/", s.a.PluginSources().Revision(), "/", s.set.SourcesOff, s.set.HideExplicit, s.set.SkipDisliked)
	const key = "roam-preview"
	if version != s.roamPreviewVersion {
		s.forget(key)
		s.roamPreviewVersion = version
	}
	s.keepFresh(key, time.Minute)
	res := fetch(s, key, s.svc.Catalog.RoamPreview)
	if !res.done {
		s.loading()
		return
	}
	if res.err != nil && len(res.value) == 0 {
		s.problem(res.err, func() { s.forget(key) })
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(res.value) == 0 {
		// TODO(mygo 1.0): .Gap(s.lk.tokens().Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Gap(s.lk.tokens().Space3), style.Align(style.Start)).Children(func() {
			s.emptyLine(locales.RoamEmpty())
			s.button("roam-search", locales.SearchTitle(), false).OnClick(func() {
				s.navigate("/search")
			})
		})
		return
	}
	s.sectionTitle(locales.RoamPreview())
	tok := s.lk.tokens()
	columns := 1
	if s.discoveryWidth() >= 2*s.lk.size(23)+tok.Space5 {
		columns = 2
	}
	// TODO(mygo 1.0): .GapX(tok.Space5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapX(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .GapY(tok.Space1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.GapY(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("roam-picks").Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(tok.Space5), style.GapY(tok.Space1)).Children(func() {
		for i, ch := range res.value {
			s.roamSongRow(i, ch.Track, localizeRoamReason(ch.Reason), false)
		}
	})
}

func (s *shell) roamUpcoming() {
	shown := 0
	for i := s.st.Index + 1; i < len(s.st.Queue) && shown < 6; i++ {
		item := s.st.Queue[i]
		if item.Skip != "" {
			continue
		}
		if shown == 0 {
			s.sectionTitle(locales.PanelUpNext())
		}
		s.roamSongRow(i, item.Track, s.roamReasonLabel(item.Track.ID), true)
		shown++
	}
}

func (s *shell) roamSongRow(index int, t media.Track, reason string, queued bool) {
	k := &s.lk
	tok := k.tokens()
	width := s.discoveryWidth()
	inlineReason := queued && width >= k.size(42) && reason != ""
	key := "roam-song-" + count(index) + "-" + t.ID
	// TODO(mygo 1.0): .Padding(tok.Space2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(tok.Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(tok.RadiusMd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key(key).Style(style.Padding(tok.Space2), style.Gap(tok.Space3), style.Align(style.Center), style.Radius(tok.RadiusMd))
	if hovers(row) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.hover)
	}
	row.ContextMenu(func(m *ui.Menu) {
		if queued {
			s.trackMenuAt(m, t, index)
		} else {
			s.trackMenu(m, t)
		}
	})
	row.Children(func() {
		size := float32(64)
		if inlineReason || width < k.size(20) {
			size = 44
		}
		s.cover(key+"-cover", t.Artwork, size, false)
		// TODO(mygo 1.0): .Gap(tok.Space1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(tok.Space1)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(tok.TypeBody) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.Title).Style(style.SingleLine(true), style.TextColor(k.text), style.FontSize(tok.TypeBody), style.FontWeight(600)).Tooltip(t.Title)
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				s.sourceMark(t.Source, false)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if artist := names(t.Artists); artist != "" {
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(artist).Style(style.SingleLine(true), style.MinWidth(0), style.Grow(1), style.TextColor(k.muted), style.FontSize(k.smallSize())).Tooltip(artist)
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !inlineReason && reason != "" {
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(reason).Style(style.TextColor(k.muted), style.FontSize(k.smallSize()), style.SingleLine(true)).Tooltip(reason)
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if inlineReason {
			// TODO(mygo 1.0): .Width(width * 0.34) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(tok.TypeSmall) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(reason).Style(style.Width(width*0.34), style.TextColor(k.muted), style.FontSize(tok.TypeSmall), style.SingleLine(true)).Tooltip(reason)
		}
		s.likeButton(key+"-like", t, 16)
		s.iconButton(key+"-play", "play", locales.PanelPlayTrack(t.Title), false, 16).Style(style.NoShrink(true)).OnClick(func() {
			if queued {
				s.playAt(index)
			} else {
				s.playTracks([]media.Track{t}, 0)
			}
		})
	})
}

// roamNowCard shows the currently playing roam track, its recommendation reason,
// and direct like / not-interested (with undo) / next actions.
func (s *shell) roamNowCard() {
	if !s.st.Roaming {
		return
	}
	cur, ok := s.st.Current()
	if !ok {
		return
	}
	k := &s.lk
	t := cur.Track
	reason := s.roamReasonLabel(t.ID)
	tok := k.tokens()
	// TODO(mygo 1.0): .Padding(tok.Space4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(tok.Space4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(tok.RadiusMd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	card := ui.Row().Key("roam-now").Style(style.Align(style.Center), style.Wrap(true), style.Padding(tok.Space4), style.Gap(tok.Space4), style.Radius(tok.RadiusMd), style.Background(k.surface)).Margin(0, 0, tok.Space5)
	if !k.tonal {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		card.Border(1, k.border)
	}
	card.Children(func() {
		width := s.discoveryWidth()
		// TODO(mygo 1.0): .Gap(tok.Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MinWidth(min(width-2*tok.Space4, k.size(20))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Align(style.Center), style.Gap(tok.Space3), style.Grow(1), style.MinWidth(min(width-2*tok.Space4, k.size(20)))).Children(func() {
			s.cover("roam-now-cover", t.Artwork, min(88, width*0.2), false)
			// TODO(mygo 1.0): .Gap(tok.Space1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(tok.Space1)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.words(locales.RoamNowTitle())).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.TextColor(k.accent))
				// TODO(mygo 1.0): .FontSize(tok.TypeSubtitle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(style.FontSize(tok.TypeSubtitle), style.FontWeight(600), style.TextColor(k.text), style.SingleLine(true)).Tooltip(t.Title)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if artist := names(t.Artists); artist != "" {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(artist).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true)).Tooltip(artist)
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if reason != "" {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.RoamReasonLabel(reason)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(2)).Tooltip(reason)
				}
			})
		})
		// TODO(mygo 1.0): .Gap(tok.Space2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(tok.Space2), style.Align(style.Center), style.Wrap(true)).Children(func() {
			s.likeButton("roam-now-like", t, 16)
			s.button("roam-not-interested", locales.RoamNotInterested(), false).OnClick(func() {
				s.setDisliked(t, true)
			})
			s.button("roam-next", locales.PlayerNext(), false).OnClick(func() {
				s.nextTrack()
			})
		})
	})
}

// roamPrefsDialog shows local taste profile management: toggle learning,
// inspect summary entries, forget individual items, export JSON, and clear all.
func (s *shell) roamPrefsDialog() {
	if !s.roamPrefsOpen {
		return
	}
	k := &s.lk
	items, tracks, artists, genres := s.roamProfile()
	s.dialog(&s.roamPrefsOpen, dialogOptions{key: "roam-prefs", title: locales.RoamPrefsTitle(), width: 560}, func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoamLocalPrivacy()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
			learning := s.st.Learning
			label := locales.RoamLearn()
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&learning).Label(label).Changed() {
				s.setRoamLearning(learning)
			}
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.Grow(1), style.MinWidth(0), style.TextColor(k.text))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(items) == 0 {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RoamPrefsEmpty()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.Padding(8, 0))
			return
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoamLocalSummary(tracks, artists, genres)).Style(style.FontSize(k.smallSize()), style.FontWeight(500), style.TextColor(k.text))
		const maxShown = 50
		limit := min(len(items), maxShown)
		ui.Column().Style(style.Gap(6)).Children(func() {
			for i := range limit {
				it := items[i]
				s.roamPrefRow(i, it)
			}
		})
	}, func() {
		s.dialogButton("roam-prefs-export", locales.RoamExport(), false).OnClick(func() {
			s.exportRoamProfile()
		})
		clearBtn := s.dialogButton("roam-prefs-clear", locales.RoamClear(), false).Disabled(len(items) == 0 && s.st.LearnedPlays == 0)
		clearBtn.OnClick(func() {
			s.clearRoamProfile()
		})
		// TODO(mygo 1.0): this handler changes s.roamPrefsOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("roam-prefs-close", locales.TrackInfoClose(), true).AutoFocus().OnClick(func() {
			s.roamPrefsOpen = false
		})
	})
}

func (s *shell) roamPrefRow(index int, it app.RoamPreference) {
	k := &s.lk
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key("roam-pref-"+count(index)+"-"+it.Kind+"-"+it.Key).
		Style(style.Align(style.Center), style.Gap(10), style.Padding(8, 10), style.Radius(k.radiusSm), style.Background(k.surface2))
	title := it.Key
	if it.Label != "" {
		title = it.Label
	}
	kind := roamKindLabel(it.Kind)
	meta := roamPrefMeta(it)
	row.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(kind).Style(style.FontSize(k.captionSize()), style.FontWeight(600), style.TextColor(k.accent), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(k.bodySize()), style.TextColor(k.text), style.SingleLine(true))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if meta != "" {
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(meta).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
			}
		})
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%+.1f", it.Score).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true))
		s.button("roam-forget-"+count(index)+"-"+it.Kind+"-"+it.Key, locales.RoamForget(), false).OnClick(func() {
			s.forgetRoamPreference(it)
		})
	})
}

func roamKindLabel(kind string) string {
	switch kind {
	case "artist":
		return locales.RoamKindArtist()
	case "genre":
		return locales.RoamKindGenre()
	default:
		return locales.RoamKindTrack()
	}
}

func roamPrefMeta(it app.RoamPreference) string {
	var parts []string
	if it.Favorite {
		parts = append(parts, locales.RoamPrefFavorite())
	}
	if it.Liked {
		parts = append(parts, locales.RoamPrefLiked())
	}
	if it.Disliked {
		parts = append(parts, locales.RoamPrefDisliked())
	}
	if it.Plays > 0 {
		parts = append(parts, locales.RoamPrefPlays(it.Plays))
	}
	if it.Skips > 0 {
		parts = append(parts, locales.RoamPrefSkips(it.Skips))
	}
	return strings.Join(parts, " · ")
}

func (s *shell) setRoamMode(mode recommend.RoamMode) {
	if err := s.svc.Roam.SetMode(mode); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}

func (s *shell) setRoamLearning(enabled bool) {
	if err := s.svc.Roam.SetLearning(enabled); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
	s.p.SetLearning(enabled)
}

func (s *shell) clearRoamProfile() {
	if err := s.svc.Roam.Clear(); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
	s.p.ClearLearning()
}

func (s *shell) forgetRoamPreference(it app.RoamPreference) {
	var err error
	switch it.Kind {
	case "track":
		err = s.svc.Roam.ForgetTrack(it.Key)
	case "artist":
		err = s.svc.Roam.ForgetArtist(it.Key)
	case "genre":
		err = s.svc.Roam.ForgetGenre(it.Key)
	}
	if err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}

func (s *shell) exportRoamProfile() {
	win := s.win
	go func() {
		name := "mixyun-taste-profile-" + time.Now().Format("2006-01-02") + ".json"
		path, err := saveFileDialog(mygo.SaveDialogOptions{
			Parent:            win,
			Title:             locales.RoamExportTitle(),
			DefaultPath:       name,
			ButtonLabel:       locales.RoamExport(),
			Filters:           []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
			CreateDirectories: true,
		})
		if err == nil && path == "" {
			return
		}
		if err == nil {
			err = s.svc.Roam.Export(path)
		}
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.notes = append(s.notes, notice(locales.RoamExported(filepath.Base(path))))
		})
	}()
}

// roamReasonLabel formats the cached recommendation reason for trackID in the
// active UI language, returning "" when trackID has no roam reason.
func (s *shell) roamReasonLabel(trackID string) string {
	ch, ok := s.svc.Roam.Reason(trackID)
	if !ok || ch.Reason == "" {
		return ""
	}
	return localizeRoamReason(ch.Reason)
}

func localizeRoamReason(reason string) string {
	switch reason {
	case "pushed by the last roam":
		return locales.RoamReasonRecent()
	case "you skipped it quickly before":
		return locales.RoamReasonSkipped()
	case "a favorite you replay":
		return locales.RoamReasonFavoriteReplay()
	case "you liked this song":
		return locales.RoamReasonLiked()
	case "you replay this song":
		return locales.RoamReasonReplay()
	case "a new song to discover":
		return locales.RoamReasonDiscovery()
	case "you played it before":
		return locales.RoamReasonPlayed()
	case "a familiar pick":
		return locales.RoamReasonFamiliar()
	case "something new to explore":
		return locales.RoamReasonExplore()
	case "matches your preferred mood":
		return locales.RoamReasonMood()
	case "a balanced pick":
		return locales.RoamReasonBalanced()
	}
	if artist, ok := strings.CutPrefix(reason, "shares a playlist with "); ok {
		return locales.RoamReasonPlaylist(artist)
	}
	if artist, ok := strings.CutPrefix(reason, "you often listen to this artist alongside "); ok {
		return locales.RoamReasonTogether(artist)
	}
	if artist, ok := strings.CutPrefix(reason, "you like "); ok {
		return locales.RoamReasonArtist(artist)
	}
	if genre, ok := strings.CutPrefix(reason, "you enjoy "); ok {
		return locales.RoamReasonGenre(genre)
	}
	if artist, ok := strings.CutPrefix(reason, "a new song and new genre by new artist "); ok {
		return locales.RoamReasonDiscoveryArtistGenre(artist)
	}
	if artist, ok := strings.CutPrefix(reason, "a new song by new artist "); ok {
		return locales.RoamReasonDiscoveryArtist(artist)
	}
	if genre, ok := strings.CutPrefix(reason, "a new song in new genre "); ok {
		return locales.RoamReasonDiscoveryGenre(genre)
	}
	return reason
}

func (s *shell) startPersonalRoam() {
	ctx := s.startRoamRequest()
	go func() {
		tracks, err := s.svc.Catalog.Roam(ctx, app.RoamPersonal)
		s.update(func() { s.finishRoam(ctx, tracks, err) })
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

func (s *shell) finishRoam(ctx context.Context, tracks []media.Track, err error) {
	// A response may already be waiting on the UI thread when another request wins.
	if ctx != s.roamContext {
		return
	}
	s.stopRoamRequest()
	switch {
	case err != nil:
		s.notes = append(s.notes, noticeOf(err))
	case len(tracks) == 0:
		s.notes = append(s.notes, notice(locales.RoamNothing()))
	default:
		s.forget("roam-preview")
		s.playEndless(tracks, func(ctx context.Context) ([]media.Track, error) {
			queue := s.p.State().Queue
			queued := make([]media.Track, len(queue))
			for i, item := range queue {
				queued[i] = item.Track
			}
			return s.svc.Catalog.RoamBatch(ctx, app.RoamPersonal, queued)
		})
	}
}
