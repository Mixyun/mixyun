package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/recommend"
	"github.com/fzn0x/mixmusic/locales"
)

var roamModes = [3]recommend.RoamMode{
	recommend.RoamFamiliar,
	recommend.RoamBalanced,
	recommend.RoamExplore,
}

func roamModeIndex(mode recommend.RoamMode) int {
	for i, m := range roamModes {
		if m == mode {
			return i
		}
	}
	return 1
}

func roamModeDesc(mode recommend.RoamMode) string {
	switch mode {
	case recommend.RoamFamiliar:
		return locales.RoamModeFamiliarDesc()
	case recommend.RoamExplore:
		return locales.RoamModeExploreDesc()
	default:
		return locales.RoamModeBalancedDesc()
	}
}

// roamProfile returns the cached local taste summary and counts, rebuilt
// only when the app's roam profile version changes rather than on every
// frame of the roam page and preferences dialog.
func (s *shell) roamProfile() ([]app.RoamPreference, int, int, int) {
	version := s.svc.Roam.Version()
	if s.roamProfileReady && s.roamProfileVersion == version {
		return s.roamProfileItems, s.roamProfileTracks, s.roamProfileArtists, s.roamProfileGenres
	}
	items := s.svc.Roam.Summary()
	tracks, artists, genres := 0, 0, 0
	for _, item := range items {
		switch item.Kind {
		case "track":
			tracks++
		case "artist":
			artists++
		case "genre":
			genres++
		}
	}
	s.roamProfileItems = items
	s.roamProfileTracks, s.roamProfileArtists, s.roamProfileGenres = tracks, artists, genres
	s.roamProfileVersion = version
	s.roamProfileReady = true
	return items, tracks, artists, genres
}

func (s *shell) roamModeSlider() {
	c := ui.Current()
	k := &s.lk
	labels := []string{locales.RoamModeFamiliar(), locales.RoamModeBalanced(), locales.RoamModeExplore()}
	selected := roamModeIndex(s.svc.Roam.Mode())
	if s.phone.on {
		choice := ui.NewSignal(selected)
		ui.Row().Key("roam-control").Style(style.Gap(8)).Children(func() {
			for i, label := range labels {
				active := func() bool { return choice.Get() == i }
				b := s.buttonBase().Key(i).Style(style.Height(44), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Radius(22), style.Background(k.surface), style.TextColor(k.text), style.When(active, style.Background(k.text), style.TextColor(k.bg))).Label(label).AccessSelected(active)
				b.OnClick(func() {
					if choice.Peek() != i {
						s.tick(feelSelection)
						s.setRoamMode(roamModes[i])
						choice.Set(i)
					}
				})
				b.Children(func() {
					k.labelWeight(ui.Text(label).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0)))
				})
			}
		})

		return
	}
	value := ui.NewSignal(float64(selected))
	mode := ui.NewMemo(func() int { return int(value.Get()) })
	const radius = 14
	tok := k.tokens()
	ui.Row().Key("roam-control").Style(style.Align(style.Center), style.Wrap(true), style.Gap(tok.Space3), style.Margin(0, 0, tok.Space5)).Children(func() {
		slider := ui.SliderBase(value, 0, 2, ui.SliderOptions{Step: 1}).Key("roam-mode").Style(style.Width(min(156, s.discoveryWidth())), style.Height(36), style.Padding(0, radius, 0, radius), style.Cursor(style.CursorPointer)).Label(locales.RoamModeLabel())
		slider.OnChange(func() {
			s.setRoamMode(roamModes[mode.Peek()])
		})
		desc := func() string { return roamModeDesc(roamModes[mode.Get()]) }
		slider.Tooltip(desc)
		ui.Text(func() string { return labels[mode.Get()] }).Style(style.FontSize(tok.TypeBody), style.FontWeight(600), style.TextColor(k.accent))
		ui.Text(desc).Style(style.FontSize(tok.TypeSmall), style.TextColor(k.muted), style.MinWidth(0))
		rtl := ui.Untrack(c.Direction) == ui.RightToLeft
		slider.Draw(func(p *ui.Painter, r ui.Rect) {
			cur := mode.Peek()
			y := r.Y + r.H/2
			track := ui.Rect{X: r.X + 2, Y: y - 12, W: r.W - 4, H: 24}
			p.Fill(track, mixUI(k.bg, k.text, 0.22), 12)
			step := (r.W - 2*radius) / 2
			filled := track
			filled.W = 24 + float32(cur)*step
			if rtl {
				filled.X += track.W - filled.W
			}
			p.Fill(filled, k.accent, 12)
			for i := range labels {
				pos := i
				if rtl {
					pos = 2 - i
				}
				x := r.X + radius + step*float32(pos)
				if i == cur {
					p.Fill(ui.Rect{X: x - radius, Y: y - radius + 1, W: 28, H: 28}, style.RGBA(0, 0, 0, 0.14), radius)
					p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: 28, H: 28}, style.RGB(255, 255, 255), radius)
				} else {
					ink := k.muted
					if i < cur {
						ink = k.accentText
					}
					p.Fill(ui.Rect{X: x - 2, Y: y - 2, W: 4, H: 4}, ink, 2)
				}
			}
		})
		ui.Watch(mode.Get, func(_, _ int) { slider.Repaint() })
	})
}

