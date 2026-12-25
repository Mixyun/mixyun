package main

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

var statsRanges = []struct {
	label func() string
	days  int
}{{locales.StatsThisWeek, 7}, {locales.StatsThisMonth, 30}, {locales.StatsAllTime, 0}}

func (s *shell) statsPage() {
	k := &s.lk
	labels := make([]string, len(statsRanges))
	for i, r := range statsRanges {
		labels[i] = r.label()
	}
	years := s.recapYears()
	if len(years) > 0 {
		labels = append(labels, recapLabel())
	}
	if s.statsRange >= len(labels) {
		s.statsRange = 0
	}
	s.pageScroll(func() {
		s.headTitle = locales.StatsTitle()
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Column().Style(style.Gap(16)).Padding(12, 0, 24).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.size(1.875)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(s.headTitle)).Style(style.FontSize(k.size(1.875)), style.FontWeight(650))
			for index := range labels {
				labels[index] = k.words(labels[index])
			}
			s.chips(labels, nil, &s.statsRange)
		})
		if len(years) > 0 && s.statsRange == len(statsRanges) {
			s.recapView(years)
			return
		}
		st := s.svc.Collection.Stats(statsRanges[s.statsRange].days)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.Plays == 0 {
			// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.StatsNothingCounted())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
			// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.StatsCountRule()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
			return
		}
		hours := st.Minutes / 60
		spent := locales.FormatMinutes(strconv.Itoa(st.Minutes))
		if hours > 0 {
			spent = locales.FormatHourMinutes(strconv.Itoa(hours), strconv.Itoa(st.Minutes%60))
		}
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(24), style.Wrap(true)).Margin(0, 0, 28).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, metric := range []struct{ label, value string }{
				{locales.StatsColPlays(), thousands(st.Plays)},
				{locales.StatsListeningTime(), spent},
			} {
				ui.Column().Style(style.Gap(4), style.Grow(1)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(k.sentence(metric.label)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
					// TODO(mygo 1.0): .FontSize(k.size(1.625)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(metric.value).Style(style.FontSize(k.size(1.625)), style.FontWeight(600), style.FontFeatures("tnum"))
				})
			}
		})
		s.dayChart(st.Daily)
		s.heatmap()
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(32), style.Wrap(true), style.Align(style.Start)).Margin(0, 0, 36).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0)).Children(func() {
				s.sectionTitle(locales.StatsTheMix())
				s.sourceBreakdown(st)
			})
			ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0)).Children(func() {
				s.sectionTitle(locales.StatsTopArtists())
				s.artistRanking(st.TopArtists)
			})
		})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(48), style.Wrap(true), style.Align(style.Start)).Margin(0, 0, 48).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0)).Children(func() {
				s.sectionTitle(locales.StatsByLanguage())
				s.labelBars(st.Languages)
			})
			ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0)).Children(func() {
				s.sectionTitle(locales.StatsByGenre())
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Text(locales.StatsGenreNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 12)
				s.labelBars(st.Genres)
			})
		})
		s.sectionTitle(locales.StatsTopTracks())
		tracks := make([]media.Track, len(st.TopTracks))
		for i, t := range st.TopTracks {
			tracks[i] = t.Track
		}
		s.trackList("top-tracks", tracks, trackListOptions{art: true, album: true})
	})
}

// niceCeil rounds a value up to a clean tick: 1, 2, 2.5 or 5 times a
// power of ten.
func niceCeil(v float64) float64 {
	if v <= 0 {
		return 0
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*p >= v {
			return m * p
		}
	}
	return 10 * p
}

// dayTip is the day of the chart whose minutes show above it: the one the
// pointer came on, or the arrow keys went to.
type dayTip struct {
	day            int
	shown, pointer bool
	// over is the column under the pointer, from 1, and focused whether
	// the chart had the focus, in the last frame; told asks to read the
	// day out, as the keys went to it.
	over          int
	focused, told bool
}

// dayLabel writes a date of the stats as "Tue 20 Oct".
func dayLabel(date string) string {
	t, err := time.ParseInLocation(time.DateOnly, date, time.Local)
	if err != nil {
		return date
	}
	return locales.FormatWeekdayDayMonth(weekdayName(t), strconv.Itoa(t.Day()), monthName(t))
}

