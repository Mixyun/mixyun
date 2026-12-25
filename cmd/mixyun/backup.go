package main

import (
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("sync", 20, (*shell).backupSettings) }

// restartApp starts Mixyun again, to put an imported backup in place;
// tests replace it.
var restartApp = func(sys *app.System) { sys.Restart() }

// backupSettings export a backup of what the user made in Mixyun, and
// import one (#7).
func (s *shell) backupSettings() {
	s.group(locales.BackupGroup(), func() {
		s.row(locales.BackupExportTitle(), locales.BackupExportAbout(), func() {
			s.button("backup-export", locales.BackupExportButton(), false).OnClick(func() {
				s.exportBackup()
			})
		}, "backup export move computer")
		s.row(locales.BackupImportTitle(), locales.BackupImportAbout(), func() {
			s.button("backup-import", locales.BackupImportButton(), false).OnClick(func() {
				s.chooseBackup()
			})
		}, "backup import restore move computer")
	})
	message, button := locales.BackupImportConfirm(), locales.BackupImportConfirmButton()
	if onPhone {
		message, button = locales.BackupImportPhoneConfirm(), locales.BackupImportButton()
	}
	open := ui.NewSignal(s.importing)
	s.confirm("import-backup", open, locales.BackupImportTitle(), message, button, func() {
		s.importing = false
		s.importBackup(s.importPath)
	})
	ui.Watch(open.Get, func(on, prev bool) {
		if !on && prev {
			s.importing = false
		}
	})
}

// backupFilters are the files a backup is.
func backupFilters() []mygo.FileFilter {
	return []mygo.FileFilter{{Name: locales.BackupFilter(), Extensions: []string{"zip"}}}
}

// exportBackup asks where to save a backup, beside the main thread, and
// saves it there.
func (s *shell) exportBackup() {
	win := s.win
	phone := onPhone
	go func() {
		name := app.BackupName(time.Now())
		var path string
		var err error
		if phone {
			path, err = s.savePhoneBackup(name)
		} else {
			path, err = saveFileDialog(mygo.SaveDialogOptions{Parent: win, Title: locales.BackupExportTitle(), DefaultPath: name,
				ButtonLabel: locales.BackupExportButton(), Filters: backupFilters(), CreateDirectories: true})
			if err == nil && path != "" {
				err = s.svc.System.ExportBackup(path)
			}
		}
		if err == nil && path == "" {
			return
		}
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.notes = append(s.notes, notice(locales.BackupSaved(filepath.Base(path))))
		})
	}()
}

func (s *shell) savePhoneBackup(name string) (string, error) {
	dir, err := os.MkdirTemp("", "mixyun-backup-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, name)
	if err := s.svc.System.ExportBackup(path); err != nil {
		return "", err
	}
	saved, err := saveFileCopy(path, name)
	if err != nil || saved == "" {
		return "", err
	}
	return name, nil
}

// chooseBackup asks for the backup to import, beside the main thread,
// then asks before replacing anything.
func (s *shell) chooseBackup() {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.BackupImportTitle(), Filters: backupFilters()})
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			case len(paths) > 0:
				// The question is asked in Settings › Cloud sync, also of the
				// command palette.
				s.navigate(settingsPath("sync", ""))
				s.importPath, s.importing = paths[0], true
			}
		})
	}()
}

// importBackup checks the backup at path and, when it is one, starts
// Mixyun again to put it in place; otherwise it says why, and nothing
// changes.
func (s *shell) importBackup(path string) {
	phone := onPhone
	go func() {
		if _, err := s.svc.System.ImportBackup(path); err != nil {
			s.update(func() { s.notes = append(s.notes, noticeOf(err)) })
			return
		}
		if phone {
			s.update(func() { s.notes = append(s.notes, notice(locales.BackupImportPending())) })
		} else {
			restartApp(s.svc.System)
		}
	}()
}