func (s *shell) roamPage() {
	k := &s.lk
	s.pageScroll(func() {
		roaming := func() bool { s.playback.Queue.Get(); return s.p.State().Roaming }
		start := func(active bool) {
			label := locales.RoamStart()
			if active {
				label = locales.RoamRestart()
			}
			if s.roamContext != nil {
				label = locales.RoamStarting()
			}
			button := func() {
				b := s.button("roam-start", label, true).Disabled(s.roamContext != nil).OnClick(s.startPersonalRoam)
				if s.phone.on {
					b.Style(style.AlignSelf(style.Start), style.Height(44), style.Radius(22), style.Margin(6, 0, 0), style.Background(style.RGB(255, 255, 255)), style.TextColor(style.RGB(24, 24, 25)))
					s.pressMotion(b, 0.98)
				}
			}
			if !s.phone.on {
				button()
				return
			}
			if active {
				ui.DynamicOn(s.roamPageKey, func(string) {
					cur, _ := s.p.State().Current()
					s.phoneRoamCard(cur.Track, true, button)
				})
				return
			}
			res := s.roamChoices()
			ui.Dynamic(func() {
				var first media.Track
				if res.ready() && len(res.value) > 0 {
					first = res.value[0].Track
				}
				s.phoneRoamCard(first, false, button)
			})
		}
		prefs := func() { s.roamPrefsSignal().Set(true) }
		if s.phone.on {
			s.phoneHeading(locales.RoamTitle(), func() {
				s.phoneHeaderButton("roam-prefs", "equalizer", locales.RoamPreferences()).OnClick(prefs)
			})
			s.roamModeSlider()
			ui.DynamicOn(roaming, start)
		} else {
			s.discoveryHeader(locales.RoamTitle(), func() {
				ui.DynamicOn(roaming, start)
				s.button("roam-prefs", locales.RoamPreferences(), false).OnClick(prefs)
			})
			s.roamModeSlider()
		}
		ui.DynamicOn(s.roamPageKey, func(string) {
			s.st = s.p.State()
			if s.st.Roaming {
				if s.set.Autoplay {
					ui.Text(locales.RoamNextBatch()).Style(style.TextColor(k.muted), style.FontSize(k.smallSize()), style.Margin(0, 0, 12))
				}
				if !s.phone.on {
					s.roamNowCard()
				} else if cur, ok := s.st.Current(); ok {
					s.roamNowActions(cur.Track)
				}
				s.roamUpcoming()
			} else {
				s.roamPreview()
			}
		})
	})
}