// describeDay tells a day's minutes and plays.
func describeDay(d library.DayPlays) string {
	return locales.StatsDayTip(dayLabel(d.Date), strconv.Itoa(d.Minutes), d.Plays)
}

// dayChart draws the minutes listened each day as columns in the accent. A
// day's minutes and plays show above it as the pointer comes on it, or the
// arrow keys go to it while the chart has the focus; below, the days show
// as a table, newest first.
func (s *shell) dayChart(days []library.DayPlays) {
	c := ui.Current()
	k := &s.lk
	n := len(days)
	if n == 0 {
		return
	}
	tip := &s.statsDay
	tip.day = min(tip.day, n-1)
	peak, most := 0, 0
	for i, d := range days {
		if d.Minutes > most {
			peak, most = i, d.Minutes
		}
	}
	top := niceCeil(float64(most))
	peakLabel := locales.FormatMinutes(strconv.Itoa(most))
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	peakWidth, _ := c.MeasureText(0, ui.Span{Text: peakLabel, Style: style.FontSize(k.captionSize())})
	every := 1
	switch {
	case n > 31:
		every = 15
	case n > 7:
		every = 7
	}
	s.sectionTitle(locales.StatsDayByDay())
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(locales.StatsMinutesEachDay()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 12)
	// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.FormatMinutes(fmt.Sprintf("%.0f", top))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
	// The chart grows with a wide pane.
	// TODO(mygo 1.0): .Height(min(max(160, 0.12*s.paneWidth()), 320)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	plot := ui.Box().Style(style.Height(min(max(160, 0.12*s.paneWidth()), 320)), style.Width(style.Fill), style.BorderColor(k.border), style.BorderWidth(0, 0, 1, 0)).Margin(4, 0, 0).
		Label(locales.StatsMinutesLabel()).Description(locales.StatsArrowKeys()).Focusable().
		Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W / float32(n)
			for i, d := range days {
				h := float32(0)
				if top > 0 {
					h = float32(float64(d.Minutes)/top) * r.H
				}
				if h > 0 {
					fill := k.accent
					if tip.shown && i == tip.day {
						fill = k.accent.Mix(k.text, 0.28)
					}
					p.Fill(ui.Rect{X: r.X + float32(i)*w + max(1, w*0.15), Y: r.Y + r.H - h, W: max(1, w*0.7), H: h}, fill, 0)
				}
				if i == peak && d.Minutes > 0 {
					x := max(0, min(float32(i)*w+(w-peakWidth)/2, r.W-peakWidth))
					p.Text(r.X+x, r.Y+r.H-h-16, peakLabel, k.captionSize(), k.text)
				}
			}
		})
	// The chart's own shortcuts, which go before the window's arrows.
	for _, nav := range []struct {
		key  ui.Key
		step int
	}{{ui.KeyLeft, -1}, {ui.KeyRight, 1}, {ui.KeyHome, -n}, {ui.KeyEnd, n}} {
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
		if plot.Shortcut(0, nav.key) {
			if !tip.shown {
				tip.day = n - 1
			}
			tip.day, tip.shown, tip.pointer, tip.told = min(max(tip.day+nav.step, 0), n-1), true, false, true
		}
	}
	// A column of the plot for each day, which the pointer comes on and
	// the tip goes above.
	columns := make([]ui.Element, n)
	over := 0
	plot.Children(func() {
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Align(style.Stretch)).Children(func() {
			for i := range days {
				columns[i] = ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
				if columns[i].Hovered() {
					over = i + 1
				}
			}
		})
	})
	if over != tip.over {
		switch {
		case over > 0:
			tip.day, tip.shown, tip.pointer = over-1, true, true
		case tip.pointer:
			tip.shown, tip.pointer = false, false
		}
		tip.over = over
	}
	switch focused := plot.Focused(); {
	case focused && !tip.focused && !tip.shown:
		tip.day, tip.shown = n-1, true
	case !focused && tip.focused && !tip.pointer:
		tip.shown = false
	}
	tip.focused = plot.Focused()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tip.shown {
		told := describeDay(days[tip.day])
		if tip.told {
			c.Announce(told)
			tip.told = false
		}
		// The tip of a day at an end of the chart goes along it, not past.
		at, self := style.AnchorTop, style.AnchorBottom
		switch f := (float32(tip.day) + 0.5) / float32(n); {
		case f < 0.1:
			at, self = style.AnchorTopLeft, style.AnchorBottomLeft
		case f > 0.9:
			at, self = style.AnchorTopRight, style.AnchorBottomRight
		}
		ui.Overlay(func() {
			// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
			ui.Box().AttachTo(columns[tip.day], at, self).Style(style.Margin(6, 0, 6, 0), style.Padding(6, 10), style.Radius(k.radiusSm), style.Background(k.text), style.TextColor(k.bg)).PassThrough(true).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(told).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.NoWrap(true))
			})
		})
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Width(style.Fill)).Margin(4, 0, 12).Children(func() {
		for i, d := range days {
			label := ""
			switch {
			case i == n-1:
				label = locales.StatsToday()
			case (n-1-i)%every == 0:
				if t, err := time.ParseInLocation("2006-01-02", d.Date, time.Local); err == nil {
					if n <= 7 {
						label = weekdayName(t)
					} else {
						label = locales.FormatDayMonth(strconv.Itoa(t.Day()), monthName(t))
					}
				}
			}
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text := ui.Text(label).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.Grow(1), style.Basis(0), style.MinWidth(0), style.NoWrap(true))
			if i == n-1 {
				// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
				text.TextAlign(style.End)
			}
		}
	})
	// MyGo's Collapsible, built of its parts for pointerKeys to reach its
	// trigger: a click on it leaves Space to play or pause.
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.NoShrink(true)).Margin(0, 0, 48).Children(func() {
		t := &k.theme
		// TODO(mygo 1.0): ui.CollapsibleBase takes a signal in 1.0, not a pointer: keep s.statsTable in a *ui.Signal and pass it
		table := ui.CollapsibleBase(&s.statsTable)
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingStart(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingEnd(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingEnd(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(t.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		trigger := s.pointerKeys(table.Trigger).Style(style.AlignSelf(style.Start), style.Align(style.Center), style.Gap(t.Space(1)), style.Padding(t.Space(1), 0), style.PaddingStart(t.Space(0.5)), style.PaddingEnd(t.Space(2)), style.Radius(t.Radius))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if trigger.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			trigger.Background(t.SurfaceHover)
		}
		trigger.Children(func() {
			// TODO(mygo 1.0): .Progress is not in 1.0: see docs/ui/migration.md
			disclosure(90*table.Progress(), t.TextMuted)
			ui.Text(k.words(locales.StatsShowTable())).Style(style.SingleLine(true))
		})
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .PaddingStart is an attribute now: put s.PaddingStart(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		table.Panel(func() {
			columns := []ui.TableColumn{{Title: locales.StatsColDay()}, {Title: locales.StatsColMinutes(), Width: 110, Align: style.End}, {Title: locales.StatsColPlays(), Width: 90, Align: style.End}}
			// Ten rows show at once, under the header.
			row := k.theme.Space(8)
			// TODO(mygo 1.0): ui.Table takes the items and a key in 1.0, not a *ListState: ui.Table(items, key, columns, func(it T, col int) { … }); selection is .Select or .SelectMany
			// TODO(mygo 1.0): .Height(row*float32(min(n, 10)+1) + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Table(&s.statsRows, columns, n, func(i, col int) {
				d := days[n-1-i]
				switch col {
				case 0:
					ui.Text(dayLabel(d.Date)).Style(style.SingleLine(true))
				case 1:
					ui.Text(fmt.Sprint(d.Minutes)).Style(style.FontFeatures("tnum"))
				case 2:
					ui.Text(fmt.Sprint(d.Plays)).Style(style.FontFeatures("tnum"))
				}
			}).Style(style.Height(row*float32(min(n, 10)+1)+1), style.MaxWidth(520)).Margin(8, 0, 0)
		}).Padding(t.Space(1), 0).PaddingStart(t.Space(5.5)).Gap(t.Space(2))
	})
}

// disclosure draws the arrow of a disclosure as MyGo's Collapsible draws
// its own: pointing right, turned by deg degrees clockwise.
func disclosure(deg float32, ink style.Color) {
	ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy, d := r.X+r.W/2, r.Y+r.H/2, r.W/8
		sin, cos := math.Sincos(float64(deg) * math.Pi / 180)
		at := func(x, y float32) (float32, float32) {
			return cx + x*float32(cos) - y*float32(sin), cy + x*float32(sin) + y*float32(cos)
		}
		var path ui.Path
		path.MoveTo(at(-d, -2*d)).LineTo(at(d, 0)).LineTo(at(-d, 2*d))
		p.StrokePath(&path, 1.5, ink)
	})
}

