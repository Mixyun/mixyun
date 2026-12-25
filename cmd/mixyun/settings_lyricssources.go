package main

// The sources of lyrics in Settings › Lyrics › Lyrics: a row a source,
// with its switch and what it is sent, in the order MixMusic asks them
// (settings.Lyrics.SourceOrder). A row drags onto another, which it takes
// the place of, or moves a place up or down with Alt+Up and Alt+Down, as
// Edit home's shelves do (homelayout.go's movedOnto). The last source on
// can't be switched off, and reset to default puts the list back as it
// comes. A change looks the lyrics of the track that plays up again.

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// lyricsSourceText tells the user of a source of lyrics, by its key: its
// name, and what MixMusic sends it.
func lyricsSourceText() map[string]struct{ name, sent string } {
	return map[string]struct{ name, sent string }{
		settings.LyricsBetterLyrics: {"Better Lyrics", locales.LyricsSourceBetterLyricsSent()},
		settings.LyricsUnison:       {"Unison", locales.LyricsSourceUnisonSent()},
		settings.LyricsLRCLIB:       {"LRCLIB", locales.LyricsSourceLRCLIBSent()},
		settings.LyricsYouTubeMusic: {"YouTube Music", locales.LyricsSourceYouTubeMusicSent()},
		settings.LyricsCaptions:     {locales.LyricsSourceCaptionsName(), locales.LyricsSourceCaptionsSent()},
	}
}

// lyricsSourcesAbout describes the list of the sources of lyrics.
func lyricsSourcesAbout() string {
	if onPhone { // no keyboard to move them with
		return locales.LyricsSourcesAboutTouch()
	}
	return locales.LyricsSourcesAbout()
}

// lyricsSourceDrag is a source of lyrics dragged, by its key.
type lyricsSourceDrag struct{ key string }

func init() { addSettings(lyricsRows, 10, (*shell).lyricsSourcesRow) }

// lyricsSourcesRow lists the sources of lyrics, as the package's comment
// tells.
func (s *shell) lyricsSourcesRow() {
	k := &s.lk
	order := s.set.SourceOrder()
	words := []string{"reset to default", "order", "move", "switch off"}
	for _, src := range order {
		words = append(words, lyricsSourceText()[src.Key].name, lyricsSourceText()[src.Key].sent)
	}
	if !s.findable(locales.LyricsSourcesTitle(), lyricsSourcesAbout(), words...) {
		return
	}
	s.show(func() {
		list := ui.Column().Key("lyrics-sources").Style(style.Gap(4), style.Padding(14, 0))
		// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
		focus := ui.Local(list, "focus", func() string { return "" })
		list.Children(func() {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Row().Style(style.Gap(24)).Margin(0, 0, 8).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.LyricsSourcesTitle()).Style(style.FontSize(k.bodySize()))
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(lyricsSourcesAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				})
				ui.Row().Style(style.NoShrink(true)).Children(func() {
					s.button("lyrics-sources-reset", locales.LyricsSourcesReset(), false).Disabled(defaultSources(order)).OnClick(func() {
						s.setLyricsSources(nil)
					})
				})
			})
			on := 0
			for _, src := range order {
				if !src.Off {
					on++
				}
			}
			for i := range order {
				s.lyricsSourceRow(i, order, on, focus)
			}
		})
	})
}

