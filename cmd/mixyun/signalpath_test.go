package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/audio"
	"github.com/mixyun/mixyun/internal/audio/output"
	"github.com/mixyun/mixyun/internal/player"
)

func signalFixture() app.TrackInfo {
	pcm := output.PCMFormat{SampleRate: 96000, Channels: 2, ValidBits: 32, ContainerBits: 32, Encoding: "signed", ByteOrder: "little"}
	return app.TrackInfo{Playing: true, Plays: app.PlaysEngine,
		Engine: &audio.Loaded{Ready: true, Format: audio.Format{Codec: "FLAC", Container: "FLAC", BitDepth: 24, SampleRate: 96000, Channels: 2}, Rate: 96000, Speed: 1, Volume: 1, DecoderChannels: 2, OutputChannels: 2, OutputActive: true, Backend: "ALSA"},
		Output: &app.TrackOutput{Name: "TimeEar TEU-8 Pro", USB: output.USBStats{Endpoint: "usb", UACVersion: "2.0", BufferFrames: 3840, Format: output.OutputFormat{Exclusive: true, Negotiated: pcm, Hardware: pcm}}}}
}

func TestSignalPathEvidence(t *testing.T) {
	info := signalFixture()
	line := func(label string) string {
		for _, row := range signalRows(info) {
			if row.label == label {
				return row.value
			}
		}
		return ""
	}
	if line("Output") != "ALSA · Exclusive · Bit-perfect unverified" || line("Hardware readback") != "S32_LE · 96 kHz · Stereo" {
		t.Fatal(signalRows(info))
	}
	info.Output.USB.Format.Hardware = output.PCMFormat{}
	info.Engine.Format.SampleRate = 44100
	if line("Hardware readback") != "" || line("Negotiated PCM") == "" || !strings.Contains(line("Output"), "Processed") || !strings.Contains(line("Resampling"), "44.1 kHz → 96 kHz") {
		t.Fatal(signalRows(info))
	}
	info.Engine.Backend = "PulseAudio"
	info.Output = &app.TrackOutput{Name: "Speakers"}
	info.Engine.HeadphoneEQ = true
	if !strings.Contains(line("Output"), "PulseAudio · Shared") || line("Hardware readback") != "Unknown" || !strings.Contains(line("Volume / DSP"), "Headphone profile") {
		t.Fatal(signalRows(info))
	}
	info.Engine.OutputActive = false
	if line("Output") != "Output closed" || line("Negotiated PCM") != "" {
		t.Fatal(signalRows(info))
	}
	info.Plays = app.PlaysConnect
	if len(signalRows(info)) != 0 {
		t.Fatal(signalRows(info))
	}
}

func TestSignalPathDialog(t *testing.T) {
	for _, view := range []string{"desktop", "narrow", "phone"} {
		t.Run(view, func(t *testing.T) {
			width, height := 1280, 820
			if view == "narrow" {
				width, height = 760, 580
			}
			if view == "phone" {
				width, height = 393, 852
				asDevice(t, "android", width, height)
			}
			s := newTestShell(t)
			f := withTrackInfo(t, signalFixture())
			s.p.PlayTracks(testTracks, 0)
			s.settle(t, func(st player.State) bool { return st.Playing && st.Source != nil })
			tt := testerOf(t, s, width, height)
			if view != "desktop" {
				tt.SetLocale("zh-Hans")
				defer tt.SetLocale("")
				s.showTrackInfo(testTracks[0])
			} else {
				click(t, s, tt, "Signal path")
			}
			until(t, s, tt, "DAC", func() bool { return tt.HasText("TimeEar TEU-8 Pro · UAC 2.0") })
			tt.Advance(350 * time.Millisecond)
			if dir := os.Getenv("MIXYUN_RENDER"); dir != "" {
				shot(t, tt, dir, "signal-"+view)
			}
			n := len(f.asks())
			tt.Advance(1100 * time.Millisecond)
			until(t, s, tt, "retire inactive output", func() bool { tt.Advance(100 * time.Millisecond); return !tt.HasText("TimeEar TEU-8 Pro · UAC 2.0") })
			if len(f.asks()) != n {
				t.Fatal("reread file on refresh")
			}
			if view == "desktop" {
				s.p.PlayTracks(testTracks, 1)
				s.settle(t, func(st player.State) bool {
					return st.Playing && st.Source != nil && st.Source.Track.ID == testTracks[1].ID
				})
				until(t, s, tt, "follow playback", func() bool {
					return s.trackInfo.track.ID == testTracks[1].ID && tt.HasText("TimeEar TEU-8 Pro · UAC 2.0")
				})
			}
		})
	}
}
