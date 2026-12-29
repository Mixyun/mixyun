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
	initial := s.statsRange
	if initial >= len(labels) {
		initial = 0
	}
	if len(years) == 0 && initial >= len(statsRanges) {
		initial = 0
	}
	s.statsRange = initial
	rangeSig := ui.NewSignal(initial)
	ui.Watch(rangeSig.Get, func(v, _ int) { s.statsRange = v })
	s.pageScroll(func() {
		if s.phone.on {
			s.pageHeader(locales.StatsTitle(), labels, rangeSig)
		} else {
			s.headTitle = locales.StatsTitle()
			ui.Column().Style(style.Gap(16), style.Padding(12, 0, 24, 0)).Children(func() {
				ui.Text(k.words(s.headTitle)).Style(style.FontSize(k.size(1.875)), style.FontWeight(650))
				for i := range labels {
					labels[i] = k.words(labels[i])
				}
				s.statsTabs(labels, rangeSig)
			})
		}
		ui.DynamicOn(rangeSig.Get, func(index int) {
			if len(years) > 0 && index == len(statsRanges) {
				s.recapView(years)
				return
			}
			if index < 0 || index >= len(statsRanges) {
				return
			}
			s.statsBody(statsRanges[index].days)
		})
	})
}

// statsTabs switches the stats' ranges, and the recap when years have one.
func (s *shell) statsTabs(labels []string, selected *ui.Signal[int]) {
	k := &s.lk
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		for i, p := range labels {
			i, p := i, p
			attrs := []style.Attr{
				style.Height(32), style.Padding(0, 16, 0, 16), style.Gap(6), style.Radius(k.round(32)),
				style.Cursor(style.CursorPointer), style.TextColor(k.text),
				style.Hover(style.Background(k.surface2.Mix(k.text, 0.08))),
				style.Pressed(style.Background(k.surface3)),
			}
			b := s.buttonBase().Key("stats-tab-" + p).Style(attrs...).Label(p)
			b.Style(style.Dynamic(func() style.Attr {
				if selected.Get() == i {
					return style.Background(k.selected)
				}
				return style.Background(k.surface2)
			}))
			b.OnClick(func() { selected.Set(i) })
			s.pressMotion(b, 0.95)
			b.Children(func() {
				t := ui.Text(k.sentence(p)).Style(style.FontSize(k.smallSize()), style.SingleLine(true))
				k.labelWeight(t)
				t.Style(style.Dynamic(func() style.Attr {
					if selected.Get() == i {
						return style.TextColor(k.selectedText)
					}
					return style.TextColor(k.text)
				}))
			})
		}
	})
}

func (s *shell) statsBody(days int) {
	k := &s.lk
	st := s.svc.Collection.Stats(days)
	if st.Plays == 0 {
		s.taste = nil
		if s.phone.on {
			s.sectionTitle(k.words(locales.StatsNothingCounted()))
			s.emptyLine(locales.StatsCountRule())
			return
		}
		ui.Text(k.words(locales.StatsNothingCounted())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
		ui.Text(locales.StatsCountRule()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		return
	}
	hours := st.Minutes / 60
	spent := locales.FormatMinutes(strconv.Itoa(st.Minutes))
	if hours > 0 {
		spent = locales.FormatHourMinutes(strconv.Itoa(hours), strconv.Itoa(st.Minutes%60))
	}
	ui.Row().Style(style.Gap(24), style.Wrap(true), style.Margin(0, 0, 28)).Children(func() {
		for _, metric := range []struct{ label, value string }{
			{locales.StatsColPlays(), thousands(st.Plays)},
			{locales.StatsListeningTime(), spent},
		} {
			metric := metric
			ui.Column().Style(style.Gap(4), style.Grow(1)).Children(func() {
				ui.Text(k.sentence(metric.label)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				ui.Text(metric.value).Style(style.FontSize(k.size(1.625)), style.FontWeight(600), style.FontFeatures("tnum"))
			})
		}
	})
	s.dayChart(st.Daily)
	s.heatmap()
	ui.Row().Style(style.Gap(32), style.Wrap(true), style.Align(style.Start), style.Margin(0, 0, 36)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0)).Children(func() {
			s.sectionTitle(locales.StatsTheMix())
			s.sourceBreakdown(st)
		})
		ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0)).Children(func() {
			s.sectionTitle(locales.StatsTopArtists())
			s.artistRanking(st.TopArtists)
		})
	})
	s.statsTaste(library.TasteRange{Days: days})
	ui.Row().Style(style.Gap(48), style.Wrap(true), style.Align(style.Start), style.Margin(0, 0, 48)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0)).Children(func() {
			s.sectionTitle(locales.StatsByLanguage())
			s.labelBars(st.Languages)
		})
		ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0)).Children(func() {
			s.sectionTitle(locales.StatsByGenre())
			ui.Text(locales.StatsGenreNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 12))
			s.labelBars(st.Genres)
		})
	})
	s.sectionTitle(locales.StatsTopTracks())
	tracks := make([]media.Track, len(st.TopTracks))
	for i, t := range st.TopTracks {
		tracks[i] = t.Track
	}
	s.trackList("top-tracks", tracks, trackListOptions{art: true, album: true})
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

