package main

// Editing the tags of the music on this computer (#339): Edit info… and
// Move to album… in the menu of a song on this computer, and Edit album…
// in the menu of an album of it. Each opens its dialog once MixMusic knows
// it can change the files: a file that is read-only, in a folder it can't
// write in, or of a kind whose tags it doesn't write, as WAV, says so
// instead. internal/app's LocalFiles writes each file safely, has the
// library read it again at once, and the queue show it.

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/tagwrite"
	"github.com/fzn0x/mixmusic/locales"
)

// tagDialogs are the dialogs that change tags, and seq counts their
// openings, so that what a write tells once it's done goes to the dialog
// that asked for it, if it's still open.
type tagDialogs struct {
	edit tagEditor
	move albumMover
	seq  int
}

// tagForm is the text of the fields of Edit info… and Edit album….
type tagForm struct {
	title, artists, album, albumArtists, track, disc, year, genre string
}

// tagEditor is the dialog of Edit info… of a song, or of Edit album…: the
// songs it changes, by their IDs, and the name it gives them; the album
// they were on, which its page may show; the form, and as it opened; the
// cover the files are to hold, which coverURL shows, nil for none, and
// coverSet once the user chose another or took it away; and while it
// writes, how many songs it wrote, and why the last save failed.
type tagEditor struct {
	open     ui.Signal[bool]
	album    bool
	ids      []string
	name     string
	from     string
	form     tagForm
	was      tagForm
	cover    ui.Signal[*tagwrite.Picture]
	coverURL ui.Signal[string]
	coverSet bool
	saving   ui.Signal[bool]
	done     ui.Signal[int]
	problem  ui.Signal[string]
	seq      int
}

// albumMover is the dialog of Move to album…: the song it moves, the
// search of the albums, the albums it found of the index's version, the
// one chosen, "" while the search names a new one, what moving there
// writes besides, and while it writes, why the last move failed.
type albumMover struct {
	open    ui.Signal[bool]
	track   media.Track
	query   ui.Signal[string]
	shownQ  string
	version uint64
	found   []media.Album
	chosen  ui.Signal[string]
	note    ui.Signal[string]
	saving  ui.Signal[bool]
	problem ui.Signal[string]
	seq     int
}

// moveChoices is how many albums Move to album… shows at once.
const moveChoices = 8

// tagItems are the items of the menu of a song on this computer that
// change its tags. The mini player has none: its window is too small for
// their dialogs.
func (s *shell) tagItems(m *ui.Menu, t media.Track) {
	if s.mini.win != nil || t.Source != media.SourceFile {
		return
	}
	m.Item(locales.LocalTagsEditInfoItem()).OnClick(func() {
		s.editInfo(t)
	})
	m.Item(locales.LocalTagsMoveToAlbumItem()).OnClick(func() {
		s.moveToAlbum(t)
	})
}

// editAlbumOf is Edit album… in the menu of the page of an album on this
// computer, of its tracks.
func (s *shell) editAlbumOf(m *ui.Menu, source media.Source, tracks []media.Track) {
	if source != media.SourceFile || len(tracks) == 0 || tracks[0].Album == nil {
		return
	}
	s.editAlbumItem(m, media.Album{ID: tracks[0].Album.ID, Source: source})
}

// editAlbumItem is Edit album… in the menu of an album on this computer.
func (s *shell) editAlbumItem(m *ui.Menu, a media.Album) {
	if s.mini.win != nil || a.Source != media.SourceFile {
		return
	}
	m.Item(locales.LocalTagsEditAlbumItem()).OnClick(func() {
		s.editAlbum(a.ID)
	})
}

