package main

// Downloads: the tracks, albums, playlists and mixes the user downloads to
// play without the network, their marks on the tracks' rows, and their
// page in the library.

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// bigDownload is how many tracks, or bytes, a download takes before
// MixMusic asks first.
const (
	bigDownload      = 100
	bigDownloadBytes = 1 << 30
)

// downloadable reports whether t downloads: a track of YouTube Music, or
// a Spotify track, as its recording there, but a live stream, which has no
// file to keep, once playback or a download found it live.
func (s *shell) downloadable(t media.Track) bool {
	return (t.Source == media.SourceYouTube || t.Source == media.SourceSpotify) && !s.kept.Live(t.ID)
}

// anyDownloadable reports whether a track of tracks downloads, at the cost
// of one, as a rule: for the head of a page, in each frame.
func (s *shell) anyDownloadable(tracks []media.Track) bool {
	for _, t := range tracks {
		if s.downloadable(t) {
			return true
		}
	}
	return false
}

// downloadableOf is the tracks of tracks that download.
func (s *shell) downloadableOf(tracks []media.Track) []media.Track {
	out := make([]media.Track, 0, len(tracks))
	for _, t := range tracks {
		if s.downloadable(t) {
			out = append(out, t)
		}
	}
	return out
}

// confirmDownload runs run, which downloads tracks, after asking when they
// are many, or take a gigabyte or so.
func (s *shell) confirmDownload(tracks []media.Track, run func()) {
	size, big := s.downloadSize(tracks)
	if !big {
		run()
		return
	}
	s.ask(locales.DownloadsConfirmTitle(len(tracks)), locales.DownloadsConfirmMessage(byteSize(size)),
		locales.DownloadsConfirmOK(), run)
}

// downloadSize is about how many bytes tracks take, downloaded, and
// whether they're as many, or as big, as MixMusic asks before downloading.
func (s *shell) downloadSize(tracks []media.Track) (size int64, big bool) {
	size = s.svc.Downloads.Estimate(tracks)
	return size, len(tracks) > bigDownload || size >= bigDownloadBytes
}

// download downloads tracks on their own, telling what downloads.
func (s *shell) download(tracks []media.Track) {
	tracks = s.downloadableOf(tracks)
	if len(tracks) == 0 {
		return
	}
	s.confirmDownload(tracks, func() {
		s.svc.Downloads.Add(tracks)
		msg := locales.DownloadsStarting(len(tracks))
		if len(tracks) == 1 {
			msg = locales.DownloadsStartingTrack(tracks[0].Title)
			if tracks[0].Source == media.SourceSpotify {
				msg = locales.DownloadsStartingTrackSpotify(tracks[0].Title)
			}
		}
		s.notes = append(s.notes, notice(msg))
	})
}

// downloadItems are the items of a track's menu that download it, stop its
// download, or remove it.
func (s *shell) downloadItems(m *ui.Menu, t media.Track) {
	if !s.downloadable(t) {
		return
	}
	switch s.kept.State(t.ID).Kind {
	case downloads.Done:
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.DownloadsMenuRemove()).OnClick(func() {
			s.svc.Downloads.Remove(t.ID)
			s.notes = append(s.notes, notice(locales.DownloadsRemoved(t.Title)))
		})
	case downloads.Waiting, downloads.Downloading:
		m.Item(locales.DownloadsMenuCancel()).OnClick(func() {
			s.svc.Downloads.Remove(t.ID)
		})
	case downloads.Failed:
		m.Item(locales.DownloadsMenuRetry()).OnClick(func() {
			s.svc.Downloads.Retry(t.ID)
		})
		m.Item(locales.DownloadsMenuCancel()).OnClick(func() {
			s.svc.Downloads.Remove(t.ID)
		})
	default:
		m.Item(locales.DownloadsMenuDownload()).OnClick(func() {
			s.download([]media.Track{t})
		})
	}
}

// downloadHead is what downloads with an album, a playlist, a mix or the
// liked songs: the collection, and the tracks its page holds now.
type downloadHead struct {
	c      downloads.Collection
	tracks []media.Track
}

func albumDownload(a media.Album) *downloadHead {
	return &downloadHead{c: downloads.Collection{ID: "album:" + a.ID, Kind: "album", Title: a.Title, Source: a.Source,
		Artwork: a.Artwork, Total: a.TrackCount}, tracks: a.Tracks}
}

