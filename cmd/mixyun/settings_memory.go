package main

// Settings › About › Advanced › Memory use (#384): Record memory use, which is off at
// each start, and while it's on, Save a heap profile. internal/app's
// memory.go keeps them in the logs folder.

import (
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(advancedOf("about"), 10, (*shell).memorySettings) }

// memorySettings record how MixMusic uses its memory, for a report of a
// problem: Settings › About › Advanced › Memory use.
func (s *shell) memorySettings() {
	sys := s.svc.System
	s.group(locales.MemoryUse(), func() {
		on := sys.RecordingMemory()
		s.row(locales.MemoryRecordTitle(), locales.MemoryRecordAbout(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&on).Label(locales.MemoryRecordTitle()).Changed() {
				if err := sys.RecordMemory(on); err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
			}
		}, "memory ram heap profile leak usage report problem")
		if !sys.RecordingMemory() {
			return
		}
		s.row(locales.MemoryHeapTitle(), locales.MemoryHeapAbout(), func() {
			s.button("heap-profile", locales.MemorySaveHeap(), false).OnClick(func() {
				s.saveHeapProfile()
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if opensFolders() && s.button("memory-logs", locales.MemoryOpenLogs(), false).Clicked() {
				if err := sys.OpenLogsFolder(); err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
			}
		}, "memory heap profile pprof")
	})
}

// saveHeapProfile saves a profile of the Go heap in the logs folder,
// beside the main thread, and tells its name in a toast.
func (s *shell) saveHeapProfile() {
	go func() {
		name, err := s.svc.System.SaveHeapProfile()
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.notes = append(s.notes, notice(locales.MemorySaved(name)))
		})
	}()
}
