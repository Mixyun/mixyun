package main

import (
	"context"
	"runtime"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) playerWidth() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	return w - s.railWidth() - 2*s.lk.gutter
}

const stackedPlayerWidth = 740

func (s *shell) playerExtra() float32 {
	if s.playerWidth() < stackedPlayerWidth {
		return 44
	}
	return 0
}

// playerBar shows what plays, the transport and where it is in the track,
// and the volume; the next track waits in view under the current one. It
// sits below the page, leaving the sidebar its full height.
// shortcut: its buttons are fixed; show, hide and reorder them as upstream's fzn0x/mixmusic#588 settles (#6).
func (s *shell) playerBar() {
	c := ui.Current()
	k := &s.lk
	w := s.playerWidth()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.set.ShowSpectrum && s.set.SpectrumPosition == settings.SpectrumPlayerBar && !c.Preferences().ReduceMotion {
		// Keep the strip reserved while paused so page content never jumps.
		// TODO(mygo 1.0): .Margin(k.gutter) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Margin(0, k.gutter), style.Height(12), style.NoShrink(true)).Children(func() { s.visualizer(12) })
	}
	// TODO(mygo 1.0): .Height(k.player) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin(k.gutter) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(style.Height(k.player), style.NoShrink(true), style.Margin(0, k.gutter), style.Padding(0, 9), style.Gap(8))
	// Over the cover's backdrop, the bar has no ground of its own: the backdrop shows through.
	bare := s.onBackdrop()
	if k.floating {
		shade := 0.16
		if k.dark {
			shade = 0.4
		}
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		bar.Margin(0, k.gutter, floatMargin).Radius(k.radius)
		if !bare {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			bar.Background(col(over(nrgba(k.surface2), nrgba(k.bg)))).Shadow(0, 6, 20, -6, style.RGBA(0, 0, 0, float32(shade)))
		}
	} else if !bare {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		bar.Background(k.surface).BorderWidth(1, 0, 0, 0).BorderColor(k.border)
	}
	// Give the two sides equal space around the transport whenever they fit.
	// On narrow pages let the title trim before squeezing the controls.
	const transportMin = 240
	inner := w - 2*9 - 2*8 // padding and gaps between the three groups
	// Five 32-wide buttons, their gaps and the fixed volume control.
	const side = 5*36 + 140
	transport := max(float32(transportMin), min(inner-2*side, inner*0.30))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if extra := s.playerExtra(); extra > 0 {
		// Give the auxiliary controls their own row so the title stays readable.
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		bar.Height(k.player + extra).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8)).Children(func() { s.nowPlayingInfo(true) })
					// TODO(mygo 1.0): .Width(max(float32(transportMin), w/2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(max(float32(transportMin), w/2)), style.NoShrink(true), style.Align(style.Center)).Children(func() {
						s.transport()
						s.progress()
					})
				})
				ui.Row().Style(style.Gap(4), style.Justify(style.End)).Children(func() { s.playerSide() })
			})
		})
		return
	}
	bar.Children(func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(72), style.Gap(12)).Children(func() { s.nowPlayingInfo(w < 800) })
		// TODO(mygo 1.0): .Width(transport) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(transport), style.NoShrink(true), style.Gap(6), style.Align(style.Center)).Children(func() {
			s.transport()
			s.progress()
		})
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
}

// barRoom is the height the player bar takes at the window's foot, with
// the margin under it when it floats.
func (k *look) barRoom() float32 {
	if k.floating {
		return k.player + floatMargin
	}
	return k.player
}

