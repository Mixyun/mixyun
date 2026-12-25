package main

// The now playing page tells, under the credits, what the track playing's
// audio is, as "FLAC · 24-bit · 96 kHz · 2304 kbit/s", from its Track
// info; clicked, it opens the Track info.

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// nowQualityView is the track the line tells of, when it started telling,
// and when it last asked.
type nowQualityView struct {
	id           string
	playback     playbackIdentity
	since, asked time.Time
	// Refit only when the text, typeface or column changes.
	full, fitted, font string
	width, size        float32
}

// nowQualityLine shows the quality of t, the track playing, once known.
func (s *shell) nowQualityLine(t media.Track) {
	k := &s.lk
	line := s.currentQuality(t)
	if line == "" {
		return
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := s.buttonBase().Style(style.Width(style.Fill), style.Justify(style.Start), style.MinWidth(0), style.Cursor(style.CursorPointer)).Tooltip(line).Label(locales.TrackInfoTitle())
	b.OnClick(func() {
		s.showTrackInfo(t)
	})
	width := b.LayoutBounds().W
	v := &s.nowQuality
	if v.full != line || v.width != width || v.font != k.body || v.size != k.smallSize() {
		v.full, v.width, v.font, v.size = line, width, k.body, k.smallSize()
		v.fitted = fitQualityLine(line, width, v.font, v.size)
	}
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(v.fitted).Style(style.SingleLine(true), style.MinWidth(0), style.FontSize(k.smallSize()), style.TextColor(k.muted))
	})
}

// Keep each value with its unit. The full line remains in the tooltip.
func fitQualityLine(line string, available float32, font string, size float32) string {
	c := ui.Current()
	for available > 0 {
		last := strings.LastIndex(line, " · ")
		if last < 0 {
			break
		}
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		width, _ := c.MeasureText(0, ui.Span{Text: line, Style: style.Of(style.Font(font), style.FontSize(size))})
		if width+2 <= available {
			break
		}
		line = line[:last]
	}
	return line
}

func (s *shell) currentQuality(t media.Track) string {
	c := ui.Current()
	v := &s.nowQuality
	now := s.playingSource(t)
	key := "now-quality:" + t.ID
	at := c.Now()
	if playback := s.playbackOf(t); v.id != t.ID || v.playback != playback {
		s.forget(key)
		*v = nowQualityView{id: t.ID, playback: playback, since: at, asked: at}
	}
	l := fetch(s, key, func(ctx context.Context) (app.TrackInfo, error) { return trackInfoOf(s, ctx, t, now) })
	// As the dialog: the engine opens the track a moment after it's asked.
	if l.done && l.err == nil && (l.value.Playing != (now != nil) || waitsForEngine(l.value, now)) &&
		at.Sub(v.asked) >= time.Second && at.Sub(v.since) < trackInfoWait {
		v.asked = at
		s.refetch(key)
	}
	if !l.done || l.err != nil || l.value.Playing != (now != nil) {
		return ""
	}
	return qualityLine(l.value)
}

// qualityLine is info's codec, bit depth, sample rate and bitrate, those
// it knows, joined by " · ": "" for a track Spotify plays, whose audio
// MixMusic doesn't see.
func qualityLine(info app.TrackInfo) string {
	if info.Plays == app.PlaysSpotify || info.Plays == app.PlaysConnect {
		return ""
	}
	f, ok := formatOf(info)
	st := info.Stream
	var parts []string
	switch {
	case ok && f.Codec != "":
		parts = append(parts, f.Codec)
	case st != nil && st.Codec != "":
		parts = append(parts, st.Codec)
	}
	if ok && f.BitDepth > 0 {
		parts = append(parts, locales.TrackInfoBitDepth(f.BitDepth))
	}
	if ok && f.SampleRate > 0 {
		parts = append(parts, kilohertz(f.SampleRate))
	}
	switch file := info.File; {
	case st != nil && st.Bitrate > 0:
		parts = append(parts, locales.TrackInfoBitrateValue(int(st.Bitrate+0.5)))
	case file != nil && file.Bitrate() > 0:
		parts = append(parts, locales.TrackInfoBitrateValue(int(file.Bitrate()+0.5)))
	}
	return strings.Join(parts, " · ")
}
