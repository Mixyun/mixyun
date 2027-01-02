package main

import (
	"context"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/cmd/mixyun/internal/playbackui"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

func (s *shell) playerWidth() float32 {
	c := ui.Current()
	w := c.Size().Peek().Width
	return w - s.railWidth() - 2*s.lk.gutter
}

const stackedPlayerWidth = 740

func (s *shell) playerExtra() float32 {
	if s.playerWidth() < stackedPlayerWidth {
		return 44
	}
	return 0
}

// playerRoom includes the visualizer even while paused, so the last
// item on a page can always scroll clear of the controls.
func (s *shell) playerRoom() float32 {
	if !s.lk.floating {
		return 0
	}
	room := s.lk.barRoom() + s.playerExtra()
	if s.barSpectrum() {
		room += 12
	}
	return room
}

func (s *shell) barSpectrum() bool {
	c := ui.Current()
	return s.set.ShowSpectrum && s.set.SpectrumPosition == settings.SpectrumPlayerBar && !ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
}

// playerBar floats above the scrolling pane. Only its own bounds sample
// the backdrop; the sidebar and the queue keep their own surfaces.
func (s *shell) playerBar() ui.Element {
	k := &s.lk
	w := s.playerWidth()
	extra := s.playerExtra()
	if s.barSpectrum() {
		strip := ui.Box().Style(style.Height(12), style.NoShrink(true), style.Margin(0, k.gutter))
		if k.floating {
			strip.Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(k.barRoom()+extra))
		}
		strip.Children(func() { s.visualizer(12) })
	}
	const pad, gap = 12, 12
	bar := ui.Row().Key("desktop-player").Style(style.NoShrink(true), style.Height(k.player+extra), style.Padding(0, pad), style.Gap(gap), style.Align(style.Center))
	// The space between controls belongs to the player, never a track below it.
	bar.OnClick(s.expandPlayer)
	s.move.bar = bar
	if s.move.leaving {
		// A resize or a sidebar change may have moved the destination.
		ui.AfterFrame(func() {
			if bar.Valid() && s.move.leaving {
				s.move.origin = bar.Bounds()
			}
		})
	}
	if k.floating {
		tint := col(over(nrgba(k.surface2), nrgba(k.bg)))
		rim, shade, opacity := float32(0.76), float32(0.15), float32(0.43)
		if k.dark {
			rim, shade, opacity = 0.14, 0.38, 0.59
		}
		bar.Style(style.Position(style.Absolute), style.Left(k.gutter), style.Right(k.gutter), style.Bottom(floatMargin))
		bar.Material(frost{glass.Blur{Radius: 12}, tint.Alpha(opacity)})
		bar.Style(style.Radius(k.radius), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, rim)),
			style.Shadow(style.BoxShadow{Y: 5, Blur: 22, Spread: -5, Color: style.RGBA(0, 0, 0, shade)}))
	} else {
		bar.Style(style.Margin(0, k.gutter), style.Background(k.surface), style.BorderWidth(1, 0, 0, 0), style.BorderColor(k.border))
	}
	// The transport stays centered when the two sides can share the
	// remaining space. Reserve room for device and speed menu anchors.
	const transportMin = 232
	inner := w - 2*(pad+gap+1)
	const side = 5*roomOutput + 140
	transport := max(float32(transportMin), min(inner-2*side, inner*0.36, 560))
	center := func(width float32) {
		ui.Column().Style(style.Width(width), style.NoShrink(true), style.Gap(2), style.Align(style.Center)).Children(func() {
			s.transport()
			s.progressRow(false)
		})
	}
	if extra > 0 {
		// Give the auxiliary controls their own row so the title stays readable.
		bar.Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8)).Children(func() { s.nowPlayingInfo(true) })
					center(max(float32(transportMin), w/2))
				})
				ui.Row().Style(style.Gap(4), style.Justify(style.End)).Children(func() { s.playerSide() })
			})
		})
		return bar
	}
	bar.Children(func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(72), style.Gap(12)).Children(func() { s.nowPlayingInfo(w < 800) })
		center(transport)
		// Let the right group grow to its intrinsic width when the speed
		// icon becomes a label. Its right edge anchors the open speed menu.
		minimum := float32(side)
		if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
			minimum -= roomOutput // no status bar lyrics button
		}
		if speed, _ := s.playingSpeed(); *speed != 1 {
			minimum += 32
		}
		if s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect {
			minimum += roomOutput
		}
		if s.castShown() {
			minimum += roomOutput
		}
		if hasSurround(s.st) {
			minimum += 44
		}
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(minimum), style.Gap(4), style.Justify(style.End)).Children(func() { s.playerSide() })
	})
	return bar
}