func playlistDownload(p media.Playlist) *downloadHead {
	kind := "playlist"
	if p.Source == media.SourceLocal {
		kind = "mix"
	}
	return &downloadHead{c: downloads.Collection{ID: "playlist:" + p.ID, Kind: kind, Title: p.Title, Source: p.Source,
		Artwork: p.Artwork, Total: p.TrackCount}, tracks: p.Tracks}
}

// shownTitle is the collection's title as the interface shows it: liked
// songs keep "Liked songs" in the downloads' index, and show it translated.
func shownTitle(id, title string) string {
	if id == "liked" {
		return locales.RailLikedSongs()
	}
	return title
}

func likedDownload(liked []media.Track) *downloadHead {
	return &downloadHead{c: downloads.Collection{ID: "liked", Kind: "liked", Title: "Liked songs", Source: media.SourceLocal}, tracks: liked}
}

// downloadAction is where the download of a collection is, as its head's
// button and its menu say, and what choosing it does.
type downloadAction struct {
	label, item string
	done        bool
	run         func()
}

// downloadOf tells where the download of d is: not asked for, under way,
// missing tracks its page holds now, or done.
func (s *shell) downloadOf(d *downloadHead) downloadAction {
	v, held := s.kept.Collection(d.c.ID)
	title := shownTitle(d.c.ID, d.c.Title)
	remove := func(question string) func() {
		return func() {
			s.ask(locales.DownloadsRemoveTitle(), question, locales.LibraryRemove(), func() {
				s.svc.Downloads.RemoveCollection(d.c.ID)
				s.notes = append(s.notes, notice(locales.DownloadsRemoved(title)))
			})
		}
	}
	switch {
	case !held:
		return downloadAction{locales.DownloadsButtonDownload(), locales.DownloadsMenuDownload(), false, func() { s.downloadCollection(d) }}
	case v.Waiting > 0:
		return downloadAction{locales.DownloadsButtonProgress(v.Kept, len(v.Tracks)), locales.DownloadsMenuCancel(), false,
			remove(locales.DownloadsStopQuestion(title))}
	}
	if more := s.missing(d); more > 0 {
		return downloadAction{locales.DownloadsButtonMore(more), locales.DownloadsMenuMore(more), false,
			func() { s.downloadCollection(d) }}
	}
	return downloadAction{locales.DownloadsButtonDone(), locales.DownloadsMenuRemove(), true,
		remove(locales.DownloadsRemoveQuestion(title))}
}

// missingMemo is how many tracks of a page its download misses, as counted
// last: of the snapshot of version, for the tracks starting at first.
type missingMemo struct {
	version uint64
	first   *media.Track
	n, of   int
}

// missing counts the tracks of d's page, a collection downloaded, that its
// download doesn't hold or failed to download, which downloading it again
// downloads: once for each change of the downloads, not in each frame, as
// a playlist holds thousands. Those it holds that the page no longer does
// don't count, as downloading it again doesn't try them.
func (s *shell) missing(d *downloadHead) int {
	var first *media.Track
	if len(d.tracks) > 0 {
		first = &d.tracks[0]
	}
	v := s.kept.Version()
	if m, ok := s.missingMemos[d.c.ID]; ok && m.version == v && m.first == first && m.of == len(d.tracks) {
		return m.n
	}
	tracks := s.downloadableOf(d.tracks)
	n := s.kept.Missing(d.c.ID, tracks)
	for _, t := range tracks {
		if s.kept.State(t.ID).Kind == downloads.Failed {
			n++
		}
	}
	s.missingMemos[d.c.ID] = missingMemo{version: v, first: first, n: n, of: len(d.tracks)}
	return n
}

// downloadCollection downloads the tracks of d's page, as its collection.
func (s *shell) downloadCollection(d *downloadHead) {
	tracks := s.downloadableOf(d.tracks)
	if len(tracks) == 0 {
		s.notes = append(s.notes, notice(locales.DownloadsNothing()))
		return
	}
	s.confirmDownload(tracks, func() {
		s.svc.Downloads.AddCollection(d.c, tracks)
		msg := locales.DownloadsCollection(shownTitle(d.c.ID, d.c.Title))
		if d.c.Total > len(d.tracks) {
			msg = locales.DownloadsCollectionPartial(shownTitle(d.c.ID, d.c.Title), len(d.tracks), d.c.Total)
		}
		s.notes = append(s.notes, notice(msg))
	})
}

