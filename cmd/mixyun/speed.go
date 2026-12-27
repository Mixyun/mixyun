package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// speedSteps are the speeds the speed button's menu offers, which its
// slider goes between and past, from settings.MinSpeed to
// settings.MaxSpeed.
var speedSteps = []float64{0.75, 1, 1.1, 1.25, 1.5, 1.75, 2}

// playingSpeed is the setting of the speed of the kind of track that plays,
// and whether it's the podcasts': an episode plays at theirs, a song, or
// nothing, at the songs'.
func (s *shell) playingSpeed() (speed *float64, podcasts bool) {
	if cur, ok := s.currentTrackPeek(); ok && cur.IsEpisode() {
		return &s.set.PodcastSpeed, true
	}
	return &s.set.SongSpeed, false
}

// speedTitle names the speed of songs, or of podcasts.
func speedTitle(podcasts bool) string {
	if podcasts {
		return locales.SpeedOfPodcasts()
	}
	return locales.SpeedOfSongs()
}

// setSpeed sets the speed of the kind of track that plays, which the
// settings keep and the player takes in.
func (s *shell) setSpeed(v float64) {
	speed, _ := s.playingSpeed()
	*speed = settings.CleanSpeed(v)
	s.persistSettings()
}

// speedLocked tells why the speed of what plays can't change, or "" when
// it can: Spotify's players, in MixMusic or on Spotify Connect, play its
// tracks and episodes at their own speed, as a live stream plays as it's
// broadcast. A Spotify track not on its device yet, as it loads, goes
// there, unless Spotify tracks play from YouTube Music.
func (s *shell) speedLocked() string {
	spotify := locales.SpeedMenuLockedSpotify()
	if s.playback != nil {
		src := s.playback.Source.Get()
		switch {
		case src.HasSource && src.Mode != player.ModeStream:
			return spotify
		case src.Live:
			return locales.SpeedMenuLockedLive()
		case !src.HasSource && s.set.SpotifyPlayback != settings.SpotifyPlaybackMatch:
			if tr := s.playback.Track.Get(); tr.Present && tr.Track.Source == media.SourceSpotify {
				return spotify
			}
		}
		return ""
	}
	src := s.st.Source
	switch {
	case src != nil && src.Mode != player.ModeStream:
		return spotify
	case s.st.Live:
		return locales.SpeedMenuLockedLive()
	case src == nil && s.set.SpotifyPlayback != settings.SpotifyPlaybackMatch:
		if cur, ok := s.st.Current(); ok && cur.Track.Source == media.SourceSpotify {
			return spotify
		}
	}
	return ""
}

// speedButton shows the speed of the kind of track that plays, beside the
// volume, unless it's 1×, and opens speedMenu, which changes it. While it
// can't change, the button is dimmed, and its tip tells why: MyGo shows no
// tip on a disabled button, so the box around it shows the button's.
func (s *shell) speedButton() {
	k := &s.lk
	podcasts := func() bool {
		cur, ok := s.currentTrack()
		return ok && cur.IsEpisode()
	}
	songSpeed := ui.NewSignal(s.set.SongSpeed)
	podSpeed := ui.NewSignal(s.set.PodcastSpeed)
	speedOf := func() float64 {
		if podcasts() {
			return podSpeed.Get()
		}
		return songSpeed.Get()
	}
	setCurrent := func(v float64) {
		s.setSpeed(v)
		songSpeed.Set(s.set.SongSpeed)
		podSpeed.Set(s.set.PodcastSpeed)
	}
	locked := func() string { return s.speedLocked() }
	label := func() string {
		switch why := locked(); {
		case why != "":
			return locales.SpeedMenuLabel(why)
		case speedOf() != 1:
			return locales.SpeedMenuLabel(speedLabel(speedOf()))
		}
		return locales.SpeedTitle()
	}
	open := ui.NewSignal(false)
	ui.Watch(func() string { return locked() }, func(why, _ string) {
		if why != "" {
			open.Set(false)
		}
	})
	tip := ui.Box().Key("speed-tip").Style(style.NoShrink(true))
	// The tip would cover the menu.
	tip.Tooltip(func() string {
		if open.Get() {
			return ""
		}
		return label()
	})
	tip.Children(func() {
		hovered := ui.NewSignal(false)
		ink := func() style.Color {
			switch {
			case locked() != "":
				return k.muted
			case speedOf() != 1:
				return k.accent
			case open.Get() || hovered.Get():
				return k.text
			}
			return k.muted
		}
		b := s.buttonBase().Key("speed").Style(
			style.Height(32), style.MinWidth(32), style.Padding(0, 6, 0, 6), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
			style.Hover(style.Background(k.hover)),
			style.Pressed(style.Background(k.press)),
			style.Dynamic(func() style.Attr {
				if open.Get() {
					return style.Of(style.Background(k.hover))
				}
				return style.Attr{}
			}),
			style.Opacity(func() float32 {
				if locked() != "" {
					return 0.45
				}
				return 1
			}),
			style.TextColor(ink),
		).Label(label).Disabled(func() bool { return locked() != "" }).Expanded(open)
		b.OnHover(hovered.Set)
		s.pressMotion(b, 0.9)
		b.OnClick(func() {
			if locked() == "" {
				open.Set(!open.Peek())
			}
		})
		b.Children(func() {
			ui.Show(func() bool { return locked() != "" || speedOf() == 1 }, func() {
				ui.Icon(icon("speed")).Style(style.FontSize(18))
			}, func() {
				ui.Text(func() string { return speedLabel(speedOf()) }).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
			})
		})
		s.speedMenu(b, open, speedOf, setCurrent, podcasts)
	})
}

