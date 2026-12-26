package main

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// nowPlayingPage gives the track playing the whole pane: its sleeve under
// a visualizer, or the picture of a music video, with its credits under
// it, and its lyrics.
func (s *shell) nowPlayingPage(c *ui.Context) {
	k := &s.lk
	tok := k.tokens()
	cur, ok := s.st.Current()
	if !ok {
		s.pageScroll(c, func() {
			s.pageHeader(c, locales.NowPlayingTitle(), nil, nil)
			ui.Text(c, k.words(locales.NowPlayingNothing())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
			ui.Text(c, locales.NowPlayingEmpty()).FontSize(k.subtitleSize()).FontWeight(k.leadWeight())
		})
		return
	}
	desktop := !s.phone.on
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
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Padding(lay.PadTop, lay.PadX, lay.PadBottom, left).Children(func() {
		t := cur.Track
		grid := ui.Row(c.Key("now-grid")).AlignItems(ui.Center).Justify(ui.Center).Grow(1).MinHeight(0)
		// Lyrics spacing uses the measured height from the previous frame.
		room := grid.LayoutBounds().H
		if room != s.lyricsView.room {
			s.lyricsView.room = room
			c.Invalidate()
		}
		grid.Gap(lay.Gap)
		rise := float32(0)
		if s.collecting && s.move.fromBar {
			// Measure the final layout before moving the artwork. Only the paint
			// transform changes, so the lyrics keep their full width throughout.
			target := float32(1)
			if grid.LayoutBounds().W == 0 {
				target = 0
				c.Invalidate()
			}
			rise = 1 - grid.AnimateTo("cover-entry", target, stageEnterAnim)
			if rise == 0 {
				s.move.fromBar = false
			}
		}
		if lay.Stack {
			// The sleeve goes above the lyrics only where both can't sit side by side.
			grid.Column().AlignItems(ui.Stretch)
		}
		sleeve := float32(int(lay.Sleeve))
		grid.Children(func() {
			deck := ui.Column(c.Key("now-deck")).Shrink(0).Gap(12)
			if !lay.Stack {
				deck.Width(max(244, sleeve))
			}
			var lift float32
			if rise > 0 {
				lift = (h - deck.LayoutBounds().Y - sleeve) * rise
				deck.Translate(0, lift)
			}
			deck.Children(func() {
				info := ui.Column(c).Shrink(0).Gap(lay.CreditGap)
				if lay.Stack {
					info.Row().AlignItems(ui.Center)
				}
				info.Children(func() {
					art := ui.Box(c.Key("now-art")).Size(sleeve, sleeve).Center().AlignSelf(ui.Center).Shrink(0)
					if desktop {
						art.Translate(0, -lift).Transition(coverFlight(t.ID, &stageEnterAnim))
					}
					art.Children(func() {
						s.sleeve(c, t, sleeve)
					})
					credits := ui.Column(c).Gap(tok.Space1).MinWidth(0).Opacity(1 - rise)
					if lay.Stack {
						credits.Grow(1)
					}
					credits.Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, t.Title).FontSize(k.size(1.6)).FontWeight(k.displayWeight()).Font(k.display).
								TextColor(k.text).SingleLine().Tooltip(t.Title).Grow(1).MinWidth(0).ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
							if desktop {
								s.likeButton(c, "now-like", t, 20)
							}
						})
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							s.artistLinks(c, "now-artists", t.Artists, withAlpha(k.text, 0.82))
							if t.Album != nil && t.Album.Name != "" {
								ui.Text(c, "·").FontSize(k.smallSize()).TextColor(k.muted)
								if t.Album.ID == "" {
									ui.Text(c, t.Album.Name).SingleLine().MinWidth(0).Tooltip(t.Album.Name).FontSize(k.smallSize()).TextColor(k.muted)
								} else {
									link := s.buttonBase(c.Key("now-album")).MinWidth(0).Label(t.Album.Name).Cursor(ui.CursorPointer)
									if link.Clicked() {
										s.navigate(albumPath(t.Album.ID))
									}
									link.Children(func() {
										ui.Text(c, t.Album.Name).SingleLine().MinWidth(0).Tooltip(t.Album.Name).FontSize(k.smallSize()).TextColor(k.muted)
									})
								}
							}
							if s.st.Waiting {
								ui.Text(c, "·").FontSize(k.smallSize()).TextColor(k.muted)
								ui.Text(c, k.sentence(locales.NowPlayingWaiting())).FontSize(k.smallSize()).TextColor(k.muted)
							}
							s.videoToggle(c)
							s.highlightButton(c)
							if !t.IsEpisode() {
								stage := s.iconButton(c, "now-stage", "expand", locales.LyricsFullScreen(), false, 18)
								if s.nowControls.active && !s.nowControls.visible && !stage.FocusVisible() {
									stage.Opacity(0)
								}
								if stage.Clicked() {
									s.toggleStage()
								}
							}
						})
						s.nowQualityLine(c, t)
						if s.st.Roaming {
							if reason := s.roamReasonLabel(t.ID); reason != "" {
								ui.Text(c, locales.RoamReasonLine(reason)).FontSize(k.smallSize()).TextColor(k.muted).MaxLines(2)
							}
						}
					})
				})
				if desktop {
					ui.Column(c).FillWidth().Children(func() {
						if s.set.ShowSpectrum && s.set.SpectrumPosition == settings.SpectrumPlayerBar {
							ui.Box(c).Height(12).Children(func() { s.visualizer(c, 12) })
						}
						s.progressRow(c, true)
					})
					s.transportRow(c, true)
				}
			})
			right := ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).AlignSelf(ui.Stretch).Gap(tok.Space5)
			if rise > 0 {
				right.Translate(0, 80*rise).Opacity(1 - rise)
			}
			if !lay.Stack {
				right.MaxWidth(lay.LyricsMax)
			}
			right.Children(func() {
				if desktop && s.nowQueue {
					s.playbackQueue(c, lay.Stack)
					return
				}
				lyrics := ui.Column(c).Grow(1).MinHeight(0)
				// The toolbar overlays the desktop page. Clip only the covered
				// strip so showing controls never moves the current lyric.
				if inset := s.nowControls.topInset; !lay.Stack && inset > 0 {
					lyrics.ClipInset(inset, 0, 0, 0, 0)
				}
				width := lay.LyricsMax
				if lay.Stack {
					width = w - left - lay.PadX
				}
				lyrics.Children(func() { s.lyricsWith(c, lyricsOptions{large: true, pageWidth: width}) })
				s.pluginWidgets(c)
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
func (s *shell) spectrumVisible(c *ui.Context) bool {
	return s.set.ShowSpectrum && s.st.Playing && !s.st.Buffering && !s.st.Waiting && !c.Preferences().ReduceMotion
}

// visualizer anchors the bars to the selected edge of the artwork or player bar.
func (s *shell) visualizer(c *ui.Context, height float32) {
	if !s.spectrumVisible(c) {
		return
	}
	position := s.set.SpectrumPosition
	top := position == settings.SpectrumCoverTop
	spectrum := ui.Box(c.Key("audio-spectrum")).Absolute().Left(0).Right(0).Height(height).PassThrough().Label(locales.NowPlayingVisualizer())
	if top {
		spectrum.Top(0)
	} else {
		spectrum.Bottom(0)
	}
	ink := s.lk.accent.Alpha(0.85)
	active := c.WindowActive()
	spectrum.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W < 4 || r.H < 2 {
			return
		}
		var analysis audio.Analysis
		if !s.svc.Player.ReadAnalysis(&analysis) {
			// Nothing heard here: look again in a second rather than at every frame.
			p.After(time.Second)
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
			decorationFrame(p, active, 60)
		} else {
			// Silent tracks still return a full array of zeroes.
			p.After(100 * time.Millisecond)
		}
	})
}
