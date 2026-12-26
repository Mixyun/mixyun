package main

// Lyrics timing (#610). In the lyrics source dialog, the song's own timing
// moves its lyrics earlier or later: Earlier and Later by lyricsStep a
// press, or a second with Shift, and a field that shows it in words, as
// "0.35 s earlier", and takes it typed in milliseconds. It is kept for the
// lyrics of their source alone (internal/app's lyricsoffset.go). Settings ›
// Lyrics › Lyrics has Lyrics timing, which moves every song's, for an
// output that sounds late. Every view of the line sung now takes the
// lyrics' time from lyricsAt, and the words lit from lyricsShift: the
// lines and their words keep their own times, which key the romanization
// and the translation.

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lyricsStep is how far Earlier and Later move the lyrics a press, and
// the slider of Settings a step.
const lyricsStep = settings.LyricsOffsetStep * time.Millisecond

// maxTiming is how far a timing moves lyrics at most, either way.
const maxTiming = settings.MaxLyricsOffset * time.Millisecond

// currentTrack is the track of the current queue entry, from this window's
// playback signals when it has them. Read in a binding it follows them.
func (s *shell) currentTrack() (media.Track, bool) {
	if s.playback != nil {
		t := s.playback.Track.Get()
		return t.Track, t.Present
	}
	if cur, ok := s.st.Current(); ok {
		return cur.Track, true
	}
	cur, ok := s.p.State().Current()
	return cur.Track, ok
}

// playbackSpeed is the speed the current track plays at, 1 without one.
func (s *shell) playbackSpeed() float64 {
	speed := float64(1)
	if s.playback != nil {
		speed = s.playback.Source.Get().Speed
	} else if s.st.Speed != 0 {
		speed = s.st.Speed
	} else {
		speed = s.p.State().Speed
	}
	if speed <= 0 {
		return 1
	}
	return speed
}

// playbackPosition is the song's position, from this window's playback
// signals when it has them.
func (s *shell) playbackPosition() time.Duration {
	if s.playback != nil {
		return s.playback.Position.Get()
	}
	if s.st.Position != 0 || s.p == nil {
		return s.st.Position
	}
	return s.p.State().Position
}

// linkButton is a small accent link, keyed, which runs onClick.
func (s *shell) linkButton(key, label string, onClick func()) ui.Element {
	return s.linkOf(s.lk.sentence(label), "").Key(key).Style(style.FontSize(s.lk.smallSize())).OnClick(onClick)
}

// lyricsShift is how far the lyrics ly of the track t show moved from the
// song's time, earlier above 0: the timing the listener gave the track's
// lyrics of their source, and Settings' timing of every song, which, as a
// delay of the output, grows with the speed, as lyricsLead does.
func (s *shell) lyricsShift(t media.Track, ly lyrics.Lyrics) time.Duration {
	shift := s.svc.Catalog.LyricsOffset(t, ly)
	// Reading the speed subscribes the lyric rows to source changes.
	// Keep their word clocks alive when there is no output delay to scale.
	if s.set.LyricsOffset != 0 {
		shift += time.Duration(float64(ms(s.set.LyricsOffset)) * s.playbackSpeed())
	}
	return shift
}

// lyricsAt is the time of the lyrics ly of the track t that the line sung
// now lights at: the player's position, lyricsLead ahead, moved by
// lyricsShift.
func (s *shell) lyricsAt(t media.Track, ly lyrics.Lyrics) time.Duration {
	return s.playbackPosition() + lyricsLead(s.playbackSpeed()) + s.lyricsShift(t, ly)
}

// activeLyric returns the last line lit at pos, or -1 during the intro.
func activeLyric(lines []lyrics.Line, pos time.Duration) int {
	for i, line := range lines {
		if ms(line.TimeMs) > pos {
			return i - 1
		}
	}
	return len(lines) - 1
}

// stepLyric follows the displayed line, including its timing adjustment.
// Only use lyrics already loaded for the current song.
func (s *shell) stepLyric(dir int) {
	cur, ok := s.currentTrack()
	if !ok || s.set.LyricsPlain || cur.IsEpisode() {
		return
	}
	if s.playback != nil {
		if s.playback.Loading.Peek() || s.playback.Source.Peek().Live {
			return
		}
	} else if s.st.Loading || s.st.Live {
		return
	}
	if !s.stageOpenSignal().Peek() && s.router.Path() != "/now-playing" {
		return
	}
	l, _ := s.loads["lyrics:"+cur.ID].(*loaded[lyrics.Lyrics])
	if l == nil || !l.done || l.err != nil || !l.value.Synced || l.value.Instrumental {
		return
	}
	lines := l.value.Lines
	active := activeLyric(lines, s.lyricsAt(cur, l.value))
	for i := active + dir; i >= 0 && i < len(lines); i += dir {
		if (active >= 0 && lines[i].TimeMs == lines[active].TimeMs) || strings.TrimSpace(lines[i].Text) == "" {
			continue
		}
		s.seekLine(lines[i], s.lyricsShift(cur, l.value))
		return
	}
}

