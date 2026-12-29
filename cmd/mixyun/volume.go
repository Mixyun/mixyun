package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
)

const (
	// volumeStep is how far a notch of the wheel over a volume control
	// turns the volume, as Volume up and Volume down do: about 3 dB on the
	// Natural curve (internal/volume).
	volumeStep = 0.05
	// volumeScroll is how far a touchpad scrolls over a volume control, in
	// DIPs, for each volumeStep.
	volumeScroll = 50
)

// During a drag the pointer owns the knob. Player updates can still be
// reporting an earlier move when the next one arrives.
func bindVolumeSlider(m *playbackui.Model, slider ui.Element, level *ui.Signal[float64], held *ui.Signal[bool]) {
	ui.Watch(m.VolumeLevel.Get, func(v, _ float64) {
		if !held.Peek() {
			level.Set(v)
		}
	})
	slider.OnChange(func() { m.SetVolume(level.Peek()) })
	slider.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			held.Set(ev.Button == 0)
		case ui.PointerRelease, ui.PointerCancel:
			if held.Peek() {
				held.Set(false)
				m.SetVolume(level.Peek())
			}
		}
	})
}

// wheelVolume has the wheel over e turn the volume up and down: each notch
// of a mouse wheel by volumeStep, and a touchpad by volumeStep for each
// volumeScroll it scrolls, not as it glides on after the fingers lift.
// Turning it up unmutes, from the volume before; turning it down leaves a
// muted player muted. With Ctrl or Super held, the wheel does what it does
// elsewhere.
func (s *shell) wheelVolume(e ui.Element) ui.Element {
	if s.volumeRest == nil {
		s.volumeRest = ui.NewSignal(float32(0))
	}
	rest := s.volumeRest
	return e.OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 || ev.Mods&(ui.Ctrl|ui.Super) != 0 {
			return false
		}
		if ev.Momentum {
			return true
		}
		steps := 1
		switch {
		case ev.Precise:
			v := rest.Peek() + ev.DY
			steps = int(v / volumeScroll)
			rest.Set(v - float32(steps)*volumeScroll)
		case ev.DY < 0:
			steps = -1
		}
		// Down the page is down the volume.
		by := -float64(steps) * volumeStep
		muted := s.st.Muted
		if s.playback != nil {
			muted = s.playback.Volume.Peek().Muted
		}
		if by == 0 || by < 0 && muted {
			return true
		}
		s.p.ChangeVolume(by)
		return true
	})
}