// editInfo reads the tags of the file of t, beside the main thread, and
// opens Edit info… with them, or tells why they can't be changed.
func (s *shell) editInfo(t media.Track) {
	go func() {
		ft, err := s.svc.LocalFiles.EditableTags(t.ID)
		s.update(func() {
			if err != nil {
				s.pushNote(noticeOf(err))
				return
			}
			s.tagDialogs.seq++
			e := &s.tagDialogs.edit
			form := formOf(ft.Tags)
			from := ""
			if t.Album != nil {
				from = t.Album.ID
			}
			e.album, e.ids, e.name, e.from = false, []string{t.ID}, t.Title, from
			e.form, e.was, e.coverSet, e.seq = form, form, false, s.tagDialogs.seq
			e.cover.Set(ft.Tags.Cover)
			e.coverURL.Set(ft.CoverURL)
			e.saving.Set(false)
			e.done.Set(0)
			e.problem.Set("")
			e.open.Set(true)
		})
	}()
}

// editAlbum reads the album of id and the tags its songs share, beside
// the main thread, and opens Edit album… with them, or tells why its
// songs can't be changed.
func (s *shell) editAlbum(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		a, err := s.svc.Catalog.Album(ctx, id)
		var ids []string
		for _, t := range a.Tracks {
			ids = append(ids, t.ID)
		}
		if err == nil && len(ids) == 0 {
			err = errors.New(locales.LocalTagsNoSongs())
		}
		if err == nil {
			err = s.svc.LocalFiles.Editable(ids)
		}
		var tags tagwrite.Tags
		url := ""
		if err == nil {
			ft, ferr := s.svc.LocalFiles.AlbumTags(a)
			tags, url, err = ft.Tags, ft.CoverURL, ferr
		}
		s.update(func() {
			if err != nil {
				s.pushNote(noticeOf(err))
				return
			}
			s.tagDialogs.seq++
			e := &s.tagDialogs.edit
			form := formOf(tags)
			e.album, e.ids, e.name, e.from = true, ids, a.Title, id
			e.form, e.was, e.coverSet, e.seq = form, form, false, s.tagDialogs.seq
			e.cover.Set(tags.Cover)
			e.coverURL.Set(url)
			e.saving.Set(false)
			e.done.Set(0)
			e.problem.Set("")
			e.open.Set(true)
		})
	}()
}