// roamPageKey changes as the playback state the roam page shows changes:
// whether it roams, the current roam track and its reason, and the queue
// of what comes next.
func (s *shell) roamPageKey() string {
	if m := s.playback; m != nil {
		m.Current.Get()
		m.Track.Get()
		m.Queue.Get()

	}
	st := s.p.State()
	var b strings.Builder
	fmt.Fprintf(&b, "%v/%v/%d/%d/%d", st.Roaming, st.Learning, st.Index, len(st.Queue), st.LearnedPlays)
	if cur, ok := st.Current(); ok {
		fmt.Fprintf(&b, "/%s/%s/%s/%s", cur.UID, cur.Track.ID, cur.Track.Title, s.roamReasonLabel(cur.Track.ID))
	}
	for i := st.Index + 1; i < len(st.Queue) && i < st.Index+7; i++ {
		it := st.Queue[i]
		fmt.Fprintf(&b, "|%s:%s:%s", it.UID, it.Track.ID, it.Skip)
	}
	return b.String()
}

// Use the first recommendation as the cover. The button remains available
// during loading, with an empty library, and after a failed preview.
func (s *shell) phoneRoamCard(t media.Track, active bool, start func()) {
	k := &s.lk
	full := style.Of(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Right(0))
	white := style.RGB(255, 255, 255)
	shade := style.RGB(12, 18, 22)
	height := min(float32(282), max(float32(182), s.discoveryWidth()*0.72))
	card := ui.Column().Style(style.Overflow(style.Clip), style.Radius(phoneBlockRadius), style.MinHeight(height), style.Justify(style.End), style.Margin(14, 0, 20), ui.GradientFill(ui.LinearGradient{From: style.RGB(104, 128, 136), To: shade, Angle: 158}))
	card.Children(func() {
		if len(t.Artwork) > 0 {
			ui.Dynamic(func() {
				side := s.discoveryWidth()
				if b := s.art.watch(s.artAt(t.Artwork, side), s.artPixels(side)); b != nil {
					ui.Image(b).Fit(ui.Cover).Style(full).PassThrough(true)
				}
			})
		}
		ui.Box().Style(full, ui.GradientFill(ui.LinearGradient{From: shade.Alpha(0.02), To: shade.Alpha(0.92), Angle: 180})).PassThrough(true)
		ui.Column().Style(style.Gap(8), style.Padding(22)).Children(func() {
			caption := locales.RoamPreview()
			if active {
				caption = locales.RoamNowTitle()
			}
			ui.Text(caption).Style(style.FontSize(k.smallSize()), style.TextColor(white.Alpha(0.9)))
			title := t.Title
			if title == "" {
				title = roamModeDesc(s.svc.Roam.Mode())
			}
			ui.Text(title).Style(style.FontSize(k.size(1.45)), style.FontWeight(700), style.TextColor(white), style.MaxLines(2))
			if active {
				detail := names(t.Artists)
				if reason := s.roamReasonLabel(t.ID); reason != "" {
					detail = locales.RoamReasonLabel(reason)
				}
				if detail != "" {
					ui.Text(detail).Style(style.FontSize(k.smallSize()), style.TextColor(white.Alpha(0.92)), style.MaxLines(2))
				}
			}
			start()
		})
	})
}

const roamPreviewKey = "roam-preview"

func (s *shell) roamChoices() *loaded[[]recommend.Choice] {
	version := fmt.Sprint(s.svc.Roam.Mode(), "/", s.svc.Roam.Version(), "/", s.svc.Collection.Version(), "/", s.svc.LocalFiles.Version(), "/", s.a.PluginSources().Revision(), "/", s.set.SourcesOff, s.set.HideExplicit, s.set.SkipDisliked)
	if version != s.roamPreviewVersion {
		s.forget(roamPreviewKey)
		s.roamPreviewVersion = version
	}
	s.keepFresh(roamPreviewKey, time.Minute)
	return fetch(s, roamPreviewKey, s.svc.Catalog.RoamPreview)
}

