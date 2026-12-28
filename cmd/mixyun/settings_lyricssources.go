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
	s.showFoundAt(locales.LyricsSourcesTitle(), lyricsSourcesAbout(), joinWords(words), func() {
		orderSig := ui.NewSignalFunc(slices.Clone(order), slices.Equal)
		focusKey := ui.NewSignal("")
		overKey := ui.NewSignal("")
		rowsByKey := map[string]ui.Element{}
		setOrder := func(next []settings.LyricsSource) {
			orderSig.Set(next)
			s.setLyricsSources(next)
		}
		list := ui.Column().Key("lyrics-sources").Style(style.Gap(4), style.Padding(14, 0))
		list.Children(func() {
			ui.Row().Style(style.Gap(24), style.Margin(0, 0, 8)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Text(locales.LyricsSourcesTitle()).Style(style.FontSize(k.bodySize()))
					ui.Text(lyricsSourcesAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Hidden(s.helpHidden)
				})
				ui.Row().Style(style.NoShrink(true)).Children(func() {
					s.button("lyrics-sources-reset", locales.LyricsSourcesReset(), false).
						Disabled(func() bool { return defaultSources(orderSig.Get()) }).
						OnClick(func() {
							orderSig.Set(settings.Default().SourceOrder())
							s.setLyricsSources(nil)
						})
				})
			})
			ui.For(orderSig, func(src settings.LyricsSource) string { return src.Key }, func(src settings.LyricsSource) {
				ui.Dynamic(func() {
					on := 0
					for _, o := range orderSig.Get() {
						if !o.Off {
							on++
						}
					}
					s.lyricsSourceRow(src, orderSig, on, focusKey, overKey, setOrder, rowsByKey)
				})
			})
		})
	})
}

func joinWords(words []string) string {
	out := ""
	for i, w := range words {
		if i > 0 {
			out += " "
		}
		out += w
	}
	return out
}