// formOf is the form of tags: several artists apart by "; ".
func formOf(t tagwrite.Tags) tagForm {
	number := func(n int) string {
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	return tagForm{title: t.Title, artists: strings.Join(t.Artists, "; "), album: t.Album,
		albumArtists: strings.Join(t.AlbumArtists, "; "), track: number(t.Track), disc: number(t.Disc),
		year: number(t.Year), genre: t.Genre}
}

// tags reads the form back: the tags of the fields that differ from was,
// which a save writes, or why it can't be saved.
func (f tagForm) tags(was tagForm) (tagwrite.Tags, tagwrite.Fields, error) {
	var t tagwrite.Tags
	var fields tagwrite.Fields
	differs := func(a, b string) bool { return strings.TrimSpace(a) != strings.TrimSpace(b) }
	number := func(s string, bad func(least, most int) string, least, most int) (int, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, nil
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < least || n > most {
			return 0, errors.New(bad(least, most))
		}
		return n, nil
	}
	if differs(f.title, was.title) {
		t.Title, fields = strings.TrimSpace(f.title), fields|tagwrite.Title
	}
	if differs(f.artists, was.artists) {
		t.Artists, fields = splitNames(f.artists), fields|tagwrite.Artists
	}
	if differs(f.album, was.album) {
		t.Album, fields = strings.TrimSpace(f.album), fields|tagwrite.Album
	}
	if differs(f.albumArtists, was.albumArtists) {
		t.AlbumArtists, fields = splitNames(f.albumArtists), fields|tagwrite.AlbumArtists
	}
	var err error
	if differs(f.track, was.track) {
		if t.Track, err = number(f.track, locales.LocalTagsTrackRange, 1, 9999); err != nil {
			return t, 0, err
		}
		fields |= tagwrite.Track
	}
	if differs(f.disc, was.disc) {
		if t.Disc, err = number(f.disc, locales.LocalTagsDiscRange, 1, 9999); err != nil {
			return t, 0, err
		}
		fields |= tagwrite.Disc
	}
	if differs(f.year, was.year) {
		if t.Year, err = number(f.year, locales.LocalTagsYearRange, 1000, 9999); err != nil {
			return t, 0, err
		}
		fields |= tagwrite.Year
	}
	if differs(f.genre, was.genre) {
		t.Genre, fields = strings.TrimSpace(f.genre), fields|tagwrite.Genre
	}
	return t, fields, nil
}

// splitNames are the names of a field of several, apart by ";".
func splitNames(s string) []string {
	var out []string
	for _, n := range strings.Split(s, ";") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// tagDialog shows Edit info… or Edit album…, over the window.
func (s *shell) tagDialog() {
	e := &s.tagDialogs.edit
	k := &s.lk
	ui.Show(&e.open, func() {
		title := locales.LocalTagsEditInfoTitle()
		if e.album {
			title = locales.LocalTagsEditAlbumTitle()
		}
		save := func() {
			if !e.saving.Peek() {
				s.saveTags()
			}
		}
		s.dialog(&e.open, dialogOptions{key: "tags", title: title, width: 560, alert: e.saving.Peek()}, func() {
			about := locales.LocalTagsAboutSong(e.name)
			if e.album {
				about = locales.LocalTagsAboutAlbum(len(e.ids), e.name)
			}
			ui.Text(about).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
			ui.Column().Style(style.Gap(12)).Children(func() {
				field := func(key, label string, value *string, width float32, focus bool) {
					ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
						ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(112), style.NoShrink(true))
						sig := ui.NewSignal(*value)
						input := keyboard(ui.TextInputBase(sig), fieldFind).OnChange(func() {
							*value = sig.Peek()
						}).OnSubmit(save)
						in := input.Key("tags-" + key).Label(label).Style(style.Width(width))
						if focus {
							in.AutoFocus()
						}
					})
				}
				if !e.album {
					field("title", locales.LocalTagsTitle(), &e.form.title, 360, true)
					field("artists", locales.LocalTagsArtists(), &e.form.artists, 360, false)
				}
				field("album", locales.LocalTagsAlbum(), &e.form.album, 360, e.album)
				field("album-artists", locales.LocalTagsAlbumArtist(), &e.form.albumArtists, 360, false)
				ui.Text(locales.LocalTagsSeparate()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.Margin(0, 0, 0, 128))
				if !e.album {
					field("track", locales.LocalTagsTrack(), &e.form.track, 96, false)
					field("disc", locales.LocalTagsDisc(), &e.form.disc, 96, false)
				}
				field("year", locales.LocalTagsYear(), &e.form.year, 96, false)
				if !e.album {
					field("genre", locales.LocalTagsGenre(), &e.form.genre, 360, false)
				}
				s.tagCover(e)
			})
			ui.Show(func() bool { return e.problem.Get() != "" }, func() {
				ui.Text(func() string { return e.problem.Get() }).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
			})
		}, func() {
			s.dialogButton("tags-cancel", locales.LibraryCancel(), false).Disabled(func() bool { return e.saving.Get() }).OnClick(func() {
				e.open.Set(false)
			})
			ui.DynamicOn(func() string {
				if e.saving.Get() {
					if len(e.ids) > 1 {
						return locales.LocalTagsSavingCount(e.done.Get()+1, len(e.ids))
					}
					return locales.LocalTagsSaving()
				}
				return locales.LibrarySave()
			}, func(label string) {
				s.dialogButton("tags-save", label, true).Disabled(func() bool { return e.saving.Get() }).OnClick(save)
			})
		})
	})
}

