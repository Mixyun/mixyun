package main

// The output device: which of this computer's audio devices MixMusic's own
// player plays on, as Settings › Playback chooses it, and the device
// button beside the volume in the player bar. outputChoices and
// outputMenu are what any place that offers the choice shows, as the mini
// player's panel can.

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// outputDevicesKey is the key the output devices load at.
const outputDevicesKey = "output-devices"

// outputChoice is one of the places MixMusic's own player can play: the
// system's default device, a device of this computer, or the device
// chosen, while it isn't there.
type outputChoice struct {
	// Device is what the settings keep of it: none for the system's
	// default.
	Device settings.OutputDevice
	// Label names it, Detail tells more: the device the system's default is
	// now, or that the device chosen isn't connected.
	Label, Detail string
	// Chosen is set on the choice of the settings.
	Chosen bool
}

// title is the choice's label with its detail, on one line, as a select
// shows it.
func (o outputChoice) title() string {
	if o.Detail == "" {
		return o.Label
	}
	return o.Label + " · " + o.Detail
}

// outputChoices lists where MixMusic's own player can play: the system's
// default, then each output device by name, those of one name told apart
// by a number, and the device chosen, while it isn't among them. Until
// the devices are listed, the device chosen stands for itself.
func outputChoices(devices []app.OutputDevice, listed bool, chosen settings.OutputDevice) []outputChoice {
	def := outputChoice{Label: locales.OutputChoiceSystemDefault(), Chosen: chosen.ID == ""}
	names := map[string]int{}
	for _, d := range devices {
		names[d.Name]++
		if d.Default {
			def.Detail = d.Name
		}
	}
	out := []outputChoice{def}
	seen := map[string]int{}
	found := false
	for _, d := range devices {
		label := d.Name
		if names[d.Name] > 1 {
			seen[d.Name]++
			label = fmt.Sprintf("%s · %d", d.Name, seen[d.Name])
		}
		on := chosen.ID != "" && d.ID == chosen.ID
		found = found || on
		out = append(out, outputChoice{Device: settings.OutputDevice{ID: d.ID, Name: d.Name}, Label: label, Chosen: on})
	}
	if chosen.ID != "" && !found {
		c := outputChoice{Device: chosen, Label: chosen.Name, Chosen: true}
		if c.Label == "" {
			c.Label = locales.OutputChoiceChosen()
		}
		if listed {
			c.Detail = locales.OutputChoiceNotConnected()
		}
		out = append(out, c)
	}
	return out
}

// outputDevices is the output devices, as they loaded last.
func (s *shell) outputDevices() *loaded[[]app.OutputDevice] {
	return fetch(s, outputDevicesKey, s.svc.Player.OutputDevices)
}

// chooseOutput has MixMusic's own player play on the device d, the system's
// default for none, from where the track is.
func (s *shell) chooseOutput(d settings.OutputDevice) {
	if d.ID == s.set.OutputDevice.ID {
		return
	}
	s.set.OutputDevice = d
	s.save()
	s.refreshChrome()
}

// outputAside tells why what plays now doesn't play on the output device,
// "" when it does: a cast device, or Spotify's own player, plays it.
func (s *shell) outputAside() string {
	if d, on := s.svc.Player.CastingTo(); on {
		return locales.OutputChoiceAsideCast(d.Name)
	}
	src := s.st.Source
	if s.playback != nil {
		if st := s.playback.Source.Peek(); st.HasSource {
			mode := st.Mode
			if mode != player.ModeStream {
				if mode == player.ModeConnect {
					return locales.OutputChoiceAsideConnect()
				}
				return locales.OutputChoiceAsideSystem()
			}
			return ""
		}
	}
	if src != nil && src.Mode != player.ModeStream {
		if src.Mode == player.ModeConnect {
			return locales.OutputChoiceAsideConnect()
		}
		return locales.OutputChoiceAsideSystem()
	}
	return ""
}

// outputMenu lists the choices of outputChoices in a menu, the one chosen
// checked, and why what plays now doesn't play there, if it doesn't.
func (s *shell) outputMenu(m *ui.Menu) {
	devices := s.outputDevices()
	if aside := s.outputAside(); aside != "" {
		m.Item(aside).Disabled(true)
		m.Separator()
	}
	for _, o := range outputChoices(devices.value, devices.done && devices.err == nil, s.set.OutputDevice) {
		item := m.Item(o.Label).Radio(o.Chosen)
		if o.Detail != "" {
			item.Subtitle(o.Detail)
		}
		device := o.Device
		item.OnClick(func() {
			s.chooseOutput(device)
		})
	}
	switch {
	case !devices.done:
		m.Item(locales.OutputChoiceLooking()).Disabled(true)
	case devices.err != nil:
		m.Item(devices.err.Error()).Disabled(true)
	}
}

