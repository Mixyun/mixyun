package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/locales"
)

// One scan per window, only on request. Closing or replacing it drops the
// charts and cancels the decoder without touching playback or the queue.
type audioInspector struct {
	open    *ui.Signal[bool]
	request *ui.Signal[*inspection]
	cancel  context.CancelFunc
}

type inspection struct {
	track    media.Track
	playback playbackIdentity
	info     app.TrackInfo
	data     *audio.FileAnalysis
	failed   bool
	view     *ui.Signal[timeView]
	chart    analysisChart
}

func (v *audioInspector) stop() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	if v.request != nil {
		v.request.Set(nil)
	}
}

// analyseStreamAudio reads the full audio of a track that isn't held as a
// complete local file; tests replace it.
var analyseStreamAudio = func(s *shell, ctx context.Context, t media.Track, now *player.Source, info app.TrackInfo) (*audio.FileAnalysis, error) {
	return s.svc.Player.AnalyseTrackAudio(ctx, t, now, info)
}

func (s *shell) inspectAudio(t media.Track) {
	v := &s.inspector
	v.init()
	v.stop()
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	now := s.playingSource(t)
	loading := &inspection{track: t, playback: s.playbackOf(t)}
	get := trackInfoOf
	v.request.Set(loading)
	v.open.Set(true)
	go func() {
		info, err := get(s, ctx, t, now)
		var data *audio.FileAnalysis
		if err == nil && ctx.Err() == nil {
			if info.File != nil {
				data, err = scanTrackFile(ctx, t, info.File)
			} else {
				data, err = analyseStreamAudio(s, ctx, t, now, info)
				if errors.Is(err, app.ErrAnalysisUnavailable) {
					err = nil
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
		s.postUI(func() {
			if ctx.Err() != nil || !v.open.Peek() || v.request.Peek() != loading {
				return
			}
			result := &inspection{track: t, playback: loading.playback, info: info, data: data, failed: err != nil, view: ui.NewSignal(timeView{zoom: 1})}
			v.request.Set(result)
		})
	}()
}

func scanTrackFile(ctx context.Context, t media.Track, file *app.TrackFile) (*audio.FileAnalysis, error) {
	f, err := store.OpenShared(file.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	_, start, end, _ := localfiles.CuePartOf(t.ID)
	return audio.AnalyseFile(ctx, f, start, end)
}

func (v *audioInspector) init() {
	if v.open == nil {
		v.open = ui.NewSignal(false)
		v.request = ui.NewSignal[*inspection](nil)
	}
}

func (s *shell) audioInspectorDialog() {
	v := &s.inspector
	v.init()
	ui.Watch(v.open.Get, func(on, _ bool) {
		if !on {
			v.stop()
		}
	})
	s.dialog(v.open, dialogOptions{key: "audio-inspector", title: locales.AudioInspectorTitle(), width: 820}, func() {
		ui.DynamicOn(v.request.Get, func(r *inspection) {
			if r != nil {
				s.inspectionBody(r)
			}
		})
	}, func() {
		ui.Show(func() bool { r := v.request.Get(); return r != nil && r.view != nil && r.data == nil }, func() {
			s.dialogButton("analysis-retry", locales.AudioInspectorRetry(), false).OnClick(func() {
				if r := v.request.Peek(); r != nil {
					s.inspectAudio(r.track)
				}
			})
		})
		s.dialogButton("analysis-close", locales.TrackInfoClose(), true).AutoFocus().OnClick(func() { v.open.Set(false) })
	})
}

func (s *shell) inspectionBody(r *inspection) {
	k := &s.lk
	note := func(text string) { ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)) }
	ui.Column().Style(style.Gap(4)).Children(func() {
		ui.Text(r.track.Title).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))).Selectable()
		if r.view == nil {
			return
		}
		if a := r.data; a != nil {
			var file app.TrackFile
			kind := locales.AudioInspectorStream()
			if r.info.File != nil {
				file = *r.info.File
				kind = fileLabel(file.Kind)
				if _, _, _, cue := localfiles.CuePartOf(r.track.ID); cue {
					file.Size = 0
				}
			}
			file.Format = a.Format
			line := qualityLine(app.TrackInfo{File: &file, Stream: r.info.Stream})
			note(strings.Join([]string{kind, line, channelsName(a.Format.Channels)}, " · "))
		} else if line := qualityLine(r.info); line != "" {
			note(line)
		}
	})
	switch {
	case r.view == nil:
		note(locales.AudioInspectorAnalyzing())
		return
	case r.failed:
		ui.Text(locales.AudioInspectorFailed()).Style(style.TextColor(k.danger))
		return
	case r.data == nil:
		note(locales.AudioInspectorNoFile())
		s.liveOutput(r)
		return
	}
	a := r.data
	ui.DynamicOn(r.view.Get, func(view timeView) { s.analysisPlot(r, view) })
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		metric := func(name, value string) {
			ui.Column().Style(style.Grow(1), style.MinWidth(120), style.Gap(3), style.Padding(10, 12), style.Radius(8), style.Background(k.surface2)).Children(func() {
				note(name)
				ui.Text(value).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.FontWeight(style.Weight(k.leadWeight()))).Selectable()
			})
		}
		if a.HasLoudness {
			metric(locales.AudioInspectorLoudness(), fmt.Sprintf("%.1f LUFS", a.IntegratedLUFS))
		}
		metric(locales.AudioInspectorPeak(), sampleDB(a.PeakDB))
		metric("RMS", sampleDB(a.RMSDB))
		if !math.IsInf(a.RMSDB, -1) {
			metric(locales.AudioInspectorCrest(), fmt.Sprintf("%.1f dB", a.PeakDB-a.RMSDB))
		}
		if a.HasCorrelation {
			correlation := fmt.Sprintf("%+.2f", a.Correlation)
			if math.Abs(a.Correlation) < 0.005 {
				correlation = "0.00"
			}
			metric(locales.AudioInspectorCorrelation(), correlation)
		}
	})
	ui.Column().Style(style.Gap(5)).Children(func() {
		cutoff := locales.AudioInspectorNoCutoff()
		if a.CutoffHz > 0 {
			cutoff = fmt.Sprintf("≈ %.1f kHz", float64(a.CutoffHz)/1000)
		}
		ui.Text(locales.AudioInspectorCutoff() + " · " + cutoff).Style(style.FontSize(k.bodySize())).Selectable()
		if a.LowByteZero {
			note(locales.AudioInspectorLowByte())
		}
		note(locales.AudioInspectorCaution())
	})
}