func sourceCounts(stats library.Stats) []library.LabelPlays {
	rows := []library.LabelPlays{
		{Label: sourceName(media.SourceSpotify), Plays: stats.Spotify},
		{Label: sourceName(media.SourceYouTube), Plays: stats.YouTube},
		{Label: locales.SourcesFiles(), Plays: stats.Files},
		{Label: "Navidrome", Plays: stats.Navidrome},
	}
	other := stats.Plays
	for _, row := range rows {
		other -= row.Plays
	}
	if other > 0 {
		rows = append(rows, library.LabelPlays{Label: locales.StatsOtherLanguage(), Plays: other})
	}
	rows = slices.DeleteFunc(rows, func(row library.LabelPlays) bool { return row.Plays == 0 })
	slices.SortStableFunc(rows, func(left, right library.LabelPlays) int { return cmp.Compare(right.Plays, left.Plays) })
	return rows
}

func (s *shell) sourceBreakdown(stats library.Stats) {
	look := &s.lk
	ui.Column().Style(style.Gap(18), style.Padding(6, 0)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, row := range sourceCounts(stats) {
			share := float32(row.Plays) / float32(stats.Plays)
			ui.Column().Style(style.Gap(7)).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(look.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(row.Label).Style(style.FontSize(look.bodySize()), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					// TODO(mygo 1.0): .FontSize(look.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(look.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.RecapPlays(row.Plays)).Style(style.FontSize(look.smallSize()), style.TextColor(look.muted), style.NoShrink(true))
					// TODO(mygo 1.0): .FontSize(look.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%.1f%%", 100*share).Style(style.FontSize(look.bodySize()), style.FontFeatures("tnum"), style.NoShrink(true))
				})
				// TODO(mygo 1.0): .Background(look.surface3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(6), style.Radius(3), style.Background(look.surface3)).Draw(func(painter *ui.Painter, rect ui.Rect) {
					rect.W *= share
					painter.Fill(rect, look.accent, 3)
				})
			})
		}
	})
}

