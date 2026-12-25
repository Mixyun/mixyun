package main

import (
	"math"

	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// iconButton is a 32px button of an icon, in muted ink, which turns to ink
// over a tint on hover, and to the accent when on.
func (s *shell) iconButton(key, name, label string, on bool, size float32) ui.Element {
	return s.untippedIconButton(key, name, label, on, size).Tooltip(label)
}

// untippedIconButton is an iconButton without its tip, for a button whose
// hover shows something else above it, as the mini player's volume does.
func (s *shell) untippedIconButton(key, name, label string, on bool, size float32) ui.Element {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(label)
	ink := k.muted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		ink = k.accent
	case b.Hovered():
		ink = k.text
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press)
	} else if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	s.pressMotion(b, 0.9)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon(name)).Style(style.FontSize(size), style.TextColor(ink))
	})
	return b
}

// roundButton is a transport button: a 38px circle with a 2px outline, or,
// as the main button, a 48px solid ink circle that turns to the accent on
// hover. With tonal controls, the main one is the accent's, and the
// others an icon on a tint while hovered.
func (s *shell) roundButton(key, name, label string, main, disabled bool) ui.Element {
	if main {
		return s.round(key, name, label, true, disabled, 48, 22)
	}
	return s.round(key, name, label, false, disabled, 38, 18)
}

// round is a round button of size, with a glyph of the size given.
func (s *shell) round(key, name, label string, main, disabled bool, size, glyph float32) ui.Element {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := s.buttonBase().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label).
		Disabled(disabled)
	ink := k.text
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	switch {
	case k.tonal:
		ink = s.tonalRound(b, main, disabled)
	case disabled:
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.45))
		if main {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(k.text)
			ink = k.bg
		} else {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			b.Border(2, k.outline)
		}
	case main && b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.accent)
		ink = k.accentText
	case main:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.text)
		ink = k.bg
	case b.Pressed():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.text).Border(2, k.text)
		ink = k.bg
	case b.Hovered():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover).Border(2, k.outline)
	default:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.Border(2, k.outline)
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	switch {
	case k.motion == motionExpressive:
		// The shape follows what the button does: the play button, round
		// while paused, squares off while it plays, as Material's toggles
		// do once on, and squeezes as it is pressed.
		r := size / 2
		if main && name == "pause" {
			r = 0.3 * size
		}
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if !disabled && b.Pressed() {
			r *= 0.6
		}
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		b.Radius(b.AnimateTo("shape", r, k.spring(true)))
		s.pressMotion(b, 0.92)
	case k.moves():
		s.pressMotion(b, 0.94)
	case !disabled && b.Pressed():
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		b.Scale(0.97, 0.97)
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon(name)).Style(style.FontSize(glyph), style.TextColor(ink))
	})
	return b
}

// tonalRound fills a transport button b as tonal controls do, and
// returns its ink.
func (s *shell) tonalRound(b ui.Element, main, disabled bool) style.Color {
	k := &s.lk
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case main && disabled:
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.accent).Style(ui.LiveOpacity(0.45))
	case main && b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.accent.Mix(k.bg, 0.14))
	case main && b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.accent.Mix(k.text, 0.14))
	case main:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.accent)
	case disabled:
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.45))
		return k.text
	case b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press)
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	default:
		return k.text
	}
	if main {
		return k.accentText
	}
	return k.text
}

// pressMotion squeezes b to scale while pressed, on the theme's spring,
// and lets it go back: themes whose motion is standard press at once,
// where the button does.
func (s *shell) pressMotion(b ui.Element, scale float32) {
	k := &s.lk
	if !k.moves() {
		return
	}
	target := float32(1)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		target = scale
	}
	// A button at rest, and one that never moved, keeps no spring going.
	// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
	if target != 1 || !b.Settled("press") {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		v := b.AnimateTo("press", target, k.spring(true))
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		b.Scale(v, v)
	}
}

