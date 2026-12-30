package main

import (
	"runtime"

	"github.com/mixyun/mixyun/internal/app"
)

// onPhone tells whether MixYun runs on a phone or a tablet (app.OnPhone),
// for the windows to leave out what belongs to computers: tests set it to
// try what phones show.
var onPhone = app.OnPhone()

// floatsLyrics tells whether a computer shows the floating lyrics: Linux
// doesn't, as each of its window managers shows a clear window on top its
// own way. Tests set it to try either.
var floatsLyrics = runtime.GOOS != "linux"

// opensFolders tells whether the system shows MixYun's folders in a file
// manager and gives it others from a picker: computers do, and phones,
// whose apps keep their files to themselves, don't (#893).
func opensFolders() bool { return !onPhone }
