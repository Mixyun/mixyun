package main

import (
	"runtime"
	"slices"

	"github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("audio", 10, (*shell).outputSettings) }

// audioRows are the rows of Settings › Audio › Output, which register from
// their features' files.
const audioRows = "audio › Output"

// outputSettings are where and how the sound comes out: the device, its
// loudness and surround.
func (s *shell) outputSettings() {
	s.group(locales.AudioOutputGroup(), func() { s.settingsOf(audioRows) })
}

func init() { addSettings(audioRows, 10, (*shell).outputDeviceRow) }

// outputDeviceRow chooses the device MixMusic's own player plays on, in
// Settings › Audio › Output: the system's default, or a device by name.
// Phones have no such row: their system routes their audio, to headphones,
// Bluetooth or AirPlay.
func (s *shell) outputDeviceRow() {
	if onPhone {
		return
	}
	description := outputDescription()
	if s.set.OutputDevice.ID != "" && s.svc.Player.OutputFallback() {
		description = locales.OutputDescriptionGone(s.set.OutputDevice.Name)
	}
	s.row(locales.OutputDevice(), description, func() {
		devices := s.outputDevices()
		choices := outputChoices(devices.value, devices.done && devices.err == nil, s.set.OutputDevice)
		titles := make([]string, len(choices))
		chosen := ""
		for i, o := range choices {
			titles[i] = o.title()
			if o.Chosen {
				chosen = titles[i]
			}
		}
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, titles).Style(style.Width(260)).Label(locales.OutputDevice()).Changed() {
			if i := slices.Index(titles, chosen); i >= 0 {
				s.chooseOutput(choices[i].Device)
			}
		}
		s.iconButton("output-again", "refresh", locales.OutputLookAgain(), false, 16).OnClick(func() {
			s.refetch(outputDevicesKey)
		})
	}, "speakers", "headphones", "sound card", "dac", "audio device")
}

// outputDescription tells what the output device does, in Settings ›
// Playback.
func outputDescription() string { return locales.OutputDescription() }

func init() { addSettings(audioRows, 11, (*shell).nativeRateRow) }

// nativeRateRow has the device chosen switch to the rate of the FLAC that
// plays, in Settings › Audio › Output: on macOS, with a device chosen.
func (s *shell) nativeRateRow() {
	if runtime.GOOS != "darwin" || s.set.OutputDevice.ID == "" {
		return
	}
	s.row(locales.OutputNativeRateTitle(), locales.OutputNativeRateDescription(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.OutputDevice.NativeRate).Label(locales.OutputNativeRateTitle()).Changed() {
			s.save()
		}
	}, "sample rate", "44.1", "96", "hi-res", "dac")
}