func (s *shell) artistRanking(artists []library.ArtistPlays) {
	look := &s.lk
	for index, artist := range artists {
		id := artist.Artist.ID
		name := artist.Artist.Name
		label := locales.StatsArtistPlays(name, artist.Plays)
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		button := s.buttonBase().Style(style.Width(style.Fill), style.Height(48), style.Gap(10), style.Padding(0, 6, 0, 6), style.Align(style.Center)).Label(label).Tooltip(label).Disabled(id == "")
		if id != "" {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			button.Cursor(style.CursorPointer)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if button.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				button.Background(look.surface2)
			}
			button.OnClick(func() {
				s.navigate(artistPath(id))
			})
		}
		button.Children(func() {
			// TODO(mygo 1.0): .FontSize(look.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(look.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(count(index+1)).Style(style.Width(20), style.FontSize(look.smallSize()), style.TextColor(look.muted), style.FontFeatures("tnum"))
			var art []media.Image
			if id != "" && s.inView(button) {
				if result := fetch(s, "artist:"+id, func(ctx context.Context) (media.Artist, error) { return s.svc.Catalog.Artist(ctx, id) }); result.done {
					art = result.value.Artwork
				}
			}
			if len(art) > 0 {
				s.cover("stat-artist-art-"+count(index), art, 34, true)
			} else {
				// TODO(mygo 1.0): .Background(look.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(34), style.Height(34), style.NoShrink(true), style.Radius(17), style.Background(look.surface2), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(look.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("user")).Style(style.FontSize(17), style.TextColor(look.muted))
				})
			}
			// TODO(mygo 1.0): .FontSize(look.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(name).Style(style.FontSize(look.bodySize()), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
			// TODO(mygo 1.0): .FontSize(look.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(look.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RecapPlays(artist.Plays)).Style(style.FontFeatures("tnum"), style.FontSize(look.smallSize()), style.TextColor(look.muted), style.NoShrink(true))
		})
	}
}

