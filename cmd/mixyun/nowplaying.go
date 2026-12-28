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
	k := &s.lk
	ui.Show(func() bool {
		_, ok := s.currentTrack()
		return !ok
	}, func() {
		s.pageScroll(func() {
			s.pageHeader(locales.NowPlayingTitle(), nil, nil)
			ui.Text(k.words(locales.NowPlayingNothing())).Style(
				style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())),
				style.Font(k.display), style.TextColor(k.accent),
			)
			ui.Text(locales.NowPlayingEmpty()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		})
	}, func() {
		s.nowPlayingContent()
	})
}

type nowPageKey struct {
	uid, title, artists, album, albumID, artwork, entry string
	source                                              bool
	w, h                                                float32
	desktop, roaming                                    bool
	queue                                               bool
	duration                                            int64
}

func (s *shell) nowPlayingContent() {
	c := ui.Current()
	k := &s.lk
	tok := k.tokens()
	desktop := !s.phone.on
	key := func() nowPageKey {
		ck := nowPageKey{w: c.Size().Get().Width, h: c.Size().Get().Height, desktop: desktop, queue: s.nowQueue}
		if desktop && !c.Preferences().Hover() {
			ck.w -= s.railWidth()
			ck.h -= max(48, c.TitleBar().Get().Height)
		}
		if cur, ok := s.currentTrack(); ok {
			ck.uid, ck.title, ck.artists = cur.ID, cur.Title, names(cur.Artists)
			ck.artwork = artworkURL(cur.Artwork, 64)
			if cur.Album != nil {
				ck.album, ck.albumID = cur.Album.Name, cur.Album.ID
			}
		}
		if s.playback != nil {
			ck.duration = int64(s.playback.Duration.Get())
			ck.source = s.playback.Source.Get().HasSource
			ck.entry = s.playback.Current.Get().UID
		}
		if s.p != nil {
			ck.roaming = s.p.State().Roaming
		} else {
			ck.roaming = s.st.Roaming
		}
		return ck
	}
	// Coming from the player bar, the artwork flies to its place while the
	// controls and lyrics rise in from below. Only the paint transform
	// changes, so the lyrics keep their full width throughout.
	var riseAnim *ui.Animated
	if s.collecting && s.move.fromBar {
		riseAnim = s.move.coverRise
	}
	ui.DynamicOn(key, func(ck nowPageKey) {
		if ck.uid == "" {
			return
		}
		cur, ok := s.currentTrackPeek()
		if !ok {
			return
		}
		t := cur
		w, h := ck.w, ck.h
		lay := nowPlayingLayout(w, h, tok, k.gutter)
		if desktop {
			lay = deckLayout(w, h, k.scale, ck.roaming)
		}
		left := lay.PadX
		if s.nowControls.active {
			left = max(left, foldedRailWidth+8)
			lay.LyricsMax -= left - lay.PadX
		}
		gridAttrs := []style.Attr{
			style.Align(style.Center), style.Justify(style.Center), style.Grow(1), style.MinHeight(0), style.Gap(lay.Gap),
		}
		if lay.Stack {
			// The sleeve goes above the lyrics only where both can't sit side by side.
			gridAttrs = append(gridAttrs, style.Direction(style.Vertical), style.Align(style.Stretch))
		}
		sleeve := float32(int(lay.Sleeve))
		rise := func() float32 {
			if riseAnim == nil {
				return 0
			}
			return 1 - riseAnim.Get()
		}
		// Keep the artwork on its own flight path. A window-height offset
		// would bring the controls in from beyond the bottom of tall windows.
		lift := func() float32 { return 80 * rise() }
		fade := func() float32 { return 1 - rise() }
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Padding(lay.PadTop, lay.PadX, lay.PadBottom, left)).Children(func() {
			grid := ui.Row().Key("now-grid").Style(gridAttrs...)
			// Lyrics spacing follows the page's height, which is the grid's.
			if room := h - lay.PadTop - lay.PadBottom; room != s.lyricsView.room {
				s.lyricsView.room = room
			}
			grid.Children(func() {
				deckAttrs := []style.Attr{style.NoShrink(true), style.Gap(12)}
				if !lay.Stack {
					deckAttrs = append(deckAttrs, style.Width(max(244, sleeve)))
				}
				if riseAnim != nil {
					deckAttrs = append(deckAttrs, style.Y(lift))
				}
				deck := ui.Column().Key("now-deck").Style(deckAttrs...)
				deck.Children(func() {
					infoAttrs := []style.Attr{style.NoShrink(true), style.Gap(lay.CreditGap)}
					if lay.Stack {
						infoAttrs = append(infoAttrs, style.Direction(style.Horizontal), style.Align(style.Center))
					}
					info := ui.Column().Style(infoAttrs...)
					info.Children(func() {
						artAttrs := []style.Attr{
							style.Width(sleeve), style.Height(sleeve), style.Align(style.Center), style.Justify(style.Center),
							style.AlignSelf(style.Center), style.NoShrink(true),
						}
						if riseAnim != nil {
							artAttrs = append(artAttrs, style.Y(func() float32 { return -lift() }))
						}
						if desktop && s.move.fromBar {
							// Only a page entering from the player bar (or one built
							// while it arrived) carries the match, so an ordinary
							// retained rebuild does not re-fly the same artwork.
							artAttrs = append(artAttrs, coverFlight(t.ID, stageEnterAnim))
						}
						ui.Box().Key("now-art").Style(artAttrs...).Children(func() {
							ui.DynamicOn(func() bool { return s.playback.Playing.Get() && !s.playback.Buffering.Get() }, func(bool) { s.sleeve(t, sleeve) })
						})
						creditAttrs := []style.Attr{style.Gap(tok.Space1), style.MinWidth(0)}
						if lay.Stack {
							creditAttrs = append(creditAttrs, style.Grow(1))
						}
						if riseAnim != nil {
							creditAttrs = append(creditAttrs, style.Opacity(fade))
						}
						credits := ui.Column().Style(creditAttrs...)
						credits.Children(func() {
							ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
								ui.Text(t.Title).Style(
									style.FontSize(k.size(1.6)), style.FontWeight(style.Weight(k.displayWeight())),
									style.Font(k.display), style.TextColor(k.text), style.SingleLine(true), style.Grow(1), style.MinWidth(0),
								).Tooltip(t.Title).ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
								if desktop {
									s.likeButton("now-like", t, 20)
								}
							})
							ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
								s.artistLinks("now-artists", t.Artists, withAlpha(k.text, 0.82))
								if t.Album != nil && t.Album.Name != "" {
									ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
									if t.Album.ID == "" {
										ui.Text(t.Album.Name).Style(style.SingleLine(true), style.MinWidth(0), style.FontSize(k.smallSize()), style.TextColor(k.muted)).Tooltip(t.Album.Name)
									} else {
										link := s.buttonBase().Key("now-album").Style(style.MinWidth(0), style.Cursor(style.CursorPointer)).Label(t.Album.Name)
										link.OnClick(func() {
											s.navigate(albumPath(t.Album.ID))
										})
										link.Children(func() {
											ui.Text(t.Album.Name).Style(style.SingleLine(true), style.MinWidth(0), style.FontSize(k.smallSize()), style.TextColor(k.muted)).Tooltip(t.Album.Name)
										})
									}
								}
								ui.Show(func() bool {
									if s.playback != nil {
										return s.playback.Waiting.Get()
									}
									return s.st.Waiting
								}, func() {
									ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
									ui.Text(k.sentence(locales.NowPlayingWaiting())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
								})
								s.videoToggle()
								s.highlightButton()
								if !t.IsEpisode() {
									stage := s.iconButton("now-stage", "expand", locales.LyricsFullScreen(), false, 18)
									stage.Style(style.Opacity(func() float32 {
										if s.nowControls.active && !s.nowControls.vis.Get() && !stage.FocusVisible() {
											return 0
										}
										return 1
									}))
									stage.OnClick(func() {
										s.toggleStage()
									})
								}
							})
						})
						s.nowQualityLine(t)
						if ck.roaming {
							if reason := s.roamReasonLabel(t.ID); reason != "" {
								ui.Text(locales.RoamReasonLine(reason)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(2))
							}
						}
					})
					if desktop {
						controls := ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.NoShrink(true))
						if riseAnim != nil {
							controls.Style(style.Opacity(fade))
						}
						controls.Children(func() {
							ui.DynamicOn(s.controlsKey, func(controlsKey) {
								ui.Column().Style(style.Width(style.Fill)).Children(func() {
									if s.set.ShowSpectrum && s.set.SpectrumPosition == settings.SpectrumPlayerBar {
										ui.Box().Style(style.Height(12)).Children(func() { s.visualizer(12) })
									}
									s.progressRow(true)
								})
								s.transportRow(true)
							})
						})
					}
				})
				if riseAnim != nil {
					prog := riseAnim
					ui.AfterFrame(func() {
						if !s.move.coverArmed {
							s.move.coverArmed = true
							prog.Set(1)
						}
					})
				}
				rightAttrs := []style.Attr{style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.AlignSelf(style.Stretch), style.Gap(tok.Space5)}
				if !lay.Stack {
					rightAttrs = append(rightAttrs, style.MaxWidth(lay.LyricsMax))
				}
				if riseAnim != nil {
					rightAttrs = append(rightAttrs, style.Y(lift), style.Opacity(fade))
				}
				right := ui.Column().Style(rightAttrs...)
				right.Children(func() {
					if desktop && s.nowQueue {
						s.playbackQueue(lay.Stack)
						return
					}
					width := lay.LyricsMax
					if lay.Stack {
						width = w - left - lay.PadX
					}
					lyrics := ui.Column().Style(style.Grow(1), style.MinHeight(0))
					lyrics.Children(func() { s.lyricsWith(lyricsOptions{large: true, pageWidth: width}) })
					s.pluginWidgets()
				})
			})
		})
	})
}