// barRoom is the height the player bar takes at the window's foot, with
// the margin under it when it floats.
func (k *look) barRoom() float32 {
	if k.floating {
		return k.player + floatMargin
	}
	return k.player
}

func (k *look) playerArtSize() float32 {
	return min(56, k.player-20)
}

func (s *shell) expandPlayer() {
	if _, ok := s.currentTrackPeek(); !ok {
		return
	}
	if !ui.Current().Preferences().ReduceMotion {
		s.move.library = s.router.Location()
		s.move.origin = s.move.bar.Bounds()
		if !s.move.leaving {
			s.move.coverAnim.Jump(0)
		}
		s.move.coverArmed = false
		s.setFromBar(true)
	}
	s.navigate("/now-playing")
}

func (s *shell) nowPlayingInfo(compact bool) {
	m := s.playback
	k := &s.lk
	if m == nil {
		ui.Text(k.words(locales.PlayerPickSomething())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		return
	}
	size := k.playerArtSize()
	c := ui.Current()
	sizeR := c.Size()
	ui.Show(func() bool { return !m.Current.Get().Present }, func() {
		ui.Text(k.words(locales.PlayerPickSomething())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}, func() {
		// The artwork and its menu follow the current track; the title and
		// artist line below are bound to the model signals in place.
		ui.Dynamic(func() {
			t := m.Track.Get()
			if !t.Present {
				return
			}
			tr := t.Track
			art := s.buttonBase().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Cursor(style.CursorPointer), s.playerFlight("art", false)).Label(locales.PlayerOpenNowPlaying())
			art.ContextMenu(func(menu *ui.Menu) { s.trackMenu(menu, tr) })
			art.OnClick(s.expandPlayer)
			art.Children(func() { s.cover("player-cover", tr.Artwork, size, false) })
			if compact {
				art.Tooltip(trackLine(tr))
			}
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(3), s.playerFlight("credits", false)).Children(func() {
			link := s.buttonBase().Style(style.Justify(style.Start), style.MinWidth(0), style.Cursor(style.CursorPointer)).Label(func() string {
				if cur, ok := m.CurrentTrack(); ok {
					return cur.Title
				}
				return ""
			})
			link.OnClick(func() {
				cur, ok := m.CurrentTrack()
				if !ok {
					return
				}
				if cur.Album != nil && cur.Album.ID != "" {
					s.navigate(albumPath(cur.Album.ID))
					return
				}
				s.expandPlayer()
			})
			link.Children(func() {
				title := playbackui.Title(m).Style(style.FontSize(k.bodySize()), style.FontWeight(600), style.SingleLine(true), style.MinWidth(0))
				title.Tooltip(func() string {
					if cur, ok := m.CurrentTrack(); ok {
						return cur.Title
					}
					return ""
				})
			})
			ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
				ui.Dynamic(func() {
					t := m.Track.Get()
					if t.Present {
						s.sourceMark(t.Track.Source, false)
					}
				})
				artistsLine := func() string {
					t := m.Track.Get()
					if !t.Present {
						return ""
					}
					return s.artistsLineFrom(t.Track, m.Source.Get())
				}
				artists := ui.Text(artistsLine).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
				artists.Tooltip(artistsLine)
			})
			ui.Show(func() bool {
				if s.panel == "queue" {
					return false
				}
				next, ok := m.Queue.Get().UpNext()
				cur, has := m.CurrentTrack()
				if !ok || !has || next.Track.ID == cur.ID {
					return false
				}
				return sizeR.Get().Width >= 1100
			}, func() {
				line := func() string {
					next, ok := m.Queue.Get().UpNext()
					if !ok {
						return ""
					}
					return locales.PlayerUpNextLine(next.Track.Title, names(next.Track.Artists))
				}
				up := ui.Text(line).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.Opacity(0.82), style.SingleLine(true), style.MinWidth(0))
				up.Tooltip(line)
			})
		})
		if compact {
			return
		}
		ui.Dynamic(func() {
			t := m.Track.Get()
			if !t.Present {
				return
			}
			ui.Row().Style(style.NoShrink(true)).Children(func() {
				s.iconButton("player-signal", "playing", locales.TrackInfoSignalPath(), false, 18).OnClick(func() { s.showSignalPath(t.Track) })
				s.likeButton("player-like", t.Track, 18)
				s.dislikeButton("player-dislike", t.Track, 18)
			})
		})
	})
}

