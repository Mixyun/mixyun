package main

// The clips of albums' moving covers on the now playing page (#569). With
// Show moving covers on and a source of clips set, which waits for its
// choice (internal/app/movingcovers.go), the sleeve loops the clip of the
// album that plays, muted and cut to fill its square, wherever the track
// plays: a loop follows no clock. It plays in the loop mode of the page
// of the picture of music videos (video.go, public/video.js), whose web
// view, link and fade it shares, and pauses with the music.
//
// The picture of a music video wins, and nothing shows while the mini
// player is open. The cover shows until the clip's first frame, and on any
// failure: a clip that didn't play is tried once more, of another
// rendition, then the track keeps its cover until MixMusic starts again.
// While the desktop asks for less motion, a button plays it.

import (
	"context"
	"log"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// movingClips is what the window keeps of the clips of the tracks played,
// by their IDs: the clip that didn't play, which the next ask leaves out,
// those whose clips failed twice, which keep their covers, and those the
// user asked to play while the desktop asks for less motion.
type movingClips struct {
	failed         map[string]string
	broken, played map[string]bool
}

// clipKey is the key of what fetch got of the clip of track id.
func clipKey(id string) string { return "clip:" + id }

// clipSleeve builds the sleeve of t, size wide, as the clip of its album
// that loops, and reports whether it did: not while the clip is looked
// for, nor for an album of none.
func (s *shell) clipSleeve(t media.Track, size float32) bool {
	c := ui.Current()
	m := &s.moving.clips
	if !s.set.MovingCovers || !s.svc.Player.HasClips() || m.broken[t.ID] || s.videoProblem() != "" || s.svc.System.MiniPlayerOpen() {
		return false
	}
	res := s.clipSource(t)
	if !res.ready() || res.err != nil {
		return false
	}
	src := &res.value
	k := &s.lk
	v := &s.video
	playingNow := func() bool {
		if s.playback != nil {
			return s.playback.Playing.Peek() && !s.playback.Buffering.Peek()
		}
		return s.st.Playing && !s.st.Buffering
	}
	wantOf := func() videoWant {
		filter := ""
		if k.fx.phosphor {
			filter = videoFilter
		}
		return videoWant{src: src, track: t.ID, active: true, playing: playingNow(), filter: filter}
	}
	setWant := func() {
		if v.statusSig == nil {
			v.statusSig = ui.NewSignal(v.status)
		}
		v.gen++
		gen := v.gen
		v.want = wantOf()
		v.mounted = true
		if s.phone.sheet {
			ui.AfterFrame(s.followVideo)
		}
		ui.OnCleanup(func() {
			if v.gen == gen {
				v.mounted = false
				v.want = videoWant{}
			}
		})
	}
	box := ui.Box().Key("sleeve-clip").Style(style.Width(size), style.Height(size), style.MinWidth(size), style.MaxWidth(size), style.MinHeight(size), style.MaxHeight(size), style.NoShrink(true), style.Radius(k.radiusSm), style.Overflow(style.Clip), style.Position(style.Relative))
	box.Children(func() {
		shown := v.status.Src == src.Src && v.status.Shown
		s.movingCover("sleeve", t.Artwork, size, playingNow() && !shown, locales.CollectionMovingCover(t.Title))
		ui.Show(func() bool {
			return !c.Preferences().ReduceMotion || m.played[t.ID]
		}, func() {
			if v.view == nil {
				s.makeVideoView()
				return
			}
			if v.statusSig == nil {
				v.statusSig = ui.NewSignal(v.status)
			}
			web := ui.WebView(v.view).Key("clip "+src.Src).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(size), style.Height(size), style.MinWidth(size), style.MaxWidth(size), style.MinHeight(size), style.MaxHeight(size)).Label(locales.MovingClipAlbum(t.Title))
			targetFade := ui.AnimateTo(func() float32 {
				st := v.statusSig.Get()
				if st.Src == src.Src && st.Shown {
					return 1
				}
				return 0
			}, ui.Animation{Duration: videoFade})
			web.Style(ui.LiveOpacity(targetFade))
			ui.Box().Key("sleeve-clip-over").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(size), style.Height(size)).ContextMenu(func(menu *ui.Menu) { s.trackMenu(menu, t) })
			setWant()
		}, func() {
			b := s.buttonBase().Style(style.Width(42), style.Height(42), style.Radius(21), style.Background(k.accent), style.Position(style.Absolute), style.Right(8), style.Bottom(8), style.Cursor(style.CursorPointer)).Label(locales.MovingClipPlay()).Tooltip(locales.MovingClipPlay())
			b.OnClick(func() {
				if m.played == nil {
					m.played = map[string]bool{}
				}
				m.played[t.ID] = true
				s.refreshPageView()
				s.refreshChrome()
			})
			b.Children(func() {
				ui.Icon(icon("play")).Style(style.FontSize(18), style.TextColor(k.accentText))
			})
		})
	})
	return true
}

// clipSource returns the clip of the album of t, looked for once, for the
// largest sleeve, so that a window resized keeps it; one that didn't play
// is left out. It follows the player, as the picture does: a refresh of
// the page doesn't ask for it again.
func (s *shell) clipSource(t media.Track) *loaded[app.VideoSource] {
	key := clipKey(t.ID)
	o := app.CoverClipOptions{Px: s.artPixels(videoFrame), Failed: s.moving.clips.failed[t.ID]}
	l := fetch(s, key, func(ctx context.Context) (app.VideoSource, error) { return s.svc.Player.MovingCover(ctx, t, o) })
	delete(s.showing, key)
	return l
}

// clipTold takes in that the page couldn't play the clip of what plays,
// and reports whether it was that clip: it is looked for again, leaving
// it out, once; then the track keeps its cover, and the clip goes.
func (s *shell) clipTold(st videoStatus) bool {
	t, ok := s.currentTrackPeek()
	if !ok {
		return false
	}
	l, ok := s.loads[clipKey(t.ID)].(*loaded[app.VideoSource])
	if !ok || !l.done || l.err != nil || l.value.Src != st.Src {
		return false
	}
	m := &s.moving.clips
	if _, again := m.failed[t.ID]; again {
		if m.broken == nil {
			m.broken = map[string]bool{}
		}
		if !m.broken[t.ID] {
			m.broken[t.ID] = true
			log.Printf("mixmusic: the moving cover of %s doesn't play: %s", t.ID, st.Failed)
			s.svc.Player.ForgetMovingCover(t)
		}
		return true
	}
	if m.failed == nil {
		m.failed = map[string]string{}
	}
	m.failed[t.ID] = st.Src
	s.forget(clipKey(t.ID))
	return true
}

// movingCoverItem is Find the moving cover again, in the menu of a track,
// while albums' clips are looked for: what was found of its album's, or
// that it has none, is forgotten, and looked for again.
func (s *shell) movingCoverItem(m *ui.Menu, t media.Track) {
	if !s.set.MovingCovers || !s.svc.Player.HasClips() || t.IsEpisode() {
		return
	}
	m.Item(locales.MovingClipFindAgain()).OnClick(func() {
		s.svc.Player.ForgetMovingCover(t)
		c := &s.moving.clips
		delete(c.failed, t.ID)
		delete(c.broken, t.ID)
		s.forget(clipKey(t.ID))
		s.pushNote(notice(locales.MovingClipLooking(t.Title)))
	})
}
