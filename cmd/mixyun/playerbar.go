package main

import (
	"context"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func (s *shell) playerWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	return w - s.railWidth() - 2*s.lk.gutter
}

const stackedPlayerWidth = 740

func (s *shell) playerExtra(c *ui.Context) float32 {
	if s.playerWidth(c) < stackedPlayerWidth {
		return 44
	}
	return 0
}

// playerBar shows what plays, the transport and where it is in the track,
// and the volume; the next track waits in view under the current one. It
// sits below the page, leaving the sidebar its full height.
// shortcut: its buttons are fixed; show, hide and reorder them as upstream's fzn0x/mixmusic#588 settles (#6).
func (s *shell) playerBar(c *ui.Context) {
	k := &s.lk
	w := s.playerWidth(c)
	if s.set.ShowSpectrum && s.set.SpectrumPosition == settings.SpectrumPlayerBar && !c.Preferences().ReduceMotion {
		// Keep the strip reserved while paused so page content never jumps.
		ui.Box(c).Margin(0, k.gutter).Height(12).Shrink(0).Children(func() { s.visualizer(c, 12) })
	}
	bar := ui.Row(c).Height(k.player).Shrink(0).Margin(0, k.gutter).Padding(0, 9).Gap(8)
	// Over the cover's backdrop, the bar has no ground of its own: the backdrop shows through.
	bare := s.onBackdrop()
	if k.floating {
		shade := 0.16
		if k.dark {
			shade = 0.4
		}
		bar.Margin(0, k.gutter, floatMargin).Radius(k.radius)
		if !bare {
			bar.Background(col(over(nrgba(k.surface2), nrgba(k.bg)))).Shadow(0, 6, 20, -6, ui.RGBA(0, 0, 0, float32(shade)))
		}
	} else if !bare {
		bar.Background(k.surface).BorderWidth(1, 0, 0, 0).BorderColor(k.border)
	}
	// Give the two sides equal space around the transport whenever they fit.
	// On narrow pages let the title trim before squeezing the controls.
	const transportMin = 240
	inner := w - 2*9 - 2*8 // padding and gaps between the three groups
	// Five 32-wide buttons, their gaps and the fixed volume control.
	const side = 5*36 + 140
	transport := max(float32(transportMin), min(inner-2*side, inner*0.30))
	if extra := s.playerExtra(c); extra > 0 {
		// Give the auxiliary controls their own row so the title stays readable.
		bar.Height(k.player + extra).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Row(c).Gap(8).Children(func() {
					ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(8).Children(func() { s.nowPlayingInfo(c, true) })
					ui.Column(c).Width(max(float32(transportMin), w/2)).Shrink(0).AlignItems(ui.Center).Children(func() {
						s.transport(c)
						s.progress(c)
					})
				})
				ui.Row(c).Gap(4).Justify(ui.End).Children(func() { s.playerSide(c) })
			})
		})
		return
	}
	bar.Children(func() {
		ui.Row(c).Grow(1).Basis(0).MinWidth(72).Gap(12).Children(func() { s.nowPlayingInfo(c, w < 800) })
		ui.Column(c).Width(transport).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
			s.transport(c)
			s.progress(c)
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
		ui.Row(c).Grow(1).Basis(0).MinWidth(minimum).Gap(4).Justify(ui.End).Children(func() { s.playerSide(c) })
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

func (k *look) playerArtSize() float32 {
	if k.player < 80 {
		return k.player - 16
	}
	return 62
}

func (s *shell) nowPlayingInfo(c *ui.Context, compact bool) {
	k := &s.lk
	cur, ok := s.st.Current()
	if !ok {
		ui.Text(c, k.words(locales.PlayerPickSomething())).FontSize(k.smallSize()).TextColor(k.muted)
		return
	}
	t := cur.Track
	// The artwork fills a short bar, but its margins.
	size := k.playerArtSize()
	art := s.buttonBase(c.Key("player-art")).Size(size, size).Shrink(0).Label(locales.PlayerOpenNowPlaying()).Cursor(ui.CursorPointer)
	art.Transition(coverFlight(t.ID, &stageExitAnim))
	art.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
	if art.Clicked() {
		if !c.Preferences().ReduceMotion {
			s.move.fromBar = true
		}
		s.navigate("/now-playing")
	}
	art.Children(func() { s.cover(c, "player-cover", t.Artwork, size, false) })
	if compact {
		art.Tooltip(trackLine(t))
	}
	ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
		if t.Album != nil && t.Album.ID != "" {
			link := s.buttonBase(c.Key("player-title")).Justify(ui.Start).MinWidth(0).Label(t.Title).Cursor(ui.CursorPointer)
			if link.Clicked() {
				s.navigate(albumPath(t.Album.ID))
			}
			link.Children(func() { ui.Text(c, t.Title).FontSize(k.bodySize()).SingleLine().MinWidth(0).Tooltip(t.Title) })
		} else {
			ui.Text(c, t.Title).FontSize(k.bodySize()).SingleLine().Tooltip(t.Title)
		}
		ui.Row(c).Gap(6).MinWidth(0).Children(func() {
			s.sourceMark(c, t.Source, false)
			artists := s.artistsLine(t)
			ui.Text(c, artists).FontSize(k.smallSize()).TextColor(k.muted).SingleLine().MinWidth(0).Tooltip(artists)
		})
		if next, ok := s.st.UpNext(); ok && next.Track.ID != t.ID && s.panel != "queue" {
			if w, _ := c.Size(); w >= 1100 {
				line := locales.PlayerUpNextLine(next.Track.Title, names(next.Track.Artists))
				ui.Text(c, line).FontSize(k.captionSize()).TextColor(k.muted).SingleLine().Tooltip(line)
			}
		}
	})
	if compact {
		return
	}
	ui.Row(c).Shrink(0).Children(func() {
		s.likeButton(c, "player-like", t, 18)
		s.dislikeButton(c, "player-dislike", t, 18)
	})
}