// lyricsSourceRow is the row of a source of lyrics: it drags onto another,
// and moves with Alt+Up and Alt+Down while it has the focus, which focus
// tells it takes once it moved.
func (s *shell) lyricsSourceRow(src settings.LyricsSource, orderSig *ui.Signal[[]settings.LyricsSource], on int, focusKey, overKey *ui.Signal[string], setOrder func([]settings.LyricsSource), rowsByKey map[string]ui.Element) {
	k := &s.lk
	text := lyricsSourceText()[src.Key]
	state := locales.LyricsSourceOn()
	if src.Off {
		state = locales.LyricsSourceOff()
	}
	row := ui.Row().Style(
		style.MinHeight(56), style.Padding(0, 8, 0, 0), style.Gap(0), style.Radius(k.radiusSm),
		style.Background(k.surface2),
		style.Hover(style.Background(k.surface2.Mix(k.text, 0.06))),
	).Label(locales.LyricsSourceRowLabel(text.name, state)).Focusable()
	rowsByKey[src.Key] = row
	if focusKey.Peek() == src.Key {
		row.AutoFocus()
	}
	row.OnFocus(func(focused bool) {
		if focused && focusKey.Peek() != src.Key {
			focusKey.Set(src.Key)
		}
	})
	row.Style(style.Dynamic(func() style.Attr {
		drag := overKey.Get()
		if drag == "" || drag == src.Key {
			return style.Attr{}
		}
		order := orderSig.Get()
		from, to := shelfAt(order, drag), shelfAt(order, src.Key)
		if from < 0 || to < 0 {
			return style.Attr{}
		}
		if from < to {
			return style.Shadow(style.BoxShadow{Y: -2, Color: k.accent, Inset: true})
		}
		return style.Shadow(style.BoxShadow{Y: 2, Color: k.accent, Inset: true})
	}))
	row.OnDragOver(func(d lyricsSourceDrag, over bool) {
		if over && d.key != src.Key {
			overKey.Set(d.key)
		} else if overKey.Peek() == d.key {
			overKey.Set("")
		}
	})
	row.OnDrop(func(d lyricsSourceDrag, _ ui.Point) {
		overKey.Set("")
		if d.key != src.Key {
			s.tick(feelSelection)
			setOrder(movedOnto(orderSig.Peek(), d.key, src.Key))
		}
	})
	step := func(to int) {
		order := orderSig.Peek()
		if to >= 0 && to < len(order) {
			next := movedOnto(order, src.Key, order[to].Key)
			if slices.Equal(next, order) {
				return
			}
			focusKey.Set(src.Key)
			setOrder(next)
		}
	}
	row.OnShortcut(ui.Alt, ui.KeyUp, func() {
		order := orderSig.Peek()
		step(max(shelfAt(order, src.Key)-1, 0))
	})
	row.OnShortcut(ui.Alt, ui.KeyDown, func() {
		order := orderSig.Peek()
		step(min(shelfAt(order, src.Key)+1, len(order)-1))
	})
	dragging := ui.NewSignal(false)
	row.Style(style.When(func() bool { return dragging.Get() }, style.Opacity(0.4)))
	row.Children(func() {
		grip := s.gripDrag("lyrics-source-grip-"+src.Key, lyricsSourceDrag{src.Key})
		grip.OnDragging(func(on bool) { dragging.Set(on) })
		grip.DragAxis(style.Vertical).OnPointer(func(ev ui.PointerEvent) {
			if ev.Pointer != ui.PointerTouch {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				dragging.Set(true)
			case ui.PointerMove:
				if !dragging.Peek() {
					return
				}
				target := ""
				for key, el := range rowsByKey {
					if el.Valid() && el.Bounds().Contains(ev.Window) {
						target = key
						break
					}
				}
				if target != "" && target != src.Key {
					overKey.Set(target)
				} else if overKey.Peek() != "" {
					overKey.Set("")
				}
			case ui.PointerRelease, ui.PointerCancel:
				if !dragging.Peek() {
					return
				}
				dragging.Set(false)
				target := overKey.Peek()
				overKey.Set("")
				if ev.Kind == ui.PointerRelease && target != "" && target != src.Key {
					s.tick(feelSelection)
					focusKey.Set(src.Key)
					setOrder(movedOnto(orderSig.Peek(), src.Key, target))
				}
			}
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(8, 12, 8, 2), style.Gap(2)).IgnoreInput(true).Children(func() {
			ink := k.text
			if src.Off {
				ink = k.muted
			}
			ui.Text(text.name).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			ui.Text(text.sent).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Hidden(s.helpHidden)
		})
		lit := !src.Off
		// The last source on stays on: lyrics come from somewhere.
		last := lit && on == 1
		label := text.name
		if last {
			label = locales.LyricsSourceLastOn(text.name)
		}
		sig := ui.NewSignal(lit)
		sw := s.pointerKeys(ui.Switch(sig, "").Label(label))
		if last {
			sw.Disabled(true)
		}
		sw.OnChange(func() {
			if last {
				return
			}
			order := slices.Clone(orderSig.Peek())
			for i := range order {
				if order[i].Key == src.Key {
					order[i].Off = !sig.Peek()
				}
			}
			setOrder(order)
		})
	})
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
	s.persistSettings()
	s.lyricsAgain()
}

// lyricsAgain has the lyrics of the track that plays, and the transcript
// of an episode, looked up again, as the sources of lyrics changed.
func (s *shell) lyricsAgain() {
	if cur, ok := s.p.State().Current(); ok {
		s.invalidateTrackLyrics(cur.Track)
		s.forget(lyricsCandidatesKey(cur.Track))
		s.forget("transcript:" + cur.Track.ID)
	}
}

func init() { addSettings(lyricsRows, 20, (*shell).preferWordsRow) }

// preferWordsRow has lyrics timed word by word come first.
func (s *shell) preferWordsRow() {
	s.helpRow(locales.LyricsPreferWords(), locales.LyricsPreferWordsDescription(), func() {
		s.settingsSwitch(&s.set.LyricsPreferWords, locales.LyricsPreferWords(), func() {
			s.save()
			s.lyricsAgain()
		})
	}, "word by word", "karaoke")
}

func init() { addSettings(lyricsRows, 30, (*shell).captionLanguageRow) }

// captionLanguageRow chooses the language of the captions lyrics come
// from: the video's own, or one Translate lyrics to offers.
func (s *shell) captionLanguageRow() {
	s.helpRow(locales.LyricsCaptionLanguage(), locales.LyricsCaptionLanguageDescription(), func() {
		options := make([]string, 0, len(translateLanguages)+1)
		options = append(options, locales.LyricsCaptionLanguageOriginal())
		chosen := options[0]
		for _, l := range translateLanguages {
			options = append(options, l.name())
			if l.code == s.set.LyricsCaptionLanguage {
				chosen = l.name()
			}
		}
		s.settingsSelect(chosen, options, locales.LyricsCaptionLanguage(), func(v string) {
			s.set.LyricsCaptionLanguage = ""
			if i := slices.Index(options, v); i > 0 {
				s.set.LyricsCaptionLanguage = translateLanguages[i-1].code
			}
			s.save()
			s.lyricsAgain()
		}).Style(style.Width(220))
	}, "subtitles", "captions")
}