func (s *shell) nowPlayingInfo(compact bool) {
	m := s.playback
	k := &s.lk
	if m == nil {
		ui.Text(k.words(locales.PlayerPickSomething())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		return
	}
	size := float32(62)
	if k.player < 80 {
		size = k.player - 16
	}
	sizeR := ui.Current().Size()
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
			art := s.buttonBase().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.PlayerOpenNowPlaying())
			art.ContextMenu(func(menu *ui.Menu) { s.trackMenu(menu, tr) })
			art.OnClick(func() { s.navigate("/now-playing") })
			art.Children(func() { s.cover("player-cover", tr.Artwork, size, false) })
			if compact {
				art.Tooltip(trackLine(tr))
			}
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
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
				s.navigate("/now-playing")
			})
			link.Children(func() {
				title := playbackui.Title(m).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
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
				up := ui.Text(line).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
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
	on := s.a.IsLiked(t.ID)
	label := locales.PlayerLike()
	if on {
		label = locales.PlayerUnlike()
	}
	if s.ratingButton(key, "heart", label, on, size) {
		s.setLiked(t, !on)
	}
}

// dislikeButton dislikes a track, or no longer.
func (s *shell) dislikeButton(key string, t media.Track, size float32) {
	on := s.a.IsDisliked(t.ID)
	label := locales.PlayerDislike()
	if on {
		label = locales.PlayerUndislike()
	}
	if s.ratingButton(key, "dislike", label, on, size) {
		s.setDisliked(t, !on)
	}
}

// ratingButton is a 32px button of the icon name, which tells whether the
// user rates the track so: muted, in ink under the pointer, and filled
// with the accent when on. It reports whether it was clicked.
func (s *shell) ratingButton(key, name, label string, on bool, size float32) bool {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
	ink := k.muted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		ink = k.accent
	case b.Hovered():
		ink = k.text
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := b.Clicked()
	b.Children(func() {
		svg := icons[name]
		if on {
			svg = solidIcons[name]
		}
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(svg).Style(style.FontSize(size), style.TextColor(ink))
	})
	return clicked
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
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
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
		s.update(func() {
			if err != nil {
				// The library keeps what it had: the player too.
				s.p.Disliked(t.ID, !on)
				s.notes = append(s.notes, noticeOf(err))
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
	s.actionToasts = append(s.actionToasts, actionToast{locales.PlayerDisliked(t.Title), locales.PlayerUndo(), func() {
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
	row := ui.Row().Style(style.Gap(12))
	button := s.roundButton
	if deck {
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		row.FillWidth().Gap(0).Justify(style.SpaceBetween)
		button = s.deckButton
	}
	row.Children(func() {
		if deck {
			s.miniVolume()
		}
		s.iconButton("shuffle", "shuffle", locales.PlayerShuffle(), s.st.Shuffle, 18).OnClick(func() {
			s.tick(feelSelection)
			s.p.ToggleShuffle()
		})
		button("previous", "previous", locales.PlayerPrevious(), false, false).OnClick(func() {
			s.tick(feelLight)
			s.prevTrack()
		})
		if s.playback != nil {
			playbackui.ToggleButton(s.playback, s.barOptions())
		} else {
			name, label := toggleOf(s.st)
			button("toggle", name, label, true, true)
		}
		// TODO(Phase 6): restore the buffering pulse with a Show-scoped
		// animation, so an idle button requests no frames.
		button("next", "next", locales.PlayerNext(), false, false).OnClick(func() {
			s.tick(feelLight)
			s.nextTrack()
		})
		rep, label := "repeat", locales.PlayerRepeatOff()
		switch s.st.Repeat {
		case player.RepeatAll:
			label = locales.PlayerRepeatAll()
		case player.RepeatOne:
			rep, label = "repeatOne", locales.PlayerRepeatOne()
		}
		s.iconButton("repeat", rep, label, s.st.Repeat != player.RepeatOff, 18).OnClick(func() {
			s.tick(feelSelection)
			s.p.CycleRepeat()
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if deck && s.iconButton("now-queue-toggle", "queue", locales.PlayerQueue(), s.nowQueue, 18).Clicked() {
			s.togglePanel("queue")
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

// progress shows where the track is, and seeks once the user lets go. A
// live stream shows that it is, in place of a time and a length, and has
// no seeking; nor has a track that loads, as it can't be paused either.
func (s *shell) progress() {
	s.progressRow(false)
}

func (s *shell) progressRow(deck bool) {
	c := ui.Current()
	k := &s.lk
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.st.Live {
		s.seeking = false
		ui.Row().Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.sentence(locales.PlayerLive())).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.Width(44), style.TextAlign(style.End))
			edge := 1.0
			// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep edge in a *ui.Signal and pass it
			ui.Slider(&edge, 0, 1).Key("seek").Style(style.Grow(1), style.MinWidth(0)).Label(locales.PlayerNoSeeking()).Disabled(true)
			ui.Box().Style(style.Width(44))
		})
		return
	}
	cur, ok := s.st.Current()
	dur := s.st.Duration
	if dur <= 0 && ok {
		dur = ms(cur.Track.DurationMs)
	}
	if !s.seeking {
		s.seekTo = s.st.Position.Seconds()
	}
	elapsed := clock(time.Duration(s.seekTo * float64(time.Second)))
	length := clockLength(dur)
	if deck {
		seek := s.seekSlider(&s.seekTo, max(dur.Seconds(), 1), true).Style(style.Width(style.Fill)).KeepFocus().Label(locales.PlayerSeek()).Disabled(!ok || s.st.Loading)
		s.seekRelease(seek, ok)
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween)).Children(func() {
			if s.playback != nil {
				playbackui.Elapsed(s.playback).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.SingleLine(true))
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
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		measured, _ := c.MeasureText(0, ui.Span{Text: widest, Style: style.Of(style.Font(k.body), style.FontSize(k.captionSize()), style.FontFeatures("tnum"))})
		width = max(width, measured+2)
	}
	ui.Row().Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		if s.playback != nil {
			playbackui.Elapsed(s.playback).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(width), style.SingleLine(true), style.TextAlign(style.End))
		} else {
			ui.Text(elapsed).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(width), style.SingleLine(true), style.TextAlign(style.End))
		}
		seek := s.seekSlider(&s.seekTo, max(dur.Seconds(), 1), false).Style(style.Grow(1), style.MinWidth(0)).KeepFocus().
			Label(locales.PlayerSeek()).Disabled(!ok || s.st.Loading)
		s.seekRelease(seek, ok)
		if s.playback != nil {
			playbackui.Length(s.playback).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(width), style.SingleLine(true))
		} else {
			ui.Text(length).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(width), style.SingleLine(true))
		}
	})
}

func (s *shell) seekRelease(seek ui.Element, ok bool) {
	pinAcross(seek, &s.seekPin)
	// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
	_, _, held := seek.Dragged()
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if ok && !held && (s.seeking || seek.Changed()) {
		s.p.Seek(time.Duration(s.seekTo * float64(time.Second)))
	}
	s.seeking = held
}

// pinAcross keeps a finger dragging slider sl across on it, on a phone or
// a tablet, rather than on the pages around it: the now playing sheet's
// pages slide across too (#1038). Past the slop, a finger drags the
// innermost Draggable along its way, and a slider is none, so the sheet's
// pages took the finger from the seek bar and slid to the lyrics. As a
// Draggable across that never moves, at pin, the slider is that
// innermost one, and follows the finger as it does.
func pinAcross(sl ui.Element, pin *ui.Point) {
	if !onPhone {
		return
	}
	*pin = ui.Point{}
	sl.Draggable(pin, ui.DraggableOptions{Axis: ui.Horizontal, Bounds: &ui.Rect{}, Rigid: true})
}

func (s *shell) playerSide() {
	s.sideControls(false)
}

func (s *shell) playbackExtras() {
	ui.Row().Key("playback-extras").Style(style.Gap(4), style.NoShrink(true)).Children(func() {
		cur, _ := s.st.Current()
		s.dislikeButton("player-dislike", cur.Track, 18)
		s.sideControls(true)
	})
}

func (s *shell) sideControls(deck bool) {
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
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		slot.Margin(0, -4, 0, 0)
	} else {
		slot.Children(func() {
			// TODO(mygo 1.0): this handler changes s.set.StatusBarLyrics, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.iconButton("statuslyrics", "statuslyrics", locales.PlayerStatusBarLyrics(), s.set.StatusBarLyrics, 18).OnClick(func() {
				s.set.StatusBarLyrics = !s.set.StatusBarLyrics
				s.save()
			})
		})
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if !deck && s.iconButton("queue", "queue", locales.PlayerQueue(), s.panel == "queue", 18).Clicked() {
		s.togglePanel("queue")
	}
	s.castButton()
	if s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect {
		s.devicesButton()
	}
	s.speedButton()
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
	on := s.set.Surround
	label := locales.PlayerSurroundOff()
	if on {
		label = locales.PlayerSurroundOn()
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Height(32), style.Padding(0, 6, 0, 6), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)

	ink := k.muted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		ink = k.accent
	case b.Hovered():
		ink = k.text
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press)
	} else if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	s.pressMotion(b, 0.9)
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("5.1").Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
	})
	// TODO(mygo 1.0): this handler changes s.set.Surround, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		s.set.Surround = !on
		s.save()
	})
}

func (s *shell) togglePanel(p string) {
	if s.desktopPlaying() {
		s.nowQueue = !s.nowQueue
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
		return
	}
	s.panel, s.set.Panel = p, p
	if p == "" {
		s.set.Panel = "none"
	}
	s.save()
}

// volumeControl mutes, and sets the volume, as the wheel over it does. Its
// slider keeps its width whatever the window's, so that a turn of the
// volume takes the same stroke.
func (s *shell) volumeControl() {
	v := s.st.Volume
	if s.st.Muted {
		v = 0
	}
	s.wheelVolume(ui.Row().Style(style.Gap(4), style.Width(140), style.NoShrink(true))).Children(func() {
		name, label := muteOf(s.st)
		s.iconButton("mute", name, label, false, 18).OnClick(func() {
			s.p.ToggleMute()
		})
		s.volume = v
		// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep s.volume in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Slider(&s.volume, 0, 1).Key("volume").Style(style.Grow(1), style.MinWidth(0)).KeepFocus().Label(locales.PlayerVolume()).Changed() {
			s.p.SetVolume(s.volume)
		}
	})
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
		s.notes = append(s.notes, noticeOf(err))
	}
}
