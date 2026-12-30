package app

// Recording memory use (#384): Settings › About › Record memory use has
// MixYun write how it uses its memory to memory.log in the logs folder
// each minute, and save heap profiles there (internal/diag), until it's
// turned off or MixYun quits. It is off at each start: nothing keeps it.

import (
	"errors"
	"fmt"
	"log"
	"runtime"
	"strings"

	"github.com/mixyun/mixyun/internal/diag"

	"github.com/egoist/mygo"
)

// errNoLogs is returned where MixYun keeps no log.
var errNoLogs = errors.New("MixYun keeps no log here")

// memoryRecorder returns the recorder of the logs folder, made at its
// first use, or nil where MixYun keeps no log.
func (a *App) memoryRecorder() *diag.MemoryRecorder {
	if a.opts.LogsDir == "" {
		return nil
	}
	a.memoryOnce.Do(func() { a.memory = diag.NewMemoryRecorder(a.opts.LogsDir) })
	return a.memory
}

// RecordMemory turns recording MixYun's memory use on or off: while on,
// memory.log in the logs folder gets a line of it each minute, and a heap
// profile once it passes diag.MemoryThreshold.
func (s *System) RecordMemory(on bool) error {
	r := s.a.memoryRecorder()
	if r == nil {
		return errNoLogs
	}
	if !on {
		if r.On() {
			r.Stop()
			log.Print("mixyun: stopped recording memory use")
		}
		return nil
	}
	if r.On() {
		return nil
	}
	head := fmt.Sprintf("Recording, MixYun %s on %s/%s", s.a.version(), runtime.GOOS, runtime.GOARCH)
	if err := r.Start(head); err != nil {
		return fmt.Errorf("can't record memory use: %w", err)
	}
	log.Print("mixyun: recording memory use in memory.log")
	return nil
}

// RecordingMemory reports whether MixYun records its memory use.
func (s *System) RecordingMemory() bool {
	r := s.a.memoryRecorder()
	return r != nil && r.On()
}

// SaveHeapProfile saves a profile of the Go heap in the logs folder, and
// returns its name.
func (s *System) SaveHeapProfile() (string, error) {
	r := s.a.memoryRecorder()
	if r == nil {
		return "", errNoLogs
	}
	name, err := r.SaveProfile()
	if err != nil {
		return "", fmt.Errorf("can't save a heap profile: %w", err)
	}
	log.Printf("mixyun: saved a heap profile, %s", name)
	return name, nil
}

// MemoryFiles returns the names of the files recording memory use left in
// the logs folder: memory.log, and the heap profiles, oldest first.
func (s *System) MemoryFiles() []string {
	if s.a.opts.LogsDir == "" {
		return nil
	}
	return diag.MemoryFiles(s.a.opts.LogsDir)
}

// memoryNote tells a report of a problem of the files recording memory
// use left in the logs folder: "" when there are none.
func (s *System) memoryNote() string {
	files := s.MemoryFiles()
	if len(files) == 0 {
		return ""
	}
	return "Recording memory use left " + strings.Join(files, ", ") +
		" in the same folder: they hold only how MixYun uses its memory, nothing of your music or accounts. Attach them too.\n"
}

// stopMemory stops recording memory use, as the app closes.
func (a *App) stopMemory() {
	if r := a.memoryRecorder(); r != nil {
		r.Stop()
	}
}

// watchMemory has MixYun let go of what it can ask for again as the
// system runs short of memory (#907): phones say so, desktops never do.
func (a *App) watchMemory() {
	mygo.App.OnMemoryWarning(a.freeMemory)
}

// freeMemory forgets the results MixYun keeps of what it asked for, which
// it asks for again: the shelves of related music, the details of
// episodes, the colours of artwork and the cover palettes.
func (a *App) freeMemory() {
	a.related.clear()
	a.episodeDetails.clear()
	a.colors.clear()
	if a.palettes != nil {
		a.palettes.clear()
	}
}
