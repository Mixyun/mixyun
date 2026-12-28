package main

import (
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The full-screen lyrics, the stage, cover the window: the cover blurred
// and darkened for a ground; at the left, the buttons of the player, the
// track's cover, title and artist; in the middle its lyrics, in one of the
// styles of lyricsstyles.go; and at the right the covers of the tracks next
// in the queue (lyricsstageside.go). The lines are those of Now Playing's
// lyrics (lyricsWith): the same lyrics, the same translation and
// romanization the user chose there, and a click on a line plays the song
// from there. The stage is offered only on large-screen devices
// (stageAvailable): tablets, unfolded foldables and TVs. It has no controls
// for its style, the size of its text or its ball: those are Settings'.
//
// The stage sets its own ink, white over the dark ground, whatever the
// theme: a light theme's black text would not read on the cover.

var (
	// stageInk is the ink of the stage, and stageDim its quieter one, for
	// what is small: both read at 4.5:1 on the lightest the ground gets,
	// that of a white cover under the style's scrim, which a test checks.
	stageInk = mygostyle.RGB(255, 255, 255)
	stageDim = stageInk.Alpha(0.8)
)

var (
	// stageGlide is how the lyrics glide to the line sung, slowly, as the
	// song goes on to the next, instead of jumping there. While the computer
	// asks for less motion they do jump.
	stageGlide = ui.Animation{Duration: 650 * time.Millisecond, Ease: ui.EaseInOut}
)

// stageFade is how long a line takes to fade and blur to where its distance
// from the line sung puts it, as the lyrics glide.
const stageFade = 600 * time.Millisecond

// stageState is the stage's own.
type stageState struct {
	// open is set while the stage shows.
	open *ui.Signal[bool]
	// shown stays set while the stage is on screen, including while it
	// animates out after open becomes false.
	shown bool
	modal bool
	// entering counts initial builds after opening so the first frame starts
	// at the hidden pose and the second launches the entrance animation.
	entering int
	// closing counts builds after open becomes false so the exit pose is
	// committed before checking Transitioning() to unmount.
	closing int
	// look is what the stage was last built in. When it changes, the lines
	// change height, and the line sung is centered again at once, not glided
	// to.
	look stageLook
	// glided is set in a frame in which the line sung asked the lyrics to
	// glide to it, so that the list doesn't jump there too.
	glided bool
	// ball is what the line sung tells the ball of itself, which the overlay
	// over the lyrics paints it from (lyricsballrig.go).
	ball     ballRig
	ballLine bool // the current build has a timed line to feed the overlay
	// scale is how big the lines are drawn (stageScale): 1, and less in a
	// window narrower than a phone's.
	scale float32
}

// stageOpenSignal returns the stage's open signal, making it on first use.
func (s *shell) stageOpenSignal() *ui.Signal[bool] {
	if s.stage.open == nil {
		s.stage.open = ui.NewSignal(false)
	}
	return s.stage.open
}

// stageAvailable reports whether the full-screen lyrics are offered: only
// on large screens, tablets, unfolded foldables and TVs, in the mobile app
// with a window wider than a phone's. Desktop builds leave the mode out for
// large-screen devices; narrow phone layouts don't show it.
func (s *shell) stageAvailable() bool { return onPhone && !s.phone.on }

// lyricsBallOn reports whether the bouncing ball shows over the full-screen
// lyrics, for the large-screen devices that offer them.
func (s *shell) lyricsBallOn() bool { return s.stageAvailable() && s.set.LyricsBall }

// lineScale is the scale of the stage's lines, 1 before the stage set one.
func (st *stageState) lineScale() float32 {
	if st.scale <= 0 {
		return 1
	}
	return st.scale
}

// stageScale is how big the stage draws its lines in a window w wide: as
// set on a computer, and smaller in a window narrower than a phone's, as a
// phone held upright, down to half, about 30 DIPs a line in the default
// style, so that a long word fits the width rather than breaking.
func stageScale(w float32) float32 {
	if w >= phoneWidth {
		return 1
	}
	return min(max(w/640, 0.5), 1)
}

// stageLook is what sets the height of the stage's lines: the style, the
// size of the text, the room the ball keeps above each line, and the size of
// the window, which wraps them.
type stageLook struct {
	style  settings.LyricStyle
	custom settings.LyricCustom
	size   float64
	ball   bool
	w, h   float32
}

// toggleStage shows the stage, or hides it. Nothing playing, and a podcast's
// episode, have no lyrics to show. It is offered only on large screens
// (stageAvailable).
func (s *shell) toggleStage() {
	if !s.stageAvailable() {
		return
	}
	open := s.stageOpenSignal()
	if open.Peek() {
		open.Set(false)
		return
	}
	cur, ok := s.currentTrack()
	switch {
	case !ok:
		s.pushNote(notice(locales.CmdPlayFirst()))
	case cur.IsEpisode():
		s.pushNote(notice(locales.LyricsStagePodcast()))
	default:
		open.Set(true)
	}
}

// stageKeys run the window's shortcuts, which wait behind a dialog, over the
// stage: the arrows seek, Space plays and pauses and the rest do what they
// do elsewhere. The stage has no keys of its own: its style, the size of its
// text and its ball are Settings'.
func (s *shell) stageKeys() { s.runShortcuts() }

// stageKey is what rebuilds the stage: the track shown, the window's size
// and the style and size of the lyrics.
type stageKey struct {
	uid, title, artists, artwork string
	w, h, top, bottom            float32
	style                        settings.LyricStyle
	custom                       settings.LyricCustom
	size                         float64
	ball                         bool
	plain                        bool
	data                         uint64
}

// lyricStage shows the stage over the window while it is open.
func (s *shell) lyricStage(window ui.Element) {
	c := ui.Current()
	open := s.stageOpenSignal()
	st := &s.stage
	shownSig := ui.NewSignal(false)
	modalSig := ui.NewSignal(false)
	progress := ui.NewAnimated(0, stageEnterAnim)
	ui.Watch(func() bool { return open.Get() }, func(on, _ bool) {
		if on {
			shownSig.Set(true)
			progress.Animate(1, stageEnterAnim)
		} else {
			modalSig.Set(false)
			progress.Animate(0, stageExitAnim)
		}
	})
	ui.Watch(func() bool { return open.Get() && progress.Settled() }, func(settled, _ bool) {
		st.modal = settled
		modalSig.Set(settled)
	})
	ui.Watch(func() bool { return !open.Get() && progress.Settled() }, func(closed, _ bool) {
		if closed {
			shownSig.Set(false)
			st.shown = false
			st.ball = ballRig{}
			st.look = stageLook{}
		}
	})
	ui.Watch(func() bool { return shownSig.Get() }, func(shown, _ bool) {
		st.shown = shown
	})
	dataRev := ui.NewSignal(uint64(0))
	lastLoad := ""
	if cur, ok := s.currentTrackPeek(); ok {
		lastLoad = s.stageLoadSig(cur.ID)
	}
	ui.AfterFrame(func() {
		sig := ""
		if cur, ok := s.currentTrackPeek(); ok {
			sig = s.stageLoadSig(cur.ID)
		}
		if sig != lastLoad {
			lastLoad = sig
			dataRev.Set(dataRev.Peek() + 1)
		}
	})
	window.Hidden(func() bool { return modalSig.Get() })
	ui.Watch(func() bool {
		cur, ok := s.currentTrack()
		return ok && !cur.IsEpisode()
	}, func(ok, _ bool) {
		if !ok && open.Peek() {
			open.Set(false)
		}
	})
	ui.Watch(func() bool { return open.Get() }, func(on, _ bool) {
		if !on {
			// Shown again, it centers the line sung at once.
			st.look = stageLook{}
			st.ball = ballRig{}
		}
	})
	ui.Show(func() bool { return shownSig.Get() }, func() {
		key := func() stageKey {
			// Recompute the key when the chrome revision moves, so a setting
			// change remakes the stage, while one that leaves the look and size
			// the same alone leaves its reported plan and scroll.
			_ = s.chromeRev.Get()
			k := stageKey{
				w: c.Size().Get().Width, h: c.Size().Get().Height,
				style: s.set.LyricsStyle, size: s.set.LyricsSize, ball: s.lyricsBallOn(), plain: s.set.LyricsPlain,
				data: dataRev.Get(),
			}
			if k.style == settings.LyricStyleCustom {
				k.custom = s.set.LyricsCustom.Clean()
			}
			area := c.SafeArea().Get()
			k.top, k.bottom = area.Top, area.Bottom
			if s.playback != nil {
				if t := s.playback.Track.Get(); t.Present {
					k.uid = t.Track.ID
					k.title = t.Track.Title
					k.artists = names(t.Track.Artists)
					k.artwork = artworkURL(t.Track.Artwork, backdropPixels)
				}
			} else if cur, ok := s.st.Current(); ok {
				k.uid = cur.Track.ID
				k.title = cur.Track.Title
				k.artists = names(cur.Track.Artists)
				k.artwork = artworkURL(cur.Track.Artwork, backdropPixels)
			}
			return k
		}
		ui.DynamicOn(key, func(k stageKey) {
			if k.uid == "" {
				return
			}
			cur, ok := s.currentTrackPeek()
			if !ok || cur.IsEpisode() {
				return
			}
			t := cur
			w, h := k.w, k.h
			if w <= 0 || h <= 0 {
				return
			}
			style := lyricStyleWith(k.style, k.custom)
			ball := k.ball
			s.stage.scale = stageScale(w)
			if look := (stageLook{k.style, k.custom, k.size, ball, w, h}); look != s.stage.look {
				s.stage.look = look
				view := &s.lyricsView.stage
				view.scrolled, view.userAt = -1, time.Time{}
			}
			// Its lyrics refresh with the page.
			s.collecting = true
			defer func() { s.collecting = false }()
			ui.Overlay(func() {
				type stageLayer struct{ modal, role bool }
				ui.DynamicOn(func() stageLayer {
					return stageLayer{modal: modalSig.Get(), role: open.Get()}
				}, func(layer stageLayer) {
					modal := layer.modal
					back := ui.Box().Key("lyric-stage-back").Style(
						mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(0), mygostyle.Right(0), mygostyle.Bottom(0),
						mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
					).IgnoreInput(func() bool { return !layer.role }).AccessHidden(func() bool { return !layer.role })
					if modal {
						back.Modal()
					}
					back.OnClick(func() {
						open.Set(false)
					}).OverlayShortcut(0, ui.KeyEscape, func() {
						open.Set(false)
					})
					back.Style(ui.LiveOpacity(progress))
					back.Children(func() {
						scrim := ui.Box().Key("lyric-stage-scrim").Style(
							mygostyle.Position(mygostyle.Absolute), mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill),
							mygostyle.Background(mygostyle.RGBA(0, 0, 0, 0.45)), mygostyle.ZIndex(-1),
						).PassThrough(true)
						panel := ui.Box().Key("lyric-stage-panel").Style(
							mygostyle.Width(w), mygostyle.Height(h), mygostyle.Overflow(mygostyle.Clip),
						).Label(locales.LyricsFullScreen())
						if layer.role {
							panel.Role(ui.RoleDialog)
						}
						panel.Style(ui.LivePose(func() mygostyle.Transform {
							p := progress.Get()
							if w < phoneWidth {
								return mygostyle.Transform{YPercent: 10 * (1 - p), Scale: 0.95 + 0.05*p}
							}
							return mygostyle.Transform{Y: 20 * (1 - p), Scale: 0.96 + 0.04*p}
						}))
						panel.Children(func() {
							ui.Box().Key("stage-focus").Style(
								mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(1), mygostyle.Height(1),
							).Label(locales.LyricsFullScreen()).Focusable().AutoFocus().FocusRing(false)
							ui.Dynamic(func() { s.stageGround(panel, t, style) })
							s.stageKeys()
							top, bottom := k.top, k.bottom
							if w < phoneWidth {
								s.stageUpright(t, w, h, top, bottom, style)
								s.stageClose(top + 28)
								return
							}

							margin := max(24, 0.03*w)
							left := min(max(0.26*w, 190), 380)
							cover := min(left, 0.42*h)
							// A narrow window has room for the lyrics before the buttons and the
							// covers of the queue.
							controls, queue := w >= 600, w >= 760
							ui.Row().Style(mygostyle.Width(w), mygostyle.Height(h), mygostyle.Align(mygostyle.Center), mygostyle.Padding(0, margin), mygostyle.Gap(max(20, 0.02*w))).Children(func() {
								ui.Row().Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Start), mygostyle.Gap(16)).Children(func() {
									if controls {
										s.stageControls(cover)
									}
									ui.Column().Style(mygostyle.Width(left), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(14)).Children(func() {
										s.stageCover(t, cover, style)
										ui.Text(t.Title).Style(mygostyle.FontSize(s.lk.size(1)), mygostyle.FontWeight(700), mygostyle.TextColor(stageInk), mygostyle.TextAlign(mygostyle.Center), mygostyle.MaxLines(2))
										ui.Text(names(t.Artists)).Style(mygostyle.FontSize(s.lk.smallSize()), mygostyle.TextColor(stageDim), mygostyle.TextAlign(mygostyle.Center), mygostyle.MaxLines(1))
									})
								})
								ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(h)).Children(func() {
									s.stageLyrics(style)
								})
								if queue {
									s.stageQueue(h)
								}
							})
							s.stageClose(top + 20)
							s.stageDrag()
						})
						scrim.Hidden(false)
						_ = scrim
					})
				})
			})
			_ = window
		})
	})
}