// artistsLineFrom is artistsLine from the model's source snapshot, read in
// a binding so the line follows track and playback changes.
func (s *shell) artistsLineFrom(t media.Track, src playbackui.SourceState) string {
	line := names(t.Artists)
	if src.HasSource {
		switch {
		case src.Mode == player.ModeStream && src.TrackID != t.ID:
			line = locales.PlayerViaYouTube(line, sourceName(src.TrackSource))
		case src.Mode == player.ModeConnect:
			line = locales.PlayerOnSpotify(line)
		}
	}
	if sp := src.Speed; sp > 0 && sp != 1 && src.HasSource {
		line = locales.PlayerSpeed(line, speedLabel(sp))
	}
	if src.Waiting {
		line = locales.PlayerWaiting(line)
	}
	return line
}

// likeButton likes a track, or no longer.
func (s *shell) likeButton(key string, t media.Track, size float32) {
	if s.phone.on {
		s.phoneRating(key, t, size, false)
		return
	}
	on := s.a.IsLiked(t.ID)
	label := locales.PlayerLike()
	if on {
		label = locales.PlayerUnlike()
	}
	s.ratingButton(key, "heart", label, on, size, func() {
		s.setLiked(t, !on)
	})
}

// dislikeButton dislikes a track, or no longer.
func (s *shell) dislikeButton(key string, t media.Track, size float32) {
	if s.phone.on {
		s.phoneRating(key, t, size, true)
		return
	}
	on := s.a.IsDisliked(t.ID)
	label := locales.PlayerDislike()
	if on {
		label = locales.PlayerUndislike()
	}
	s.ratingButton(key, "dislike", label, on, size, func() {
		s.setDisliked(t, !on)
	})
}

// ratingButton is a 32px button of the icon name, which tells whether the
// user rates the track so: muted, in ink under the pointer, and filled
// with the accent when on. Its click runs onClick.
func (s *shell) ratingButton(key, name, label string, on bool, size float32, onClick func()) {
	k := &s.lk
	svg := icons[name]
	ink := k.muted
	if on {
		svg = solidIcons[name]
		ink = k.accent
	}
	st := style.Of(
		style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(k.hover), style.TextColor(k.text)),
	)
	b := s.buttonBase().Key(key).Style(st).Label(label).Tooltip(label).OnClick(onClick)
	if s.phone.on && size >= 20 {
		b.Style(style.Width(44), style.Height(44), style.Radius(k.round(44)), style.NoShrink(true))
		s.pressMotion(b, 0.86)
	}
	b.Children(func() {
		if k.fx.litomore && name == "heart" {
			fill := k.surface
			if on {
				fill = k.tiles[1]
			}
			ui.Box().Style(style.Width(size), style.Height(size)).Draw(func(p *ui.Painter, r ui.Rect) { pixelHeart(p, r, k.text, fill) })
			return
		}
		ui.Icon(svg).Style(style.FontSize(size), style.TextColor(ink))
	})
}

