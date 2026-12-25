package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// nowPlayingPage gives the track playing the whole pane: its sleeve under
// a visualizer, or the picture of a music video, with its credits under
// it, and its lyrics.
func (s *shell) nowPlayingPage() {
	c := ui.Current()
	k := &s.lk
	tok := k.tokens()
	cur, ok := s.st.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !ok {
		s.pageScroll(func() {
			s.pageHeader(locales.NowPlayingTitle(), nil, nil)
			// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.NowPlayingNothing())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
			// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.NowPlayingEmpty()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		})
		return
	}
	desktop := !s.phone.on
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	if !c.Preferences().Hover() && desktop {
		w -= s.railWidth()
		h -= max(48, c.TitleBar().Height)
	}
	lay := nowPlayingLayout(w, h, tok, k.gutter)
	if desktop {
		lay = deckLayout(w, h, k.scale, s.st.Roaming)
	}
	left := lay.PadX
	if s.nowControls.active {
		left = max(left, foldedRailWidth+8)
		lay.LyricsMax -= left - lay.PadX
	}
	// TODO(mygo 1.0): .Padding(lay.PadTop) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Padding(lay.PadTop, lay.PadX, lay.PadBottom, left)).Children(func() {
		t := cur.Track
		grid := ui.Row().Key("now-grid").Style(style.Align(style.Center), style.Justify(style.Center), style.Grow(1), style.MinHeight(0))
		// Lyrics spacing uses the measured height from the previous frame.
		room := grid.LayoutBounds().H
		if room != s.lyricsView.room {
			s.lyricsView.room = room
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		grid.Gap(lay.Gap)
		if lay.Stack {
			// The sleeve goes above the lyrics only where both can't sit side by side.
			// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Column is an attribute now: put s.Direction(s.Vertical) in the element's Style, given a signal or a function of the state
			grid.Column().AlignItems(style.Stretch)
		}
		sleeve := float32(int(lay.Sleeve))
		grid.Children(func() {
			deck := ui.Column().Key("now-deck").Style(style.NoShrink(true), style.Gap(12))
			if !lay.Stack {
				// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
				deck.Width(max(244, sleeve))
			}
			deck.Children(func() {
				// TODO(mygo 1.0): .Gap(lay.CreditGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				info := ui.Column().Style(style.NoShrink(true), style.Gap(lay.CreditGap))
				if lay.Stack {
					// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Row is an attribute now: put s.Direction(s.Horizontal) in the element's Style, given a signal or a function of the state
					info.Row().AlignItems(style.Center)
				}
				info.Children(func() {
					// TODO(mygo 1.0): .Size(sleeve) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key("now-art").Style(style.Width(sleeve), style.Height(sleeve), style.Align(style.Center), style.Justify(style.Center), style.AlignSelf(style.Center), style.NoShrink(true)).Children(func() {
						s.sleeve(t, sleeve)
					})
					// TODO(mygo 1.0): .Gap(tok.Space1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					credits := ui.Column().Style(style.Gap(tok.Space1), style.MinWidth(0))
					if lay.Stack {
						// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
						credits.Grow(1)
					}
					credits.Children(func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
							// TODO(mygo 1.0): .FontSize(k.size(1.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(t.Title).Style(style.FontSize(k.size(1.6)), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.text), style.SingleLine(true), style.Grow(1), style.MinWidth(0)).Tooltip(t.Title).ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
							if desktop {
								s.likeButton("now-like", t, 20)
							}
						})
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							s.artistLinks("now-artists", t.Artists, withAlpha(k.text, 0.82))
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if t.Album != nil && t.Album.Name != "" {
								// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
								if t.Album.ID == "" {
									// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(t.Album.Name).Style(style.SingleLine(true), style.MinWidth(0), style.FontSize(k.smallSize()), style.TextColor(k.muted)).Tooltip(t.Album.Name)
								} else {
									// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
									link := s.buttonBase().Style(style.MinWidth(0), style.Cursor(style.CursorPointer)).Label(t.Album.Name)
									link.OnClick(func() {
										s.navigate(albumPath(t.Album.ID))
									})
									link.Children(func() {
										// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(t.Album.Name).Style(style.SingleLine(true), style.MinWidth(0), style.FontSize(k.smallSize()), style.TextColor(k.muted)).Tooltip(t.Album.Name)
									})
								}
							}
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if s.st.Waiting {
								// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
								// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(k.sentence(locales.NowPlayingWaiting())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
							}
							s.videoToggle()
							s.highlightButton()
							if !t.IsEpisode() {
								stage := s.iconButton("now-stage", "expand", locales.LyricsFullScreen(), false, 18)
								if s.nowControls.active && !s.nowControls.visible && !stage.FocusVisible() {
									// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
									stage.Style(ui.LiveOpacity(0))
								}
								stage.OnClick(func() {
									s.toggleStage()
								})
							}
						})
						s.nowQualityLine(t)
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if s.st.Roaming {
							if reason := s.roamReasonLabel(t.ID); reason != "" {
								// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(locales.RoamReasonLine(reason)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(2))
							}
						}
					})
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if desktop {
					ui.Column().Style(style.Width(style.Fill)).Children(func() {
						if s.set.ShowSpectrum && s.set.SpectrumPosition == settings.SpectrumPlayerBar {
							ui.Box().Style(style.Height(12)).Children(func() { s.visualizer(12) })
						}
						s.progressRow(true)
					})
					s.transportRow(true)
				}
			})
			// TODO(mygo 1.0): .Gap(tok.Space5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			right := ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.AlignSelf(style.Stretch), style.Gap(tok.Space5))
			if !lay.Stack {
				// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
				right.MaxWidth(lay.LyricsMax)
			}
			right.Children(func() {
				if desktop && s.nowQueue {
					s.playbackQueue(lay.Stack)
					return
				}
				lyrics := ui.Column().Style(style.Grow(1), style.MinHeight(0))
				width := lay.LyricsMax
				if lay.Stack {
					width = w - left - lay.PadX
				}
				lyrics.Children(func() { s.lyricsWith(lyricsOptions{large: true, pageWidth: width}) })
				s.pluginWidgets()
			})
		})
	})
}

