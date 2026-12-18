package main

import (
	"errors"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/diag"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("about", 20, (*shell).performanceSettings) }

func (s *shell) performanceSettings(c *ui.Context) {
	if !mygo.IsDev() {
		return
	}
	sys := s.svc.System
	dir := sys.LogsFolder()
	if dir == "" {
		return
	}
	s.group(c, locales.PerformanceTitle(), func() {
		about, status := locales.PerformanceAbout(), ""
		switch {
		case sys.RecordingPerformance() != s.set.PerformanceLog:
			status = locales.PerformanceRestart()
		case sys.RecordingPerformance():
			status = locales.PerformanceRecording()
		}
		// A phone, which shows no row's explanation, still says to reopen.
		s.rowWith(c, locales.PerformanceRecord(), func() {
			if !s.lk.phone {
				ui.Text(c, about+" ")
			}
			ui.Text(c, status)
		}, func() {
			if s.switchOf(c.Key("performance-log"), &s.set.PerformanceLog).Label(locales.PerformanceRecord()).Changed() {
				s.save()
			}
		}, "log diagnostics slow frames stutter jank 日志 卡顿 帧率", about)
		s.row(c, locales.PerformanceLog(), "", func() {
			if s.button(c, "copy-performance", locales.PerformanceCopy(), false).Clicked() {
				go s.copyPerformance(dir)
			}
		})
	})
}

func (s *shell) copyPerformance(dir string) {
	report, err := diag.RecentPerformance(dir)
	s.update(func() {
		switch {
		case errors.Is(err, os.ErrNotExist):
			s.notes = append(s.notes, notice(locales.PerformanceEmpty()))
		case err != nil:
			s.notes = append(s.notes, noticeOf(err))
		case report == "":
			s.notes = append(s.notes, notice(locales.PerformanceEmpty()))
		default:
			copyText(report)
			s.notes = append(s.notes, notice(locales.PerformanceCopied()))
		}
	})
}

func performancePage(path string, sheet bool) string {
	if sheet {
		return "now-playing-sheet"
	}
	first := section(path)
	_, sub, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	switch first {
	case "settings":
		for _, tab := range settingsTabs {
			if sub == tab {
				return first + "/" + sub
			}
		}
	case "library":
		for _, tab := range librarySections {
			if sub == tab {
				return first + "/" + sub
			}
		}
	case "home", "search", "album", "artist", "playlist", "podcast", "now-playing", "remote", "explore", "roam", "stats", "more", "plugin", "marketplace":
		return first
	default:
		return "other"
	}
	return first
}