// dayTip is the day of the chart whose minutes show above it.
type dayTip struct {
	day            int
	shown, pointer bool
	over           int
	focused, told  bool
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
	initialDay := min(max(s.statsDay.day, 0), n-1)
	tipDay := ui.NewSignal(initialDay)
	shown := ui.NewSignal(false)
	pointer := ui.NewSignal(false)
	peak, most := 0, 0
	for i, d := range days {
		if d.Minutes > most {
			peak, most = i, d.Minutes
		}
	}
	top := niceCeil(float64(most))
	peakLabel := locales.FormatMinutes(strconv.Itoa(most))
	peakStyle := style.Of(style.FontSize(k.captionSize()))
	peakWidth := ui.ShapeText(peakLabel, peakStyle, 0).Width
	every := 1
	switch {
	case n > 31:
		every = 15
	case n > 7:
		every = 7
	}
	s.sectionTitle(locales.StatsDayByDay())
	ui.Text(locales.StatsMinutesEachDay()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 12))
	ui.Text(locales.FormatMinutes(fmt.Sprintf("%.0f", top))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
	plot := ui.Box().Style(
		style.Height(min(max(160, 0.12*s.paneWidth()), 320)), style.Width(style.Fill),
		style.BorderColor(k.border), style.BorderWidth(0, 0, 1, 0), style.Margin(4, 0, 0, 0),
	).Label(locales.StatsMinutesLabel()).Description(locales.StatsArrowKeys()).Focusable().
		Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W / float32(n)
			day := tipDay.Peek()
			for i, d := range days {
				h := float32(0)
				if top > 0 {
					h = float32(float64(d.Minutes)/top) * r.H
				}
				if h > 0 {
					fill := k.accent
					if shown.Peek() && i == day {
						fill = k.accent.Mix(k.text, 0.28)
					}
					p.Fill(ui.Rect{X: r.X + float32(i)*w + max(1, w*0.15), Y: r.Y + r.H - h, W: max(1, w*0.7), H: h}, fill, 0)
				}
				if i == peak && d.Minutes > 0 {
					x := max(0, min(float32(i)*w+(w-peakWidth)/2, r.W-peakWidth))
					l := p.ShapeText(peakLabel, peakStyle, 0)
					p.Text(l, r.X+x, r.Y+r.H-h-16, k.text)
				}
			}
		})
	setDay := func(day int, announce bool) {
		if day < 0 || day >= n {
			return
		}
		if tipDay.Peek() != day || !shown.Peek() {
			tipDay.Set(day)
			shown.Set(true)
		}
		if pointer.Peek() {
			pointer.Set(false)
		}
		if announce {
			c.Announce(describeDay(days[day]))
		}
	}
	plot.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 {
			return false
		}
		cur := tipDay.Peek()
		if !shown.Peek() {
			cur = n - 1
		}
		next := cur
		switch ev.Key {
		case ui.KeyLeft:
			next = cur - 1
		case ui.KeyRight:
			next = cur + 1
		case ui.KeyHome:
			next = 0
		case ui.KeyEnd:
			next = n - 1
		default:
			return false
		}
		setDay(min(max(next, 0), n-1), true)
		return true
	})
	plot.OnFocus(func(focused bool) {
		if focused && !shown.Peek() {
			setDay(n-1, false)
		} else if !focused && !pointer.Peek() {
			shown.Set(false)
		}
	})
	// A column of the plot for each day, which the pointer comes on and
	// the tip goes above.
	columns := make([]ui.Element, n)
	plot.Children(func() {
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Align(style.Stretch)).Children(func() {
			for i := range days {
				i := i
				col := ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
				col.OnHover(func(in bool) {
					switch {
					case in && (tipDay.Peek() != i || !pointer.Peek()):
						pointer.Set(true)
						tipDay.Set(i)
						shown.Set(true)
					case !in && pointer.Peek() && tipDay.Peek() == i:
						pointer.Set(false)
						shown.Set(false)
					}
				})
				columns[i] = col
			}
		})
	})
	ui.Effect(func() {
		tipDay.Get()
		shown.Get()
		plot.Repaint()
	})
	ui.Show(shown, func() {
		ui.DynamicOn(tipDay.Get, func(day int) {
			if day < 0 || day >= n {
				return
			}
			at := ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: 6}
			switch f := (float32(day) + 0.5) / float32(n); {
			case f < 0.1:
				at.Align = style.Start
			case f > 0.9:
				at.Align = style.End
			}
			ui.AttachTo(columns[day], at, func(panel ui.Element) {
				panel.Style(style.Margin(6, 0, 6, 0), style.Padding(6, 10), style.Radius(k.radiusSm), style.Background(k.text), style.TextColor(k.bg)).
					PassThrough(true).Children(func() {
					ui.Text(describeDay(days[day])).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.NoWrap(true))
				})
			})
		})
	})
	ui.Row().Style(style.Width(style.Fill), style.Margin(4, 0, 12)).Children(func() {
		for i, d := range days {
			i, d := i, d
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
			attrs := []style.Attr{style.FontSize(k.captionSize()), style.TextColor(k.muted), style.Grow(1), style.Basis(0), style.MinWidth(0), style.NoWrap(true)}
			if i == n-1 {
				attrs = append(attrs, style.TextAlign(style.End))
			}
			ui.Text(label).Style(attrs...)
		}
	})
	// MyGo's Collapsible, built of its parts for pointerKeys to reach its
	// trigger: a click on it leaves Space to play or pause.
	tableSig := ui.NewSignal(s.statsTable)
	ui.Watch(tableSig.Get, func(v, _ bool) { s.statsTable = v })
	ui.Column().Style(style.NoShrink(true), style.Margin(0, 0, 48)).Children(func() {
		t := &k.theme
		table := ui.CollapsibleBase(tableSig)
		trigger := s.pointerKeys(table.Trigger).Style(
			style.AlignSelf(style.Start), style.Align(style.Center), style.Gap(t.Space(1)),
			style.Padding(t.Space(1), 0), style.PaddingStart(t.Space(0.5)), style.PaddingEnd(t.Space(2)),
			style.Radius(t.Radius), style.Hover(style.Background(t.SurfaceHover)),
		).Label(k.words(locales.StatsShowTable()))
		trigger.Children(func() {
			ui.Icon(func() *ui.SVG {
				if tableSig.Get() {
					return icon("chevronDown")
				}
				return icon("chevronRight")
			}).Style(style.FontSize(16), style.TextColor(t.TextMuted))
			ui.Text(k.words(locales.StatsShowTable())).Style(style.SingleLine(true))
		})
		table.Panel(func(panel ui.Element) {
			panel.Style(style.Gap(t.Space(2)), style.Padding(t.Space(1), 0), style.PaddingStart(t.Space(5.5)))
			columns := []ui.TableColumn{{Title: locales.StatsColDay()}, {Title: locales.StatsColMinutes(), Width: 110, Align: style.End}, {Title: locales.StatsColPlays(), Width: 90, Align: style.End}}
			// Ten rows show at once, under the header.
			row := k.theme.Space(8)
			rows := slices.Clone(days)
			slices.Reverse(rows)
			tb := ui.Table(rows, func(d library.DayPlays) string { return d.Date }, columns, func(d library.DayPlays, col int) {
				switch col {
				case 0:
					ui.Text(dayLabel(d.Date)).Style(style.SingleLine(true))
				case 1:
					ui.Text(fmt.Sprint(d.Minutes)).Style(style.FontFeatures("tnum"))
				case 2:
					ui.Text(fmt.Sprint(d.Plays)).Style(style.FontFeatures("tnum"))
				}
			})
			tb.Style(style.Height(row*float32(min(n, 10)+1)+1), style.MaxWidth(520), style.Margin(8, 0, 0, 0))
		})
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
		for _, row := range sourceCounts(stats) {
			row := row
			share := float32(row.Plays) / float32(stats.Plays)
			ui.Column().Style(style.Gap(7)).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Text(row.Label).Style(style.FontSize(look.bodySize()), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					ui.Text(locales.RecapPlays(row.Plays)).Style(style.FontSize(look.smallSize()), style.TextColor(look.muted), style.NoShrink(true))
					ui.Textf("%.1f%%", 100*share).Style(style.FontSize(look.bodySize()), style.FontFeatures("tnum"), style.NoShrink(true))
				})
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
		index, artist := index, artist
		id := artist.Artist.ID
		name := artist.Artist.Name
		label := locales.StatsArtistPlays(name, artist.Plays)
		button := s.buttonBase().Style(
			style.Width(style.Fill), style.Height(48), style.Gap(10), style.Padding(0, 6, 0, 6),
			style.Align(style.Center),
		).Label(label).Tooltip(label).Disabled(id == "")
		if id != "" {
			button.Style(style.Cursor(style.CursorPointer), style.Hover(style.Background(look.surface2)))
			button.OnClick(func() {
				s.navigate(artistPath(id))
			})
		}
		button.Children(func() {
			ui.Text(count(index+1)).Style(style.Width(20), style.FontSize(look.smallSize()), style.TextColor(look.muted), style.FontFeatures("tnum"))
			ui.Dynamic(func() {
				var art []media.Image
				if id != "" && button.InView(ui.InViewOptions{}).Get() {
					if result := fetch(s, "artist:"+id, func(ctx context.Context) (media.Artist, error) { return s.svc.Catalog.Artist(ctx, id) }); result.ready() {
						art = result.value.Artwork
					}
				}
				if len(art) > 0 {
					s.cover("stat-artist-art-"+count(index), art, 34, true)
				} else {
					ui.Box().Style(style.Width(34), style.Height(34), style.NoShrink(true), style.Radius(17), style.Background(look.surface2), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(icon("user")).Style(style.FontSize(17), style.TextColor(look.muted))
					})
				}
			})
			ui.Text(name).Style(style.FontSize(look.bodySize()), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
			ui.Text(locales.RecapPlays(artist.Plays)).Style(style.FontFeatures("tnum"), style.FontSize(look.smallSize()), style.TextColor(look.muted), style.NoShrink(true))
		})
	}
}