// seekLine plays the song from a line of lyrics moved by shift: from its
// time less shift, never before the track's start, so that it is the line
// sung then.
func (s *shell) seekLine(line lyrics.Line, shift time.Duration) {
	s.p.Seek(max(ms(line.TimeMs)-shift, 0))
}

// songTiming is the timing of the synced lyrics ly of the track playing,
// above them, while they show synced: Earlier, the timing, Later, and
// reset while it isn't 0. The arrows and the words between them say what
// it is, with no label, so that it goes on one line with the other
// choices on the now playing page, which leaves the lyrics their room.
func (s *shell) songTiming(ly lyrics.Lyrics, where string) {
	cur, ok := s.currentTrack()
	if !ok || !ly.Synced || s.set.LyricsPlain {
		return
	}
	s.songTimingOf(cur, ly, where)
}

func (s *shell) songTimingOf(t media.Track, ly lyrics.Lyrics, where string) {
	if !ly.Synced {
		return
	}
	d := ui.NewSignal(s.svc.Catalog.LyricsOffset(t, ly))
	if s.lyricsTimingRev != nil {
		ui.Watch(s.lyricsTimingRev.Get, func(_, _ uint64) {
			if v := s.svc.Catalog.LyricsOffset(t, ly); v != d.Peek() {
				d.Set(v)
			}
		})
	}
	set := func(v time.Duration) {
		s.svc.Catalog.SetLyricsOffset(t, ly, v)
		d.Set(s.svc.Catalog.LyricsOffset(t, ly))
	}
	// Reset goes under the rest where there's no room beside it.
	ui.Row().Style(style.GapX(4), style.GapY(8), style.Wrap(true), style.Align(style.Center), style.MinWidth(0)).Children(func() {
		s.timingStep("lyrics-earlier-"+where, "back", locales.LyricsTimingEarlier(), locales.LyricsTimingEarlierTip(), d, 1, set)
		s.timingField("lyrics-timing-"+where, locales.LyricsTimingField(), d, set).Style(style.Width(100), style.FontSize(s.lk.smallSize()))
		s.timingStep("lyrics-later-"+where, "forward", locales.LyricsTimingLater(), locales.LyricsTimingLaterTip(), d, -1, set)
		ui.Show(func() bool { return d.Get() != 0 }, func() {
			s.linkButton("lyrics-timing-reset-"+where, locales.LyricsTimingReset(), func() { set(0) })
		})
	})
}

// timingStep is a button that moves the timing d of lyrics by lyricsStep,
// or a second with Shift, earlier (dir 1) or later (-1), as far as
// maxTiming, and set takes: its icon, its name, and its tip.
func (s *shell) timingStep(key, icon, name, tip string, d *ui.Signal[time.Duration], dir int, set func(time.Duration)) {
	end := time.Duration(dir) * maxTiming
	b := s.untippedIconButton(key, icon, name, false, 18).Tooltip(tip).Disabled(func() bool { return d.Get() == end })
	b.Style(style.Disabled(style.Opacity(0.4)))
	b.OnClick(func() {
		step := lyricsStep
		if ui.Current().Modifiers()&ui.Shift != 0 {
			step = time.Second
		}
		cur := d.Peek()
		if dir > 0 {
			set(min(cur+step, end))
		} else {
			set(max(cur-step, end))
		}
	})
}