func (s *shell) roamPreview() {
	res := s.roamChoices()
	if !res.done {
		s.loading()
		return
	}
	if res.err != nil && len(res.value) == 0 {
		s.problem(res.err, func() { s.forget(roamPreviewKey) })
		return
	}
	if len(res.value) == 0 {
		ui.Column().Style(style.Gap(s.lk.tokens().Space3), style.Align(style.Start)).Children(func() {
			s.emptyLine(locales.RoamEmpty())
			s.button("roam-search", locales.SearchTitle(), false).OnClick(func() {
				if s.phone.on {
					s.focusSearch()
				} else {
					s.navigate("/search")
				}
			})
		})
		return
	}
	if s.phone.on {
		s.sectionTitle(locales.PanelUpNext())
	} else {
		s.sectionTitle(locales.RoamPreview())
	}
	tok := s.lk.tokens()
	columns := 1
	if s.discoveryWidth() >= 2*s.lk.size(23)+tok.Space5 {
		columns = 2
	}
	ui.Box().Key("roam-picks").Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(tok.Space5), style.GapY(tok.Space1)).Children(func() {
		for i, ch := range res.value {
			s.roamSongRow(i, ch.Track, localizeRoamReason(ch.Reason), "")
		}
	})
}

func (s *shell) roamUpcoming() {
	shown := 0
	for i := s.st.Index + 1; i < len(s.st.Queue) && shown < 6; i++ {
		item := s.st.Queue[i]
		if item.Skip != "" {
			continue
		}
		if shown == 0 {
			s.sectionTitle(locales.PanelUpNext())
		}
		s.roamSongRow(i, item.Track, s.roamReasonLabel(item.Track.ID), item.UID)
		shown++
	}
}

func (s *shell) roamSongRow(index int, t media.Track, reason, uid string) {
	k := &s.lk
	tok := k.tokens()
	width := s.discoveryWidth()
	inlineReason := uid != "" && width >= k.size(42) && reason != ""
	key := "roam-song-" + count(index) + "-" + t.ID
	row := ui.Row().Key(key).Style(style.Padding(tok.Space2), style.Gap(tok.Space3), style.Align(style.Center), style.Radius(tok.RadiusMd), style.Hover(style.Background(k.hover)))
	play := func() {
		if uid != "" {
			s.p.PlayEntry(uid)
		} else {
			s.playTracks([]media.Track{t}, 0)
		}
	}
	if s.phone.on {
		row.Style(style.Padding(8, 0)).Role(ui.RoleButton).Label(locales.PanelPlayTrack(t.Title)).OnClick(play)
	}
	row.ContextMenu(func(m *ui.Menu) {
		s.trackMenuForEntry(m, t, uid)
	})
	row.Children(func() {
		size := float32(64)
		if s.phone.on || inlineReason || width < k.size(20) {
			size = 44
		}
		s.cover(key+"-cover", t.Artwork, size, false)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(tok.Space1)).Children(func() {
			ui.Text(t.Title).Style(style.SingleLine(true), style.TextColor(k.text), style.FontSize(tok.TypeBody), style.FontWeight(600)).Tooltip(t.Title)
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				if !s.phone.on {
					s.sourceMark(t.Source, false)
				}
				if artist := names(t.Artists); artist != "" {
					ui.Text(artist).Style(style.SingleLine(true), style.MinWidth(0), style.Grow(1), style.TextColor(k.muted), style.FontSize(k.smallSize())).Tooltip(artist)
				}
			})
			if !inlineReason && reason != "" {
				ui.Text(reason).Style(style.TextColor(k.muted), style.FontSize(k.smallSize()), style.SingleLine(true)).Tooltip(reason)
			}
		})
		if inlineReason {
			ui.Text(reason).Style(style.Width(width*0.34), style.TextColor(k.muted), style.FontSize(tok.TypeSmall), style.SingleLine(true)).Tooltip(reason)
		}
		if s.phone.on {
			more := s.iconButton(key+"-more", "more", locales.TracksMoreFor(t.Title), false, 20)
			s.trackActionsButton(more, t, uid, nil)
		} else {
			s.likeButton(key+"-like", t, 16)
			s.iconButton(key+"-play", "play", locales.PanelPlayTrack(t.Title), false, 16).Style(style.NoShrink(true)).OnClick(play)
		}
	})
}

