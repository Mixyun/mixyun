package main

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

var statsRanges = []struct {
	label func() string
	days  int
}{{locales.StatsThisWeek, 7}, {locales.StatsThisMonth, 30}, {locales.StatsAllTime, 0}}

func (s *shell) statsPage(c *ui.Context) {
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
	s.pageScroll(c, func() {
		if s.phone.on {
			s.pageHeader(c, locales.StatsTitle(), labels, &s.statsRange)
		} else {
			s.headTitle = locales.StatsTitle()
			ui.Column(c).Gap(16).Padding(12, 0, 24).Children(func() {
				ui.Text(c, k.words(s.headTitle)).FontSize(k.size(1.875)).FontWeight(650)
				for index := range labels {
					labels[index] = k.words(labels[index])
				}
				s.chips(c, labels, nil, &s.statsRange)
			})
		}
		if len(years) > 0 && s.statsRange == len(statsRanges) {
			s.recapView(c, years)
			return
		}
		st := s.svc.Collection.Stats(statsRanges[s.statsRange].days)
		if st.Plays == 0 {
			if s.phone.on {
				s.sectionTitle(c, k.words(locales.StatsNothingCounted()))
				s.emptyLine(c, locales.StatsCountRule())
				return
			}
			ui.Text(c, k.words(locales.StatsNothingCounted())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
			ui.Text(c, locales.StatsCountRule()).FontSize(k.subtitleSize()).FontWeight(k.leadWeight())
			return
		}
		hours := st.Minutes / 60
		spent := locales.FormatMinutes(strconv.Itoa(st.Minutes))
		if hours > 0 {
			spent = locales.FormatHourMinutes(strconv.Itoa(hours), strconv.Itoa(st.Minutes%60))
		}
		ui.Row(c).Gap(24).Wrap().Margin(0, 0, 28).Children(func() {
			for _, metric := range []struct{ label, value string }{
				{locales.StatsColPlays(), thousands(st.Plays)},
				{locales.StatsListeningTime(), spent},
			} {
				ui.Column(c).Gap(4).Grow(1).Children(func() {
					ui.Text(c, k.sentence(metric.label)).FontSize(k.smallSize()).TextColor(k.muted)
					ui.Text(c, metric.value).FontSize(k.size(1.625)).FontWeight(600).FontFeatures("tnum")
				})
			}
		})
		s.dayChart(c, st.Daily)
		s.heatmap(c)
		ui.Row(c).Gap(32).Wrap().AlignItems(ui.Start).Margin(0, 0, 36).Children(func() {
			ui.Column(c).Grow(1).Basis(300).MinWidth(0).Children(func() {
				s.sectionTitle(c, locales.StatsTheMix())
				s.sourceBreakdown(c, st)
			})
			ui.Column(c).Grow(1).Basis(300).MinWidth(0).Children(func() {
				s.sectionTitle(c, locales.StatsTopArtists())
				s.artistRanking(c, st.TopArtists)
			})
		})
		ui.Row(c).Gap(48).Wrap().AlignItems(ui.Start).Margin(0, 0, 48).Children(func() {
			ui.Column(c).Grow(1).Basis(300).MinWidth(0).Children(func() {
				s.sectionTitle(c, locales.StatsByLanguage())
				s.labelBars(c, st.Languages)
			})
			ui.Column(c).Grow(1).Basis(300).MinWidth(0).Children(func() {
				s.sectionTitle(c, locales.StatsByGenre())
				ui.Text(c, locales.StatsGenreNote()).FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 12)
				s.labelBars(c, st.Genres)
			})
		})
		s.sectionTitle(c, locales.StatsTopTracks())
		tracks := make([]media.Track, len(st.TopTracks))
		for i, t := range st.TopTracks {
			tracks[i] = t.Track
		}
		s.trackList(c, "top-tracks", tracks, trackListOptions{art: true, album: true})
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
func (s *shell) dayChart(c *ui.Context, days []library.DayPlays) {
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
	peakWidth, _ := c.MeasureText(0, ui.Span{Text: peakLabel, Size: k.captionSize()})
	every := 1
	switch {
	case n > 31:
		every = 15
	case n > 7:
		every = 7
	}
	s.sectionTitle(c, locales.StatsDayByDay())
	ui.Text(c, locales.StatsMinutesEachDay()).FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 12)
	ui.Text(c, locales.FormatMinutes(fmt.Sprintf("%.0f", top))).FontSize(k.captionSize()).TextColor(k.muted).FontFeatures("tnum")
	// The chart grows with a wide pane.
	plot := ui.Box(c).Height(min(max(160, 0.12*s.paneWidth(c)), 320)).FillWidth().Margin(4, 0, 0).BorderWidth(0, 0, 1, 0).BorderColor(k.border).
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
		ui.Row(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).AlignItems(ui.Stretch).Children(func() {
			for i := range days {
				columns[i] = ui.Box(c).Grow(1).Basis(0).MinWidth(0)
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
	if tip.shown {
		told := describeDay(days[tip.day])
		if tip.told {
			c.Announce(told)
			tip.told = false
		}
		// The tip of a day at an end of the chart goes along it, not past.
		at, self := ui.AnchorTop, ui.AnchorBottom
		switch f := (float32(tip.day) + 0.5) / float32(n); {
		case f < 0.1:
			at, self = ui.AnchorTopLeft, ui.AnchorBottomLeft
		case f > 0.9:
			at, self = ui.AnchorTopRight, ui.AnchorBottomRight
		}
		ui.Overlay(c, func() {
			ui.Box(c).AttachTo(columns[tip.day], at, self).MarginY(6).Padding(6, 10).Radius(k.radiusSm).
				Background(k.text).TextColor(k.bg).PassThrough().Children(func() {
				ui.Text(c, told).FontSize(k.smallSize()).FontFeatures("tnum").NoWrap()
			})
		})
	}
	ui.Row(c).FillWidth().Margin(4, 0, 12).Children(func() {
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
			text := ui.Text(c, label).FontSize(k.captionSize()).TextColor(k.muted).Grow(1).Basis(0).MinWidth(0).NoWrap()
			if i == n-1 {
				text.TextAlign(ui.End)
			}
		}
	})
	// MyGo's Collapsible, built of its parts for pointerKeys to reach its
	// trigger: a click on it leaves Space to play or pause.
	ui.Column(c).Shrink(0).Margin(0, 0, 48).Children(func() {
		t := &k.theme
		table := ui.CollapsibleBase(c, &s.statsTable)
		trigger := s.pointerKeys(table.Trigger).AlignSelf(ui.Start).AlignItems(ui.Center).Gap(t.Space(1)).
			Padding(t.Space(1), 0).PaddingStart(t.Space(0.5)).PaddingEnd(t.Space(2)).Radius(t.Radius)
		if trigger.Hovered() {
			trigger.Background(t.SurfaceHover)
		}
		trigger.Children(func() {
			disclosure(c, 90*table.Progress(), t.TextMuted)
			ui.Text(c, k.words(locales.StatsShowTable())).SingleLine()
		})
		table.Panel(func() {
			columns := []ui.TableColumn{{Title: locales.StatsColDay()}, {Title: locales.StatsColMinutes(), Width: 110, Align: ui.End}, {Title: locales.StatsColPlays(), Width: 90, Align: ui.End}}
			// Ten rows show at once, under the header.
			row := k.theme.Space(8)
			ui.Table(c, &s.statsRows, columns, n, func(i, col int) {
				d := days[n-1-i]
				switch col {
				case 0:
					ui.Text(c, dayLabel(d.Date)).SingleLine()
				case 1:
					ui.Text(c, fmt.Sprint(d.Minutes)).FontFeatures("tnum")
				case 2:
					ui.Text(c, fmt.Sprint(d.Plays)).FontFeatures("tnum")
				}
			}).Height(row*float32(min(n, 10)+1)+1).MaxWidth(520).Margin(8, 0, 0)
		}).Padding(t.Space(1), 0).PaddingStart(t.Space(5.5)).Gap(t.Space(2))
	})
}

// disclosure draws the arrow of a disclosure as MyGo's Collapsible draws
// its own: pointing right, turned by deg degrees clockwise.
func disclosure(c *ui.Context, deg float32, ink ui.Color) {
	ui.Box(c).Size(16, 16).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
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

func (s *shell) sourceBreakdown(c *ui.Context, stats library.Stats) {
	look := &s.lk
	ui.Column(c).Gap(18).Padding(6, 0).Children(func() {
		for _, row := range sourceCounts(stats) {
			share := float32(row.Plays) / float32(stats.Plays)
			ui.Column(c).Gap(7).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, row.Label).FontSize(look.bodySize()).Grow(1).MinWidth(0).SingleLine()
					ui.Text(c, locales.RecapPlays(row.Plays)).FontSize(look.smallSize()).TextColor(look.muted).Shrink(0)
					ui.Text(c, fmt.Sprintf("%.1f%%", 100*share)).FontSize(look.bodySize()).FontFeatures("tnum").Shrink(0)
				})
				ui.Box(c).FillWidth().Height(6).Radius(3).Background(look.surface3).Draw(func(painter *ui.Painter, rect ui.Rect) {
					rect.W *= share
					painter.Fill(rect, look.accent, 3)
				})
			})
		}
	})
}

