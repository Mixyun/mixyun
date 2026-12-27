package playbackui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// Clock writes a duration as 3:28 or 1:02:03, as the player bar shows
// positions.
func Clock(d time.Duration) string {
	if d <= 0 {
		return "0:00"
	}
	total := int(d / time.Second)
	h, m, sec := total/3600, total/60%60, total%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

// ClockLength writes a track length rounded up to the whole second, as
// YouTube Music lists lengths and the old bottom bar showed it.
func ClockLength(d time.Duration) string {
	return Clock((d.Truncate(time.Millisecond) + time.Second - time.Millisecond).Truncate(time.Second))
}

// ToggleLabel is the play/pause button's accessible label and tooltip for
// the model's current state. Call it in a binding, not in a view body, so
// it follows Playing, Loading and Waiting.
func ToggleLabel(m *Model) string {
	switch {
	case m.Waiting.Get() && m.Source.Get().WillPlay:
		return locales.PlayerPauseWaiting()
	case m.Waiting.Get():
		return locales.PlayerPlayWaiting()
	case m.Loading.Get():
		return locales.PlayerLoading()
	case m.Playing.Get():
		return locales.PlayerPause()
	}
	return locales.PlayerPlay()
}

// ToggleIcon is the icon name of the play/pause button. Read it in a
// binding alongside ToggleLabel.
func ToggleIcon(m *Model) string {
	if m.Waiting.Get() && m.Source.Get().WillPlay || m.Playing.Get() && !m.Loading.Get() && !m.Waiting.Get() {
		return "pause"
	}
	return "play"
}

// BarOptions are the hooks and optional icon set of the production playback
// bar components. Nil callbacks delegate to the real player through Model.
type BarOptions struct {
	// Icon returns the app's SVG for name, as play or pause. Nil shows the
	// state's text label instead.
	Icon func(name string) *ui.SVG
	// OnOpenTrack runs when the title is activated, if set.
	OnOpenTrack func(media.Track)
	OnToggle    func()
	OnPrevious  func()
	OnNext      func()
}

func (o BarOptions) toggle(m *Model) {
	if o.OnToggle != nil {
		o.OnToggle()
		return
	}
	m.Toggle()
}

func (o BarOptions) previous(m *Model) {
	if o.OnPrevious != nil {
		o.OnPrevious()
		return
	}
	m.Previous()
}

func (o BarOptions) next(m *Model) {
	if o.OnNext != nil {
		o.OnNext()
		return
	}
	m.Next()
}

// Title is the production bottom bar title text. It follows the current
// track metadata signal and falls back to locales.PlayerPickSomething when
// the queue has no current entry.
func Title(m *Model) ui.Element {
	return ui.Text(func() string {
		t := m.Track.Get()
		if !t.Present {
			return locales.PlayerPickSomething()
		}
		return t.Track.Title
	})
}

// Artists is the production bottom bar artist line. It follows Track and
// returns the track's joined artist names.
func Artists(m *Model) ui.Element {
	return ui.Text(func() string {
		t := m.Track.Get()
		if !t.Present {
			return ""
		}
		names := make([]string, len(t.Track.Artists))
		for i, a := range t.Track.Artists {
			names[i] = a.Name
		}
		return strings.Join(names, ", ")
	})
}

// Elapsed is the production elapsed-time text. Its binding reads only the
// Position signal, so progress ticks update this text and nothing else.
func Elapsed(m *Model) ui.Element {
	return ui.Text(func() string { return Clock(m.Position.Get()) })
}

// Length is the production duration text. It follows Duration, with the
// track's declared length as fallback until the stream reports one.
func Length(m *Model) ui.Element {
	return ui.Text(func() string {
		d := m.Duration.Get()
		if d <= 0 {
			if t := m.Track.Get(); t.Present {
				d = time.Duration(t.Track.DurationMs) * time.Millisecond
			}
		}
		return ClockLength(d)
	})
}

// ToggleButton is the production play/pause control. Clicking it, or
// pressing Enter or Space while focused, runs the real player's Toggle
// (through Model or BarOptions.OnToggle). Its label, icon and disabled
// state are bound to the playback signals.
func ToggleButton(m *Model, o BarOptions) ui.Element {
	label := func() string { return ToggleLabel(m) }
	b := ui.ButtonBase().Key("playback-toggle").Label(label).Tooltip(label).
		Disabled(func() bool {
			if m.Loading.Get() {
				return true
			}
			cur := m.Current.Get()
			if cur.Present {
				return false
			}
			return len(m.Queue.Get().Items) == 0
		}).
		Style(
			s.Width(44), s.Height(44), s.Radius(22),
			s.Background(s.Palette.Text), s.TextColor(s.Palette.Background),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.Accent)),
		)
	b.OnClick(func() { o.toggle(m) })
	if o.Icon != nil {
		b.Children(func() {
			ui.Icon(func() *ui.SVG { return o.Icon(ToggleIcon(m)) }).Style(s.FontSize(22), s.TextColor(s.Palette.Background))
		})
	} else {
		b.Children(func() {
			ui.Text(func() string { return ToggleLabel(m) }).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
		})
	}
	return b
}

// PreviousButton and NextButton are the production previous/next controls
// around the toggle. They run the real player's Previous and Next.
func PreviousButton(m *Model, o BarOptions) ui.Element {
	b := ui.ButtonBase().Key("playback-previous").Label(locales.PlayerPrevious()).Tooltip(locales.PlayerPrevious()).
		Style(s.Width(38), s.Height(38), s.Radius(19), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.Surface))).OnClick(func() { o.previous(m) })
	if o.Icon != nil {
		b.Children(func() { ui.Icon(o.Icon("previous")).Style(s.FontSize(18), s.TextColor(s.Palette.Text)) })
	} else {
		b.Children(func() { ui.Text(locales.PlayerPrevious()).Style(s.FontSize(12), s.TextColor(s.Palette.Text)) })
	}
	return b
}

func NextButton(m *Model, o BarOptions) ui.Element {
	b := ui.ButtonBase().Key("playback-next").Label(locales.PlayerNext()).Tooltip(locales.PlayerNext()).
		Style(s.Width(38), s.Height(38), s.Radius(19), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.Surface))).OnClick(func() { o.next(m) })
	if o.Icon != nil {
		b.Children(func() { ui.Icon(o.Icon("next")).Style(s.FontSize(18), s.TextColor(s.Palette.Text)) })
	} else {
		b.Children(func() { ui.Text(locales.PlayerNext()).Style(s.FontSize(12), s.TextColor(s.Palette.Text)) })
	}
	return b
}

// PlaybackBar composes the production title, transport and time components
// in one bar. The app's playerBar embeds the same exported parts with the
// look's own styling; this composition is used by the native tester and by
// lightweight windows.
func PlaybackBar(m *Model, o BarOptions) ui.Element {
	return ui.Row().Key("playback-bar").Style(s.Gap(12), s.Align(s.Center), s.Padding(10, 12)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			title := Title(m).Style(s.FontSize(14), s.SingleLine(true), s.MinWidth(0))
			if o.OnOpenTrack != nil {
				title = title.OnClick(func() {
					if t, ok := m.CurrentTrack(); ok {
						o.OnOpenTrack(t)
					}
				})
			}
			title.Tooltip(func() string {
				if t := m.Track.Get(); t.Present {
					return t.Track.Title
				}
				return ""
			})
			Artists(m).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				Elapsed(m).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum"), s.SingleLine(true))
				ui.Text("/").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				Length(m).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum"), s.SingleLine(true))
			})
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			PreviousButton(m, o)
			ToggleButton(m, o)
			NextButton(m, o)
		})
	})
}