// roamNowCard shows the currently playing roam track, its recommendation reason,
// and direct like / not-interested (with undo) / next actions.
func (s *shell) roamNowCard() {
	if !s.st.Roaming {
		return
	}
	cur, ok := s.st.Current()
	if !ok {
		return
	}
	k := &s.lk
	t := cur.Track
	reason := s.roamReasonLabel(t.ID)
	tok := k.tokens()
	cardAttrs := []style.Attr{style.Align(style.Center), style.Wrap(true), style.Padding(tok.Space4), style.Gap(tok.Space4), style.Radius(tok.RadiusMd), style.Background(k.surface), style.Margin(0, 0, tok.Space5)}
	if !k.tonal {
		cardAttrs = append(cardAttrs, style.BorderWidth(1), style.BorderColor(k.border))
	}
	card := ui.Row().Key("roam-now").Style(cardAttrs...)
	card.Children(func() {
		width := s.discoveryWidth()
		ui.Row().Style(style.Align(style.Center), style.Gap(tok.Space3), style.Grow(1), style.MinWidth(min(width-2*tok.Space4, k.size(20)))).Children(func() {
			s.cover("roam-now-cover", t.Artwork, min(88, width*0.2), false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(tok.Space1)).Children(func() {
				ui.Text(k.words(locales.RoamNowTitle())).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.TextColor(k.accent))
				ui.Text(t.Title).Style(style.FontSize(tok.TypeSubtitle), style.FontWeight(600), style.TextColor(k.text), style.SingleLine(true)).Tooltip(t.Title)
				if artist := names(t.Artists); artist != "" {
					ui.Text(artist).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true)).Tooltip(artist)
				}
				if reason != "" {
					ui.Text(locales.RoamReasonLabel(reason)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(2)).Tooltip(reason)
				}
			})
		})
		s.roamNowActions(t)
	})
}

func (s *shell) roamNowActions(t media.Track) {
	ui.Row().Style(style.Gap(s.lk.tokens().Space2), style.Align(style.Center), style.Wrap(true)).Children(func() {
		s.likeButton("roam-now-like", t, 16)
		s.button("roam-not-interested", locales.RoamNotInterested(), false).OnClick(func() {
			s.setDisliked(t, true)
		})
		s.button("roam-next", locales.PlayerNext(), false).OnClick(func() {
			s.nextTrack()
		})
	})
}

// roamPrefsDialog shows local taste profile management: toggle learning,
// inspect summary entries, forget individual items, export JSON, and clear all.
var roamPrefsOpenSignals = map[*shell]*ui.Signal[bool]{}

func (s *shell) roamPrefsSignal() *ui.Signal[bool] {
	sig := roamPrefsOpenSignals[s]
	if sig == nil {
		sig = ui.NewSignal(false)
		roamPrefsOpenSignals[s] = sig
	}
	return sig
}

func (s *shell) roamPrefsDialog() {
	k := &s.lk
	open := s.roamPrefsSignal()
	ui.Show(open, func() {
		items, tracks, artists, genres := s.roamProfile()
		s.dialog(open, dialogOptions{key: "roam-prefs", title: locales.RoamPrefsTitle(), width: 560}, func() {
			ui.Text(locales.RoamLocalPrivacy()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
				learning := ui.NewSignal(s.svc.Roam.Learning())
				label := locales.RoamLearn()
				sw := s.pointerKeys(ui.Switch(learning, label))
				sw.OnChange(func() {
					s.setRoamLearning(learning.Peek())
				})
				ui.Text(label).Style(style.Grow(1), style.MinWidth(0), style.TextColor(k.text))
			})
			ui.Show(func() bool { return len(items) == 0 }, func() {
				ui.Text(locales.RoamPrefsEmpty()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.Padding(8, 0))
			})
			ui.Show(func() bool { return len(items) > 0 }, func() {
				ui.Text(locales.RoamLocalSummary(tracks, artists, genres)).Style(style.FontSize(k.smallSize()), style.FontWeight(500), style.TextColor(k.text))
				const maxShown = 50
				limit := min(len(items), maxShown)
				ui.Column().Style(style.Gap(6)).Children(func() {
					for i := range limit {
						it := items[i]
						s.roamPrefRow(i, it)
					}
				})
			})
		}, func() {
			s.dialogButton("roam-prefs-export", locales.RoamExport(), false).OnClick(func() {
				s.exportRoamProfile()
			})
			clearBtn := s.dialogButton("roam-prefs-clear", locales.RoamClear(), false).Disabled(len(items) == 0 && s.st.LearnedPlays == 0)
			clearBtn.OnClick(func() {
				s.clearRoamProfile()
			})
			s.dialogButton("roam-prefs-close", locales.TrackInfoClose(), true).AutoFocus().OnClick(func() {
				open.Set(false)
			})
		})
	})
}

