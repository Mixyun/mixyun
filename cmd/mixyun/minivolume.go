package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/locales"
)

// miniVolumeLinger is how long the mini player's volume slider stays once
// nothing holds it: long enough for the pointer to cross from the button
// to it.
const miniVolumeLinger = 400 * time.Millisecond

// miniVolumeState is what the mini player's volume keeps from frame to
// frame: whether its slider shows, and when it goes once nothing holds it;
// hush is set when Escape or a press elsewhere closed it, which keeps it
// closed until the pointer and the focus leave the button; inSlider is set
// when the pointer is over the slider, or it is dragged or has the
// keyboard's focus.
type miniVolumeState struct {
	open, hush, inSlider bool
	until                time.Time
}

// miniVolume is the mini player's volume, which has no room for the player
// bar's slider: a button that mutes and unmutes as the player bar's does,
// over which the wheel turns the volume, and a small slider above it. The
// slider shows while the pointer is over the button or it, while it is
// dragged, and while the keyboard's focus is on either, which Tab moves
// from the button to it; it goes a moment after.
func (s *shell) miniVolume(m *playbackui.Model) {
	c := ui.Current()
	k := &s.lk
	hover := ui.NewSignal(false)
	buttonFocus := ui.NewSignal(false)
	panelHover := ui.NewSignal(false)
	held := ui.NewSignal(false)
	sliderFocus := ui.NewSignal(false)
	sliderFocused := ui.NewSignal(false)
	open := ui.NewSignal(false)
	hush := ui.NewSignal(false)
	hold := ui.NewMemo(func() bool {
		return hover.Get() || buttonFocus.Get() || panelHover.Get() || held.Get() || sliderFocus.Get()
	})
	muteName := func() string { n, _ := playbackMute(m); return n }
	muteLabel := func() string { _, l := playbackMute(m); return l }
	b := s.buttonBase().Key("mini-mute").Style(
		style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(k.hover)),
		style.Pressed(style.Background(k.press)),
	).Label(muteLabel).Tooltip(muteLabel)
	// TODO(mygo 1.0): wheelVolume in volume.go still handles old HandleInput
	// and reads s.p.State(); it needs the OnScroll migration in that file.
	b = s.wheelVolume(b)
	b.OnHover(func(in bool) { hover.Set(in) })
	b.OnClick(func() { m.ToggleMute() })
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return icon(muteName()) }).Style(
			style.FontSize(16),
			style.TextColor(func() style.Color {
				if hover.Get() {
					return k.text
				}
				return k.muted
			}),
		)
	})
	ui.Watch(func() bool { return b.FocusVisible() }, func(v, _ bool) { buttonFocus.Set(v) })
	var cancelLinger func()
	ui.OnCleanup(func() {
		if cancelLinger != nil {
			cancelLinger()
			cancelLinger = nil
		}
	})
	// A dismissal (Escape or a press outside) keeps the popover closed
	// until the pointer and focus leave the volume button.
	ui.Watch(open.Get, func(isOpen, prev bool) {
		if prev && !isOpen {
			if hover.Peek() || buttonFocus.Peek() || panelHover.Peek() || held.Peek() ||
				sliderFocus.Peek() || sliderFocused.Peek() {
				hush.Set(true)
				if sliderFocused.Peek() {
					b.Focus()
				}
			}
		}
	})
	ui.Watch(hold.Get, func(on, _ bool) {
		if on {
			if cancelLinger != nil {
				cancelLinger()
				cancelLinger = nil
			}
			if !hush.Peek() {
				open.Set(true)
			}
			return
		}
		hush.Set(false)
		if open.Peek() && cancelLinger == nil {
			cancelLinger = c.After(miniVolumeLinger, func() {
				cancelLinger = nil
				if !hold.Peek() {
					open.Set(false)
				}
			})
		}
	})
	ui.PopoverBase(b, open, func(panel ui.Element) {
		panelHover.Set(false)
		held.Set(false)
		sliderFocus.Set(false)
		sliderFocused.Set(false)
		ui.OnCleanup(func() {
			panelHover.Set(false)
			held.Set(false)
			sliderFocus.Set(false)
		})
		panel.Style(
			style.Padding(4, 10), style.Radius(k.radiusSm), style.Background(k.raised),
			style.BorderWidth(1), style.BorderColor(k.border),
			style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -8, Color: style.RGBA(0, 0, 0, 0.45)}),
		)
		panel.OnHover(func(in bool) { panelHover.Set(in) })
		// TODO(mygo 1.0): wheelVolume in volume.go still needs migration.
		s.wheelVolume(panel)
		panel.Children(func() {
			sliderVal := ui.NewSignal(m.VolumeLevel.Peek())
			ui.Watch(func() float64 { return m.VolumeLevel.Get() }, func(v, _ float64) {
				if !held.Peek() {
					sliderVal.Set(v)
				}
			})
			// A click leaves the focus where it was, as the player bar's
			// does: the slider closes once the pointer leaves it.
			slider := ui.Slider(sliderVal, 0, 1).Key("mini-volume").Style(style.Width(112)).
				KeepFocus().Label(locales.VolumeCurveGroup())
			slider.OnChange(func() {
				m.SetVolume(sliderVal.Peek())
			})
			slider.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					held.Set(true)
				case ui.PointerRelease, ui.PointerCancel:
					if held.Peek() {
						held.Set(false)
						m.SetVolume(sliderVal.Peek())
					}
				}
			})
			ui.Watch(func() bool { return slider.FocusVisible() }, func(v, _ bool) { sliderFocus.Set(v) })
			ui.Watch(func() bool { return slider.Focused() }, func(v, _ bool) { sliderFocused.Set(v) })
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.End, Offset: 4})
}
