package main

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The settings' controls, made with MyGo's signal widgets: the settings
// themselves live in the shell's settings value, which each control
// writes on the user's change before saving.

// settingsRecording is the shared signal of the shortcut being recorded.
func (s *shell) settingsRecording() *ui.Signal[string] {
	f := &s.find
	if f.recordingSig == nil {
		f.recordingSig = ui.NewSignal(s.recording)
	}
	return f.recordingSig
}

// setSettingsRecording sets the shortcut recording, in the shell and in
// the signal the shortcut rows read.
func (s *shell) setSettingsRecording(v string) {
	s.recording = v
	if sig := s.find.recordingSig; sig != nil && sig.Peek() != v {
		sig.Set(v)
	}
}

// shortcutsRevision wakes the shortcut rows as the shortcuts change.
func (s *shell) shortcutsRevision() *ui.Signal[int] {
	f := &s.find
	if f.shortcutsRev == nil {
		f.shortcutsRev = ui.NewSignal(0)
	}
	return f.shortcutsRev
}

func (s *shell) shortcutsChanged() {
	if rev := s.find.shortcutsRev; rev != nil {
		rev.Set(rev.Peek() + 1)
	}
}

// settingsSwitch is a switch of a setting that holds in p; after runs
// once the user has turned it and p holds its new value.
func (s *shell) settingsSwitch(p *bool, label string, after func()) ui.Element {
	el, sig := s.settingsBoolSwitch(*p, label, func(v bool) {
		*p = v
		if after != nil {
			after()
		}
	})
	_ = sig
	return el
}

// settingsBoolSwitch is a switch of its own signal, for a row whose
// other controls depend on the choice.
func (s *shell) settingsBoolSwitch(initial bool, label string, commit func(bool)) (ui.Element, *ui.Signal[bool]) {
	sig := ui.NewSignal(initial)
	el := s.pointerKeys(ui.Switch(sig, "").Label(label))
	el.OnChange(func() {
		if commit != nil {
			commit(sig.Peek())
		}
	})
	return el, sig
}

// settingsFlag is the shared signal of a boolean setting that other row
// builders follow, keyed by key.
func (s *shell) settingsFlag(key string, initial bool) *ui.Signal[bool] {
	f := &s.find
	if f.boolSigs == nil {
		f.boolSigs = map[string]*ui.Signal[bool]{}
	}
	if sig, ok := f.boolSigs[key]; ok {
		return sig
	}
	sig := ui.NewSignal(initial)
	f.boolSigs[key] = sig
	return sig
}

// settingsSelect is a select of a setting; commit runs with the chosen
// option once the user changes it.
func (s *shell) settingsSelect(initial string, options []string, label string, commit func(string)) ui.Element {
	sig := ui.NewSignal(initial)
	el := s.pointerKeys(ui.Select(sig, options))
	el.Label(label)
	el.OnChange(func() {
		if commit != nil {
			commit(sig.Peek())
		}
	})
	return el
}

// settingsStepper is a slider stepped by step, committing the user's
// changes.
func (s *shell) settingsStepper(initial, lo, hi, step float64, key, label string, commit func(float64)) ui.Element {
	sig := ui.NewSignal(initial)
	el := ui.StepSlider(sig, lo, hi, step).Key(key).Label(label)
	el.OnChange(func() {
		if commit != nil {
			commit(sig.Peek())
		}
	})
	return el
}

// settingsSegmented is a segmented choice, committing the user's choice
// of index.
func (s *shell) settingsSegmented(initial int, label string, labels []string, commit func(int)) ui.Element {
	k := &s.lk
	sig := ui.NewSignal(initial)
	seg := s.segmentedParts(sig)
	track := []style.Attr{
		style.Height(34), style.Radius(k.round(34)), style.Overflow(style.Clip),
		style.NoShrink(true),
	}
	if k.tonal {
		track = append(track, style.Background(k.surface2))
	} else {
		track = append(track, style.BorderWidth(2), style.BorderColor(k.outline))
	}
	if k.tonal && s.onBackdrop() {
		track = append(track, style.Background(withAlpha(k.bg, 0.3)))
	}
	seg.Group.Style(track...).Label(label).OnChange(func() {
		if commit != nil {
			commit(sig.Peek())
		}
	})
	seg.Group.Children(func() {
		for i, raw := range labels {
			i, raw := i, raw
			l := k.words(raw)
			part := s.pointerKeys(seg.Segment()).Style(
				style.Padding(0, 14, 0, 14), style.Height(style.Fill), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(k.hover)),
			).Label(l)
			if k.pill {
				part.Style(style.Radius(17))
			}
			part.Style(style.Dynamic(func() style.Attr {
				if sig.Get() == i {
					return style.Of(style.Background(k.selected), style.TextColor(k.selectedText))
				}
				return style.TextColor(k.text)
			}))
			part.Children(func() {
				ui.Text(k.sentence(l)).Style(style.FontSize(k.smallSize()), style.NoWrap(true))
			})
		}
	})
	return seg.Group
}