// tagCover is the cover of the dialog of e: the one the files are to
// hold, a way to choose another, and one to take it away.
func (s *shell) tagCover(e *tagEditor) {
	k := &s.lk
	ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
		ui.Text(locales.LocalTagsCover()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Width(112), style.NoShrink(true))
		ui.Show(func() bool { return e.cover.Get() != nil }, func() {
			ui.DynamicOn(e.coverURL.Get, func(url string) {
				s.cover("tags-cover-art", []media.Image{{URL: url}}, 72, false)
			})
		}, func() {
			ui.Text(locales.LocalTagsNone()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		ui.Column().Style(style.Gap(8)).Children(func() {
			s.dialogButton("tags-cover-choose", locales.LocalTagsChooseImage(), false).Disabled(func() bool { return e.saving.Get() }).OnClick(func() {
				s.chooseTagCover(e.seq)
			})
			ui.Show(func() bool { return e.cover.Get() != nil }, func() {
				s.dialogButton("tags-cover-remove", locales.LocalTagsRemoveCover(), false).Disabled(func() bool { return e.saving.Get() }).OnClick(func() {
					e.cover.Set(nil)
					e.coverURL.Set("")
					e.coverSet = true
				})
			})
		})
	})
}

// chooseTagCover asks for an image file, beside the main thread, which the
// dialog of seq then shows as the cover to write: a JPEG or PNG image of
// at most 10 MB.
func (s *shell) chooseTagCover(seq int) {
	win := s.win
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{Parent: win, Title: locales.LocalTagsChooseCoverTitle(),
			Filters: []mygo.FileFilter{{Name: locales.LocalTagsImages(), Extensions: []string{"jpg", "jpeg", "png"}}}})
		if err == nil && len(paths) == 0 {
			return
		}
		var pic tagwrite.Picture
		url := ""
		if err == nil {
			pic, url, err = s.svc.LocalFiles.CoverOf(paths[0])
		}
		s.update(func() {
			e := &s.tagDialogs.edit
			if !e.open.Peek() || e.seq != seq {
				return
			}
			if err != nil {
				e.problem.Set(locales.LocalTagsBadImage(err.Error()))
				return
			}
			e.cover.Set(&pic)
			e.coverURL.Set(url)
			e.coverSet = true
			e.problem.Set("")
		})
	}()
}

// saveTags writes what the dialog changed, beside the main thread: the
// fields that differ from those it opened with.
func (s *shell) saveTags() {
	e := &s.tagDialogs.edit
	t, fields, err := e.form.tags(e.was)
	if err != nil {
		e.problem.Set(err.Error())
		return
	}
	if e.coverSet {
		t.Cover, fields = e.cover.Peek(), fields|tagwrite.Cover
	}
	if fields == 0 {
		e.open.Set(false)
		return
	}
	e.saving.Set(true)
	e.done.Set(0)
	e.problem.Set("")
	seq, ids, name, album, from := e.seq, slices.Clone(e.ids), e.name, e.album, e.from
	go func() {
		n, err := s.svc.LocalFiles.EditTags(ids, t, fields, func(done int) {
			s.update(func() {
				if e := &s.tagDialogs.edit; e.seq == seq {
					e.done.Set(done)
				}
			})
		})
		s.update(func() {
			e := &s.tagDialogs.edit
			mine := e.open.Peek() && e.seq == seq
			if mine {
				e.saving.Set(false)
			}
			if n > 0 {
				s.retagged(ids, from)
			}
			switch {
			case err != nil && mine:
				msg := sentenceOf(err.Error())
				if n > 0 {
					msg = locales.LocalTagsSavedSome(n, len(ids), msg)
				}
				e.problem.Set(msg)
			case err != nil:
				s.pushNote(noticeOf(err))
			case album:
				if mine {
					e.open.Set(false)
				}
				s.pushNote(notice(locales.LocalTagsSavedAlbum(name, n)))
			default:
				if mine {
					e.open.Set(false)
				}
				s.pushNote(notice(locales.LocalTagsSavedTags(name)))
			}
		})
	}()
}

// sentenceOf is text as a sentence: its first letter capital, and a full
// stop at its end.
func sentenceOf(text string) string {
	if text == "" {
		return text
	}
	text = strings.ToUpper(text[:1]) + text[1:]
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}