// artistsLine is the line under the title of t, which plays: its
// artists, and how it plays, where it plays from elsewhere, at another
// speed, or waits.
func (s *shell) artistsLine(t media.Track) string {
	line := names(t.Artists)
	if src := s.st.Source; src != nil {
		switch {
		case src.Mode == player.ModeStream && src.Track.ID != t.ID:
			line = locales.PlayerViaYouTube(line, sourceName(src.Track.Source))
		case src.Mode == player.ModeConnect:
			line = locales.PlayerOnSpotify(line)
		}
	}
	// While MixMusic plays it at another speed than its own.
	if sp := s.st.Speed; sp > 0 && sp != 1 && s.st.Source != nil {
		line = locales.PlayerSpeed(line, speedLabel(sp))
	}
	if s.st.Waiting {
		line = locales.PlayerWaiting(line)
	}
	return line
}

// likeButton likes a track, or no longer.
func (s *shell) likeButton(c *ui.Context, key string, t media.Track, size float32) {
	on := s.a.IsLiked(t.ID)
	label := locales.PlayerLike()
	if on {
		label = locales.PlayerUnlike()
	}
	if s.ratingButton(c, key, "heart", label, on, size) {
		s.setLiked(t, !on)
	}
}

// dislikeButton dislikes a track, or no longer.
func (s *shell) dislikeButton(c *ui.Context, key string, t media.Track, size float32) {
	on := s.a.IsDisliked(t.ID)
	label := locales.PlayerDislike()
	if on {
		label = locales.PlayerUndislike()
	}
	if s.ratingButton(c, key, "dislike", label, on, size) {
		s.setDisliked(t, !on)
	}
}