// settingsLink is a link that runs fn when clicked.
func (s *shell) settingsLink(key, label string, fn func()) ui.Element {
	in := s.linkOf(s.lk.sentence(label), "").Key(key).Style(style.FontSize(s.lk.smallSize()), style.Cursor(style.CursorPointer))
	in.OnClick(fn)
	return in
}

// settingsColorWell is a colour well of a setting; commit runs with the
// colour the user picked.
func (s *shell) settingsColorWell(initial style.Color, label string, commit func(style.Color)) ui.Element {
	sig := ui.NewSignal(initial)
	el := s.colorWellOf(sig).Label(label)
	el.OnChange(func() {
		if commit != nil {
			commit(sig.Peek())
		}
	})
	return el
}

// settingsChoices chooses one of a few ways, each with a title and what
// it does: a radio button each, the chosen one filled with the accent;
// selected -1 chooses none. The search of the settings finds it by its
// label and its options' titles and descriptions.
func (s *shell) settingsChoices(key, label string, selected int, options []choice, commit func(int)) {
	s.settingsChoicesWith(ui.NewSignal(selected), key, label, options, commit)
}

// settingsChoicesWith is settingsChoices with its choice in sig, for a
// row whose other controls follow the choice.
func (s *shell) settingsChoicesWith(sig *ui.Signal[int], key, label string, options []choice, commit func(int)) {
	var text strings.Builder
	for _, o := range options {
		text.WriteString(o.title + " " + o.description + " ")
	}
	s.found(label, text.String(), func() {
		k := &s.lk
		ui.Column().Key(key).Style(style.Gap(4), style.Padding(14, 0)).Label(label).Children(func() {
			for i, o := range options {
				i, o := i, o
				b := s.buttonBase().Style(
					style.Gap(14), style.Padding(10, 12), style.Radius(k.radiusSm),
					style.Justify(style.Start), style.Align(style.Start), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(k.hover)),
				).Label(o.title).Disabled(o.disabled).Children(func() {
					ui.Box().Style(
						style.Width(18), style.Height(18), style.NoShrink(true), style.Radius(9),
						style.BorderWidth(2), style.BorderColor(k.outline), style.Align(style.Center),
						style.Justify(style.Center), style.Margin(2, 0, 0, 0),
					).Children(func() {
						ui.Box().Style(style.Width(10), style.Height(10), style.Radius(5), style.Background(k.accent)).
							Hidden(func() bool { return sig.Get() != i })
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(o.title).Style(style.FontSize(k.bodySize()))
						if !k.phone {
							note := ui.Text(o.description).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
							if !o.disabled {
								note.Hidden(s.helpHidden)
							}
						}
					})
				})
				b.OnClick(func() {
					if o.disabled || sig.Peek() == i {
						return
					}
					sig.Set(i)
					if commit != nil {
						commit(i)
					}
				})
			}
		})
	})
}

// rowLive is a setting whose description follows a signal, as a slider's
// value does: initial describes it for the search, desc builds it.
func (s *shell) rowLive(title, initial string, desc func() string, control func(), words ...string) {
	s.liveSetting(title, initial, desc, false, nil, control, words...)
}

// valueRow puts a short value (1×, 3 s) beside its label. Longer notes
// still get the full width of a second line in rowLive.
func (s *shell) valueRow(title, initial string, value func() string, control func(), words ...string) {
	s.liveSetting(title, initial, value, true, nil, control, words...)
}

func (s *shell) liveSetting(title, initial string, desc func() string, inline bool, hide func() bool, control func(), words ...string) {
	k := &s.lk
	row := s.settingRow(func(text ui.Element) {
		if inline {
			text = text.Style(style.Direction(style.Horizontal), style.Gap(10), style.Align(style.Center), style.Wrap(true))
		}
		text.Children(func() {
			label := ui.Text(title).Style(style.FontSize(k.bodySize()))
			if !k.phone {
				k.labelWeight(label)
			}
			note := ui.Text(func() string { return desc() }).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			if hide != nil {
				note.Hidden(hide)
			}
		})
	}, control)
	if pg := s.find.building; pg != nil && pg.inside == 0 {
		s.find.pending = nil
		initialDesc := initial
		if k.phone && !inline {
			initialDesc = phoneNote(initialDesc)
		}
		pg.registerItem(row, title, initialDesc, strings.Join(words, " "))
	}
}