// setLiked likes a track or no longer, beside the main thread: liking a
// Spotify track asks Spotify. Liking a disliked track takes the dislike
// back, which the player hears of at once.
func (s *shell) setLiked(t media.Track, on bool) {
	// A phone's tick, as the heart fills or empties (#910).
	if on {
		s.tick(feelLight)
	} else {
		s.tick(feelSelection)
	}
	if on && s.a.IsDisliked(t.ID) {
		s.p.Disliked(t.ID, false)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := s.svc.Collection.SetLiked(ctx, t, on)
		s.ratingChanged(func() {
			if err != nil {
				s.pushNote(noticeOf(err))
			}
		})
	}()
}

// setDisliked dislikes a track or no longer. The player hears of it at
// once, and moves on from the track if it plays, while the settings skip
// disliked songs; the library keeps it, and YouTube Music hears of it,
// beside the main thread. A dislike says so at once, in a toast whose undo
// takes it back, likes the track again if it was liked, and goes back to
// it where it was if it played.
func (s *shell) setDisliked(t media.Track, on bool) {
	s.p.Disliked(t.ID, on)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := s.svc.Collection.SetDisliked(ctx, t, on)
		s.ratingChanged(func() {
			if err != nil {
				// The library keeps what it had: the player too.
				s.p.Disliked(t.ID, !on)
				s.pushNote(noticeOf(err))
			}
		})
	}()
	if !on {
		return
	}
	liked := s.a.IsLiked(t.ID)
	back := func() {}
	if cur, ok := s.st.Current(); ok && cur.Track.ID == t.ID && s.set.SkipDisliked {
		uid, at := cur.UID, s.st.Position
		playing := s.st.Playing || s.st.Loading || s.st.Waiting && s.st.WillPlay
		back = func() { s.p.Return(uid, at, playing) }
	}
	s.pushActionToast(actionToast{locales.PlayerDisliked(t.Title), locales.PlayerUndo(), func() {
		s.p.Disliked(t.ID, false)
		if liked {
			s.setLiked(t, true)
		} else {
			s.setDisliked(t, false)
		}
		back()
	}})
}

func (s *shell) transport() {
	s.transportRow(false)
}