// downloadButton is the button of a collection's head that downloads it.
// The tracks added to the collection downloaded download first, as the
// page shows them (syncDownload).
func (s *shell) downloadButton(d *downloadHead) {
	s.syncDownload(d)
	a := s.downloadOf(d)
	s.button("head-download", a.label, a.done).OnClick(func() {
		a.run()
	})
}

// withDownload adds the download of d to menu, a collection's.
func (s *shell) withDownload(menu func(m *ui.Menu), d *downloadHead) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		menu(m)
		if !s.anyDownloadable(d.tracks) {
			return
		}
		m.Separator()
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		if a := s.downloadOf(d); m.Item(a.item).Chosen() {
			a.run()
		}
	}
}

// downloadAlbum and downloadPlaylist fetch what a collection holds, and
// download it.
func (s *shell) downloadAlbum(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		a, err := s.svc.Catalog.Album(ctx, id)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.downloadCollection(albumDownload(a))
		})
	}()
}

func (s *shell) downloadPlaylist(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), wholeWait)
		defer cancel()
		p, err := s.svc.Catalog.Playlist(ctx, id)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.downloadCollection(playlistDownload(p))
		})
	}()
}

// downloadMark tells, after a track's source mark, where its download is:
// downloaded, waiting, downloading as a ring that fills, or failed, with
// the reason in its label and tooltip. It takes its room in every row
// while the downloads hold anything, so that the columns stay in line, and
// none otherwise.
func (s *shell) downloadMark(key string, t media.Track, on bool) {
	if !s.kept.Any() {
		return
	}
	k := &s.lk
	st := s.kept.State(t.ID)
	box := ui.Box().Key(key).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
	// The current row is flooded with the accent, or, with tonal controls,
	// filled quieter: the mark takes the inks that read there, as the
	// source mark does.
	ink, track, accent, danger := k.muted, k.muted.Alpha(0.5), k.accent, k.danger
	switch {
	case on && k.tonal:
		ink, track, accent = k.selectedSub, k.selectedSub.Alpha(0.4), k.selectedText
	case on:
		ink, track, accent, danger = k.accentText, k.accentText.Alpha(0.4), k.accentText, k.accentText
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch st.Kind {
	case downloads.Done:
		box.Label(locales.DownloadsMarkDone()).Tooltip(locales.DownloadsMarkDone()).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("download")).Style(style.FontSize(13), style.TextColor(ink))
		})
	case downloads.Waiting:
		box.Label(locales.DownloadsMarkWaiting()).Tooltip(locales.DownloadsMarkWaiting()).Draw(func(p *ui.Painter, r ui.Rect) {
			var ring ui.Path
			ring.Circle(r.X+7, r.Y+7, 5.5)
			p.StrokePath(&ring, 1.5, track)
		})
	case downloads.Downloading:
		label := locales.DownloadsDownloading()
		if st.Progress >= 0 {
			label = locales.DownloadsMarkProgress(int(math.Round(st.Progress * 100)))
		}
		v := float32(max(st.Progress, 0.04))
		box.Label(label).Tooltip(label).Draw(func(p *ui.Painter, r ui.Rect) {
			var ring, arc ui.Path
			ring.Circle(r.X+7, r.Y+7, 5.5)
			p.StrokePath(&ring, 1.5, track)
			circleFromTop(&arc, r.X+7, r.Y+7, 5.5)
			arc.Trim(0, v)
			p.StrokePath(&arc, 1.5, accent)
		})
	case downloads.Failed:
		label := locales.DownloadsMarkFailed(st.Why)
		box.Label(label).Tooltip(label).Children(func() {
			// TODO(mygo 1.0): .TextColor(danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("alert")).Style(style.FontSize(13), style.TextColor(danger))
		})
	}
}