// stageUpright lays the stage out in a window narrower than a phone's, as
// a phone held upright: the cover small, beside the title and the artist,
// over the lyrics, which take the whole width. The cover's column of a
// computer's stage would leave the lyrics a third of the width, a word or
// two a line. It keeps clear of the system's bars, top and bottom.
func (s *shell) stageUpright(t media.Track, w, h, top, bottom float32, style lyricStyle) {
	k := &s.lk
	ui.Column().Style(mygostyle.Width(w), mygostyle.Height(h), mygostyle.Padding(top+20, 0, bottom, 0)).Children(func() {
		// The end leaves room for the close button (stageClose).
		ui.Row().Key("stage-head").Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(12), mygostyle.Padding(0, 72, 8, 20)).Children(func() {
			s.stageCover(t, 56, style)
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
				ui.Text(t.Title).Style(mygostyle.FontSize(k.bodySize()), mygostyle.FontWeight(700), mygostyle.TextColor(stageInk), mygostyle.MaxLines(1))
				ui.Text(names(t.Artists)).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(stageDim), mygostyle.MaxLines(1))
			})
		})
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinHeight(0)).Children(func() {
			s.stageLyrics(style)
		})
	})
}

// Don't carry a flight across a seek, a track change or untimed lyrics.
func (s *shell) stageLyrics(style lyricStyle) {
	view := &s.lyricsView.stage
	cur, _ := s.currentTrackPeek()
	seek := func() uint64 {
		if s.playback != nil {
			return s.playback.SeekRevision.Get()
		}
		return s.st.SeekRevision
	}
	seekPeek := seek()
	if view.track != cur.ID || view.seekRevision != seekPeek {
		s.stage.ball = ballRig{}
	}
	if !s.lyricsBallOn() {
		s.stage.ball = ballRig{}
	}
	seekSeen := false
	ui.Watch(seek, func(_, _ uint64) {
		if !seekSeen {
			seekSeen = true
			return
		}
		s.stage.ball = ballRig{}
	})
	s.stage.ballLine = false
	s.lyricsWith(lyricsOptions{stage: &style})
	if s.lyricsBallOn() {
		ballOverlay(&s.stage.ball)
	} else {
		s.stage.ball = ballRig{}
	}
}