// labelBars shows the plays of each language or genre as bars in the
// accent, the most first; a language its tracks don't tell is "other".
func (s *shell) labelBars(rows []library.LabelPlays) {
	k := &s.lk
	if len(rows) == 0 {
		ui.Text("—").Style(style.TextColor(k.muted))
		return
	}
	top := float32(rows[0].Plays)
	ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
		for _, r := range rows {
			r := r
			label := cmp.Or(r.Label, locales.StatsOtherLanguage())
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Label(locales.StatsArtistPlays(label, r.Plays)).Children(func() {
				ui.Text(label).Style(style.FontSize(k.smallSize()), style.Width(72), style.NoShrink(true), style.SingleLine(true))
				frac := float32(r.Plays) / top
				ui.Box().Style(style.Grow(1), style.Basis(0), style.Height(10)).Draw(func(p *ui.Painter, rect ui.Rect) {
					p.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: max(2, rect.W*frac), H: rect.H}, k.accent, 3)
				})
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
	ui.Text(locales.StatsHeatmapNote()).Style(style.FontSize(look.smallSize()), style.TextColor(look.muted), style.Margin(0, 0, 12))
	width := max(180, s.paneWidth()-2*look.gutter)
	weeks := heatmapWeeks
	if width < 540 {
		weeks = (heatmapWeeks + 1) / 2
	}
	pitch := min(18, width/float32(weeks))
	side := max(3, pitch-2)
	ui.Column().Style(style.Gap(12), style.Margin(0, 0, 32)).Children(func() {
		for start := 0; start < len(days); start += 7 * weeks {
			start := start
			ui.Row().Children(func() {
				lastLabel := -weeks
				for week := 0; week < weeks && start+7*week < len(days); week++ {
					week := week
					first := start + 7*week
					column := days[first:min(first+7, len(days))]
					ui.Column().Style(style.Width(pitch), style.Gap(2)).Children(func() {
						ui.Box().Style(style.Height(look.smallSize() + 4)).Children(func() {
							for _, day := range column {
								if day.Date[8:] == "01" && float32(week-lastLabel)*pitch >= 32 && float32(weeks-week)*pitch >= 30 {
									date, _ := time.Parse(time.DateOnly, day.Date)
									ui.Text(monthName(date)).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(36), style.SingleLine(true), style.FontSize(look.captionSize()), style.TextColor(look.muted))
									lastLabel = week
									break
								}
							}
						})
						for _, day := range column {
							day := day
							ui.Box().Style(style.Width(side), style.Height(side), style.Radius(min(3, side/4)), style.Background(palette[heatLevel(day.Plays, most)])).Tooltip(describeDay(day))
						}
					})
				}
			})
		}
		ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			ui.Text(locales.StatsLess()).Style(style.FontSize(look.captionSize()), style.TextColor(look.muted))
			for _, ink := range palette {
				ui.Box().Style(style.Width(10), style.Height(10), style.Radius(2), style.Background(ink))
			}
			ui.Text(locales.CollectionMore()).Style(style.FontSize(look.captionSize()), style.TextColor(look.muted))
		})
	})
}