// lyricsSourceRow is the row of the source at i of order, of which on are
// on: it drags onto another, and moves with Alt+Up and Alt+Down while it
// has the focus, which focus tells it takes once it moved.
func (s *shell) lyricsSourceRow(i int, order []settings.LyricsSource, on int, focus *string) {
	k := &s.lk
	src := order[i]
	text := lyricsSourceText()[src.Key]
	state := locales.LyricsSourceOn()
	if src.Off {
		state = locales.LyricsSourceOff()
	}
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key("lyrics-source-"+src.Key).Style(style.MinHeight(56), style.Padding(0, 8, 0, 0), style.Gap(0), style.Radius(k.radiusSm), style.Background(k.surface2)).Label(locales.LyricsSourceRowLabel(text.name, state)).Focusable()
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.surface2.Mix(k.text, 0.06))
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d, over := ui.DragOver[lyricsSourceDrag](row); over && d.key != src.Key {
		// The accent's line shows where it goes: below, from above, and
		// above, from below.
		if shelfAt(order, d.key) < i {
			// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			row.InsetShadow(0, -2, 0, 0, k.accent)
		} else {
			// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			row.InsetShadow(0, 2, 0, 0, k.accent)
		}
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d, ok := ui.Drop[lyricsSourceDrag](row); ok && d.key != src.Key {
		s.tick(feelSelection)
		s.setLyricsSources(movedOnto(order, d.key, src.Key))
	}
	step := func(to int) {
		if to >= 0 && to < len(order) {
			s.setLyricsSources(movedOnto(order, src.Key, order[to].Key))
			*focus = src.Key
		}
	}
	row.OnShortcut(ui.Alt, ui.KeyUp, func() { step(i - 1) })
	row.OnShortcut(ui.Alt, ui.KeyDown, func() { step(i + 1) })
	if *focus == src.Key {
		*focus = ""
		// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		row.Focus().ScrollIntoView()
	}
	var grip ui.Element
	row.Children(func() {
		grip = s.gripDrag("lyrics-source-grip-"+src.Key, lyricsSourceDrag{src.Key})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(8, 12, 8, 2), style.Gap(2)).IgnoreInput(true).Children(func() {
			ink := k.text
			if src.Off {
				ink = k.muted
			}
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text.name).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text.sent).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		lit := !src.Off
		// The last source on stays on: lyrics come from somewhere.
		last := lit && on == 1
		label := text.name
		if last {
			label = locales.LyricsSourceLastOn(text.name)
		}
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&lit).Label(label).Disabled(last).Changed() && !last {
			next := slices.Clone(order)
			next[i].Off = !lit
			s.setLyricsSources(next)
		}
	})
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if grip.Dragging() {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		row.Style(ui.LiveOpacity(0.4))
	}
}

// defaultSources reports whether order is the sources' own: every one on,
// in their own order.
func defaultSources(order []settings.LyricsSource) bool {
	if len(order) != len(settings.LyricsSourceKeys) {
		return false
	}
	for i, src := range order {
		if src.Off || src.Key != settings.LyricsSourceKeys[i] {
			return false
		}
	}
	return true
}

// setLyricsSources keeps order as the sources of lyrics, nil as they
// come, and looks the lyrics of the track that plays up again.
func (s *shell) setLyricsSources(order []settings.LyricsSource) {
	if order == nil {
		order = []settings.LyricsSource{}
	}
	s.set.LyricsSources = order
	s.save()
	s.lyricsAgain()
}

// lyricsAgain has the lyrics of the track that plays, and the transcript
// of an episode, looked up again, as the sources of lyrics changed.
func (s *shell) lyricsAgain() {
	if cur, ok := s.st.Current(); ok {
		s.invalidateTrackLyrics(cur.Track)
		s.forget(lyricsCandidatesKey(cur.Track))
		s.forget("transcript:" + cur.Track.ID)
	}
}

func init() { addSettings(lyricsRows, 20, (*shell).preferWordsRow) }

// preferWordsRow has lyrics timed word by word come first.
func (s *shell) preferWordsRow() {
	s.row(locales.LyricsPreferWords(), locales.LyricsPreferWordsDescription(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.LyricsPreferWords).Label(locales.LyricsPreferWords()).Changed() {
			s.save()
			s.lyricsAgain()
		}
	}, "word by word", "karaoke")
}

func init() { addSettings(lyricsRows, 30, (*shell).captionLanguageRow) }

// captionLanguageRow chooses the language of the captions lyrics come
// from: the video's own, or one Translate lyrics to offers.
func (s *shell) captionLanguageRow() {
	s.row(locales.LyricsCaptionLanguage(), locales.LyricsCaptionLanguageDescription(), func() {
		options := make([]string, 0, len(translateLanguages)+1)
		options = append(options, locales.LyricsCaptionLanguageOriginal())
		chosen := options[0]
		for _, l := range translateLanguages {
			options = append(options, l.name())
			if l.code == s.set.LyricsCaptionLanguage {
				chosen = l.name()
			}
		}
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, options).Style(style.Width(220)).Label(locales.LyricsCaptionLanguage()).Changed() {
			s.set.LyricsCaptionLanguage = ""
			if i := slices.Index(options, chosen); i > 0 {
				s.set.LyricsCaptionLanguage = translateLanguages[i-1].code
			}
			s.save()
			s.lyricsAgain()
		}
	}, "subtitles", "captions")
}