// ratingButton is a button of the icon name, which tells whether the
// user rates the track so: muted, in ink under the pointer, and filled
// with the accent when on. It reports whether it was clicked.
func (s *shell) ratingButton(c *ui.Context, key, name, label string, on bool, size float32) bool {
	k := &s.lk
	b := s.buttonBase(c.Key(key)).Size(32, 32).Radius(k.round(32)).Label(label).Tooltip(label).Cursor(ui.CursorPointer)
	if s.phone.on && size >= 20 {
		b.Size(44, 44).Radius(k.round(44)).Shrink(0)
	}
	ink := k.muted
	switch {
	case on:
		ink = k.accent
	case b.Hovered():
		ink = k.text
	}
	if b.Hovered() {
		b.Background(k.hover)
	}
	clicked := b.Clicked()
	b.Children(func() {
		svg := icons[name]
		if on {
			svg = solidIcons[name]
		}
		ui.Icon(c, svg).FontSize(size).TextColor(ink)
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

func (s *shell) transport(c *ui.Context) {
	s.transportRow(c, false)
}

func (s *shell) transportRow(c *ui.Context, deck bool) {
	_, hasTrack := s.st.Current()
	row := ui.Row(c).Gap(12)
	button := s.roundButton
	if deck {
		row.FillWidth().Gap(0).Justify(ui.SpaceBetween)
		button = s.deckButton
	} else if s.phone.on {
		row.FillWidth().Gap(0).Justify(ui.SpaceBetween).AlignItems(ui.Center)
		button = s.sheetTransportButton
	}
	row.Children(func() {
		if deck {
			s.miniVolume(c)
		}
		if s.phone.on && !deck {
			mode, label := repeatOf(s.st.Repeat)
			if s.st.Shuffle {
				mode, label = "shuffle", locales.PlayerShuffle()
			} else if s.st.Repeat == player.RepeatOff {
				mode = "inOrder"
			}
			if s.iconButton(c, "play-mode", mode, label, false, 22).Size(44, 44).Clicked() {
				s.tick(feelSelection)
				s.p.CyclePlayMode()
			}
		} else {
			shuffle := s.iconButton(c, "shuffle", "shuffle", locales.PlayerShuffle(), s.st.Shuffle, 18)
			if s.phone.on {
				shuffle.Size(44, 44)
			}
			if shuffle.Clicked() {
				s.tick(feelSelection)
				s.p.ToggleShuffle()
			}
		}
		if button(c, "previous", "previous", locales.PlayerPrevious(), false, false).Clicked() {
			s.tick(feelLight)
			s.prevTrack()
		}
		name, label := toggleOf(s.st)
		main := button(c, "toggle", name, label, true, s.st.Loading || !hasTrack && len(s.st.Queue) == 0)
		s.playToggle(c, main)
		if button(c, "next", "next", locales.PlayerNext(), false, false).Clicked() {
			s.tick(feelLight)
			s.nextTrack()
		}
		if s.phone.on && !deck {
			if s.iconButton(c, "sheet-queue", "queue", locales.PlayerQueue(), false, 22).Size(44, 44).Clicked() {
				s.openPhoneQueue()
			}
			return
		}
		rep, label := repeatOf(s.st.Repeat)
		repeat := s.iconButton(c, "repeat", rep, label, s.st.Repeat != player.RepeatOff, 18)
		if s.phone.on {
			repeat.Size(44, 44)
		}
		if repeat.Clicked() {
			s.tick(feelSelection)
			s.p.CycleRepeat()
		}
		if deck && s.iconButton(c, "now-queue-toggle", "queue", locales.PlayerQueue(), s.nowQueue, 18).Clicked() {
			s.togglePanel("queue")
		}
	})
}

func (s *shell) playToggle(c *ui.Context, main ui.Element) {
	if pulses(s.st) {
		opacity := float32(0.7)
		if !c.Preferences().ReduceMotion {
			opacity = 0.55 + 0.45*main.Loop("busy", 900*time.Millisecond, ui.EaseInOut)
		}
		main.Opacity(opacity)
	}
	if main.Clicked() {
		s.tick(feelLight)
		s.p.Toggle()
	}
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
func (s *shell) progress(c *ui.Context) {
	s.progressRow(c, false)
}

func (s *shell) progressRow(c *ui.Context, deck bool) {
	k := &s.lk
	if s.st.Live {
		s.seeking = false
		ui.Row(c).Gap(8).FillWidth().MaxWidth(640).Children(func() {
			ui.Text(c, k.sentence(locales.PlayerLive())).FontSize(k.captionSize()).TextColor(k.accent).Width(44).TextAlign(ui.End)
			edge := 1.0
			ui.Slider(c.Key("seek"), &edge, 0, 1).Grow(1).MinWidth(0).Label(locales.PlayerNoSeeking()).Disabled(true)
			ui.Box(c).Width(44)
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
		seek := s.seekSlider(c, &s.seekTo, max(dur.Seconds(), 1), true).FillWidth().KeepFocus().Label(locales.PlayerSeek()).Disabled(!ok || s.st.Loading)
		if s.phone.on {
			seek.Height(36)
		}
		s.seekRelease(seek, ok)
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
			for _, stamp := range []string{elapsed, length} {
				ui.Text(c, stamp).FontSize(k.captionSize()).TextColor(k.muted).FontFeatures("tnum").SingleLine()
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
		measured, _ := c.MeasureText(0, ui.Span{Text: widest, Font: k.body, Size: k.captionSize(), Features: "tnum"})
		width = max(width, measured+2)
	}
	ui.Row(c).Gap(8).FillWidth().MaxWidth(640).AlignItems(ui.Center).Children(func() {
		ui.Text(c, elapsed).FontSize(k.captionSize()).TextColor(k.muted).
			FontFeatures("tnum").Width(width).SingleLine().TextAlign(ui.End)
		seek := s.seekSlider(c, &s.seekTo, max(dur.Seconds(), 1), false).Grow(1).MinWidth(0).KeepFocus().
			Label(locales.PlayerSeek()).Disabled(!ok || s.st.Loading)
		s.seekRelease(seek, ok)
		ui.Text(c, length).FontSize(k.captionSize()).TextColor(k.muted).FontFeatures("tnum").Width(width).SingleLine()
	})
}

func (s *shell) seekRelease(seek ui.Element, ok bool) {
	pinAcross(seek, &s.seekPin)
	_, _, held := seek.Dragged()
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

func (s *shell) playerSide(c *ui.Context) {
	s.sideControls(c, false)
}

func (s *shell) playbackExtras(c *ui.Context) {
	ui.Row(c.Key("playback-extras")).Gap(4).Shrink(0).Children(func() {
		cur, _ := s.st.Current()
		s.dislikeButton(c, "player-dislike", cur.Track, 18)
		s.sideControls(c, true)
	})
}

func (s *shell) sideControls(c *ui.Context, deck bool) {
	room := s.outputRoom(c)
	if hasSurround(s.st) {
		s.surroundButton(c)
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
	slot := ui.Row(c.Key("statuslyrics-slot")).Shrink(0)
	if !room.lyrics {
		slot.Margin(0, -4, 0, 0)
	} else {
		slot.Children(func() {
			if s.iconButton(c, "statuslyrics", "statuslyrics", locales.PlayerStatusBarLyrics(), s.set.StatusBarLyrics, 18).Clicked() {
				s.set.StatusBarLyrics = !s.set.StatusBarLyrics
				s.save()
			}
		})
	}
	if !deck && s.iconButton(c, "queue", "queue", locales.PlayerQueue(), s.panel == "queue", 18).Clicked() {
		s.togglePanel("queue")
	}
	s.castButton(c)
	if s.set.SpotifyPlayback == settings.SpotifyPlaybackConnect {
		s.devicesButton(c)
	}
	s.speedButton(c)
	s.outputButton(c, room)
	if !deck {
		s.volumeControl(c)
	}
	// A phone shows one window, which fills its screen: it has no
	// floating window, nor has Linux (floatsLyrics).
	if !onPhone && floatsLyrics {
		// It opens the floating window.
		float := s.iconButton(c, "mini", "mini", locales.PlayerFloat(), false, 18)
		float.ContextMenu(func(m *ui.Menu) {
			// The floating window locks, and unlocks, here too.
			if m.Item(locales.FloatLock()).Checked(s.set.FloatLocked).Chosen() {
				s.lockFloat(!s.set.FloatLocked)
			}
		})
		if float.Clicked() {
			go s.svc.System.ToggleFloatingLyrics()
		}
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
func (s *shell) surroundButton(c *ui.Context) {
	k := &s.lk
	on := s.set.Surround
	label := locales.PlayerSurroundOff()
	if on {
		label = locales.PlayerSurroundOn()
	}
	b := s.buttonBase(c.Key("surround")).Height(32).PaddingX(6).Radius(k.round(32)).Label(label).Tooltip(label).
		Cursor(ui.CursorPointer)
	ink := k.muted
	switch {
	case on:
		ink = k.accent
	case b.Hovered():
		ink = k.text
	}
	if b.Pressed() {
		b.Background(k.press)
	} else if b.Hovered() {
		b.Background(k.hover)
	}
	s.pressMotion(b, 0.9)
	b.Children(func() {
		ui.Text(c, "5.1").FontSize(k.smallSize()).FontWeight(600).FontFeatures("tnum").TextColor(ink).SingleLine().Shrink(0)
	})
	if b.Clicked() {
		s.set.Surround = !on
		s.save()
	}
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
func (s *shell) volumeControl(c *ui.Context) {
	v := s.st.Volume
	if s.st.Muted {
		v = 0
	}
	s.wheelVolume(ui.Row(c).Gap(4).Width(140).Shrink(0)).Children(func() {
		name, label := muteOf(s.st)
		if s.iconButton(c, "mute", name, label, false, 18).Clicked() {
			s.p.ToggleMute()
		}
		s.volume = v
		if ui.Slider(c.Key("volume"), &s.volume, 0, 1).Grow(1).MinWidth(0).KeepFocus().Label(locales.PlayerVolume()).Changed() {
			s.p.SetVolume(s.volume)
		}
	})
}

// devicesButton chooses the Spotify Connect device that plays Spotify
// tracks.
func (s *shell) devicesButton(c *ui.Context) {
	b := s.iconButton(c, "devices", "devices", locales.PlayerDevices(), false, 18)
	b.Menu(func(m *ui.Menu) {
		chosen := s.set.SpotifyDevice
		devices := fetch(s, "devices", s.svc.Player.Devices)
		if m.Item(locales.PlayerDeviceDefault()).Checked(chosen == "").Chosen() {
			s.setDevice("")
		}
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
			if m.Item(label).Checked(chosen == d.ID).Disabled(d.Restricted).Chosen() {
				s.setDevice(d.ID)
			}
		}
	})
	if b.Clicked() {
		s.forget("devices")
	}
}

func (s *shell) setDevice(id string) {
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SpotifyDevice = id }); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}