func (s *shell) artistRanking(c *ui.Context, artists []library.ArtistPlays) {
	look := &s.lk
	for index, artist := range artists {
		id := artist.Artist.ID
		name := artist.Artist.Name
		label := locales.StatsArtistPlays(name, artist.Plays)
		button := s.buttonBase(c.Key("stat-artist-" + count(index))).FillWidth().Height(48).Gap(10).PaddingX(6).
			Label(label).Tooltip(label).Disabled(id == "").AlignItems(ui.Center)
		if id != "" {
			button.Cursor(ui.CursorPointer)
			if button.Hovered() {
				button.Background(look.surface2)
			}
			if button.Clicked() {
				s.navigate(artistPath(id))
			}
		}
		button.Children(func() {
			ui.Text(c, count(index+1)).Width(20).FontSize(look.smallSize()).TextColor(look.muted).FontFeatures("tnum")
			var art []media.Image
			if id != "" && s.inView(c, button) {
				if result := fetch(s, "artist:"+id, func(ctx context.Context) (media.Artist, error) { return s.svc.Catalog.Artist(ctx, id) }); result.done {
					art = result.value.Artwork
				}
			}
			if len(art) > 0 {
				s.cover(c, "stat-artist-art-"+count(index), art, 34, true)
			} else {
				ui.Box(c).Size(34, 34).Shrink(0).Radius(17).Background(look.surface2).Center().Children(func() {
					ui.Icon(c, icon("user")).FontSize(17).TextColor(look.muted)
				})
			}
			ui.Text(c, name).FontSize(look.bodySize()).Grow(1).MinWidth(0).SingleLine()
			ui.Text(c, locales.RecapPlays(artist.Plays)).FontFeatures("tnum").FontSize(look.smallSize()).TextColor(look.muted).Shrink(0)
		})
	}
}

