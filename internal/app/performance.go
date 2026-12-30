package app

import (
	"log"
	"os"

	"github.com/mixyun/mixyun/internal/diag"
)

// StartPerformance runs before the main window attaches to MyGo.
func (a *App) StartPerformance() (func(), error) {
	if !a.settings.Get().PerformanceLog || a.opts.LogsDir == "" {
		return func() {}, nil
	}
	p, err := diag.StartPerformance(a.opts.LogsDir, a.version())
	if err != nil {
		return nil, err
	}
	const name = "MYGO_FRAME_STATS"
	old, had := os.LookupEnv(name)
	if err := os.Setenv(name, "1"); err != nil {
		p.Close()
		return nil, err
	}
	previous := log.Writer()
	log.SetOutput(p.Route(previous))
	a.performance = p
	return func() {
		log.SetOutput(previous)
		p.Close()
		if had {
			_ = os.Setenv(name, old)
		} else {
			_ = os.Unsetenv(name)
		}
	}, nil
}

func (s *System) RecordingPerformance() bool { return s.a.performance != nil }

func (s *System) PerformanceFrame(page string, glass bool, width, height, scale float32) {
	if p := s.a.performance; p != nil {
		p.Context(page, glass, width, height, scale)
	}
}