func (s *shell) transportRow(deck bool) {
	k := &s.lk
	row := ui.Row().Style(style.Gap(12), style.Align(style.Center))
	button := s.deckButton

	if deck {
		row.Style(style.Width(style.Fill), style.Gap(0), style.Justify(style.SpaceBetween))
	} else if s.phone.on {
		row.Style(style.Width(style.Fill), style.Gap(0), style.Justify(style.SpaceBetween), style.Align(style.Center))
		button = func(key, name, label string, main, disabled bool) ui.Element {
			b := s.sheetTransportButton(key, name, label, main, disabled)
			return s.phone.pages.moveButton(b, key)
		}
	}
	row.Children(func() {
		if deck {
			ui.Box().Style(s.deckFade()).Children(func() { s.miniVolume(s.playback) })
		}
		if s.phone.on && !deck {
			mode, label := repeatOf(s.st.Repeat)
			if s.st.Shuffle {
				mode, label = "shuffle", locales.PlayerShuffle()
			} else if s.st.Repeat == player.RepeatOff {
				mode = "inOrder"
			}
			s.iconButton("play-mode", mode, label, false, 22).Style(s.phone.pages.secondaryControl(), style.Width(44), style.Height(44)).OnClick(func() { s.tick(feelSelection); s.p.CyclePlayMode() })
		} else {
			s.iconButton("shuffle", "shuffle", locales.PlayerShuffle(), s.st.Shuffle, 18).Style(s.playerFlight("shuffle", deck)).OnClick(func() {
				s.tick(feelSelection)
				s.p.ToggleShuffle()
			})
		}
		playback := func() {
			button("previous", "previous", locales.PlayerPrevious(), false, false).Style(s.playerFlight("previous", deck)).OnClick(func() {
				s.tick(feelLight)
				s.prevTrack()
			})
			if s.phone.on && !deck {
				name, label := toggleOf(s.st)
				button("toggle", name, label, true, s.st.Loading || len(s.st.Queue) == 0).OnClick(func() { s.tick(feelLight); s.p.Toggle() })
			} else if s.playback != nil {
				toggle := playbackui.ToggleButton(s.playback, s.barOptions())
				toggle.Style(s.playerFlight("toggle", deck))
				if !deck && k.floating {
					toggle.Style(style.Shadow(style.BoxShadow{Y: 3, Blur: 10, Spread: -2, Color: k.text.Alpha(0.22)}), style.Pressed(style.Scale(0.94)))
				}
			} else {
				name, label := toggleOf(s.st)
				button("toggle", name, label, true, true)
			}
			// TODO(Phase 6): restore the buffering pulse with a Show-scoped
			// animation, so an idle button requests no frames.
			button("next", "next", locales.PlayerNext(), false, false).Style(s.playerFlight("next", deck)).OnClick(func() {
				s.tick(feelLight)
				s.nextTrack()
			})
		}
		if s.phone.on && !deck {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(playback)
			s.phone.pages.moveButton(s.iconButton("sheet-queue", "queue", locales.PlayerQueue(), false, 22), "queue").Style(style.Width(44), style.Height(44)).OnClick(s.openPhoneQueue)
			return
		}
		playback()
		rep, label := repeatOf(s.st.Repeat)
		s.iconButton("repeat", rep, label, s.st.Repeat != player.RepeatOff, 18).Style(s.playerFlight("repeat", deck)).OnClick(func() {
			s.tick(feelSelection)
			s.p.CycleRepeat()
		})
		if deck {
			s.iconButton("now-queue-toggle", "queue", locales.PlayerQueue(), s.nowQueue, 18).Style(s.deckFade()).OnClick(func() {
				s.togglePanel("queue")
			})
		}
	})
}

// toggleOf is the icon and the label of the play button, which tells
// what it does: a track that loads can't be paused, and one that waits for
// the network plays once it's back unless paused.
func toggleOf(st player.State) (name, label string) {
	switch {
	case st.Waiting && st.WillPlay:
		return "pause", locales.PlayerPauseWaiting()
	case st.Waiting:
		return "play", locales.PlayerPlayWaiting()
	case st.Loading:
		return "play", locales.PlayerLoading()
	case st.Playing:
		return "pause", locales.PlayerPause()
	}
	return "play", locales.PlayerPlay()
}

// pulses reports whether the play button pulses: while the track buffers,
// or waits for the network to play.
func pulses(st player.State) bool { return st.Buffering || st.Waiting && st.WillPlay }