// retagged has the pages shown take in the songs of ids whose tags
// changed: the albums and artists of this computer ask the library again,
// and the page of the album from, which they were on, shows the album
// they're on now, should it have gone.
func (s *shell) retagged(ids []string, from string) {
	for key := range s.shown {
		if strings.HasPrefix(key, "album:"+string(media.SourceFile)+":") || strings.HasPrefix(key, "artist:"+string(media.SourceFile)+":") {
			s.refetch(key)
		}
	}
	if from == "" || s.router.Path() != albumPath(from) {
		return
	}
	if slices.ContainsFunc(s.svc.LocalFiles.Albums(), func(a media.Album) bool { return a.ID == from }) {
		return
	}
	for _, t := range s.svc.LocalFiles.Tracks() {
		if t.ID == ids[0] && t.Album != nil {
			s.navigate(albumPath(t.Album.ID))
			return
		}
	}
}

// moveToAlbum opens Move to album… of t, once MixMusic knows it can
// change its file, beside the main thread, or tells why it can't.
func (s *shell) moveToAlbum(t media.Track) {
	go func() {
		err := s.svc.LocalFiles.Editable([]string{t.ID})
		s.update(func() {
			if err != nil {
				s.pushNote(noticeOf(err))
				return
			}
			s.tagDialogs.seq++
			mv := &s.tagDialogs.move
			mv.track, mv.seq, mv.shownQ, mv.version, mv.found = t, s.tagDialogs.seq, "", 0, nil
			mv.query.Set("")
			mv.chosen.Set("")
			mv.note.Set("")
			mv.saving.Set(false)
			mv.problem.Set("")
			mv.open.Set(true)
		})
	}()
}

// moveFound returns the albums of the library the search of mv finds, but
// the song's own: searched again only once the search or the library
// changed, not in each frame.
func (s *shell) moveFound(mv *albumMover) []media.Album {
	v := s.svc.LocalFiles.Version()
	q := mv.query.Get()
	if mv.found != nil && mv.shownQ == q && mv.version == v {
		return mv.found
	}
	mv.shownQ, mv.version, mv.found = q, v, []media.Album{}
	words := strings.Fields(fold(q))
	for _, a := range s.svc.LocalFiles.Albums() {
		if mv.track.Album != nil && a.ID == mv.track.Album.ID {
			continue
		}
		text := fold(a.Title + " " + names(a.Artists))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			mv.found = append(mv.found, a)
			if len(mv.found) == moveChoices {
				break
			}
		}
	}
	return mv.found
}