// pointerKeys leaves the keys without modifiers that run commands, as
// Space plays or pauses, to those commands while e has the focus and shows
// no ring for it, as after a click: MyGo gives a focused control Space and
// Enter before the window's shortcuts, and the control would act again. A
// focus that shows its ring keeps them, as one that Tab gave, for Space and
// Enter to press what Tab reached; so does one whose ring a press of Space
// or Enter showed. It does nothing while a shortcut is being recorded.
func (s *shell) pointerKeys(e ui.Element) ui.Element {
	if len(s.plainKeys) == 0 || !e.Focused() || e.FocusVisible() {
		return e
	}
	for _, k := range s.plainKeys {
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
		if e.Shortcut(0, k.key) {
			k.run()
		}
	}
	return e
}

// hovers tells whether the pointer is over e, a row or a tile of a list
// that scrolls, for its look and the buttons it shows then: never on a
// phone or a tablet, whose pointer is a finger, over what it scrolls too.
// The rows under a finger scrolling a list lit up, one after another, and
// showed their buttons (#1040). MyGo's phones don't tell that their
// pointer can't hover (Preferences.NoHover), which a computer's touch
// screen does.
func hovers(e ui.Element) bool {
	c := ui.Current()
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	return !onPhone && !c.Preferences().NoHover && e.Hovered()
}

// buttonBase, switchOf, selectOf, linkOf and colorWellOf are MyGo's
// controls, whose focus after a click leaves Space to play or pause
// (pointerKeys).
func (s *shell) buttonBase() ui.Element { return s.pointerKeys(ui.ButtonBase()) }
func (s *shell) switchOf(on *bool) ui.Element {
	// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
	return s.pointerKeys(ui.Switch(on))
}
func (s *shell) selectOf(chosen *string, options []string) ui.Element {
	return s.pointerKeys(ui.Select(chosen, options))
}
func (s *shell) linkOf(label, url string) ui.Element {
	return s.pointerKeys(ui.Link(label, url))
}
func (s *shell) colorWellOf(color *style.Color) ui.Element {
	return s.pointerKeys(ui.ColorWell(color))
}

// dialogButton is button for a dialog, where the window's shortcuts wait:
// Space and Enter press it after a click too, as they press the buttons of
// MyGo's own dialogs.
func (s *shell) dialogButton(key, label string, primary bool) ui.Element {
	return s.styledButton(ui.ButtonBase().Key(key), label, primary)
}

// button is a 40px button with a label: a filled accent block when
// primary, else a 2px outline that inverts to solid ink when pressed, or,
// with tonal controls, a tonal fill.
func (s *shell) button(key, label string, primary bool) ui.Element {
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	return s.styledButton(s.buttonBase(), label, primary)
}

// styledButton gives b, a button's base, the look of button.
func (s *shell) styledButton(b ui.Element, label string, primary bool) ui.Element {
	k := &s.lk
	// TODO(mygo 1.0): .AlignSelf is an attribute now: put s.AlignSelf(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	b.Height(40).PaddingX(24).Radius(k.round(40)).Label(label).Cursor(style.CursorPointer).AlignSelf(style.Start)
	ink := k.text
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case k.tonal && !primary && b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.tonalFill.Mix(k.tonalInk, 0.18))
		ink = k.tonalInk
	case k.tonal && !primary && b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.tonalFill.Mix(k.tonalInk, 0.1))
		ink = k.tonalInk
	case k.tonal && !primary:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.tonalFill)
		ink = k.tonalInk
	case primary && b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.accent.Mix(k.text, 0.14))
		ink = k.accentText
	case primary:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.accent)
		ink = k.accentText
	case b.Pressed():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.text).Border(2, k.text)
		ink = k.bg
	case b.Hovered():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover).Border(2, k.outline)
	default:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.Border(2, k.outline)
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if k.moves() {
		s.pressMotion(b, 0.94)
	} else if b.Pressed() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		b.Scale(0.97, 0.97)
	}
	// The label keeps its width: the button's, made of it, may round a
	// fraction of a pixel short of it, and cut its last letter.
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		t := ui.Text(k.sentence(label)).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
		k.labelWeight(t)
	})
	return b
}

