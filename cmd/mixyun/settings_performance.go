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

func (s *shell) performanceSettings() {
	if !mygo.IsDev() {
		return
	}
	sys := s.svc.System
	dir := sys.LogsFolder()
	if dir == "" {
		return
	}
	s.group(locales.PerformanceTitle(), func() {
		about := locales.PerformanceAbout()
		logSig := ui.NewSignal(s.set.PerformanceLog)
		status := func() string {
			on := logSig.Get()
			switch {
			case sys.RecordingPerformance() != on:
				return locales.PerformanceRestart()
			case sys.RecordingPerformance():
				return locales.PerformanceRecording()
			}
			return ""
		}
		// A phone, which shows no row's explanation, still says to reopen.
		s.rowWith(locales.PerformanceRecord(), func() {
			if !s.lk.phone {
				ui.Show(s.settingsHelp(), func() { ui.Text(about + " ") })
			}
			ui.Text(func() string { return status() })
		}, func() {
			el := s.pointerKeys(ui.Switch(logSig, "").Label(locales.PerformanceRecord()))
			el.OnChange(func() {
				s.set.PerformanceLog = logSig.Peek()
				s.save()
			})
		}, "log diagnostics slow frames stutter jank 日志 卡顿 帧率", about)
		s.row(locales.PerformanceLog(), "", func() {
			s.button("copy-performance", locales.PerformanceCopy(), false).OnClick(func() {
				go s.copyPerformance(dir)
			})
		})
	})
}

func (s *shell) copyPerformance(dir string) {
	report, err := diag.RecentPerformance(dir)
	s.update(func() {
		switch {
		case errors.Is(err, os.ErrNotExist):
			s.pushNote(notice(locales.PerformanceEmpty()))
		case err != nil:
			s.pushNote(noticeOf(err))
		case report == "":
			s.pushNote(notice(locales.PerformanceEmpty()))
		default:
			copyText(report)
			s.pushNote(notice(locales.PerformanceCopied()))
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