// labelBars shows the plays of each language or genre as bars in the
// accent, the most first; a language its tracks don't tell is "other".
func (s *shell) labelBars(rows []library.LabelPlays) {
	k := &s.lk
	if len(rows) == 0 {
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("—").Style(style.TextColor(k.muted))
		return
	}
	top := float32(rows[0].Plays)
	ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
		for _, r := range rows {
			label := cmp.Or(r.Label, locales.StatsOtherLanguage())
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Label(locales.StatsArtistPlays(label, r.Plays)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(k.smallSize()), style.Width(72), style.NoShrink(true), style.SingleLine(true))
				frac := float32(r.Plays) / top
				ui.Box().Style(style.Grow(1), style.Basis(0), style.Height(10)).Draw(func(p *ui.Painter, rect ui.Rect) {
					p.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: max(2, rect.W*frac), H: rect.H}, k.accent, 3)
				})
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strconv.Itoa(r.Plays)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(40), style.NoShrink(true))
			})
		}
	})
}

// heatmapWeeks is how many weeks the heatmap shows: a year, and this week.
const heatmapWeeks = 53

func heatLevel(plays, most int) int {
	if plays <= 0 {
		return 0
	}
	return min(4, 1+int(4*math.Log(float64(plays))/math.Log(float64(max(2, most)))))
}

func (s *shell) heatmap() {
	look := &s.lk
	today := time.Now()
	days := s.svc.Collection.Daily((heatmapWeeks-1)*7 + int(today.Weekday()) + 1)
	most := 0
	for _, day := range days {
		most = max(most, day.Plays)
	}
	palette := [5]style.Color{look.surface3}
	for level := 1; level <= 4; level++ {
		palette[level] = look.surface3.Mix(look.accent, float32(level)/4)
	}
	s.sectionTitle(locales.StatsHeatmap())
	// TODO(mygo 1.0): .FontSize(look.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(look.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(locales.StatsHeatmapNote()).Style(style.FontSize(look.smallSize()), style.TextColor(look.muted)).Margin(0, 0, 12)
	width := max(180, s.paneWidth()-2*look.gutter)
	weeks := heatmapWeeks
	if width < 540 {
		weeks = (heatmapWeeks + 1) / 2
	}
	pitch := min(18, width/float32(weeks))
	side := max(3, pitch-2)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.Gap(12)).Margin(0, 0, 32).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for start := 0; start < len(days); start += 7 * weeks {
			ui.Row().Children(func() {
				lastLabel := -weeks
				for week := 0; week < weeks && start+7*week < len(days); week++ {
					first := start + 7*week
					column := days[first:min(first+7, len(days))]
					// TODO(mygo 1.0): .Width(pitch) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(pitch), style.Gap(2)).Children(func() {
						// TODO(mygo 1.0): .Height(look.smallSize() + 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Height(look.smallSize() + 4)).Children(func() {
							for _, day := range column {
								if day.Date[8:] == "01" && float32(week-lastLabel)*pitch >= 32 && float32(weeks-week)*pitch >= 30 {
									date, _ := time.Parse(time.DateOnly, day.Date)
									// TODO(mygo 1.0): .FontSize(look.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(look.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(monthName(date)).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(36), style.SingleLine(true), style.FontSize(look.captionSize()), style.TextColor(look.muted))
									lastLabel = week
									break
								}
							}
						})
						for _, day := range column {
							// TODO(mygo 1.0): .Size(side) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(min(3, side/4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(palette[heatLevel(day.Plays, most)]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(side), style.Height(side), style.Radius(min(3, side/4)), style.Background(palette[heatLevel(day.Plays, most)])).Tooltip(describeDay(day))
						}
					})
				}
			})
		}
		ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(look.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(look.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.StatsLess()).Style(style.FontSize(look.captionSize()), style.TextColor(look.muted))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, ink := range palette {
				// TODO(mygo 1.0): .Background(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(10), style.Height(10), style.Radius(2), style.Background(ink))
			}
			// TODO(mygo 1.0): .FontSize(look.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(look.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.CollectionMore()).Style(style.FontSize(look.captionSize()), style.TextColor(look.muted))
		})
	})
}