// currentTrackPeek reads the current track without subscribing.
func (s *shell) currentTrackPeek() (media.Track, bool) {
	if s.playback != nil {
		t := s.playback.Track.Peek()
		return t.Track, t.Present
	}
	if cur, ok := s.st.Current(); ok {
		return cur.Track, true
	}
	cur, ok := s.p.State().Current()
	return cur.Track, ok
}

// stageDrag is the strip along the top of the stage that drags the window
// under a hidden title bar, as the top bar does, clear of the window's
// buttons. Absolute, and last, it paints and takes the pointer above the
// lyrics there.
func (s *shell) stageDrag() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Box().Key("stage-drag").Style(
		mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0),
		mygostyle.Dynamic(func() mygostyle.Attr {
			b := bar.Get()
			if b.Height <= 0 {
				return mygostyle.Invisible(true)
			}
			return mygostyle.Of(mygostyle.Left(b.Left), mygostyle.Right(b.Right), mygostyle.Height(b.Height))
		}),
	).DragWindow()
}

// stageGround paints the softened cover and its scrim under the lyrics.
func (s *shell) stageGround(panel ui.Element, t media.Track, st lyricStyle) {
	b := s.art.backdrop(t.Artwork)
	panel.Style(mygostyle.Background(mygostyle.RGB(0, 0, 0)))
	if b == nil {
		accent := s.lk.accent
		panel.Draw(func(p *ui.Painter, r ui.Rect) { paintStageGround(p, r, nil, accent, st.scrim) })
		return
	}
	backdropImage(b).Style(mygostyle.ZIndex(-1))
	ui.Box().Key("stage-veil").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Left(0), mygostyle.ZIndex(-1)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) { paintStageVeil(p, r, st.scrim) })
}