func (s *shell) roamPrefRow(index int, it app.RoamPreference) {
	k := &s.lk
	row := ui.Row().Key("roam-pref-"+count(index)+"-"+it.Kind+"-"+it.Key).
		Style(style.Align(style.Center), style.Gap(10), style.Padding(8, 10), style.Radius(k.radiusSm), style.Background(k.surface2))
	title := it.Key
	if it.Label != "" {
		title = it.Label
	}
	kind := roamKindLabel(it.Kind)
	meta := roamPrefMeta(it)
	row.Children(func() {
		ui.Text(kind).Style(style.FontSize(k.captionSize()), style.FontWeight(600), style.TextColor(k.accent), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(title).Style(style.FontSize(k.bodySize()), style.TextColor(k.text), style.SingleLine(true))
			if meta != "" {
				ui.Text(meta).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
			}
		})
		ui.Textf("%+.1f", it.Score).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true))
		s.button("roam-forget-"+count(index)+"-"+it.Kind+"-"+it.Key, locales.RoamForget(), false).OnClick(func() {
			s.forgetRoamPreference(it)
		})
	})
}

func roamKindLabel(kind string) string {
	switch kind {
	case "artist":
		return locales.RoamKindArtist()
	case "genre":
		return locales.RoamKindGenre()
	default:
		return locales.RoamKindTrack()
	}
}

func roamPrefMeta(it app.RoamPreference) string {
	var parts []string
	if it.Favorite {
		parts = append(parts, locales.RoamPrefFavorite())
	}
	if it.Liked {
		parts = append(parts, locales.RoamPrefLiked())
	}
	if it.Disliked {
		parts = append(parts, locales.RoamPrefDisliked())
	}
	if it.Plays > 0 {
		parts = append(parts, locales.RoamPrefPlays(it.Plays))
	}
	if it.Skips > 0 {
		parts = append(parts, locales.RoamPrefSkips(it.Skips))
	}
	return strings.Join(parts, " · ")
}

func (s *shell) setRoamMode(mode recommend.RoamMode) {
	if err := s.svc.Roam.SetMode(mode); err != nil {
		s.pushNote(noticeOf(err))
		return
	}
	s.refreshPageView()
}

func (s *shell) setRoamLearning(enabled bool) {
	if err := s.svc.Roam.SetLearning(enabled); err != nil {
		s.pushNote(noticeOf(err))
	}
	s.p.SetLearning(enabled)
}

func (s *shell) clearRoamProfile() {
	if err := s.svc.Roam.Clear(); err != nil {
		s.pushNote(noticeOf(err))
	}
	s.p.ClearLearning()
	s.refreshDialogs()
	s.refreshPageView()
}

func (s *shell) forgetRoamPreference(it app.RoamPreference) {
	var err error
	switch it.Kind {
	case "track":
		err = s.svc.Roam.ForgetTrack(it.Key)
	case "artist":
		err = s.svc.Roam.ForgetArtist(it.Key)
	case "genre":
		err = s.svc.Roam.ForgetGenre(it.Key)
	}
	if err != nil {
		s.pushNote(noticeOf(err))
	}
	s.refreshDialogs()
}

func (s *shell) exportRoamProfile() {
	win := s.win
	go func() {
		name := "mixyun-taste-profile-" + time.Now().Format("2006-01-02") + ".json"
		path, err := saveFileDialog(mygo.SaveDialogOptions{
			Parent:            win,
			Title:             locales.RoamExportTitle(),
			DefaultPath:       name,
			ButtonLabel:       locales.RoamExport(),
			Filters:           []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
			CreateDirectories: true,
		})
		if err == nil && path == "" {
			return
		}
		if err == nil {
			err = s.svc.Roam.Export(path)
		}
		s.update(func() {
			if err != nil {
				s.pushNote(noticeOf(err))
				return
			}
			s.pushNote(notice(locales.RoamExported(filepath.Base(path))))
		})
	}()
}