// labelBars shows the plays of each language or genre as bars in the
// accent, the most first; a language its tracks don't tell is "other".
func (s *shell) labelBars(c *ui.Context, rows []library.LabelPlays) {
	k := &s.lk
	if len(rows) == 0 {
		ui.Text(c, "—").TextColor(k.muted)
		return
	}
	top := float32(rows[0].Plays)
	ui.Column(c).Gap(8).FillWidth().Children(func() {
		for _, r := range rows {
			label := cmp.Or(r.Label, locales.StatsOtherLanguage())
			ui.Row(c).Gap(12).AlignItems(ui.Center).Label(locales.StatsArtistPlays(label, r.Plays)).Children(func() {
				ui.Text(c, label).FontSize(k.smallSize()).Width(72).Shrink(0).SingleLine()
				frac := float32(r.Plays) / top
				ui.Box(c).Grow(1).Basis(0).Height(10).Draw(func(p *ui.Painter, rect ui.Rect) {
					p.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: max(2, rect.W*frac), H: rect.H}, k.accent, 3)
				})
				ui.Text(c, strconv.Itoa(r.Plays)).FontSize(k.smallSize()).TextColor(k.muted).FontFeatures("tnum").Width(40).Shrink(0)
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

func (s *shell) heatmap(c *ui.Context) {
	look := &s.lk
	today := time.Now()
	days := s.svc.Collection.Daily((heatmapWeeks-1)*7 + int(today.Weekday()) + 1)
	most := 0
	for _, day := range days {
		most = max(most, day.Plays)
	}
	palette := [5]ui.Color{look.surface3}
	for level := 1; level <= 4; level++ {
		palette[level] = look.surface3.Mix(look.accent, float32(level)/4)
	}
	s.sectionTitle(c, locales.StatsHeatmap())
	ui.Text(c, locales.StatsHeatmapNote()).FontSize(look.smallSize()).TextColor(look.muted).Margin(0, 0, 12)
	width := max(180, s.paneWidth(c)-2*look.gutter)
	weeks := heatmapWeeks
	if width < 540 {
		weeks = (heatmapWeeks + 1) / 2
	}
	pitch := min(18, width/float32(weeks))
	side := max(3, pitch-2)
	ui.Column(c).Gap(12).Margin(0, 0, 32).Children(func() {
		for start := 0; start < len(days); start += 7 * weeks {
			ui.Row(c).Children(func() {
				lastLabel := -weeks
				for week := 0; week < weeks && start+7*week < len(days); week++ {
					first := start + 7*week
					column := days[first:min(first+7, len(days))]
					ui.Column(c).Width(pitch).Gap(2).Children(func() {
						ui.Box(c).Height(look.smallSize() + 4).Children(func() {
							for _, day := range column {
								if day.Date[8:] == "01" && float32(week-lastLabel)*pitch >= 32 && float32(weeks-week)*pitch >= 30 {
									date, _ := time.Parse(time.DateOnly, day.Date)
									ui.Text(c, monthName(date)).Absolute().Left(0).Top(0).Width(36).SingleLine().FontSize(look.captionSize()).TextColor(look.muted)
									lastLabel = week
									break
								}
							}
						})
						for _, day := range column {
							ui.Box(c).Size(side, side).Radius(min(3, side/4)).Background(palette[heatLevel(day.Plays, most)]).Tooltip(describeDay(day))
						}
					})
				}
			})
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.StatsLess()).FontSize(look.captionSize()).TextColor(look.muted)
			for _, ink := range palette {
				ui.Box(c).Size(10, 10).Radius(2).Background(ink)
			}
			ui.Text(c, locales.CollectionMore()).FontSize(look.captionSize()).TextColor(look.muted)
		})
	})
}