// progressRow shows where the track is, and seeks once the user lets go. A
// live stream shows that it is, in place of a time and a length, and has
// no seeking; nor has a track that loads, as it can't be paused either.
func (s *shell) progressRow(deck bool) {
	k := &s.lk
	if s.st.Live {
		s.seeking = false
		ui.Row().Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
			ui.Text(k.sentence(locales.PlayerLive())).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.Width(44), style.TextAlign(style.End))
			ui.Slider(ui.NewSignal(1.0), 0, 1).Key("seek").Style(style.Grow(1), style.MinWidth(0)).Label(locales.PlayerNoSeeking()).Disabled(true)
			ui.Box().Style(style.Width(44))
		})
		return
	}
	cur, ok := s.st.Current()
	dur := s.st.Duration
	if dur <= 0 && ok {
		dur = ms(cur.Track.DurationMs)
	}
	if s.playback != nil && s.seekTo != nil {
		ui.Watch(func() time.Duration { return s.playback.Position.Get() }, func(pos, _ time.Duration) {
			if !s.seeking && s.seekTo.Peek() != pos.Seconds() {
				s.seekTo.Set(pos.Seconds())
			}
		})
	}
	pos := s.st.Position
	if s.playback != nil {
		pos = s.playback.Position.Peek()
	}
	if s.seekTo != nil {
		pos = time.Duration(s.seekTo.Peek() * float64(time.Second))
	}
	countdown := func() {
		if s.playback == nil || s.playback.MixAt.Peek() == 0 {
			return
		}
		model := s.playback
		ui.Text(func() string {
			mix := s.p.State().Mix
			beats := int(math.Ceil((mix.At - model.Position.Get()).Minutes() * mix.BPM))
			if beats < 1 || beats > 16 {
				return ""
			}
			return locales.AutomixCountdown(beats)
		}).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.SingleLine(true), style.FontFeatures("tnum"))
	}
	elapsed := clock(pos)
	length := clockLength(dur)
	if deck {
		seek := s.seekSlider(s.seekTo, max(dur.Seconds(), 1), true).Style(style.Width(style.Fill)).KeepFocus().Label(locales.PlayerSeek()).Disabled(!ok || s.st.Loading)
		s.seekRelease(seek.Style(s.playerFlight("seek", deck)), ok)
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), s.deckFade()).Children(func() {
			if s.playback != nil {
				playbackui.Elapsed(s.playback).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.SingleLine(true))
				countdown()
				playbackui.Length(s.playback).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.SingleLine(true))
			} else {
				ui.Text(elapsed).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.SingleLine(true))
				ui.Text(length).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.SingleLine(true))
			}
		})
		return
	}
	// Reserve both ends for the longest clock, including the rounded-up
	// duration. Tabular digits keep the slider still while seeking.
	widest := length
	if len(elapsed) > len(length) {
		widest = elapsed
	}
	width := float32(44)
	if len(widest) > len("00:00") || k.scale > 1 {
		layout := ui.ShapeText(widest, style.Of(style.Font(k.body), style.FontSize(k.captionSize()), style.FontFeatures("tnum")), 0)
		width = max(width, layout.Width+2)
	}
	ui.Row().Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640), style.Align(style.Center)).Children(func() {
		if s.playback != nil {
			playbackui.Elapsed(s.playback).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(width), style.SingleLine(true), style.TextAlign(style.End))
		} else {
			ui.Text(elapsed).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(width), style.SingleLine(true), style.TextAlign(style.End))
		}
		seek := s.seekSlider(s.seekTo, max(dur.Seconds(), 1), false).Style(style.Grow(1), style.MinWidth(0)).KeepFocus().
			Label(locales.PlayerSeek()).Disabled(!ok || s.st.Loading)
		s.seekRelease(seek.Style(s.playerFlight("seek", deck)), ok)
		countdown()
		if s.playback != nil {
			playbackui.Length(s.playback).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(width), style.SingleLine(true))
		} else {
			ui.Text(length).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(width), style.SingleLine(true))
		}
	})
}

func (s *shell) seekRelease(seek ui.Element, ok bool) {
	pinAcross(seek, s.seekPin)
	if !ok || s.seekTo == nil {
		s.seeking = false
		return
	}
	seekNow := func() {
		s.p.Seek(time.Duration(s.seekTo.Peek() * float64(time.Second)))
	}
	seek.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			s.seeking = true
		case ui.PointerRelease:
			s.seeking = false
			seekNow()
		case ui.PointerCancel:
			s.seeking = false
		}
	})
	seek.OnChange(func() {
		if !s.seeking {
			seekNow()
		}
	})
}

// pinAcross keeps a finger dragging slider sl across on it, on a phone or
// a tablet, rather than on the pages around it: the now playing sheet's
// pages slide across too (#1038). Past the slop, a finger drags the
// innermost Draggable along its way, and a slider is none, so the sheet's
// pages took the finger from the seek bar and slid to the lyrics. As a
// Draggable across that never moves, at pin, the slider is that
// innermost one, and follows the finger as it does.
func pinAcross(sl ui.Element, pin *ui.Signal[ui.Point]) {
	if !onPhone || pin == nil {
		return
	}
	ui.AfterFrame(func() { pin.Set(ui.Point{}) })
	sl.Draggable(pin, ui.DraggableOptions{Axis: style.Horizontal, Bounds: &ui.Rect{}, Rigid: true})
}

