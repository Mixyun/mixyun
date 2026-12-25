package main

// Settings › About › Advanced › Memory use (#384): Record memory use, which is off at
// each start, and while it's on, Save a heap profile. internal/app's
// memory.go keeps them in the logs folder.

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(advancedOf("about"), 10, (*shell).memorySettings) }

// memorySettings record how MixMusic uses its memory, for a report of a
// problem: Settings › About › Advanced › Memory use.
func (s *shell) memorySettings() {
	sys := s.svc.System
	on := ui.NewSignal(sys.RecordingMemory())
	s.group(locales.MemoryUse(), func() {
		s.row(locales.MemoryRecordTitle(), locales.MemoryRecordAbout(), func() {
			el := s.pointerKeys(ui.Switch(on, "").Label(locales.MemoryRecordTitle()))
			el.OnChange(func() {
				if err := sys.RecordMemory(on.Peek()); err != nil {
					s.notes = append(s.notes, noticeOf(err))
					on.Set(sys.RecordingMemory())
					return
				}
				on.Set(sys.RecordingMemory())
			})
		}, "memory ram heap profile leak usage report problem")
		ui.Show(on, func() {
			s.row(locales.MemoryHeapTitle(), locales.MemoryHeapAbout(), func() {
				s.button("heap-profile", locales.MemorySaveHeap(), false).OnClick(func() {
					s.saveHeapProfile()
				})
				if opensFolders() {
					s.button("memory-logs", locales.MemoryOpenLogs(), false).OnClick(func() {
						if err := sys.OpenLogsFolder(); err != nil {
							s.notes = append(s.notes, noticeOf(err))
						}
					})
				}
			}, "memory heap profile pprof")
		})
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