// onBackdrop tells whether the window shows the cover's backdrop: on the
// now playing page, while a track is there, unless the user turned it
// off in Settings. The rail and the player bar
// leave their ground off over it.
func (s *shell) onBackdrop() bool {
	_, ok := s.currentTrack()
	return ok && s.set.CoverBackdrop && s.router.Path() == "/now-playing"
}

// spectrumVisible gates both the analyser and the painter's frame requests.
func (s *shell) spectrumVisible() bool {
	c := ui.Current()
	playing, buffering, waiting := s.st.Playing, s.st.Buffering, s.st.Waiting
	if s.playback != nil {
		playing = s.playback.Playing.Get()
		buffering = s.playback.Buffering.Get()
		waiting = s.playback.Waiting.Get()
	}
	return s.set.ShowSpectrum && playing && !buffering && !waiting && !c.Preferences().ReduceMotion
}

// visualizer anchors the bars to the selected edge of the artwork or player bar.
func (s *shell) visualizer(height float32) {
	if !s.set.ShowSpectrum {
		return
	}
	c := ui.Current()
	windowActive := c.WindowActive()
	ui.Show(func() bool { return s.spectrumVisible() }, func() {
		position := s.set.SpectrumPosition
		top := position == settings.SpectrumCoverTop
		attrs := []style.Attr{
			style.Position(style.Absolute), style.Left(0), style.Right(0), style.Height(height),
		}
		if top {
			attrs = append(attrs, style.Top(0))
		} else {
			attrs = append(attrs, style.Bottom(0))
		}
		var spectrum ui.Element
		spectrum = ui.Box().Key("audio-spectrum").Style(attrs...).PassThrough(true).Label(locales.NowPlayingVisualizer())
		ink := s.lk.accent.Alpha(0.85)
		spectrum.Draw(func(p *ui.Painter, r ui.Rect) {
			if s.playback != nil && (!s.playback.Playing.Peek() || s.playback.Buffering.Peek() || s.playback.Waiting.Peek()) {
				return
			}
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
				decorationFrame(p, windowActive.Peek(), 60)
			} else {
				// Silent tracks still return a full array of zeroes.
				p.RepaintAfter(100 * time.Millisecond)
			}
		})
		ui.Effect(func() {
			if s.playback != nil {
				s.playback.Playing.Get()
				s.playback.Buffering.Get()
				s.playback.Waiting.Get()
				spectrum.Repaint()
			}
		})
	})
}