// pageHeader names the page in one giant light lowercase word, which
// shrinks to fit the pane on one line, and wraps under 45% of its size,
// never cut. Pivots under it switch the page's sections; selected is the
// current one's index. Themes of other headings name it as written, at
// their sizes, over chips (plainHeader).
func (s *shell) pageHeader(title string, pivots []string, selected *int) {
	s.pageHeaderCounts(title, pivots, nil, selected)
}

// tabBarNames tells whether the phone's tabs name the page in text: with
// icon-only tabs they do not, so top-level tab pages keep their heading.
// Tests set it.
var tabBarNames = func(s *shell) bool { return false }

// pageHeaderCounts is a page's header whose pivots count what they show:
// counts[i], or nothing where it's below 0. On a tab's first page, which
// the tabs name, it shows only the pivots (#1032).
func (s *shell) pageHeaderCounts(title string, pivots []string, counts []int, selected *int) {
	if s.headTitle == "" {
		s.headTitle = title
	}
	k := &s.lk
	if tabBarNames(s) {
		if len(pivots) == 0 || selected == nil {
			return
		}
		title = ""
	}
	if k.headings != headingsLight {
		s.plainHeader(title, pivots, counts, selected)
		return
	}
	word := k.words(title)
	// Terminal's titles are prompts.
	prompt := ""
	if k.fx.prompt {
		prompt = "> "
	}
	pane := s.paneWidth() - 2*k.gutter
	size := min(max(56, 0.14*(pane+2*k.gutter)), 144) * k.scale
	// Selawik Light at the page word's tracking is about 0.47em a letter.
	natural := 0.47 * size * float32(utf8.RuneCountInString(prompt+word))
	fit := float32(1)
	if natural > pane && natural > 0 {
		fit = pane / natural
	}
	wrap := fit < 0.45
	if wrap {
		fit = 0.45
	}
	// heading sets the title, or, for its glow, its blur's ink.
	heading := func(glow bool) ui.Element {
		// The space after the prompt takes no room at the end of its text:
		// the gap stands for it.
		// TODO(mygo 1.0): .Gap(0.5 * size * fit) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.Row().Style(style.Align(style.Start), style.Gap(0.5*size*fit))
		row.Children(func() {
			text := func(s string, ink style.Color) ui.Element {
				// TODO(mygo 1.0): .FontSize(size * fit) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .LetterSpacing(-0.045 * size * fit) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				t := ui.Text(s).Style(style.FontSize(size*fit), style.FontWeight(300), style.Font(k.display), style.LetterSpacing(-0.045*size*fit), style.LineHeight(0.86), style.TextColor(ink))
				if glow {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					t.TextColor(withAlpha(k.accent, 0.45))
				}
				if k.fx.italic {
					// TODO(mygo 1.0): .Italic is an attribute now: put s.Italic(true) in the element's Style, given a signal or a function of the state
					t.Italic()
				}
				return t
			}
			if prompt != "" {
				text(strings.TrimSpace(prompt), k.accent).SingleLine().Shrink(0)
			}
			t := text(word, k.text).MinWidth(0)
			if wrap {
				t.LineHeight(0.95)
			} else {
				t.SingleLine()
			}
		})
		return row
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Column().Padding(8, 0, 32).Style(style.Gap(12)).Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case title == "":
		case k.fx.glow > 0:
			// The phosphor's glow: text-shadow 0 0 glow, whose blur is
			// twice its Gaussian's sigma.
			ui.Box().Children(func() {
				heading(true).Absolute().Top(0).Right(0).Left(0).Blur(k.fx.glow / 2).PassThrough()
				heading(false)
			})
		default:
			heading(false)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(pivots) > 0 && selected != nil {
			// TODO(mygo 1.0): .Gap(0.66 * k.pivotSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Gap(0.66*k.pivotSize()), style.Wrap(true)).Children(func() {
				for i, p := range pivots {
					p := k.words(p)
					// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
					b := s.buttonBase().Label(p).Style(style.Cursor(style.CursorPointer))
					ink := k.text.Alpha(0.38)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					switch {
					case i == *selected:
						ink = k.text
					case b.Hovered():
						ink = k.text.Alpha(0.7)
					}
					// TODO(mygo 1.0): this handler changes *selected, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					b.OnClick(func() {
						*selected = i
					})
					b.Children(func() {
						// TODO(mygo 1.0): .FontSize(k.pivotSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .LetterSpacing(-0.02 * k.pivotSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(p).Style(style.FontSize(k.pivotSize()), style.FontWeight(300), style.Font(k.display), style.LetterSpacing(-0.02*k.pivotSize()), style.TextColor(ink), style.SingleLine(true))
						if i < len(counts) && counts[i] >= 0 {
							// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(count(counts[i])).Style(style.FontSize(k.captionSize()), style.TextColor(ink), style.FontFeatures("tnum"), style.AlignSelf(style.Start), style.Margin(6, 0, 0, 3))
						}
					})
				}
			})
		}
	})
}