// speedMenu is the speed button's menu, above it while open is true: the
// steps of speedSteps, the one set checked, which set the speed and close
// it, and a slider for the speeds between and past them.
func (s *shell) speedMenu(anchor ui.Element, open *ui.Signal[bool], speedOf func() float64, setCurrent func(float64), podcasts func() bool) {
	k := &s.lk
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		title := speedTitle(podcasts())
		panel.Style(
			style.Direction(style.Vertical), style.Width(220), style.Padding(6), style.Gap(2),
			style.Radius(k.radiusSm), style.Background(k.raised), style.BorderWidth(1), style.BorderColor(k.border),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -8, Color: style.RGBA(0, 0, 0, 0.55)}),
			style.TextColor(k.text), style.Font(k.body),
		)
		panel.Children(func() {
			ui.Text(k.words(title)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.Padding(4, 10, 6))
			for _, step := range speedSteps {
				label := speedLabel(step)
				b := s.buttonBase().Style(
					style.Height(32), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(k.radiusSm),
					style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(k.hover)), style.Pressed(style.Background(k.press)),
				).Label(label).Role(ui.RoleMenuItemRadio).Checked(func() bool { return speedOf() == step })
				b.OnClick(func() {
					setCurrent(step)
					open.Set(false)
				})
				b.Children(func() {
					ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() {
						ui.Show(func() bool { return speedOf() == step }, func() {
							ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
						})
					})
					ui.Text(label).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.SingleLine(true))
					if step == 1 {
						ui.Text(k.sentence(locales.SpeedNormal())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
					}
				})
			}
			ui.Box().Style(style.Height(1), style.Margin(4, 6), style.Background(k.border))
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(4, 10)).Children(func() {
				// The window's arrows keep seeking and setting the volume.
				x := ui.NewSignal(speedOf())
				ui.Watch(x.Get, func(v, _ float64) {
					if v != speedOf() {
						setCurrent(v)
					}
				})
				ui.Watch(func() float64 { return speedOf() }, func(v, _ float64) {
					if x.Peek() != v {
						x.Set(v)
					}
				})
				ui.StepSlider(x, settings.MinSpeed, settings.MaxSpeed, settings.SpeedStep).Key("speed-slider").KeepFocus().
					Style(style.Grow(1), style.MinWidth(0)).Label(title)
				ui.Text(func() string { return speedLabel(speedOf()) }).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.TextColor(k.muted), style.Width(40), style.TextAlign(style.End), style.SingleLine(true))
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.End, Offset: 8})
}

// speedItems are the speed of the kind of track that plays in a menu, as
// the mini player's: a submenu of speedSteps, and of the speed set when
// it's none of them, the one set checked; or, while the speed can't
// change, why.
func (s *shell) speedItems(m *ui.Menu) {
	if why := s.speedLocked(); why != "" {
		m.Item(locales.SpeedMenuLabel(why)).Disabled(true)
		return
	}
	speed, podcasts := s.playingSpeed()
	set := *speed
	m.Submenu(speedTitle(podcasts), func(m *ui.Menu) {
		for _, v := range menuSpeeds(set) {
			m.Item(speedLabel(v)).Radio(v == set).OnClick(func() {
				s.setSpeed(v)
			})
		}
	})
}

// menuSpeeds are speedSteps, and v among them, in order, when it's none.
func menuSpeeds(v float64) []float64 {
	i, found := slices.BinarySearch(speedSteps, v)
	if found {
		return speedSteps
	}
	return slices.Insert(slices.Clone(speedSteps), i, v)
}
