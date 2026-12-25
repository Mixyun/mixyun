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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type timeWheelAxis struct {
	scroll ui.ScrollState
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
	if !s.set.ScheduleDarkMode {
		return
	}
	now := c.Now().Local()
	if s.set.ScheduledDark(now) != s.lk.systemDark {
		s.restyleAt(now)
	}
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(time.Minute - time.Duration(now.Second())*time.Second - time.Duration(now.Nanosecond()))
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
					for _, option := range []string{system, scheduled, manual} {
						// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
						if m.Item(option).Checked(chosen == option).Chosen() && chosen != option {
							s.tick(feelSelection)
							s.set.FollowSystem, s.set.ScheduleDarkMode = option == system, option == scheduled
							if option == scheduled {
								s.phone.darkWheelOpen = "dark-mode-start"
							} else {
								s.phone.darkWheelOpen = ""
							}
							s.save()
							s.restyle()
						}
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

func (s *shell) darkModeTime(key, label string, value *string) {
	s.found(label, "", func() {
		k := &s.lk
		h, m := parseClock(*value)
		formatted := fmt.Sprintf("%02d:%02d", h, m)
		open := s.phone.darkWheelOpen == key
		ui.Column().Key(key + "-row").Children(func() {
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			row := s.buttonBase().Style(style.Height(52), style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(label + " " + formatted).Expanded(open)
			// TODO(mygo 1.0): this handler changes s.phone.darkWheelOpen, open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			row.OnClick(func() {
				if open {
					s.phone.darkWheelOpen = ""
				} else {
					s.phone.darkWheelOpen = key
				}
				open = !open
			})
			row.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
				pillBg, pillInk := k.surface2, k.text
				if open {
					pillBg, pillInk = k.selected, k.selectedText
				}
				// TODO(mygo 1.0): .Radius(k.round(34)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(pillBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Height(34), style.Padding(0, 14, 0, 14), style.Radius(k.round(34)), style.Background(pillBg), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(pillInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(formatted).Style(style.FontSize(k.bodySize()), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(pillInk), style.SingleLine(true))
				})
			})
			if open {
				s.darkModeTimeWheel(key, h, m, formatted, value)
			}
		})
	})
}

func (s *shell) darkModeTimeWheel(key string, h, m int, formatted string, value *string) {
	k := &s.lk
	if s.phone.darkWheels == nil {
		s.phone.darkWheels = map[string]*timeWheelState{}
	}
	st := s.phone.darkWheels[key]
	if st == nil {
		st = &timeWheelState{
			hour:   timeWheelAxis{target: -1},
			minute: timeWheelAxis{target: -1},
		}
		s.phone.darkWheels[key] = st
	}
	if st.synced != formatted {
		st.hour.scroll.Y = float32(h) * timeWheelItemH
		st.minute.scroll.Y = float32(m) * timeWheelItemH
		st.hour.target, st.minute.target = -1, -1
		st.synced = formatted
	}
	wheelH := timeWheelRows * timeWheelItemH
	var nextH, nextM int
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Box().Key(key+"-wheel").Style(style.Height(wheelH), style.Width(style.Fill), style.Overflow(style.Clip)).Margin(4, 0, 12).Children(func() {
		// TODO(mygo 1.0): .Radius(k.radiusSm + 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.text.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(2*timeWheelItemH), style.Height(timeWheelItemH), style.Radius(k.radiusSm+4), style.Background(k.text.Alpha(0.08))).PassThrough(true)
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Justify(style.Center), style.Align(style.Center), style.Gap(8)).Children(func() {
			nextH = s.timeWheelColumn(key+"-hour", 24, h, &st.hour)
			// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(":").Style(style.FontSize(k.subtitleSize()), style.FontWeight(600), style.TextColor(k.text), style.Padding(0, 2), style.SingleLine(true))
			nextM = s.timeWheelColumn(key+"-minute", 60, m, &st.minute)
		})
	})
	if next := fmt.Sprintf("%02d:%02d", nextH, nextM); next != formatted {
		s.tick(feelSelection)
		*value = next
		st.synced = next
		s.save()
		s.restyle()
	}
}

func (s *shell) timeWheelColumn(key string, total, current int, axis *timeWheelAxis) int {
	k := &s.lk
	wheelH := timeWheelRows * timeWheelItemH
	clicked := -1
	sc := ui.ScrollView().Key(key).Style(style.Height(wheelH), style.Width(84)).Scrollbars(false).ScrollSnap(style.SnapMandatory).TrackScroll(&axis.scroll)
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	sc.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		if ev.Kind == ui.InputScroll || (ev.Kind == ui.InputPointerMove && ev.Button >= 0) {
			axis.target = -1
		}
		return s.scrollsInside(ev)
	})
	pos := axis.scroll.Y / timeWheelItemH
	sc.Children(func() {
		ui.Box().Style(style.Height(2*timeWheelItemH), style.NoShrink(true))
		for i := range total {
			text := fmt.Sprintf("%02d", i)
			absDist := float32(math.Abs(float64(float32(i) - pos)))
			size, weight, ink := k.bodySize(), 400, k.muted
			opacity := max(float32(0.22), 1-0.38*absDist)
			switch {
			case absDist < 0.5:
				size, weight, ink, opacity = k.subtitleSize(), 600, k.text, 1
			case absDist < 1.5:
				size, weight = k.size(1.125), 500
			}
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			item := s.buttonBase().Style(style.Height(timeWheelItemH), style.Width(style.Fill), style.NoShrink(true), style.SnapAlignY(style.Center), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(text)
			// TODO(mygo 1.0): this handler changes clicked, axis.target, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			item.OnClick(func() {
				clicked = i
				axis.target = i
				axis.scroll.ScrollTo(0, float32(i)*timeWheelItemH, timeWheelSnap)
			})
			item.Children(func() {
				// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Opacity(opacity) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(text).Style(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.FontFeatures("tnum"), style.TextColor(ink), style.Opacity(opacity), style.SingleLine(true))
			})
		}
		ui.Box().Style(style.Height(2*timeWheelItemH), style.NoShrink(true))
	})
	if clicked >= 0 {
		return clicked
	}
	snapped := min(max(int(math.Round(float64(axis.scroll.Y/timeWheelItemH))), 0), total-1)
	if axis.target >= 0 {
		if !axis.scroll.Scrolling() || snapped == axis.target {
			axis.target = -1
		} else {
			return current
		}
	}
	return snapped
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
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Margin(0, 0, 8).Style(style.Padding(0, 12, 0, 12), style.Gap(16), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.AppearanceThemeTitle())).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0))
			ui.Row().Style(style.Gap(16), style.NoShrink(true)).Children(func() { s.themeLinks() })
		})
		s.themeCards()
		s.themeOptionSettings()
	})
}