// roamReasonLabel formats the cached recommendation reason for trackID in the
// active UI language, returning "" when trackID has no roam reason.
func (s *shell) roamReasonLabel(trackID string) string {
	ch, ok := s.svc.Roam.Reason(trackID)
	if !ok || ch.Reason == "" {
		return ""
	}
	return localizeRoamReason(ch.Reason)
}

func localizeRoamReason(reason string) string {
	switch reason {
	case "pushed by the last roam":
		return locales.RoamReasonRecent()
	case "you skipped it quickly before":
		return locales.RoamReasonSkipped()
	case "a favorite you replay":
		return locales.RoamReasonFavoriteReplay()
	case "you liked this song":
		return locales.RoamReasonLiked()
	case "you replay this song":
		return locales.RoamReasonReplay()
	case "a new song to discover":
		return locales.RoamReasonDiscovery()
	case "you played it before":
		return locales.RoamReasonPlayed()
	case "a familiar pick":
		return locales.RoamReasonFamiliar()
	case "something new to explore":
		return locales.RoamReasonExplore()
	case "matches your preferred mood":
		return locales.RoamReasonMood()
	case "a balanced pick":
		return locales.RoamReasonBalanced()
	}
	if artist, ok := strings.CutPrefix(reason, "shares a playlist with "); ok {
		return locales.RoamReasonPlaylist(artist)
	}
	if artist, ok := strings.CutPrefix(reason, "you often listen to this artist alongside "); ok {
		return locales.RoamReasonTogether(artist)
	}
	if artist, ok := strings.CutPrefix(reason, "you like "); ok {
		return locales.RoamReasonArtist(artist)
	}
	if genre, ok := strings.CutPrefix(reason, "you enjoy "); ok {
		return locales.RoamReasonGenre(genre)
	}
	if artist, ok := strings.CutPrefix(reason, "a new song and new genre by new artist "); ok {
		return locales.RoamReasonDiscoveryArtistGenre(artist)
	}
	if artist, ok := strings.CutPrefix(reason, "a new song by new artist "); ok {
		return locales.RoamReasonDiscoveryArtist(artist)
	}
	if genre, ok := strings.CutPrefix(reason, "a new song in new genre "); ok {
		return locales.RoamReasonDiscoveryGenre(genre)
	}
	return reason
}

func (s *shell) startPersonalRoam() {
	ctx := s.startRoamRequest()
	go func() {
		tracks, err := s.svc.Catalog.Roam(ctx, app.RoamPersonal)
		s.update(func() { s.finishRoam(ctx, tracks, err) })
	}()
}

func (s *shell) startRoamRequest() context.Context {
	s.stopRoamRequest()
	s.roamContext, s.cancelRoam = context.WithTimeout(context.Background(), time.Minute)
	s.refreshPageView()
	return s.roamContext
}

func (s *shell) stopRoamRequest() {
	if s.cancelRoam != nil {
		s.cancelRoam()
		s.roamContext, s.cancelRoam = nil, nil
	}
}

func (s *shell) finishRoam(ctx context.Context, tracks []media.Track, err error) {
	// A response may already be waiting on the UI thread when another request wins.
	if ctx != s.roamContext {
		return
	}
	s.stopRoamRequest()
	switch {
	case err != nil:
		s.pushNote(noticeOf(err))
	case len(tracks) == 0:
		s.pushNote(notice(locales.RoamNothing()))
	default:
		s.forget(roamPreviewKey)
		s.playEndless(tracks, func(ctx context.Context) ([]media.Track, error) {
			queue := s.p.State().Queue
			queued := make([]media.Track, len(queue))
			for i, item := range queue {
				queued[i] = item.Track
			}
			return s.svc.Catalog.RoamBatch(ctx, app.RoamPersonal, queued)
		})
	}
}
