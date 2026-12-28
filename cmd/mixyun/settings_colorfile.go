package main

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The colours from a file, in Settings › Appearance › Colour and type.

// colorSources are the choices of Colours from a file.
func colorSources() []struct {
	source settings.ColorSource
	label  string
} {
	return []struct {
		source settings.ColorSource
		label  string
	}{
		{settings.ColorsTheme, locales.ColorFileSourceOff()},
		{settings.ColorsPywal, "pywal"},
		{settings.ColorsMatugen, "matugen"},
		{settings.ColorsFile, locales.ColorFileSourceFile()},
	}
}

// colorFileHelp is where docs/themes.md tells how to set up a colour file.
const colorFileHelp = "https://fzn0x.github.io/mixmusic/docs/themes/#colours-from-a-file"

func init() { addSettings(colorTypeRows, 10, (*shell).colorFileSettings) }

// colorFileSettings chooses where the colours come from, and tells what
// MixMusic read of the file.
func (s *shell) colorFileSettings() {
	// pywal, matugen and a file of colours are a computer's (#63).
	if onPhone {
		return
	}
	sources := colorSources()
	labels := make([]string, len(sources))
	chosen := labels[0]
	for i, cs := range sources {
		labels[i] = cs.label
		if cs.source == s.set.ColorSource {
			chosen = cs.label
		}
	}
	rev := ui.NewSignal(0)
	stop := s.a.Watch(func() {
		s.postUI(func() { rev.Set(rev.Peek() + 1) })
	})
	ui.OnCleanup(stop)
	s.helpRow(locales.ColorFileSourceTitle(), locales.ColorFileSourceDescription(), func() {
		sig := ui.NewSignal(chosen)
		picked := s.pointerKeys(ui.Select(sig, labels))
		picked.Label(locales.ColorFileSourceTitle())
		picked.Style(style.Width(200))
		picked.OnChange(func() {
			if i := slices.Index(labels, sig.Peek()); i >= 0 && sources[i].source != s.set.ColorSource {
				s.set.ColorSource = sources[i].source
				s.save()
				rev.Set(rev.Peek() + 1)
			}
		})
	}, "wallpaper", "a file of your own")
	const searchWords = "colour file color file wallpaper pywal matugen template copy the template how to set it up choose a file of your own"
	s.showFoundFull(locales.ColorFileTitle(), "", searchWords,
		func() bool {
			rev.Get()
			return s.set.ColorSource == settings.ColorsTheme
		},
		func() string {
			return s.set.ColorFile + " " + s.colorFile.Path + " " + string(s.colorFile.Source)
		},
		func() {
			ui.DynamicOn(rev.Get, func(_ int) {
				source := s.set.ColorSource
				if source == settings.ColorsTheme {
					return
				}
				note, bad := colorFileNote(s.colorFile, s.set, time.Now())
				shown := ""
				if s.colorFile.Source == source {
					shown = s.colorFile.Path
				}
				s.colorFileRow(source, shown, note, bad)
			})
		})
}

// colorFileRow shows the colour file of source, shown where it is, note
// what MixMusic read of it, which bad tells is a problem.
func (s *shell) colorFileRow(source settings.ColorSource, shown, note string, bad bool) {
	k := &s.lk
	s.settingRow(func(text ui.Element) {
		text.Children(func() {
			ui.Text(locales.ColorFileTitle()).Style(style.FontSize(k.bodySize()))
			if shown != "" {
				ui.Text(shown).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
			ink := k.muted
			if bad {
				ink = k.danger
			}
			ui.Text(note).Style(style.FontSize(k.smallSize()), style.TextColor(ink))
			ui.Row().Style(style.Gap(16), style.Padding(4, 0, 0, 0)).Children(func() {
				s.settingsLink("color-file-help", locales.ColorFileHelpLink(), func() {
					go s.svc.System.OpenExternal(colorFileHelp)
				})
				if source == settings.ColorsMatugen {
					s.settingsLink("copy-template", locales.ColorFileCopyTemplate(), func() {
						copyText(colorfile.MatugenTemplate)
						s.pushNote(notice(locales.ColorFileTemplateCopied()))
					})
				}
			})
		})
	}, func() {
		if source != settings.ColorsFile {
			return
		}
		in, _ := s.settingInput("color-file", s.set.ColorFile, func(path string) {
			s.set.ColorFile = settings.CleanPath(path)
			s.save()
		})
		in.Placeholder(k.sentence(locales.ColorFilePathPlaceholder())).Style(style.Width(260)).Label(locales.ColorFileTitle())
		s.button("choose-color-file", locales.ColorFileChoose(), false).Label(locales.ColorFileChooseTitle()).OnClick(func() {
			s.chooseColorFile()
		})
	})
}

// colorFileNote tells what MixMusic read of the colour file the settings
// name, as of now, and whether that's a problem.
func colorFileNote(st app.ColorFileStatus, set settings.Settings, now time.Time) (string, bool) {
	source := set.ColorSource
	switch {
	case source == settings.ColorsFile && set.ColorFile == "":
		return locales.ColorFileNoPath(), false
	case st.Source != source || st.Path == "" && st.Err == "":
		return locales.ColorFileReading(), false
	case st.Missing && source == settings.ColorsPywal:
		return locales.ColorFileMissingPywal(), true
	case st.Missing && source == settings.ColorsMatugen:
		return locales.ColorFileMissingMatugen(), true
	case st.Missing:
		return locales.ColorFileMissing(), true
	case st.Err != "" && !st.Colors.Empty():
		return locales.ColorFileUnreadKept(strings.TrimSuffix(st.Err, "."), clockOf(st.ReadAt, now)), true
	case st.Err != "":
		return locales.ColorFileUnread(strings.TrimSuffix(st.Err, ".")), true
	}
	return locales.ColorFileRead(clockOf(st.ReadAt, now)), false
}

// clockOf is the time of t, with its day unless it is now's.
func clockOf(t, now time.Time) string {
	if y, m, d := t.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return t.Format("15:04")
	}
	return t.Format("2 Jan 15:04")
}

// openFileDialog asks the user for files, as MyGo's dialog does; tests
// replace it.
var openFileDialog = func(opts mygo.OpenDialogOptions) ([]string, error) { return mygo.Dialog.Open(opts) }

// chooseColorFile asks the user for a colour file, beside the main thread,
// and reads the one they choose.
func (s *shell) chooseColorFile() {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.ColorFileChooseTitle(), ShowHiddenFiles: true,
			Filters: []mygo.FileFilter{{Name: locales.ColorFileFilterColours(), Extensions: []string{"json"}}, {Name: locales.ColorFileFilterAll(), Extensions: []string{"*"}}}})
		s.update(func() {
			switch {
			case err != nil:
				s.pushNote(noticeOf(err))
			case len(paths) > 0 && paths[0] != s.set.ColorFile:
				s.set.ColorFile = paths[0]
				s.save()
			}
		})
	}()
}
