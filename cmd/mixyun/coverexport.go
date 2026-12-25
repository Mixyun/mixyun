package main

// Export cover…, in the menu of a track, asks where to save its cover at
// the largest size its service gives, and writes it there as a PNG.

import (
	"context"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// saveFileCopy asks the user where to save a copy of path under name,
// opening the system's picker on phones (SAF on Android, Files on iOS);
// tests replace it.
var saveFileCopy = func(path, name string) (string, error) { return mygo.Dialog.SaveCopy(path, name) }

// exportCoverItem is Export cover… in the menu of a track with a cover.
func (s *shell) exportCoverItem(m *ui.Menu, t media.Track) {
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if coverURL(t) != "" && m.Item(locales.PanelExportCover()).Chosen() {
		s.exportCover(t)
	}
}

// coverURL is the address of the largest image of a cover.
func coverURL(t media.Track) string {
	return artworkURL(t.Artwork, math.MaxInt32)
}

func (s *shell) exportCover(t media.Track) {
	win, u := s.win, coverURL(t)
	fallback := artworkURL(t.Artwork, math.MaxInt32)
	name := cardFileName(t.ArtistNames() + " - " + t.Title)
	if onPhone {
		go s.exportCoverPhone(name, u, fallback)
		return
	}
	go func() {
		path, err := saveFileDialog(mygo.SaveDialogOptions{Parent: win, Title: locales.ShareSaveTitle(), DefaultPath: name,
			ButtonLabel: locales.ShareSaveButton(), Filters: []mygo.FileFilter{{Name: locales.SharePNGImage(), Extensions: []string{"png"}}}, CreateDirectories: true})
		if err == nil && path == "" {
			return
		}
		if err == nil {
			path, err = s.writeCover(path, u, fallback)
		}
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.notes = append(s.notes, notice(locales.ShareSaved(filepath.Base(path))))
		})
	}()
}

// exportCoverPhone writes the cover to a temporary PNG and hands it to the
// phone's system save picker (Dialog.SaveCopy) so the user can choose where
// to keep it: Dialog.Save on phones only returns a private temp path without
// showing any picker.
func (s *shell) exportCoverPhone(name, u, fallback string) {
	dir, err := os.MkdirTemp("", "mixyun-cover-")
	if err == nil {
		defer os.RemoveAll(dir)
	}
	var saved string
	if err == nil {
		var tmp string
		tmp, err = s.writeCover(filepath.Join(dir, name), u, fallback)
		if err == nil {
			saved, err = saveFileCopy(tmp, name)
		}
	}
	if err == nil && saved == "" {
		return
	}
	s.update(func() {
		if err != nil {
			s.notes = append(s.notes, noticeOf(err))
			return
		}
		s.notes = append(s.notes, notice(locales.ShareSaved(name)))
	})
}

// writeCover writes the image at u to path, with .png at its end, and
// returns where it wrote. When u fails and fallback differs, it falls back
// to fallback.
func (s *shell) writeCover(path, u, fallback string) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		path += ".png"
	}
	ctx, cancel := context.WithTimeout(context.Background(), cardCoverWait)
	img, err := s.art.src.Image(ctx, u)
	cancel()
	if err != nil && fallback != "" && fallback != u {
		fbCtx, fbCancel := context.WithTimeout(context.Background(), cardCoverWait)
		img, err = s.art.src.Image(fbCtx, fallback)
		fbCancel()
	}
	if err != nil {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return "", err
	}
	return path, f.Close()
}