// paintStageGround paints the ground of the stage on r: the cover b,
// stretched over it, then the veil. Without a cover, the accent's light
// stands in for it.
func paintStageGround(p *ui.Painter, r ui.Rect, b *ui.Bitmap, accent mygostyle.Color, scrim float32) {
	if b != nil {
		p.Image(b, r, ui.Cover)
	} else {
		p.Fill(r, accent.Alpha(0.4), 0)
	}
	paintStageVeil(p, r, scrim)
}

// paintStageVeil darkens r by the scrim's strength, and its foot more.
func paintStageVeil(p *ui.Painter, r ui.Rect, scrim float32) {
	top := uint8(255 * scrim)
	// Composite the extra black at the foot into the scrim's alpha.
	bottom := top + uint8((120*uint16(255-top)+127)/255)
	p.FillGradient(r, ui.LinearGradient{
		From:  mygostyle.RGBA(0, 0, 0, float32(top)/255),
		To:    mygostyle.RGBA(0, 0, 0, float32(bottom)/255),
		Angle: 180,
	}, 0)
}

// stageCover shows the track's cover, size across, in the style's corners.
func (s *shell) stageCover(t media.Track, size float32, st lyricStyle) {
	frame := ui.Box().Key("stage-cover").Style(
		mygostyle.Width(size), mygostyle.Height(size), mygostyle.NoShrink(true),
		mygostyle.Radius(st.cover), mygostyle.Overflow(mygostyle.Clip),
		mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 14, Blur: 44, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 140.0/255)}),
	)
	frame.Style(mygostyle.Background(stageInk.Alpha(0.12)))
	frame.Children(func() {
		ui.Dynamic(func() {
			if len(t.Artwork) > 0 {
				if b := s.art.watch(s.artAt(t.Artwork, size), s.artPixels(size)); b != nil {
					ui.Image(b).Fit(ui.Cover).Style(mygostyle.Width(size), mygostyle.Height(size))
				}
			}
		})
	})
}