// plainHeader names the page as written, at the sizes of the theme's
// headings: Material's display sizes, or larger and heavier for bold
// ones, as the pane widens. It shrinks to fit the pane on one line, down
// to 60% of its size, and wraps under that. Chips under it switch the
// page's sections.
func (s *shell) plainHeader(title string, pivots []string, counts []int, selected *int) {
	k := &s.lk
	pane := s.paneWidth() - 2*k.gutter
	window := pane + 2*k.gutter
	size, letter, leading := min(max(36, 0.045*window), 57), float32(0.5), float32(1.12)
	if k.headings == headingsBold {
		size, letter, leading = min(max(40, 0.06*window), 76), 0.52, 1.0
	}
	size *= k.scale
	natural := letter * size * float32(utf8.RuneCountInString(title))
	fit := float32(1)
	if natural > pane && natural > 0 {
		fit = pane / natural
	}
	wrap := fit < 0.6
	if wrap {
		fit = 0.6
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	header := ui.Column().Padding(16, 0, 28).Style(style.Gap(20))
	path := s.router.Path()
	if !s.phone.on && (path == "/search" || path == "/library" || strings.HasPrefix(path, "/library/") ||
		strings.HasPrefix(path, "/album/") || strings.HasPrefix(path, "/playlist/")) {
		tok := k.tokens()
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		header.Padding(tok.Space4, 0).Gap(tok.Space3)
		if pane < k.size(43) {
			size = min(size*fit, tok.TypeTitle)
			fit, wrap = 1, true
		}
	}
	header.Children(func() {
		if title != "" {
			// TODO(mygo 1.0): .FontSize(size * fit) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .LetterSpacing(k.tracking(-0.02, size*fit)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			t := ui.Text(title).Style(style.FontSize(size*fit), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.LetterSpacing(k.tracking(-0.02, size*fit)), style.LineHeight(leading), style.TextColor(k.text), style.MinWidth(0))
			if !wrap {
				// TODO(mygo 1.0): .SingleLine is an attribute now: put s.SingleLine(true) in the element's Style, given a signal or a function of the state
				t.SingleLine()
			}
		}
		if len(pivots) > 0 && selected != nil {
			s.chips(pivots, counts, selected)
		}
	})
}

// chips switch a page's sections: filled pills, or boxes, the chosen one
// in the fill of what is chosen; counts[i] counts what one shows, unless
// it's below 0.
func (s *shell) chips(pivots []string, counts []int, selected *int) {
	k := &s.lk
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		for i, p := range pivots {
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := s.buttonBase().Style(style.Height(32), style.Padding(0, 16, 0, 16), style.Gap(6), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(p)
			fill, ink := k.surface2, k.text
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case i == *selected:
				fill, ink = k.selected, k.selectedText
			case b.Pressed():
				fill = k.surface3
			case b.Hovered():
				fill = k.surface2.Mix(k.text, 0.08)
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(fill)
			// TODO(mygo 1.0): this handler changes *selected, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				*selected = i
			})
			s.pressMotion(b, 0.95)
			b.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				t := ui.Text(k.sentence(p)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true))
				k.labelWeight(t)
				if i < len(counts) && counts[i] >= 0 {
					// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(ink.Alpha(0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(count(counts[i])).Style(style.FontSize(k.captionSize()), style.TextColor(ink.Alpha(0.8)), style.FontFeatures("tnum"))
				}
			})
		}
	})
}