// timingField is the timing d of lyrics as a text input named label, as
// wide as its caller sets: in words while it hasn't the focus, as "0.35 s
// earlier", and in milliseconds while it has, earlier above 0 and later
// below. What is typed, set takes as Enter is pressed or the focus
// leaves, within maxTiming either way, as it is: nothing rounds it to a
// step.
func (s *shell) timingField(key, label string, d *ui.Signal[time.Duration], set func(time.Duration)) *ui.TextInputElement {
	k := &s.lk
	f := s.drafts[key]
	if f == nil {
		f = &draft{text: k.sentence(timingWords(d.Peek()))}
		s.drafts[key] = f
	}
	text := ui.NewSignal(k.sentence(timingWords(d.Peek())))
	focused := ui.NewSignal(false)
	wordsOf := func(v time.Duration) string { return k.sentence(timingWords(v)) }
	commit := func() time.Duration {
		cur := d.Peek()
		if v, ok := parseTiming(text.Peek()); ok {
			if v != cur {
				set(v)
				d.Set(v)
				cur = v
			}
		}
		return cur
	}
	in := ui.TextInput(text)
	in.Key(key).Label(label).Tooltip(locales.LyricsTimingFieldTip())
	in.OnFocus(func(on bool) {
		focused.Set(on)
		f.focused = on
		if on {
			cur := d.Peek()
			size := strconv.Itoa(int(cur / time.Millisecond))
			text.Set(size)
			f.text = size
		} else {
			cur := commit()
			words := wordsOf(cur)
			text.Set(words)
			f.text = words
		}
	})
	in.OnSubmit(func() {
		cur := commit()
		if focused.Peek() {
			size := strconv.Itoa(int(cur / time.Millisecond))
			text.Set(size)
			f.text = size
		} else {
			words := wordsOf(cur)
			text.Set(words)
			f.text = words
		}
	})
	ui.Watch(d.Get, func(v, _ time.Duration) {
		if !focused.Peek() {
			words := wordsOf(v)
			text.Set(words)
			f.text = words
		}
	})
	ui.Watch(text.Get, func(v, _ string) { f.text = v })
	return in
}

// parseTiming reads a timing typed in milliseconds, as "350", "-1200" or
// "+80 ms": ok false for text that isn't one. One past maxTiming either
// way stops there.
func parseTiming(text string) (time.Duration, bool) {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "ms"))
	text = strings.ReplaceAll(strings.ReplaceAll(text, "−", "-"), ",", ".")
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || v != v {
		return 0, false
	}
	n := settings.CleanLyricsOffset(int(math.Round(max(min(v, 1e9), -1e9))))
	return ms(n), true
}

// timingWords says how far a timing moves lyrics: "0.35 s earlier", "1 s
// later", or "as timed" for none.
func timingWords(d time.Duration) string {
	if d == 0 {
		return locales.LyricsTimingNone()
	}
	n := float64(d.Abs()) / float64(time.Second)
	sec := i18n.FormatNumber(i18n.Locale(), n, i18n.NumberOptions{MaxFractionDigits: 3})
	if d > 0 {
		return locales.LyricsTimingEarlierBy(sec)
	}
	return locales.LyricsTimingLaterBy(sec)
}

func init() { addSettings(lyricsRows, 27, (*shell).lyricsTimingRow) }

// lyricsTimingRow moves the synced lyrics of every song earlier or later:
// a slider of lyricsStep steps, settings.LyricsOffsetSlider either way,
// earlier at its start and later at its end, as time goes, and the timing
// as a field, which takes one typed as far as maxTiming. The slider keeps
// a timing past its ends where it is, and reset shows while it isn't 0.
func (s *shell) lyricsTimingRow() {
	s.row(locales.LyricsTimingTitle(), locales.LyricsTimingDescription(), func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			edge := float64(settings.LyricsOffsetSlider)
			d := ui.NewSignal(ms(s.set.LyricsOffset))
			set := func(v time.Duration) {
				s.set.LyricsOffset = int(v / time.Millisecond)
				s.save()
				d.Set(ms(s.set.LyricsOffset))
			}
			clamped := func(v time.Duration) float64 {
				return min(max(-float64(v/time.Millisecond), -edge), edge)
			}
			x := ui.NewSignal(clamped(d.Peek()))
			// Before the slider, which stays where it is as it comes.
			ui.Show(func() bool { return d.Get() != 0 }, func() {
				s.linkButton("lyrics-offset-reset", locales.LyricsTimingReset(), func() {
					set(0)
					x.Set(0)
				})
			})
			slider := ui.StepSlider(x, -edge, edge, settings.LyricsOffsetStep).Key("lyrics-offset").Style(style.Width(200)).
				Label(locales.LyricsTimingEvery()).Value(func() string { return timingWords(d.Get()) })
			ui.Watch(x.Get, func(v, _ float64) {
				if v == clamped(d.Peek()) {
					return
				}
				want := ms(-int(v))
				if want != d.Peek() {
					set(want)
				}
			})
			ui.Watch(d.Get, func(v, _ time.Duration) {
				want := clamped(v)
				if x.Peek() != want {
					x.Set(want)
				}
			})
			_ = slider
			s.timingField("lyrics-offset-ms", locales.LyricsTimingEveryField(), d, set).Style(style.Width(132))
		})
	}, "offset", "sync", "delay", "latency", "bluetooth", "headphones", "earlier", "later")
}
