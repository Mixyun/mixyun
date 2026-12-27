package main

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

const phoneThemesPath = "/settings/appearance/themes"

const (
	timeWheelItemH float32 = 36
	timeWheelRows          = 5
)

var timeWheelSnap = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut}

type timeWheelAxis struct {
	scroll *ui.ScrollState
	target int
}

type timeWheelState struct {
	hour, minute timeWheelAxis
	synced       string
}

func parseClock(v string) (hour, minute int) {
	if t, err := time.Parse("15:04", v); err == nil {
		return t.Hour(), t.Minute()
	}
	return 0, 0
}

// Check at each local minute boundary, and whenever the window redraws,
// including the first frame after it returns from the background.
func (s *shell) followDarkModeSchedule() {
	c := ui.Current()
	if s.darkCancel != nil {
		if s.set.ScheduleDarkMode {
			return
		}
		s.darkCancel()
		s.darkCancel = nil
	}
	if !s.set.ScheduleDarkMode {
		return
	}
	var check func()
	check = func() {
		s.darkCancel = nil
		if !s.set.ScheduleDarkMode {
			return
		}
		now := c.Now().Local()
		if s.set.ScheduledDark(now) != s.lk.systemDark {
			s.restyleAt(now)
		}
		next := now.Truncate(time.Minute).Add(time.Minute)
		s.darkCancel = c.After(next.Sub(now), check)
	}
	check()
}

func (s *shell) phoneAppearance() {
	mode := locales.AppearanceDisplayMode()
	s.group(locales.AppearanceThemeTitle(), func() {
		manual := locales.AppearanceManualMode()
		system := locales.AppearanceFollowSystem()
		scheduled := locales.AppearanceScheduledDarkMode()
		if s.findable(mode, "", system, scheduled, manual) {
			s.show(func() {
				chosen := manual
				switch {
				case s.set.ScheduleDarkMode:
					chosen = scheduled
				case s.set.FollowSystem:
					chosen = system
				}
				s.phoneMenuButton("appearance-mode", chosen, mode, func(m *ui.Menu) {
					current := manual
					switch {
					case s.set.ScheduleDarkMode:
						current = scheduled
					case s.set.FollowSystem:
						current = system
					}
					for _, option := range []string{system, scheduled, manual} {
						option := option
						m.Item(option).Checked(current == option).OnClick(func() {
							if current == option {
								return
							}
							s.tick(feelSelection)
							s.set.FollowSystem, s.set.ScheduleDarkMode = option == system, option == scheduled
							next := ""
							if option == scheduled {
								next = "dark-mode-start"
							}
							s.phone.darkWheelOpen = next
							if s.phone.darkWheelOpenSig != nil {
								s.phone.darkWheelOpenSig.Set(next)
							}
							s.save()
							s.restyle()
						})
					}
				}).Style(style.Margin(12, 0, 12, 0))
			})
		}
		if s.set.ScheduleDarkMode {
			s.darkModeTime("dark-mode-start", locales.AppearanceDarkModeStart(), &s.set.DarkModeStart)
			s.darkModeTime("dark-mode-end", locales.AppearanceDarkModeEnd(), &s.set.DarkModeEnd)
		}
		title := locales.AppearanceThemes()
		keywords := []string{locales.AppearanceInLightMode(), locales.AppearanceInDarkMode()}
		if s.find.on() {
			for _, t := range s.inv.Themes {
				keywords = append(keywords, t.Name, themeBy(t), t.Scheme)
			}
		}
		if s.findable(title, "", keywords...) {
			s.show(func() { s.listRow("appearance-themes", title, icon("palette"), phoneThemesPath) })
		}
	})
}

func (s *shell) phoneDarkWheelOpen() *ui.Signal[string] {
	if s.phone.darkWheelOpenSig == nil {
		s.phone.darkWheelOpenSig = ui.NewSignal(s.phone.darkWheelOpen)
	}
	return s.phone.darkWheelOpenSig
}

func (s *shell) darkModeTime(key, label string, value *string) {
	s.found(label, "", func() {
		k := &s.lk
		h, m := parseClock(*value)
		formatted := fmt.Sprintf("%02d:%02d", h, m)
		shown := ui.NewSignal(formatted)
		open := s.phoneDarkWheelOpen()
		isOpen := ui.NewMemo(func() bool { return open.Get() == key })
		ui.Column().Key(key + "-row").Children(func() {
			row := s.buttonBase().Key(key+"-row-head").Style(
				style.Height(52), style.Width(style.Fill), style.Justify(style.SpaceBetween),
				style.Align(style.Center), style.Cursor(style.CursorPointer),
			).Label(func() string {
				return label + " " + shown.Get()
			}).Expanded(isOpen)
			row.OnClick(func() {
				if open.Peek() == key {
					s.phone.darkWheelOpen = ""
					open.Set("")
					s.restyle()
				} else {
					s.phone.darkWheelOpen = key
					open.Set(key)
				}
			})
			row.Children(func() {
				ui.Text(label).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
				ui.Row().Style(
					style.Height(34), style.Padding(0, 14, 0, 14), style.Radius(k.round(34)),
					style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
					style.Dynamic(func() style.Attr {
						if isOpen.Get() {
							return style.Of(style.Background(k.selected))
						}
						return style.Of(style.Background(k.surface2))
					}),
				).Children(func() {
					ui.Text(shown).Style(
						style.FontSize(k.bodySize()), style.FontWeight(600), style.FontFeatures("tnum"),
						style.TextColor(func() style.Color {
							if isOpen.Get() {
								return k.selectedText
							}
							return k.text
						}),
						style.SingleLine(true),
					)
				})
			})
			ui.Show(isOpen, func() {
				s.darkModeTimeWheel(key, h, m, shown, value)
			})
		})
	})
}