// sectionTitle titles a section over its content, on a 1px accent rule.
func (s *shell) sectionTitle(title string) { s.sectionHead(title, nil) }

// sectionHead is a section's title, with links to what relates to it at
// its end: on a rule in the light headings, as written and heavier,
// without one, in the others.
func (s *shell) sectionHead(title string, links func()) {
	k := &s.lk
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if k.headings != headingsLight {
		size := 22 * k.scale
		if k.headings == headingsBold {
			size = 24 * k.scale
		}
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Margin(0, 0, 12).Style(style.Gap(16)).Children(func() {
			// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .LetterSpacing(k.tracking(-0.02, size)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(size), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LetterSpacing(k.tracking(-0.02, size)), style.TextColor(k.text), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			if links != nil {
				ui.Row().Style(style.Gap(16), style.NoShrink(true)).Children(links)
			}
		})
		return
	}
	// TODO(mygo 1.0): .BorderColor(k.rule) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Margin(0, 0, 16).Padding(0, 0, 8).Style(style.Gap(16), style.Align(style.End), style.BorderColor(k.rule), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.titleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .LetterSpacing(-0.02 * k.titleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(title)).Style(style.FontSize(k.titleSize()), style.FontWeight(300), style.Font(k.display), style.LetterSpacing(-0.02*k.titleSize()), style.TextColor(k.text), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if links != nil {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Row().Style(style.Gap(16), style.NoShrink(true)).Padding(0, 0, 4).Children(links)
		}
	})
}

// link is a small text in the accent that does something when clicked.
func (s *shell) link(key, label string) bool {
	// TODO(mygo 1.0): linkOf no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return s.linkOf(s.lk.sentence(label), "").Style(style.FontSize(s.lk.smallSize())).Clicked()
}

// alert tells of a problem in a coral panel, with what to do about it.
func (s *shell) alert(title, message string, actions func()) ui.Element {
	k := &s.lk
	// TODO(mygo 1.0): .Background(k.danger.Alpha(0.12).Over(k.bg)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(k.danger.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Column().Style(style.Padding(16), style.Gap(12), style.Background(k.danger.Alpha(0.12).Over(k.bg)), style.BorderWidth(1), style.BorderColor(k.danger.Alpha(0.45)), style.Radius(k.radiusSm)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		if message != "" {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(message).Style(style.FontSize(k.bodySize()), style.MaxWidth(720))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if actions != nil {
			ui.Row().Style(style.Gap(8)).Children(actions)
		}
	})
}