func (s *shell) playerSide() {
	s.sideControls(false, ui.NewSignal(false))
}

func (s *shell) playbackExtras(speedOpen *ui.Signal[bool]) {
	ui.Row().Key("playback-extras").Style(style.Gap(4), style.NoShrink(true)).Children(func() {
		cur, _ := s.st.Current()
		s.dislikeButton("player-dislike", cur.Track, 18)
		s.sideControls(true, speedOpen)
	})
}

func (s *shell) sideControls(deck bool, speedOpen *ui.Signal[bool]) {
	room := s.outputRoom()
	if hasSurround(s.st) {
		s.surroundButton()
	}
	// The menu bar's on macOS, the taskbar's on Windows; an episode has
	// no lyrics. It shows whatever the room, before the device button.
	cur, _ := s.st.Current()
	here := (runtime.GOOS == "darwin" || runtime.GOOS == "windows") && !cur.Track.IsEpisode()
	room.place(s.outputChoice(), here)
	if deck {
		room.shown = s.outputChoice()
	}
	// Always there, as the device button's slot is, so that the controls
	// after it keep what they hold as it comes and goes.
	slot := ui.Row().Key("statuslyrics-slot").Style(style.NoShrink(true))
	if !room.lyrics {
		slot.Style(style.Margin(0, -4, 0, 0))
	} else {
		slot.Children(func() {
			s.iconButton("statuslyrics", "statuslyrics", locales.PlayerStatusBarLyrics(), s.set.StatusBarLyrics, 18).OnClick(func() {
				s.set.StatusBarLyrics = !s.set.StatusBarLyrics
				s.save()
			})
		})
	}
	if !deck {
		s.iconButton("queue", "queue", locales.PlayerQueue(), s.panel == "queue", 18).OnClick(func() {
			s.togglePanel("queue")
		})
	}
	s.castButton()
	if s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect {
		s.devicesButton()
	}
	s.speedButton(speedOpen)
	s.outputButton(room)
	if !deck {
		s.volumeControl()
	}
	// A phone shows one window, which fills its screen: it has no
	// floating window, nor has Linux (floatsLyrics).
	if !onPhone && floatsLyrics {
		// It opens the floating window.
		float := s.iconButton("mini", "mini", locales.PlayerFloat(), false, 18)
		float.ContextMenu(func(m *ui.Menu) {
			// The floating window locks, and unlocks, here too.
			m.Item(locales.FloatLock()).Checked(s.set.FloatLocked).OnClick(func() {
				s.lockFloat(!s.set.FloatLocked)
			})
		})
		float.OnClick(func() {
			go s.svc.System.ToggleFloatingLyrics()
		})
	}
}

// hasSurround reports whether the track that plays has 5.1 surround audio
// beside its stereo audio.
func hasSurround(st player.State) bool {
	src := st.Source
	return src != nil && src.Mode == player.ModeStream && src.SurroundURL != ""
}

// surroundButton turns 5.1 surround on and off, as the setting of Settings
// › Playback does, for a track that has some: a 32px button of "5.1", in
// muted ink, which turns to ink over a tint on hover, and to the accent
// when on, of the layout's shape and press, as iconButton.
func (s *shell) surroundButton() {
	k := &s.lk
	onSig := ui.NewSignal(s.set.Surround)
	ui.DynamicOn(onSig.Get, func(on bool) {
		label := locales.PlayerSurroundOff()
		if on {
			label = locales.PlayerSurroundOn()
		}
		ink := k.muted
		if on {
			ink = k.accent
		}
		b := s.buttonBase().Key("surround").Style(
			style.Height(32), style.Padding(0, 6, 0, 6), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
			style.Hover(style.Background(k.hover), style.TextColor(k.text)),
			style.Pressed(style.Background(k.press)),
		).Label(label).Tooltip(label)
		s.pressMotion(b, 0.9)
		b.Children(func() {
			ui.Text("5.1").Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
		})
		b.OnClick(func() {
			s.set.Surround = !on
			onSig.Set(!on)
			s.save()
		})
	})
}