// moveDialog shows Move to album…: a search of the library's albums, those
// it finds, of which the user chooses one, or a new album the search
// names.
func (s *shell) moveDialog() {
	mv := &s.tagDialogs.move
	k := &s.lk
	ui.Show(&mv.open, func() {
		ready := func() bool {
			return !mv.saving.Get() && (mv.chosen.Get() != "" || strings.TrimSpace(mv.query.Get()) != "")
		}
		move := func() {
			if ready() {
				s.moveSong()
			}
		}
		s.dialog(&mv.open, dialogOptions{key: "move-album", title: locales.LocalTagsMoveTitle(), width: 520, alert: mv.saving.Peek()}, func() {
			ui.Text(locales.LocalTagsMoveAbout(mv.track.Title)).
				Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
			input := keyboard(ui.TextInputBase(&mv.query), fieldFind).OnChange(func() {
				found := s.moveFound(mv)
				if chosen := mv.chosen.Peek(); chosen != "" && !slices.ContainsFunc(found, func(a media.Album) bool { return a.ID == chosen }) {
					mv.chosen.Set("")
					mv.note.Set("")
				}
			}).OnSubmit(move)
			input.Key("move-album-find").AutoFocus().Label(locales.LocalTagsAlbum()).
				Placeholder(k.sentence(locales.LocalTagsFindAlbum())).Style(style.Width(400))
			found := ui.NewMemoFunc(func() []media.Album { return s.moveFound(mv) }, nil)
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.For(found, func(a media.Album) string { return a.ID }, func(a media.Album) {
					b := s.buttonBase().Style(
						style.Radius(k.radiusSm), style.Padding(8, 12), style.Justify(style.Start), style.Cursor(style.CursorPointer),
						style.BorderWidth(2), style.BorderColor(style.Transparent),
						style.Hover(style.Background(k.surface2)),
						style.When(func() bool { return mv.chosen.Get() == a.ID }, style.Background(k.surface2), style.BorderColor(k.accent)),
					).Label(a.Title + ", " + names(a.Artists))
					b.OnClick(func() {
						if !mv.saving.Peek() {
							mv.chosen.Set(a.ID)
							mv.note.Set(s.moveNote(mv.track, a))
						}
					})
					b.Children(func() {
						ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
							s.cover("move-album-art-"+a.ID, a.Artwork, 40, false)
							ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								ui.Text(a.Title).Style(style.FontSize(k.bodySize()), style.MaxLines(1))
								ui.Text(names(a.Artists)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1))
							})
						})
					})
				})
			})
			ui.Show(func() bool {
				q := strings.TrimSpace(mv.query.Get())
				return len(found.Get()) == 0 && q != ""
			}, func() {
				ui.Text(locales.LocalTagsNoAlbum()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			ui.Show(func() bool { return mv.note.Get() != "" }, func() {
				ui.Text(func() string { return mv.note.Get() }).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
			ui.Show(func() bool { return mv.problem.Get() != "" }, func() {
				ui.Text(func() string { return mv.problem.Get() }).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
			})
		}, func() {
			s.dialogButton("move-album-cancel", locales.LibraryCancel(), false).Disabled(func() bool { return mv.saving.Get() }).OnClick(func() {
				mv.open.Set(false)
			})
			ui.DynamicOn(func() string {
				if mv.saving.Get() {
					return locales.LocalTagsMoving()
				}
				if mv.chosen.Get() != "" {
					return locales.LocalTagsMove()
				}
				return locales.LocalTagsMoveNew()
			}, func(label string) {
				s.dialogButton("move-album-ok", label, true).Disabled(func() bool { return !ready() }).OnClick(move)
			})
		})
	})
}

// moveNote tells what moving t to the album a writes besides its album:
// of an album its folder groups, whose songs have no album artist, from
// another folder, the album artist they all take.
func (s *shell) moveNote(t media.Track, a media.Album) string {
	plan, err := s.svc.LocalFiles.MovePlan(t.ID, a.ID)
	if err != nil || len(plan.Others) == 0 {
		return ""
	}
	return locales.LocalTagsMoveNote(a.Title, strings.Join(plan.AlbumArtists, ", "))
}

// moveSong moves the song of the dialog, beside the main thread, to the
// album chosen, or to a new one of the search's name.
func (s *shell) moveSong() {
	mv := &s.tagDialogs.move
	mv.saving.Set(true)
	mv.problem.Set("")
	if mv.chosen.Get() == "" {
		mv.note.Set("")
	}
	seq, t, chosen, title := mv.seq, mv.track, mv.chosen.Get(), strings.TrimSpace(mv.query.Get())
	for _, a := range mv.found {
		if a.ID == chosen {
			title = a.Title
		}
	}
	from := ""
	if t.Album != nil {
		from = t.Album.ID
	}
	go func() {
		var err error
		if chosen != "" {
			err = s.svc.LocalFiles.MoveToAlbum(t.ID, chosen)
		} else {
			err = s.svc.LocalFiles.MoveToNewAlbum(t.ID, title)
		}
		s.update(func() {
			mv := &s.tagDialogs.move
			mine := mv.open.Peek() && mv.seq == seq
			if mine {
				mv.saving.Set(false)
			}
			switch {
			case err != nil && mine:
				mv.problem.Set(sentenceOf(err.Error()))
			case err != nil:
				s.pushNote(noticeOf(err))
			default:
				if mine {
					mv.open.Set(false)
				}
				s.retagged([]string{t.ID}, from)
				s.pushNote(notice(locales.LocalTagsMoved(t.Title, title)))
			}
		})
	}()
}