// sourceMark tells where a track comes from by a shape: a disc for
// Spotify, a square for YouTube Music, a ring and its hole for the music
// on this computer, two rings for MixMusic's own mixes.
func (s *shell) sourceMark(source media.Source, on bool) {
	k := &s.lk
	ink := k.muted
	switch {
	case on && k.tonal:
		ink = k.selectedSub
	case on:
		ink = k.accentText
	case source == media.SourceSpotify:
		ink = k.spotify
	case source == media.SourceYouTube:
		ink = k.youtube
	}
	ui.Box().Style(style.Width(10), style.Height(10), style.NoShrink(true)).Label(sourceName(source)).Draw(func(p *ui.Painter, r ui.Rect) {
		switch source {
		case media.SourceSpotify:
			p.Fill(ui.Rect{X: r.X + 0.8, Y: r.Y + 0.8, W: 8.4, H: 8.4}, ink, 4.2)
		case media.SourceYouTube:
			p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: 8, H: 8}, ink, 0)
		case media.SourceFile:
			// A disc of a record, with its hole, for the music on the
			// computer.
			var d ui.Path
			d.Circle(r.X+5, r.Y+5, 3.7)
			p.StrokePath(&d, 1.3, ink)
			p.Fill(ui.Rect{X: r.X + 4.2, Y: r.Y + 4.2, W: 1.6, H: 1.6}, ink, 0.8)
		default:
			var a, b ui.Path
			a.Circle(r.X+3.6, r.Y+5, 2.8)
			b.Circle(r.X+6.4, r.Y+5, 2.8)
			p.StrokePath(&a, 1.3, ink)
			p.StrokePath(&b, 1.3, ink)
		}
	})
}

// cover is artwork at size, or a raised grey frame until it comes; round
// for artists. Only what shows in the window loads, as the web
// interface's lazy images do: a frame new to the window asks for one more
// frame, which tells whether it shows.
func (s *shell) cover(key string, images []media.Image, size float32, round bool) ui.Element {
	k := &s.lk
	r := k.radiusSm
	if round {
		r = size / 2
	}
	// TODO(mygo 1.0): .Radius(r) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	frame := ui.Box().Key(key).Style(style.Width(size), style.Height(size), style.Radius(r), style.NoShrink(true), style.Overflow(style.Clip))
	var b *ui.Bitmap
	if s.inView(frame) {
		b = s.art.get(s.artAt(images, size), s.artPixels(size))
	}
	if b == nil {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		frame.Background(k.surface3)
	}
	frame.Children(func() {
		if b != nil {
			// TODO(mygo 1.0): .Radius(r) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Image(b).Fit(ui.Cover).Style(style.Width(size), style.Height(size), style.Radius(r))
		} else if key == "sleeve" {
			// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Gradient is an attribute now: put ui.GradientFill(…) in the element's Style, given a signal or a function of the state
			frame.Gradient(k.surface3.Mix(k.accent, 0.18), k.surface3, 145).AlignItems(style.Center).Justify(style.Center)
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("disc")).Style(style.FontSize(size*0.5), style.TextColor(k.muted))
		}
	})
	return frame
}

// inView reports whether e showed in the window in the frame before; for
// an element new to the window, it asks for another frame to tell.
func (s *shell) inView(e ui.Element) bool {
	c := ui.Current()
	// TODO(mygo 1.0): .InView takes ui.InViewOptions{Amount, Margin} and returns a ui.Reader[bool] in 1.0: read it with Get in a binding
	if e.InView() {
		return true
	}
	if e.Bounds() == (ui.Rect{}) {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	return false
}

func (s *shell) nearRows(key string, e ui.Element, n int, row float32) (from, to int) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	previous, known := s.listTops[key]
	top := s.followMoves(key, e)
	margin := h
	if known && float32(n)*row > h && e.Bounds().H > 0 {
		travel := float32(math.Abs(float64(top - previous)))
		margin = min(h, max(3*row, 2*travel))
	}
	from = min(max(int((-margin-top)/row), 0), n)
	to = min(max(int(math.Ceil(float64((h+margin-top)/row))), from), n)
	return from, to
}

// farFromView reports whether e, keyed key, lay more than a window's
// height from the window in the frame before, and its height then: a
// shelf far from the view keeps its room, and builds nothing. It is told
// from where e was, as followMoves says.
func (s *shell) farFromView(key string, e ui.Element) (height float32, far bool) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	s.followMoves(key, e)
	b := e.Bounds()
	if b == (ui.Rect{}) {
		return 0, false
	}
	return e.LayoutBounds().H, b.Y+b.H < -h || b.Y > 2*h
}