// circleFromTop adds a circle to p, drawn clockwise from its top, as a
// ring of progress fills.
func circleFromTop(p *ui.Path, cx, cy, r float32) {
	const k = 0.5522847498
	p.MoveTo(cx, cy-r)
	p.CubeTo(cx+r*k, cy-r, cx+r, cy-r*k, cx+r, cy)
	p.CubeTo(cx+r, cy+r*k, cx+r*k, cy+r, cx, cy+r)
	p.CubeTo(cx-r*k, cy+r, cx-r, cy+r*k, cx-r, cy)
	p.CubeTo(cx-r, cy-r*k, cx-r*k, cy-r, cx, cy-r)
}

// downloadsView is the downloaded tracks the page lists, as made last: of
// the snapshot of version, all of them or those of the collection of.
type downloadsView struct {
	version uint64
	of      string
	tracks  []media.Track
}

// downloadedTracks returns the tracks downloaded, or those of the
// collection the page shows, made again only once the downloads change.
func (s *shell) downloadedTracks() []media.Track {
	v := s.kept.Version()
	if s.downloadsList.version == v && s.downloadsList.of == s.downloadsOf && s.downloadsList.tracks != nil {
		return s.downloadsList.tracks
	}
	tracks := s.kept.Tracks()
	if col, ok := s.kept.Collection(s.downloadsOf); ok {
		tracks = make([]media.Track, 0, len(col.Tracks))
		for _, id := range col.Tracks {
			if t, ok := s.kept.Track(id); ok {
				tracks = append(tracks, t)
			}
		}
	}
	if tracks == nil {
		tracks = []media.Track{}
	}
	s.downloadsList = downloadsView{version: v, of: s.downloadsOf, tracks: tracks}
	return tracks
}

// downloadsLibrary is the library's downloads: what they hold and where,
// what downloads, the albums, playlists and mixes downloaded, and every
// track.
func (s *shell) downloadsLibrary() {
	k := &s.lk
	st := s.kept.Status()
	if _, ok := s.kept.Collection(s.downloadsOf); !ok {
		s.downloadsOf = ""
	}
	problem := func() {
		if st.Problem != "" {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			s.alert(locales.DownloadsProblemTitle(), locales.DownloadsProblemMessage(st.Problem), nil).Margin(0, 0, 32)
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.Tracks == 0 && st.Waiting == 0 && st.Failed == 0 {
		// A folder that can't be reached tells nothing of what it holds.
		if st.Problem == "" {
			// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.DownloadsEmptyTitle())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
			// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(locales.DownloadsEmptyLine()).
				Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.MaxWidth(640)).Margin(0, 0, 24)
		}
		s.downloadsFolderLine(st)
		problem()
		return
	}
	s.downloadsFolderLine(st)
	problem()
	if st.Waiting > 0 || st.Failed > 0 {
		s.downloadQueue(st)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if cols := s.kept.Collections(); len(cols) > 0 {
		s.shelf("downloaded", locales.DownloadsShelfAlbums(), func() {
			// The tiles far to either side take their room, and build
			// nothing.
			n := len(cols)
			from, to := s.nearTiles("downloaded", n)
			step := k.tileWidth() + k.gap
			if from > 0 {
				// TODO(mygo 1.0): .Width(float32(from)*step - k.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(float32(from)*step-k.gap), style.NoShrink(true))
			}
			for i := from; i < to; i++ {
				s.downloadedTile("downloaded-"+count(i), cols[i])
			}
			if to < n {
				// TODO(mygo 1.0): .Width(float32(n-to)*step - k.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(float32(n-to)*step-k.gap), style.NoShrink(true))
			}
		})
	}
	tracks := s.downloadedTracks()
	title := locales.DownloadsTracks()
	if col, ok := s.kept.Collection(s.downloadsOf); ok {
		title = shownTitle(col.ID, col.Title)
	}
	s.sectionHead(title, func() {
		if s.downloadsOf != "" && s.link("downloads-all", locales.DownloadsShowAll()) {
			s.downloadsOf = ""
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(tracks) > 0 {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(8)).Margin(0, 0, 16).Children(func() {
			s.button("downloads-play", locales.LibraryPlay(), true).OnClick(func() {
				s.playAll(tracks, false)
			})
			s.button("downloads-shuffle", locales.LibraryShuffle(), false).OnClick(func() {
				s.shuffled(tracks)
			})
		})
	}
	view := s.trackTools("downloads", "list", tracks)
	empty := locales.DownloadsNothingHere()
	if q := s.searching("downloads"); q != "" {
		empty = locales.DownloadsNoMatch(q)
	}
	s.trackList("downloads", view.tracks, trackListOptions{art: true, album: true, empty: empty})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.Tracks > 0 {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Row().Margin(32, 0, 0).Children(func() {
			s.button("downloads-remove-all", locales.DownloadsRemoveAll(), false).OnClick(func() {
				s.ask(locales.DownloadsRemoveAll(), locales.DownloadsRemoveAllQuestion(st.Tracks, byteSize(st.Bytes)),
					locales.LibraryRemove(), func() {
						s.svc.Downloads.RemoveAll()
						s.notes = append(s.notes, notice(locales.DownloadsRemovedAll()))
					})
			})
		})
	}
}

// downloadsFolderLine tells what the downloads hold and where, with links
// to their folder and their settings.
func (s *shell) downloadsFolderLine(st downloads.Status) {
	k := &s.lk
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(16), style.Wrap(true), style.Align(style.Center)).Margin(0, 0, 24).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.DownloadsFolderLine(st.Tracks, byteSize(st.Bytes), st.Folder)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MinWidth(0))
		if opensFolders() && s.link("downloads-open", locales.DownloadsOpenFolder()) {
			s.openDownloads()
		}
		if s.link("downloads-settings", locales.DownloadsSettings()) {
			s.navigate("/settings/storage")
		}
	})
}