// stageClose is the button that closes the stage, at its top right, top
// down from the window's top, or below the window's buttons on Windows.
func (s *shell) stageClose(top float32) {
	bar := ui.Current().TitleBar()
	topOf := func() float32 {
		b := bar.Get()
		if b.Right > 0 {
			return max(top, b.Height+8)
		}
		return top
	}
	b := s.buttonBase().Key("stage-close").Style(
		mygostyle.Position(mygostyle.Absolute), mygostyle.Top(topOf), mygostyle.Right(20),
		mygostyle.Width(40), mygostyle.Height(40), mygostyle.Radius(20), mygostyle.Cursor(mygostyle.CursorPointer),
		mygostyle.Hover(mygostyle.Background(stageInk.Alpha(0.16))),
	).Label(locales.LyricsStageClose()).Tooltip(locales.LyricsStageCloseTip())
	b.Children(func() { ui.Icon(icon("close")).Style(mygostyle.FontSize(18), mygostyle.TextColor(stageInk)) })
	b.OnClick(func() {
		s.stageOpenSignal().Set(false)
	})
}

// stageCredit names where the lyrics come from, as lyricsCredit does, in
// the stage's ink: their licence asks for it wherever they show.
func (s *shell) stageCredit(ly lyrics.Lyrics) {
	ui.RichText(func() {
		s.creditParts(ly)
	}).Style(mygostyle.FontSize(s.lk.captionSize()), mygostyle.TextColor(stageDim), mygostyle.Padding(16, 28))
}