// onBackdrop tells whether the window shows the cover's backdrop: on the
// now playing page, while a track is there, unless the user turned it
// off in Settings. The rail and the player bar
// leave their ground off over it.
func (s *shell) onBackdrop() bool {
	_, ok := s.st.Current()
	return ok && s.set.CoverBackdrop && s.router.Path() == "/now-playing"
}

// spectrumVisible gates both the analyser and the painter's frame requests.
func (s *shell) spectrumVisible() bool {
	c := ui.Current()
	return s.set.ShowSpectrum && s.st.Playing && !s.st.Buffering && !s.st.Waiting && !c.Preferences().ReduceMotion
}

// visualizer anchors the bars to the selected edge of the artwork or player bar.
func (s *shell) visualizer(height float32) {
	if !s.spectrumVisible() {
		return
	}
	position := s.set.SpectrumPosition
	top := position == settings.SpectrumCoverTop
	spectrum := ui.Box().Key("audio-spectrum").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Height(height)).PassThrough(true).Label(locales.NowPlayingVisualizer())
	if top {
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		spectrum.Top(0)
	} else {
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		spectrum.Bottom(0)
	}
	ink := s.lk.accent.Alpha(0.85)
	spectrum.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W < 4 || r.H < 2 {
			return
		}
		var analysis audio.Analysis
		if !s.svc.Player.ReadAnalysis(&analysis) {
			// Nothing heard here: look again in a second rather than at every frame.
			p.RepaintAfter(time.Second)
			return
		}
		bins := analysis.Bytes[:]
		bars := min(48, int(r.W/4))
		if position == settings.SpectrumPlayerBar {
			bars = min(len(bins)/2, int(r.W/4))
		}
		w := r.W / float32(bars)
		visible := false
		for i := range bars {
			// The lower bins carry the music: spread them over the bars.
			v := float32(bins[i*len(bins)/(bars*2)]) / 255
			if v == 0 {
				// Silence: a flat line of bars would look broken.
				continue
			}
			visible = true
			h := max(2, v*r.H)
			y := r.Y + r.H - h
			if top {
				y = r.Y
			}
			p.Fill(ui.Rect{X: r.X + float32(i)*w + 1, Y: y, W: w - 2, H: h}, ink, (w-2)/2)
		}
		if visible {
			p.AnimationFrameRate(60)
		} else {
			// Silent tracks still return a full array of zeroes.
			p.RepaintAfter(100 * time.Millisecond)
		}
	})
}