func sampleDB(db float64) string {
	if math.IsInf(db, -1) {
		return "−∞ dBFS"
	}
	return fmt.Sprintf("%.1f dBFS", db)
}

// This tap is post-effects and mono. Do not feed it into the file meter
// or keep displaying it after a source/queue change.
func (s *shell) liveOutput(r *inspection) {
	m := s.playback
	if m == nil || r.info.Engine == nil || !r.info.Engine.Ready || r.info.Engine.Rate <= 0 {
		return
	}
	id := r.playback
	if id.source == nil || id.remote {
		return
	}
	k := &s.lk
	ui.Show(func() bool {
		m.Current.Get()
		m.Source.Get()
		m.Track.Get()
		return m.Playing.Get() && !m.Volume.Get().Remote && !m.Buffering.Get() && !m.Waiting.Get() && s.playbackOf(r.track) == id
	}, func() {
		ui.Text(locales.AudioInspectorLive()).Style(style.FontSize(k.bodySize()))
		ink := k.accent
		ui.Box().Key("analysis-live").Style(style.Width(style.Fill), style.Height(148), style.Background(k.surface2)).Draw(func(p *ui.Painter, b ui.Rect) {
			var input audio.Analysis
			if !s.svc.Player.ReadAnalysis(&input) {
				return
			}
			w := b.W / float32(len(input.Decibels))
			for i, db := range input.Decibels {
				h := b.H * min(1, max(0, (db+100)/100))
				if h > 0 {
					p.Fill(ui.Rect{X: b.X + float32(i)*w, Y: b.Y + b.H - h, W: max(1, w-1), H: h}, ink, 0)
				}
			}
			p.RepaintAfter(time.Second / 24)
		})
		ui.Row().Style(style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text("0 Hz")
			ui.Text(kilohertz(r.info.Engine.Rate / 2))
		})
		ui.Text(locales.AudioInspectorLiveNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	})
}
