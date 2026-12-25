package main

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// A mix's cover is its tracks' covers, until the user chooses one of their
// own: Change cover…, in the menu of the mix's page and of its tile, asks
// for an image file or one of its tracks' covers, which the app keeps in
// the data folder (internal/app/mixcovers.go). Use the songs' covers goes
// back. The cover shows wherever the mix does, as its artwork.

// coverChoices is how many of a mix's tracks' covers the dialog offers.
const coverChoices = 12

// mixCovering is the dialog that changes the cover of a mix: whether it's
// open, the mix's ID and title, and whether the mix shows a cover the
// user chose.
type mixCovering struct {
	open      ui.Signal[bool]
	id, title string
	chosen    bool
}

// chosenCover reports whether art is a cover the user chose for a mix.
func chosenCover(art []media.Image) bool {
	if len(art) != 1 {
		return false
	}
	_, ok := library.CoverName(art[0].URL)
	return ok
}

// changeCoverItem is Change cover… in the menu of a mix, p, which opens
// the dialog that changes its cover.
func (s *shell) changeCoverItem(m *ui.Menu, p media.Playlist) {
	if p.Source != media.SourceLocal {
		return
	}
	m.Item(locales.MixCoverChange()).OnClick(func() {
		s.covering.id, s.covering.title, s.covering.chosen = p.ID, p.Title, chosenCover(p.Artwork)
		s.covering.open.Set(true)
	})
}

// coverDialog changes the cover of the mix s.covering names: to an image
// file the system's dialog opens, to the cover of one of its tracks, or
// back to its tracks' covers.
func (s *shell) coverDialog() {
	k := &s.lk
	cv := &s.covering
	s.dialog(&cv.open, dialogOptions{key: "mix-cover", title: locales.MixCoverTitle(), width: 560}, func() {
		id, title := cv.id, cv.title
		key := "playlist:" + id
		ui.Text(locales.MixCoverIntro(title)).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
		res := fetch(s, key, func(ctx context.Context) (media.Playlist, error) { return s.svc.Catalog.PlaylistStart(ctx, id) })
		covers := songCovers(res.value.Tracks)
		if len(covers) == 0 {
			return
		}
		ui.Row().Style(style.Wrap(true), style.Gap(8), style.Margin(16, 0, 0)).Children(func() {
			for i, t := range covers {
				b := s.buttonBase().Style(style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).Label(locales.MixCoverUse(t.Title))
				track := t
				b.OnClick(func() {
					cv.open.Set(false)
					s.coverOfTrack(id, title, track)
				})
				b.Children(func() { s.cover("mix-cover-art-"+count(i), t.Artwork, 72, false) })
			}
		})
	}, func() {
		id, title, chosen := cv.id, cv.title, cv.chosen
		if chosen {
			s.dialogButton("mix-cover-songs", locales.MixCoverSongs(), false).OnClick(func() {
				cv.open.Set(false)
				s.useSongsCovers(id, title)
			})
		}
		s.dialogButton("mix-cover-cancel", locales.MixCoverCancel(), false).OnClick(func() {
			cv.open.Set(false)
		})
		s.dialogButton("mix-cover-file", locales.MixCoverChooseImage(), true).OnClick(func() {
			cv.open.Set(false)
			s.coverOfFile(id, title)
		})
	})
}

// songCovers are the first of tracks with a cover each, one a cover.
func songCovers(tracks []media.Track) []media.Track {
	var out []media.Track
	var seen []string
	for _, t := range tracks {
		u := artworkURL(t.Artwork, 72)
		if u == "" || slices.Contains(seen, u) {
			continue
		}
		seen = append(seen, u)
		out = append(out, t)
		if len(out) == coverChoices {
			break
		}
	}
	return out
}

// coverOfFile asks for an image file, beside the main thread, and makes
// the cover of the mix of cv of the one the user chooses.
func (s *shell) coverOfFile(id, title string) {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.MixCoverChooseFor(title),
			Filters: []mygo.FileFilter{{Name: locales.MixCoverImages(), Extensions: []string{"png", "jpg", "jpeg", "gif", "webp"}}}})
		if err == nil && len(paths) == 0 {
			return
		}
		if err == nil {
			err = s.svc.Collection.SetMixCover(id, paths[0])
		}
		s.coverChanged(id, title, err)
	}()
}

// coverOfTrack makes the cover of the mix of cv of the cover of t, one of
// its tracks, beside the main thread: it may download.
func (s *shell) coverOfTrack(id, title string, t media.Track) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		s.coverChanged(id, title, s.svc.Collection.SetMixCoverOf(ctx, id, t))
	}()
}

// useSongsCovers gives the mix of cv its tracks' covers again.
func (s *shell) useSongsCovers(id, title string) {
	if err := s.svc.Collection.UseSongsCovers(id); err != nil {
		s.notes = append(s.notes, noticeOf(err))
		return
	}
	s.refetch("playlist:" + id)
	s.notes = append(s.notes, notice(locales.MixCoverSongsAgain(title)))
}

// coverChanged tells how changing the cover of the mix of cv went, from
// any goroutine, and has its page show the new one.
func (s *shell) coverChanged(id, title string, err error) {
	s.update(func() {
		if err != nil {
			if title == "" {
				title = id
			}
			s.notes = append(s.notes, player.Notice{Message: locales.MixCoverFailed(title, err.Error()), Error: true})
			return
		}
		s.refetch("playlist:" + id)
		if title == "" {
			title = id
		}
		s.notes = append(s.notes, notice(locales.MixCoverChanged(title)))
	})
}

// mixCoverFile returns the file of the cover chosen for a mix, by its
// address, for the windows to show.
func (s *shell) mixCoverFile(url string) (string, bool) { return s.svc.Collection.MixCoverFile(url) }