// followMoves returns the top of e, keyed key, in the frame before. What
// is near the view is told from there: when e moved since the frame
// before, as when its page scrolls, followMoves asks for another frame,
// for what a jump, as to the page's end, brought into view.
func (s *shell) followMoves(key string, e ui.Element) float32 {
	top := e.Bounds().Y
	s.moved(key, top)
	return top
}

// moved keeps where what is keyed key is, at, and asks for another frame
// when it moved since the frame before.
func (s *shell) moved(key string, at float32) {
	c := ui.Current()
	if was, ok := s.listTops[key]; ok && was != at {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	s.listTops[key] = at
}

// artPixels is how many pixels artwork of size DIPs takes, at the scale of
// most displays and the window's zoom.
func (s *shell) artPixels(size float32) int { return int(size * s.pixelsOf()) }

// artAt is the address of the image of images to show size DIPs across,
// at the window's pixels.
func (s *shell) artAt(images []media.Image, size float32) string {
	return artworkURL(images, int(size*s.pixelsOf()))
}

// pixelsOf is how many device pixels a DIP of the window is: a Retina
// display's 2 times the zoom. Before a frame painted, 1.5 times the zoom.
func (s *shell) pixelsOf() float32 {
	if s.pixelScale <= 0 {
		return 1.5 * s.zoomOf()
	}
	return s.pixelScale
}

// notePixels keeps the device pixels of a DIP the window paints at, for
// the sizes of its artwork, and builds again when they change, as the
// window moves to a display of another scale.
func (s *shell) notePixels(p *ui.Painter, _ ui.Rect) {
	if sc := p.Scale(); sc != s.pixelScale {
		s.update(func() { s.pixelScale = sc })
	}
}

// zoomOf is the zoom the window shows, 1 before its first frame.
func (s *shell) zoomOf() float32 {
	if s.zoom <= 0 {
		return 1
	}
	return float32(s.zoom)
}

// loading shows that a page waits for what it shows.
func (s *shell) loading() {
	ui.Row().Style(style.Padding(24, 0, 24, 0)).Children(func() { ui.Spinner().Label(locales.WidgetsLoading()) })
}

// problem tells why a page can't show what it should, in coral, with a way
// to try again.
func (s *shell) problem(err error, retry func()) {
	k := &s.lk
	// TODO(mygo 1.0): .Background(k.danger.Alpha(0.12).Over(k.bg)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(k.danger.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Padding(16), style.Gap(12), style.Background(k.danger.Alpha(0.12).Over(k.bg)), style.BorderWidth(1), style.BorderColor(k.danger.Alpha(0.45)), style.Radius(k.radiusSm), style.AlignSelf(style.Stretch)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(err.Error()).Style(style.FontSize(k.bodySize()), style.TextColor(k.text))
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if retry != nil && s.button("retry", locales.WidgetsTryAgain(), false).Clicked() {
			retry()
		}
	})
}

// emptyLine is a muted line that tells a list has nothing.
func (s *shell) emptyLine(text string) {
	// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(style.FontSize(s.lk.bodySize()), style.TextColor(s.lk.muted), style.Padding(8, 0, 8, 0))
}

// catalogWidth excludes both margins of a scrolling catalog page.
func (s *shell) catalogWidth() float32 {
	return max(0, s.paneWidth()-2*s.lk.gutter)
}

// paneWidth is the width of the main pane: the window's, but the rail's
// and the side panel's, which the phone's layout has none of.
func (s *shell) paneWidth() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	w -= s.railWidth()
	if s.panel != "" && !s.phone.on {
		w -= s.panelWidth()
		if s.lk.floating {
			w -= floatMargin
		}
	}
	return max(w, 200)
}

// panelWidth is the side panel's width, narrower in narrow windows.
func (s *shell) panelWidth() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	if w, _ := c.Size(); w < 1100 {
		return 300
	}
	return s.lk.panel
}

// choice is an option of choices: its title, what it does, and whether
// it can't be chosen.
type choice struct {
	title, description string
	disabled           bool
}

