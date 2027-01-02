package main

import (
	"runtime"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/audio/output"
	"github.com/mixyun/mixyun/locales"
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

// outputDeviceRow chooses the device MixYun's own player plays on, in
// Settings › Audio › Output: the system's default, or a device by name.
// Phones have no such row: their system routes their audio, to headphones,
// Bluetooth or AirPlay.
func (s *shell) outputDeviceRow() {
	if onPhone {
		return
	}
	row := s.helpRow
	description := outputDescription()
	if output.IsUSBExclusive(s.set.OutputDevice.ID) {
		description = ""
	} else if s.set.OutputDevice.ID != "" && s.svc.Player.OutputFallback() {
		description = locales.OutputDescriptionGone(s.set.OutputDevice.Name)
		row = s.row
	}
	row(locales.OutputDevice(), description, func() {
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
		sig := ui.NewSignal(chosen)
		sel := s.pointerKeys(ui.Select(sig, titles))
		sel.Style(style.Width(260)).Label(locales.OutputDevice())
		sel.OnChange(func() {
			if i := slices.Index(titles, sig.Peek()); i >= 0 {
				s.chooseOutput(choices[i].Device)
			}
		})
		s.iconButton("output-again", "refresh", locales.OutputLookAgain(), false, 16).OnClick(func() {
			s.refetch(outputDevicesKey)
		})
	}, "speakers", "headphones", "sound card", "dac", "audio device", locales.OutputExclusive())
}

// outputDescription tells what the output device does, in Settings ›
// Playback.
func outputDescription() string { return locales.OutputDescription() }

func init() { addSettings(audioRows, 11, (*shell).nativeRateRow) }

// nativeRateRow has the device chosen switch to the rate of the FLAC that
// plays, in Settings › Audio › Output: on macOS or a Linux USB exclusive endpoint.
func (s *shell) nativeRateRow() {
	description := locales.OutputNativeRateDescription()
	if output.IsUSBExclusive(s.set.OutputDevice.ID) {
		description = locales.OutputExclusiveDescription() + "\n" + locales.OutputExclusiveRate()
	} else if runtime.GOOS != "darwin" || s.set.OutputDevice.ID == "" {
		return
	}
	s.row(locales.OutputNativeRateTitle(), description, func() {
		s.settingsSwitch(&s.set.OutputDevice.NativeRate, locales.OutputNativeRateTitle(), s.save)
	}, "sample rate", "44.1", "96", "hi-res", "dac")
}