// outputLabel names the output device chosen, for the device button: the
// system's default, or the device, which plays the default in its place
// while it isn't there.
func (s *shell) outputLabel() string {
	d := s.set.OutputDevice
	switch {
	case d.ID == "":
		return locales.OutputChoiceButton(locales.OutputChoiceSystemDefault())
	case s.svc.Player.OutputFallback():
		return locales.OutputChoiceButtonFallback(d.Name)
	}
	return locales.OutputChoiceButton(d.Name)
}

// roomOutput is the width the device button needs beside the others in
// the player bar, with its gap.
const roomOutput = 36

// outputRoom is the device button's room in the player bar, as the frame
// before left it: the room its side has to spare with every other button
// at its full size, which a box that grows into it measures, as the first
// of the side.
func (s *shell) outputRoom() *outputSlot {
	room := ui.Box().Key("output-room").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Margin(0, -4, 0, 0))
	slot := &s.outputSlot
	c := ui.Current()
	size := room.Size()
	ui.Watch(func() float32 { return size.Get().Width }, func(w, _ float32) {
		if w == 0 || w == slot.free {
			return
		}
		beforeShown, beforeLyrics := slot.shown, slot.lyrics
		slot.free = w
		slot.place(slot.lastChoice, slot.lastLyrics)
		if slot.shown != beforeShown || slot.lyrics != beforeLyrics {
			c.Post(func() { s.refreshChrome() })
		}
	})
	if s.outputDevicesRev != nil {
		ui.Watch(s.outputDevicesRev.Get, func(_, _ uint64) {
			beforeShown, beforeLyrics := slot.shown, slot.lyrics
			slot.place(s.outputChoice(), slot.lastLyrics)
			if slot.shown != beforeShown || slot.lyrics != beforeLyrics {
				c.Post(func() { s.refreshChrome() })
			}
		})
	}
	return slot
}

// outputSlot is the device button's room, and whether it showed.
type outputSlot struct {
	free  float32
	shown bool
	// lyrics is whether the status bar lyrics button showed, which the
	// device button makes room for.
	lyrics     bool
	lastChoice bool
	lastLyrics bool
}

// place has the status bar lyrics button show wherever it is wanted, as
// it is their only switch, and then chooses whether the device button
// shows, where there is a choice to make, from the room the frame before
// left with both out.
func (o *outputSlot) place(choice, lyrics bool) {
	o.lastChoice, o.lastLyrics = choice, lyrics
	free := o.free
	if o.shown {
		free += roomOutput
	}
	if o.lyrics {
		free += roomOutput
	}
	o.lyrics = lyrics
	if o.lyrics {
		free -= roomOutput
	}
	o.shown = choice && free >= roomOutput+pick(o.shown, float32(1), 4)
}

// outputChoice reports whether there is a choice of output device to make,
// which the device button offers: while MixMusic's own player is there,
// more than one device, or a device chosen. It lists the devices whatever
// the room, so that they're there once the room is. A phone has none to
// make: its system routes its audio.
func (s *shell) outputChoice() bool {
	if !settings.NativeAudio || onPhone {
		return false
	}
	devices := s.outputDevices()
	return s.set.OutputDevice.ID != "" || len(devices.value) > 1
}

// outputButton is the device button beside the volume, where the player
// bar has room for it: its menu chooses the output device, and a click
// looks for the devices again, for the next time it opens. It's in the
// accent while a device is chosen. Its slot is there without it, so that
// the controls after it keep what they hold as it comes and goes.
func (s *shell) outputButton(room *outputSlot) {
	slot := ui.Row().Key("output-slot").Style(style.NoShrink(true))
	if !room.shown {
		// Without the gap before it.
		slot.Style(style.Margin(0, -4, 0, 0))
		return
	}
	slot.Children(func() {
		b := s.iconButton("output", "speaker", s.outputLabel(), s.set.OutputDevice.ID != "", 18)
		if runtime.GOOS == "linux" {
			// GTK can flip a native menu over the button at the bottom of
			// the window. Releasing the opening press then selects its last row.
			open := ui.NewSignal(false)
			b.PopoverMenuButton(s.outputMenu, ui.PopoverMenuButtonOptions{
				Open:      open,
				Placement: ui.Placement{Side: ui.SideTop, Align: style.End, Offset: 8},
			})
			ui.Watch(open.Get, func(shown, _ bool) {
				if shown {
					s.refetch(outputDevicesKey)
				}
			})
			return
		}
		b.Menu(s.outputMenu)
		b.OnClick(func() {
			s.refetch(outputDevicesKey)
		})
	})
}

// followOutput tells, in a notice, when the device chosen goes away and
// the system's default plays, and when it plays there again, and looks
// for the devices again then.
func (s *shell) followOutput() func() {
	return s.a.OnOutputDevice(func(note string) {
		s.update(func() {
			s.refetch(outputDevicesKey)
			s.pushNote(player.Notice{Message: note})
		})
	})
}