// choices chooses one of a few ways, each with its title and what it does:
// a radio button each, the chosen one filled with the accent; -1 chooses
// none. It tells whether the user changed the choice. The search of the
// settings finds the choices by their label, and their options' titles
// and descriptions.
func (s *shell) choices(key, label string, selected *int, options []choice) bool {
	if s.find.sifting() {
		var text strings.Builder
		for _, o := range options {
			text.WriteString(o.title + " " + o.description + " ")
		}
		if !s.findable(label, text.String()) {
			return false
		}
	}
	changed := false
	s.show(func() { changed = s.choicesOf(key, label, selected, options) })
	return changed
}

// choicesOf builds choices.
func (s *shell) choicesOf(key, label string, selected *int, options []choice) bool {
	k := &s.lk
	changed := false
	ui.Column().Key(key).Style(style.Gap(4), style.Padding(14, 0)).Label(label).Children(func() {
		for i, o := range options {
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := s.buttonBase().Style(style.Gap(14), style.Padding(10, 12), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Start), style.Cursor(style.CursorPointer)).Label(o.title).Disabled(o.disabled)
			on := i == *selected
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if o.disabled {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				b.Style(ui.LiveOpacity(0.5))
			} else if b.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(k.hover)
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if b.Clicked() && !o.disabled && !on {
				*selected, changed = i, true
			}
			b.Children(func() {
				// TODO(mygo 1.0): .Border(k.outline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Box().Style(style.Width(18), style.Height(18), style.NoShrink(true), style.Radius(9), style.BorderWidth(2), style.BorderColor(k.outline), style.Align(style.Center), style.Justify(style.Center)).Margin(2, 0, 0).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if on {
						// TODO(mygo 1.0): .Background(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(10), style.Height(10), style.Radius(5), style.Background(k.accent))
					}
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(o.title).Style(style.FontSize(k.bodySize()))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if !k.phone {
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(o.description).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
					}
				})
			})
		}
	})
	return changed
}

// segmented chooses one of a few options: segments in a 2px outline, the
// chosen one flooded with the accent; -1 chooses none. It tells whether
// the user changed the choice.
func (s *shell) segmented(key, label string, selected *int, labels ...string) bool {
	k := &s.lk
	before := *selected
	clicked := false
	seg := ui.SegmentedBase(selected).Key(key)
	// The track clips its segments, so that the chosen one's flood keeps
	// to its rounded corners.
	// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	seg.Group.Height(34).Radius(k.round(34)).Clip().Label(label).Shrink(0)
	if k.tonal {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		seg.Group.Background(k.surface2)
	} else {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		seg.Group.Border(2, k.outline)
	}
	if k.tonal && s.onBackdrop() {
		// Over the cover's backdrop, the track is a shade of it, as the search field.
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		seg.Group.Background(withAlpha(k.bg, 0.3))
	}
	seg.Group.Children(func() {
		for i, l := range labels {
			l := k.words(l)
			// TODO(mygo 1.0): .Segment() takes no index in 1.0: the first call makes segment 0, the next segment 1, so call it in their order (it was i)
			part := s.pointerKeys(seg.Segment()).Style(style.Padding(0, 14, 0, 14), style.Height(style.Fill), style.Cursor(style.CursorPointer)).Label(l)
			ink := k.text
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case i == *selected:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				part.Background(k.selected)
				ink = k.selectedText
			case part.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				part.Background(k.hover)
			}
			if k.pill {
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				part.Radius(17)
			}
			// TODO(mygo 1.0): this handler changes clicked, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			part.OnClick(func() {
				clicked = true
			})
			// A label stays whole, without an ellipsis: a single line of
			// some faces lays out a hair wider than the box measured for
			// it, as Quicksand cut "best" to "be…".
			part.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.sentence(l)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.NoWrap(true))
			})
		}
	})
	// With none chosen, MyGo's segmented control takes the first of its
	// own: only a click chooses then.
	if before < 0 && !clicked {
		*selected = before
	}
	return *selected != before
}