// openDownloads opens the folder of the downloads in the file manager.
func (s *shell) openDownloads() {
	go func() {
		if err := s.svc.Downloads.OpenFolder(); err != nil {
			s.update(func() { s.notes = append(s.notes, noticeOf(err)) })
		}
	}()
}

// downloadQueue shows what downloads: how far they came, each under way and
// next with a way to stop it, and those that failed, with why.
func (s *shell) downloadQueue(st downloads.Status) {
	k := &s.lk
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Margin(0, 0, 48).Children(func() {
		s.sectionHead(locales.DownloadsDownloading(), func() {
			if st.Waiting > 0 {
				label := locales.DownloadsPause()
				if st.Paused {
					label = locales.DownloadsResume()
				}
				if s.link("downloads-pause", label) {
					s.svc.Downloads.SetPaused(!st.Paused)
				}
				if s.link("downloads-cancel", locales.DownloadsCancelAll()) {
					s.ask(locales.DownloadsCancelAllTitle(), locales.DownloadsCancelAllQuestion(), locales.DownloadsStop(), s.svc.Downloads.CancelAll)
				}
			}
			if st.Failed > 0 && s.link("downloads-retry", locales.DownloadsRetryFailed()) {
				s.svc.Downloads.RetryFailed()
			}
		})
		if st.Waiting > 0 {
			total := st.BatchDone + st.Waiting
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Margin(0, 0, 12).Children(func() {
				ui.ProgressBar(float64(st.BatchDone) / float64(total)).Style(style.Width(240)).Label(locales.DownloadsProgressLabel())
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.DownloadsBatchCount(st.BatchDone, total)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
			})
		}
		if st.Hold != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(st.Hold).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(720)).Margin(0, 0, 12)
		}
		for _, j := range st.Jobs {
			s.jobRow(j)
		}
		if listed := len(st.Jobs); st.Waiting > listed {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.sentence(locales.DownloadsAndMore(st.Waiting-listed))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(8, 8))
		}
		for _, j := range st.FailedJobs {
			s.jobRow(j)
		}
	})
}

// jobRow is a track that downloads, waits to, or failed.
func (s *shell) jobRow(j downloads.Job) {
	k := &s.lk
	t := j.Track
	st := s.kept.State(t.ID)
	ui.Row().Key("job-"+t.ID).Style(style.Height(56), style.Padding(0, 8), style.Gap(12), style.Align(style.Center)).Children(func() {
		s.cover("job-cover-"+t.ID, t.Artwork, 40, false)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(names(t.Artists)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		})
		status, ink := locales.DownloadsStatusWaiting(), k.muted
		switch st.Kind {
		case downloads.Downloading:
			status = locales.DownloadsStatusDownloading()
			if j.Phase != "" {
				status = j.Phase
			} else if st.Progress >= 0 {
				status = fmt.Sprintf("%d%%", int(math.Round(st.Progress*100)))
			}
		case downloads.Failed:
			status, ink = locales.DownloadsStatusFailed(st.Why), k.danger
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.sentence(status)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.MaxWidth(360), style.MaxLines(2), style.Shrink(1))
		if st.Kind == downloads.Failed && s.link("job-retry-"+t.ID, locales.DownloadsRetry()) {
			s.svc.Downloads.Retry(t.ID)
		}
		s.iconButton("job-cancel-"+t.ID, "close", locales.DownloadsCancelOne(t.Title), false, 14).OnClick(func() {
			s.svc.Downloads.Remove(t.ID)
		})
	})
}

