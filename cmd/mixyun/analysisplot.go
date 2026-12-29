package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/locales"
)

// The current page of the overview at 1x, 2x or 4x time magnification.
type timeView struct{ zoom, page int }

type analysisChart struct {
	view                  timeView
	spectrum, wave, scale *ui.Bitmap
}

func (s *shell) analysisPlot(r *inspection, v timeView) {
	a, k := r.data, &s.lk
	start := len(a.Columns) * v.page / v.zoom
	end := len(a.Columns) * (v.page + 1) / v.zoom
	if r.chart.view != v {
		r.chart = drawAnalysis(a, v, start, end, s.pixelsOf())
	}
	chart := r.chart
	label := func(text string) {
		ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
	}
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text(locales.AudioInspectorSpectrum()).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())))
			ui.Row().Style(style.Gap(6)).Children(func() {
				label("−100")
				ui.Image(chart.scale).Fit(ui.FillBox).Style(style.Width(68), style.Height(9), style.Radius(3))
				label("0 dBFS")
			})
			if len(a.Columns) >= 8 {
				ui.Row().Style(style.Gap(5)).Children(func() {
					control := func(key, text, hint string, disabled bool, next timeView) {
						s.dialogButton(key, text, false).Tooltip(hint).Label(hint).Style(style.Height(32), style.Padding(0, 10), style.Disabled(style.Opacity(0.4))).Disabled(disabled).OnClick(func() { r.view.Set(next) })
					}
					if v.zoom > 1 {
						control("analysis-previous", "‹", locales.AudioInspectorPrevious(), v.page == 0, timeView{v.zoom, v.page - 1})
					}
					z := v.zoom * 2
					if z > 4 {
						z = 1
					}
					control("analysis-zoom", fmt.Sprintf("%d×", v.zoom), locales.AudioInspectorZoom(), false, timeView{z, v.page * z / v.zoom})
					if v.zoom > 1 {
						control("analysis-next", "›", locales.AudioInspectorNext(), v.page+1 == v.zoom, timeView{v.zoom, v.page + 1})
					}
				})
			}
		})
		const axis = 72
		ui.Row().Style(style.Height(206), style.Gap(6)).Children(func() {
			ui.Column().Style(style.Width(axis), style.Height(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.End)).Children(func() {
				for i := 4; i >= 0; i-- {
					if i == 0 {
						label("0 Hz")
					} else {
						label(fmt.Sprintf("%.1f kHz", float64(a.Format.SampleRate)*float64(i)/8000))
					}
				}
			})
			ui.Image(chart.spectrum).Fit(ui.FillBox).Key("analysis-spectrum").Label(locales.AudioInspectorSpectrum()).Style(style.Grow(1), style.Width(0), style.Height(style.Fill), style.Radius(6))
		})
		ui.Row().Style(style.Height(float32(32*a.Format.Channels)), style.Gap(6)).Children(func() {
			ui.Column().Style(style.Width(axis), style.Height(style.Fill), style.Justify(style.SpaceAround), style.Align(style.End)).Children(func() {
				for i := range a.Format.Channels {
					ch := fmt.Sprint(i + 1)
					if a.Format.Channels == 2 {
						ch = []string{"L", "R"}[i]
					}
					label(ch)
				}
			})
			ui.Image(chart.wave).Fit(ui.FillBox).Key("analysis-wave").Label(locales.AudioInspectorWave()).Style(style.Grow(1), style.Width(0), style.Height(style.Fill), style.Radius(6))
		})
		ui.Row().Style(style.Margin(0, 0, 0, axis+6), style.Justify(style.SpaceBetween)).Children(func() {
			lo, hi := int64(start)*a.FramesPerColumn, min(a.Frames, int64(end)*a.FramesPerColumn)
			for _, frame := range []int64{lo, lo + (hi-lo)/2, hi} {
				at := float64(frame) / float64(a.Format.SampleRate)
				if a.Format.Duration < 10*time.Second {
					label(fmt.Sprintf("%.2f s", at))
				} else {
					label(clock(time.Duration(at * float64(time.Second)).Round(time.Second)))
				}
			}
		})
	})
}

// Keep all time columns and frequency bands in the analysis. Rasterize
// only the pixels the dialog can show, taking peaks within each pixel
// so a narrow line or transient survives. Zoom redraws from the source.
func drawAnalysis(a *audio.FileAnalysis, v timeView, start, end int, pixels float32) analysisChart {
	cols := a.Columns[start:end]
	size := func(dip, limit int) int { return min(limit, int(math.Ceil(float64(dip)*float64(max(1, pixels))))) }
	width := size(720, len(cols))
	h := size(206, audio.SpectrumBands)
	lane := size(32, 64)
	heat := image.NewRGBA(image.Rect(0, 0, width, h))
	wave := image.NewRGBA(image.Rect(0, 0, width, lane*a.Format.Channels))
	scale := image.NewRGBA(image.Rect(0, 0, 256, 1))
	stops := []color.RGBA{{11, 12, 28, 255}, {39, 26, 94, 255}, {92, 46, 166, 255}, {193, 54, 133, 255}, {250, 115, 73, 255}, {255, 217, 112, 255}, {255, 255, 224, 255}}
	for i := range 256 {
		t := i * (len(stops) - 1)
		j := min(len(stops)-2, t/255)
		blend := func(a, b byte) byte { return byte(int(a) + (int(b)-int(a))*(t-255*j)/255) }
		p, q := stops[j], stops[j+1]
		scale.SetRGBA(i, 0, color.RGBA{blend(p.R, q.R), blend(p.G, q.G), blend(p.B, q.B), 255})
	}
	for x := range width {
		group := cols[x*len(cols)/width : (x+1)*len(cols)/width]
		c := group[0]
		for i := 1; i < len(group); i++ {
			c.Merge(&group[i])
		}
		for y := range h {
			var peak byte
			for _, level := range c.Spectrum[y*audio.SpectrumBands/h : (y+1)*audio.SpectrumBands/h] {
				peak = max(peak, level)
			}
			heat.SetRGBA(x, h-1-y, scale.RGBAAt(int(peak), 0))
		}
		for ch, w := range c.Wave[:a.Format.Channels] {
			ink := color.RGBA{108, 212, 209, 255}
			if ch%2 == 1 {
				ink = color.RGBA{158, 160, 255, 255}
			}
			level := func(v float32) int { return int(float32(lane-1)*(1-min(1, max(-1, v)))/2 + 0.5) }
			top, bottom := level(w.Max), level(w.Min)
			for y := range lane {
				pixel := stops[0]
				if y == lane/2 {
					pixel = stops[1]
				}
				if y >= top && y <= bottom {
					pixel = ink
				}
				wave.SetRGBA(x, lane*ch+y, pixel)
			}
		}
	}
	return analysisChart{v, ui.NewBitmap(heat), ui.NewBitmap(wave), ui.NewBitmap(scale)}
}