// pageLyricsStatus keeps the source picker available even when a track is
// marked instrumental. Only transient failures offer a retry.
func (s *shell) pageLyricsStatus(track media.Track, message string, err error) {
	k := &s.lk
	ui.Column().Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center), mygostyle.Gap(k.tokens().Space4)).Children(func() {
		title := ui.Text(message).Style(
			mygostyle.TextAlign(mygostyle.Center), mygostyle.FontSize(k.subtitleSize()),
			mygostyle.FontWeight(mygostyle.Weight(k.leadWeight())), mygostyle.TextColor(k.text),
		)
		if err != nil {
			title.Tooltip(err.Error())
		}
		ui.Row().Style(mygostyle.Wrap(true), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(8)).Children(func() {
			if err != nil {
				s.button("lyrics-retry-page", locales.WidgetsTryAgain(), true).OnClick(func() {
					s.forget("lyrics:" + track.ID)
				})
			}
			s.button("lyrics-choice-empty-page", locales.LyricsChoiceOpen(), false).OnClick(func() {
				s.openLyricsChoice(track)
			})
		})
	})
}

// lyricsEmpty says why there are no lyrics to show, in the panel's ink, or
// the stage's when o is for the stage.
func (s *shell) lyricsEmpty(o lyricsOptions, text string) {
	if o.stage == nil {
		if o.large && o.sheet == nil {
			ui.Show(func() bool {
				cur, ok := s.currentTrack()
				return ok && !cur.IsEpisode()
			}, func() {
				cur, _ := s.currentTrack()
				s.pageLyricsStatus(cur, text, nil)
			}, func() {
				s.emptyIn(text)
			})
			return
		}
		s.emptyIn(text)
		return
	}
	ui.Text(text).Style(mygostyle.FontSize(s.lk.size(1.25)), mygostyle.TextColor(stageDim), mygostyle.Padding(8, 28))
}

// lyricStyleCommands choose the style of the lyrics from the command
// palette, as the theme's commands choose a theme.
func (s *shell) lyricStyleCommands() []command {
	cmds := make([]command, 0, len(lyricStyles))
	for _, st := range lyricStyles {
		cmds = append(cmds, command{"lyrics.style." + string(st.id), locales.LyricsStageStyle(st.title()), "", locales.CmdGroupLyrics(), func() {
			s.set.LyricsStyle = st.id
			s.save()
		}})
	}
	return cmds
}