// downloadedTile is an album, a playlist or a mix downloaded, which shows
// its tracks below when chosen.
func (s *shell) downloadedTile(key string, v downloads.CollectionView) {
	var sub string
	switch {
	case v.Kept < len(v.Tracks) && v.Total > len(v.Tracks):
		sub = locales.DownloadsTileKeptOfTotal(v.Kept, len(v.Tracks), v.Total)
	case v.Kept < len(v.Tracks):
		sub = locales.DownloadsTileKept(v.Kept, len(v.Tracks))
	case v.Total > len(v.Tracks):
		sub = locales.DownloadsTileTracksOfTotal(len(v.Tracks), v.Total)
	default:
		sub = locales.DownloadsTileTracks(len(v.Tracks))
	}
	art := v.Artwork
	open, play := s.artTile(key, art, shownTitle(v.ID, v.Title), sub, v.Source, false, s.downloadsOf == v.ID, true, func(m *ui.Menu) {
		// TODO(mygo 1.0): this handler changes s.downloadsOf, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.DownloadsMenuShowTracks()).OnClick(func() {
			s.downloadsOf = v.ID
		})
		m.Item(locales.DownloadsMenuRemove()).OnClick(func() {
			s.ask(locales.DownloadsRemoveTitle(), locales.DownloadsRemoveQuestion(shownTitle(v.ID, v.Title)),
				locales.LibraryRemove(), func() { s.svc.Downloads.RemoveCollection(v.ID) })
		})
	})
	switch {
	case play:
		var tracks []media.Track
		for _, id := range v.Tracks {
			if t, ok := s.kept.Track(id); ok {
				tracks = append(tracks, t)
			}
		}
		if len(tracks) > 0 {
			s.playAll(tracks, false)
		}
	case open && s.downloadsOf == v.ID:
		s.downloadsOf = ""
	case open:
		s.downloadsOf = v.ID
	}
}

func init() { addSettings("storage", 10, (*shell).downloadSettings) }

// downloadSettings show the downloads in Settings › Storage: what they
// hold, their folder, and whether they go on over a metered connection.
func (s *shell) downloadSettings() {
	s.group(locales.DownloadSettingsTitle(), func() {
		st := s.kept.Status()
		s.row(locales.DownloadSettingsTitle(), locales.DownloadSettingsLine(st.Tracks, byteSize(st.Bytes)), func() {
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if !onPhone && s.button("show-downloads", locales.DownloadSettingsShow(), false).Label(locales.DownloadSettingsShowLabel()).Clicked() {
				s.navigate("/library/downloads")
			}
		}, "offline")
		folder, def := st.Folder, s.svc.Downloads.Default()
		// A phone's folder is the app's own, which no other app shows
		// (#893): only a problem with it is worth a row.
		if !onPhone || st.Problem != "" {
			s.downloadFolderRow(folder, def, st)
		}
		// A phone's metered connection is its mobile data, which its
		// downloads wait out at first, for Wi-Fi (#905).
		metered, meteredDesc := locales.DownloadSettingsMetered(), locales.DownloadSettingsMeteredDesc()
		if onPhone {
			metered, meteredDesc = locales.DownloadSettingsMobileData(), locales.DownloadSettingsMobileDataDesc()
		}
		s.row(metered, meteredDesc, func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.DownloadOnMetered).Label(metered).Changed() {
				s.save()
			}
		})
		s.settingsOf(downloadRows)
	})
}