func (s *shell) togglePanel(p string) {
	if s.desktopPlaying() {
		s.nowQueue = !s.nowQueue
		s.refreshChrome()
		return
	}
	if s.panel == p {
		p = ""
	}
	s.showPanel(p)
}

// showPanel shows the side panel p, "" for none, as the next start does.
func (s *shell) showPanel(p string) {
	if s.desktopPlaying() {
		s.nowQueue = p == "queue"
		s.refreshChrome()
		return
	}
	s.panel, s.set.Panel = p, p
	if p == "" {
		s.set.Panel = "none"
	}
	s.panelOpenSignal().Set(p != "")
	s.save()
}

// volumeControl mutes, and sets the volume, as the wheel over it does. Its
// slider keeps its width whatever the window's, so that a turn of the
// volume takes the same stroke.
func (s *shell) volumeControl() {
	m := s.playback
	group := ui.Row().Style(style.Gap(4), style.Width(140), style.NoShrink(true))
	if s.lk.floating {
		group.Style(style.Gap(2), style.Padding(0, 9, 0, 4), style.Radius(18),
			style.Background(s.lk.text.Alpha(0.055)), style.Hover(style.Background(s.lk.text.Alpha(0.09))))
	}
	s.wheelVolume(group).Children(func() {
		// Unmuting on the first move must not replace the captured slider.
		type muteButton struct{ name, label string }
		ui.DynamicOn(func() muteButton {
			name, label := playbackMute(m)
			return muteButton{name, label}
		}, func(b muteButton) {
			s.iconButton("mute", b.name, b.label, false, 18).OnClick(m.ToggleMute)
		})
		vol := ui.NewSignal(m.VolumeLevel.Peek())
		slider := s.volumeSlider(vol).Key("volume").Style(style.Grow(1), style.MinWidth(0)).KeepFocus().Label(locales.PlayerVolume())
		bindVolumeSlider(m, slider, vol, ui.NewSignal(false))
	})
}

func (s *shell) volumeSlider(vol *ui.Signal[float64]) ui.Element {
	if !s.lk.floating {
		return ui.Slider(vol, 0, 1)
	}
	return fineSlider(vol, 1, s.lk.accent)
}

// devicesButton chooses the Spotify Connect device that plays Spotify
// tracks.
func (s *shell) devicesButton() {
	b := s.iconButton("devices", "devices", locales.PlayerDevices(), false, 18)
	b.Menu(func(m *ui.Menu) {
		chosen := s.set.SpotifyDevice
		devices := fetch(s, "devices", s.svc.Player.Devices)
		m.Item(locales.PlayerDeviceDefault()).Checked(chosen == "").OnClick(func() {
			s.setDevice("")
		})
		switch {
		case !devices.done:
			m.Item(locales.PlayerLooking()).Disabled(true)
		case devices.err != nil:
			m.Item(devices.err.Error()).Disabled(true)
		case len(devices.value) == 0:
			m.Item(locales.PlayerNoDevices()).Disabled(true)
		}
		for _, d := range devices.value {
			label := d.Name
			if d.Active {
				label = locales.PlayerDeviceActive(label)
			}
			m.Item(label).Checked(chosen == d.ID).Disabled(d.Restricted).OnClick(func() {
				s.setDevice(d.ID)
			})
		}
	})
	b.OnClick(func() {
		s.forget("devices")
	})
}

func (s *shell) setDevice(id string) {
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SpotifyDevice = id }); err != nil {
		s.pushNote(noticeOf(err))
	}
}
