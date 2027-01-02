package main

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/audio"
	"github.com/mixyun/mixyun/internal/audio/output"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/locales"
)

func (s *shell) showSignalPath(t media.Track) {
	s.showTrackInfo(t)
	s.trackInfo.follow = true
}

// Keep the latest reading across dialog layout changes. Each load owns one
// timer and at most one pending query. Replacing the signal retires both.
func (s *shell) liveFacts(t media.Track, base app.TrackInfo, now *player.Source) {
	v := &s.trackInfo
	if v.live == nil {
		c := ui.Current()
		current := ui.NewSignal(base)
		v.live = current
		var refresh func()
		refresh = func() {
			if !v.open || v.live != current {
				return
			}
			go func() {
				next := s.svc.Player.SignalPath(base, now)
				s.postUI(func() {
					if !v.open || v.live != current {
						return
					}
					if !reflect.DeepEqual(current.Peek(), next) {
						current.Set(next)
					}
					c.After(time.Second, refresh)
				})
			}()
		}
		c.After(time.Second, refresh)
	}
	current := v.live
	ui.Dynamic(func() { s.showFacts(t, current.Get()) })
}

func sourceQuality(f audio.Format) string {
	switch f.Codec {
	case "FLAC", "PCM", "ALAC":
		if f.BitDepth > 16 && f.SampleRate > 48000 {
			return "Hi-Res"
		}
		return locales.TrackInfoQualityLossless()
	case "AAC", "MP3", "Vorbis", "Opus", "AC-3", "E-AC-3":
		return locales.TrackInfoSignalLossy()
	case "DSD":
		return "DSD"
	}
	return locales.TrackInfoSignalUnknown()
}

func pcmLine(f output.PCMFormat) string {
	bits := fmt.Sprintf("S%d_LE", f.ValidBits)
	if f.ValidBits == 24 && f.ContainerBits == 24 {
		bits = "S24_3LE"
	}
	return strings.Join([]string{bits, kilohertz(f.SampleRate), channelsName(f.Channels)}, " · ")
}

func signalRows(info app.TrackInfo) []infoRow {
	e, o := info.Engine, info.Output
	if !info.Playing || info.Remote || info.Plays != app.PlaysEngine || e == nil || !e.Ready || o == nil {
		return nil
	}
	var rows []infoRow
	add := func(label string, parts ...string) {
		rows = append(rows, infoRow{label: label, value: strings.Join(parts, " · ")})
	}
	source := sourceQuality(e.Format)
	if quality := qualityLine(info); quality != "" {
		source += " · " + quality
	}
	add(locales.TrackInfoSignalAudio(), source)
	decoded := []string{"Float32"}
	if e.Rate > 0 {
		decoded = append(decoded, kilohertz(e.Rate))
	}
	if e.DecoderChannels > 0 {
		decoded = append(decoded, channelsName(e.DecoderChannels))
	}
	add(locales.TrackInfoSignalDecoded(), decoded...)
	stages := []string{fmt.Sprintf("%.0f%%", 100*e.Volume)}
	if info.Equalizer {
		stages = append(stages, "EQ "+decibels(info.Preamp))
	}
	if e.HeadphoneEQ {
		stages = append(stages, locales.HeadphoneEQ())
	}
	if e.Speed > 0 && e.Speed != 1 {
		stages = append(stages, fmt.Sprintf("%g×", e.Speed))
	}
	if e.Levelling {
		stages = append(stages, locales.LoudnessLevelling())
	}
	if e.Trim != 0 {
		stages = append(stages, locales.TrackInfoLoudness()+" "+gainDB(e.Trim))
	}
	if g := e.ReplayGain; g != nil && g.Problem == "" && g.DB != 0 {
		stages = append(stages, "ReplayGain "+decibels(g.DB))
	}
	if e.OutputChannels == 2 && e.DecoderChannels > 2 {
		stages = append(stages, locales.TrackInfoProcessingDownmix())
	}
	add(locales.PlayerVolume()+" / DSP", stages...)
	converted := e.Format.SampleRate > 0 && e.Rate > 0 && e.Format.SampleRate != e.Rate
	if converted {
		reason := locales.TrackInfoSignalStandard()
		if e.Fallback != nil {
			reason = e.Fallback.Error()
		}
		add(locales.TrackInfoSignalRate(), kilohertz(e.Format.SampleRate)+" → "+kilohertz(e.Rate), reason)
	}
	if !e.OutputActive {
		add(locales.TrackInfoSignalOutput(), locales.TrackInfoSignalIdle())
		return rows
	}
	u := o.USB
	mode := locales.TrackInfoSignalShared()
	if u.Format.Exclusive {
		mode = locales.TrackInfoSignalExclusive()
	} else if e.Backend == "ALSA" || e.Backend == "" {
		mode = locales.TrackInfoSignalUnknown()
	}
	status := locales.TrackInfoSignalUnverified()
	if converted || len(stages) > 1 || e.Volume != 1 {
		status = locales.TrackInfoSignalProcessed()
	} else if u.Format.BitPerfectVerified {
		status = locales.TrackInfoSignalVerified()
	}
	if e.Backend != "" {
		mode = e.Backend + " · " + mode
	}
	add(locales.TrackInfoSignalOutput(), mode, status)
	device := o.Name
	if device == "" {
		device = locales.TrackInfoDefaultDevice()
	}
	if u.UACVersion != "" {
		device += " · UAC " + u.UACVersion
	}
	add(locales.OutputDevice(), device)
	switch {
	case u.Format.Hardware.SampleRate > 0:
		add(locales.TrackInfoSignalHardware(), pcmLine(u.Format.Hardware))
	case u.Format.Negotiated.SampleRate > 0:
		add(locales.TrackInfoSignalNegotiated(), pcmLine(u.Format.Negotiated))
	case o.Rate > 0:
		add(locales.TrackInfoSignalSystem(), kilohertz(int(o.Rate)))
	default:
		add(locales.TrackInfoSignalHardware(), locales.TrackInfoSignalUnknown())
	}
	if rate := u.Format.Negotiated.SampleRate; rate > 0 && u.BufferFrames > 0 {
		add(locales.TrackInfoSignalBuffer(), fmt.Sprintf("%.1f ms", 1000*float64(u.BufferFrames)/float64(rate)), fmt.Sprintf("XRUN %d", u.XRuns))
	}
	return rows
}

func (s *shell) showFacts(t media.Track, info app.TrackInfo) {
	if rows := signalRows(info); len(rows) > 0 {
		k := &s.lk
		ui.Text(locales.TrackInfoSignalPath()).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.accent))
		s.infoRows(rows)
		// The path replaces the legacy Playing and Processing summaries.
		info.Playing = false
	}
	rows := trackFacts(t, info)
	if st := s.p.State(); st.Mix.At > 0 {
		if cur, ok := st.Current(); ok && cur.Track.ID == t.ID {
			rows = append(rows, infoRow{label: locales.AutomixTitle(), value: mixDescription(st.Mix)})
		}
	}
	s.infoRows(rows)
}