func (s *shell) darkModeTimeWheel(key string, h, m int, shown *ui.Signal[string], value *string) {
	k := &s.lk
	if s.phone.darkWheels == nil {
		s.phone.darkWheels = map[string]*timeWheelState{}
	}
	st := s.phone.darkWheels[key]
	if st == nil {
		st = &timeWheelState{
			hour:   timeWheelAxis{scroll: ui.NewScrollState(), target: -1},
			minute: timeWheelAxis{scroll: ui.NewScrollState(), target: -1},
		}
		s.phone.darkWheels[key] = st
	}
	formatted := shown.Peek()
	if st.synced != formatted {
		st.hour.scroll.ScrollTo(0, float32(h)*timeWheelItemH)
		st.minute.scroll.ScrollTo(0, float32(m)*timeWheelItemH)
		st.hour.target, st.minute.target = -1, -1
		st.synced = formatted
	}
	wheelH := timeWheelRows * timeWheelItemH
	nextH, nextM := h, m
	update := func() {
		next := fmt.Sprintf("%02d:%02d", nextH, nextM)
		if next == shown.Peek() {
			return
		}
		s.tick(feelSelection)
		*value = next
		shown.Set(next)
		s.save()
	}
	ui.Box().Key(key+"-wheel").Style(style.Height(wheelH), style.Width(style.Fill), style.Overflow(style.Clip), style.Margin(4, 0, 12)).Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(2*timeWheelItemH), style.Height(timeWheelItemH), style.Radius(k.radiusSm+4), style.Background(k.text.Alpha(0.08))).PassThrough(true)
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Justify(style.Center), style.Align(style.Center), style.Gap(8)).Children(func() {
			nextH = s.timeWheelColumn(key+"-hour", 24, h, &st.hour, func(v int) {
				nextH = v
				update()
			})
			ui.Text(":").Style(style.FontSize(k.subtitleSize()), style.FontWeight(600), style.TextColor(k.text), style.Padding(0, 2), style.SingleLine(true))
			nextM = s.timeWheelColumn(key+"-minute", 60, m, &st.minute, func(v int) {
				nextM = v
				update()
			})
		})
	})
}

func (s *shell) timeWheelColumn(key string, total, current int, axis *timeWheelAxis, changed func(int)) int {
	k := &s.lk
	wheelH := timeWheelRows * timeWheelItemH
	if axis.scroll == nil {
		axis.scroll = ui.NewScrollState()
	}
	sc := axis.scroll
	view := ui.ScrollView().Key(key).Style(style.Height(wheelH), style.Width(84)).Scrollbars(false).ScrollSnap(style.SnapMandatory).TrackScroll(sc)
	view.OnScroll(func(ev ui.ScrollEvent) bool {
		axis.target = -1
		s.pull.inside = true
		return false
	})
	view.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerMove && ev.Button >= 0 {
			axis.target = -1
		}
	})
	last := current
	started := false
	ui.Watch(func() int {
		y := sc.Y()
		snapped := min(max(int(math.Round(float64(y/timeWheelItemH))), 0), total-1)
		if axis.target >= 0 && sc.Scrolling() {
			return last
		}
		return snapped
	}, func(v, _ int) {
		if !started {
			started = true
			last = v
			return
		}
		if !sc.Scrolling() && axis.target >= 0 && v == axis.target {
			axis.target = -1
		}
		if v != last {
			last = v
			changed(v)
		}
	})
	view.Children(func() {
		ui.Box().Style(style.Height(2*timeWheelItemH), style.NoShrink(true))
		for i := range total {
			i := i
			text := fmt.Sprintf("%02d", i)
			item := s.buttonBase().Key(key+"-"+text).Style(style.Height(timeWheelItemH), style.Width(style.Fill), style.NoShrink(true), style.SnapAlignY(style.Center), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(text)
			item.OnClick(func() {
				axis.target = i
				changed(i)
				sc.ScrollTo(0, float32(i)*timeWheelItemH, timeWheelSnap)
			})
			item.Children(func() {
				ui.Text(text).Style(
					style.FontFeatures("tnum"),
					style.SingleLine(true),
					style.Dynamic(func() style.Attr {
						pos := sc.Y() / timeWheelItemH
						absDist := float32(math.Abs(float64(float32(i) - pos)))
						size, weight, ink := k.bodySize(), 400, k.muted
						opacity := max(float32(0.22), 1-0.38*absDist)
						switch {
						case absDist < 0.5:
							size, weight, ink, opacity = k.subtitleSize(), 600, k.text, 1
						case absDist < 1.5:
							size, weight = k.size(1.125), 500
						}
						return style.Of(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.TextColor(ink), style.Opacity(opacity))
					}),
				)
			})
		}
		ui.Box().Style(style.Height(2*timeWheelItemH), style.NoShrink(true))
	})
	return current
}

func (s *shell) themesPage() {
	k := &s.lk
	s.pageScroll(func() {
		s.pageHeader(locales.AppearanceThemes(), nil, nil)
		if s.set.FollowSystem || s.set.ScheduleDarkMode {
			s.group(locales.AppearanceDisplayMode(), func() {
				s.automaticThemeSettings()
			})
		} else if !s.wornColors().Empty() {
			s.hint(locales.AppearanceColourFileSetsColours())
		}
		ui.Row().Style(style.Padding(0, 12, 0, 12), style.Gap(16), style.Align(style.Center), style.Margin(0, 0, 8)).Children(func() {
			ui.Text(k.words(locales.AppearanceThemeTitle())).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0))
			ui.Row().Style(style.Gap(16), style.NoShrink(true)).Children(func() { s.themeLinks() })
		})
		s.themeCards()
		s.themeOptionSettings()
	})
}