// downloadFolderRow shows the downloads' folder, and moves them to another.
func (s *shell) downloadFolderRow(folder, def string, st downloads.Status) {
	k := &s.lk
	s.rowWith(locales.DownloadSettingsFolder(), func() {
		ui.Text(folder)
		if st.Problem != "" {
			ui.Text(locales.DownloadSettingsProblem(st.Problem))
		}
	}, func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.movingDownloads {
			v := -1.0
			if s.moveTotal > 0 {
				v = float64(s.moveDone) / float64(s.moveTotal)
			}
			ui.ProgressBar(v).Style(style.Width(160)).Label(locales.DownloadSettingsMoving())
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.sentence(locales.DownloadSettingsMovingNow())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			return
		}
		// A phone keeps the downloads in MixMusic's own folder, which
		// no file manager shows, and no picker gives another (#893).
		if !opensFolders() {
			return
		}
		s.button("downloads-folder-open", locales.DownloadSettingsOpen(), false).Label(locales.DownloadSettingsOpenLabel()).OnClick(func() {
			s.openDownloads()
		})
		s.button("downloads-folder-change", locales.DownloadSettingsChange(), false).Label(locales.DownloadSettingsChangeLabel()).OnClick(func() {
			s.chooseDownloadsFolder(st)
		})
		if !samePath(folder, def) && s.link("downloads-folder-default", locales.DownloadSettingsUseDefault()) {
			s.askMoveDownloads(def, st)
		}
	}, folder, st.Problem)
}

// downloadRows are the rows of Settings › Storage › Downloads that
// register from their features' files, after its own.
const downloadRows = "playback › Downloads"

// samePath reports whether two folders are the same, as their names tell:
// regardless of case on Windows.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// chooseDownloadsFolder asks for the folder to move the downloads to.
func (s *shell) chooseDownloadsFolder(st downloads.Status) {
	go func() {
		dir, err := s.svc.Downloads.ChooseFolder(s.win)
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, noticeOf(err))
			case dir != "":
				s.askMoveDownloads(dir, st)
			}
		})
	}()
}

// askMoveDownloads asks before moving the downloads to dir, when there are
// some to move.
func (s *shell) askMoveDownloads(dir string, st downloads.Status) {
	if st.Tracks == 0 && st.Waiting == 0 {
		s.moveDownloads(dir)
		return
	}
	s.ask(locales.DownloadsMoveTitle(), locales.DownloadsMoveQuestion(st.Tracks, byteSize(st.Bytes), dir),
		locales.DownloadsMove(), func() { s.moveDownloads(dir) })
}

// moveDownloads moves the downloads to dir, showing how far it came, and
// keeps their folder in the settings once moved, on the main thread: the
// settings the window saves are its own copy.
func (s *shell) moveDownloads(dir string) {
	s.movingDownloads, s.moveDone, s.moveTotal = true, 0, 0
	go func() {
		got, err := s.svc.Downloads.Move(context.Background(), dir, func(done, total int64) {
			s.update(func() { s.moveDone, s.moveTotal = done, total })
		})
		s.update(func() {
			s.movingDownloads = false
			if err != nil {
				s.notes = append(s.notes, noticeOf(errors.New(locales.DownloadsMoveFailed(err.Error()))))
				return
			}
			s.set.DownloadsFolder = got
			s.save()
			s.notes = append(s.notes, notice(locales.DownloadsMovedTo(s.svc.Downloads.Folder())))
		})
	}()
}

// keptArt is the covers the downloads keep, which show without the
// network, else the covers of src.
type keptArt struct {
	local func(url string) (string, bool)
	src   artSource
}

func (k keptArt) Image(ctx context.Context, rawURL string) (image.Image, error) {
	if p, ok := k.local(rawURL); ok {
		if f, err := os.Open(p); err == nil {
			img, _, err := image.Decode(f)
			f.Close()
			if err == nil {
				return img, nil
			}
		}
	}
	return k.src.Image(ctx, rawURL)
}

// followNetwork tells once the network goes, while the downloads hold
// something, that they still play.
func (s *shell) followNetwork(online bool) {
	if online || s.svc.Downloads.Snapshot().Status().Tracks == 0 {
		return
	}
	s.actionToasts = append(s.actionToasts, actionToast{locales.DownloadsOffline(), locales.DownloadsOfflineAction(),
		func() { s.navigate("/library/downloads") }})
}
