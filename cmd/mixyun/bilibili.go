package main

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) bilibiliAccount(c *ui.Context, connected bool) {
	s.group(c, "Bilibili", func() {
		if connected {
			s.row(c, locales.AccountSettingsSignedIn(), locales.AccountSettingsBilibiliFolders(), func() {
				if s.button(c, "bilibili-out", locales.AccountSettingsSignOut(), false).Disabled(s.signingIn != "").Clicked() {
					s.account("bilibili", "", s.svc.Accounts.BilibiliLogout)
				}
			})
			return
		}
		s.row(c, locales.AccountSettingsBilibiliTitle(), locales.AccountSettingsBilibiliHint(), func() {
			if s.button(c, "bilibili-in", locales.AccountSettingsBilibiliTitle(), true).Disabled(s.signingIn != "").Clicked() {
				s.startBilibiliLogin()
			}
		})
	})
}

func (s *shell) startBilibiliLogin() {
	s.cancelNetEaseLogin()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	seq := s.neteaseQR.seq
	s.neteaseQR = neteaseQRState{open: true, bilibili: true, loading: true, seq: seq, cancel: cancel}
	go func() {
		defer cancel()
		report := func(status netease.QRStatus, err error) { s.update(func() { s.netEaseLoginResult(seq, status, err) }) }
		qr, err := s.svc.Accounts.BilibiliQR(ctx)
		if err != nil {
			report(0, err)
			return
		}
		s.update(func() {
			if dialog := &s.neteaseQR; dialog.open && dialog.seq == seq {
				dialog.loading, dialog.matrix, dialog.status = false, qr.Matrix, netease.QRWaiting
			}
		})
		watchNetEaseQR(ctx, 2*time.Second, func(request context.Context) (netease.QRStatus, error) {
			status, err := s.svc.Accounts.BilibiliCheck(request, qr)
			if err != nil {
				return 0, err
			}
			switch status {
			case bilibili.Confirmed:
				return netease.QRSigned, nil
			case bilibili.Scanned:
				return netease.QRConfirm, nil
			case bilibili.Waiting:
				return netease.QRWaiting, nil
			default:
				return netease.QRExpired, nil
			}
		}, report)
	}()
}

func (s *shell) bilibiliLibrary(c *ui.Context) {
	const key = "bilibili:favorites"
	folders := fetch(s, key, s.svc.Collection.BilibiliFavorites)
	switch {
	case !folders.done:
		s.loading(c)
	case folders.err != nil:
		s.problem(c, folders.err, func() { s.forget(key) })
	case len(folders.value) == 0:
		ui.Text(c, locales.AccountSettingsBilibiliEmpty())
	default:
		s.shelf(c, key, locales.AccountSettingsBilibiliFolders(), func() {
			s.nearShelfTiles(c, key, len(folders.value), func(i int) {
				folder := folders.value[i]
				if len(folder.Artwork) == 0 && folder.TrackCount > 0 {
					folder.Artwork = s.playlistStart(folder.ID).value.Artwork
				}
				s.playlistTile(c, key+count(i), folder)
			})
		})
	}
}

// bilibiliPage is the page of a Bilibili video a track names, as its URL
// carries it: "?p=2" is the second. It is false for a track that names none.
func bilibiliPage(t media.Track) (int, bool) {
	u, err := url.Parse(t.URL)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(u.Query().Get("p"))
	return n, err == nil && n > 0
}

// bilibiliStart picks where a reloaded list plays from t: the page with
// the CID t names, or the first page of a bare BV. It is false when t names
// a CID the video no longer lists: playing the page number instead could
// play another recording that now has it.
func bilibiliStart(tracks []media.Track, t media.Track) (int, bool) {
	_, native, err := media.ParseID(t.ID)
	if err != nil {
		return 0, false
	}
	if _, cid, ok := strings.Cut(native, "."); ok && cid != "" {
		i := slices.IndexFunc(tracks, func(x media.Track) bool { return x.ID == t.ID })
		return i, i >= 0
	}
	return 0, len(tracks) > 0
}

// bilibiliPartLabel names the page a track of a Bilibili video is, as "P2",
// for the menu and button that play the video from it on.
func bilibiliPartLabel(t media.Track) string {
	if n, ok := bilibiliPage(t); ok {
		return "P" + strconv.Itoa(n)
	}
	return "P1"
}

// bilibiliParts reports whether tracks are the pages of one Bilibili video,
// in page order, as a search of its BV ID lists them: IDs end in their CIDs,
// so a page keeps its recording when the upload reorders them.
func bilibiliParts(tracks []media.Track) bool {
	if len(tracks) < 2 {
		return false
	}
	bv, last := "", 0
	for _, t := range tracks {
		if t.RecordingSource() != media.SourceBilibili {
			return false
		}
		_, native, err := media.ParseID(t.ID)
		if err != nil {
			return false
		}
		b, cid, ok := strings.Cut(native, ".")
		if !ok || cid == "" {
			return false
		}
		if bv == "" {
			bv = b
		} else if b != bv {
			return false
		}
		page, ok := bilibiliPage(t)
		if !ok || page <= last {
			return false
		}
		last = page
	}
	return true
}

// playBilibiliPartsFrom plays a Bilibili video from the page at i on: the
// pages all holds, when they are the video's, or else those the video lists,
// read again. A click on the row still plays that page alone.
func (s *shell) playBilibiliPartsFrom(all []media.Track, i int, t media.Track) {
	start := -1
	if bilibiliParts(all) {
		start = i
		if i < 0 || i >= len(all) || all[i].ID != t.ID {
			start = slices.IndexFunc(all, func(x media.Track) bool { return x.ID == t.ID })
		}
	}
	if start >= 0 && start < len(all) {
		s.p.PlayTracksOrdered(all, start)
		return
	}
	s.playBilibiliParts(t)
}

// playBilibiliParts plays a Bilibili video from t's part on, reading the
// video's pages first: the menu of a track whose list doesn't hold them all.
// What plays when they arrive may be newer, as the user may have chosen
// something else meanwhile, and stays.
func (s *shell) playBilibiliParts(t media.Track) {
	_, native, err := media.ParseID(t.ID)
	if err != nil {
		s.notes = append(s.notes, noticeOf(err))
		return
	}
	cur := ""
	if c, ok := s.p.State().Current(); ok {
		cur = c.UID
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		tracks, err := s.svc.Catalog.BilibiliParts(ctx, native)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			start, ok := bilibiliStart(tracks, t)
			if !ok {
				s.notes = append(s.notes, notice(locales.TracksPartUnavailable()))
				return
			}
			s.p.PlayTracksOrderedWhen(cur, tracks, start)
		})
	}()
}
