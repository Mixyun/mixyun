package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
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

func (s *shell) roamModeSlider(c *ui.Context) {
	k := &s.lk
	labels := []string{locales.RoamModeFamiliar(), locales.RoamModeBalanced(), locales.RoamModeExplore()}
	selected := roamModeIndex(s.svc.Roam.Mode())
	if s.phone.on {
		ui.Row(c.Key("roam-control")).Gap(4).Padding(4).Radius(16).Background(k.surface).Children(func() {
			for i, label := range labels {
				button := s.buttonBase(c.Key(i)).Height(46).Grow(1).Basis(0).MinWidth(0).Radius(12).Label(label).Checked(i == selected)
				ink := k.muted
				if selected == i {
					button.Background(k.selected)
					ink = k.selectedText
				}
				if button.Clicked() && selected != i {
					s.tick(feelSelection)
					s.setRoamMode(roamModes[i])
					selected = i
				}
				button.Children(func() {
					k.labelWeight(ui.Text(c, label).TextColor(ink).FontSize(k.bodySize()).SingleLine().MinWidth(0))
				})
			}
		})
		ui.Text(c, roamModeDesc(roamModes[selected])).TextColor(k.muted).FontSize(k.smallSize()).Padding(12, 4)
		return
	}
	value := float64(selected)
	const radius = 14
	tok := k.tokens()
	ui.Row(c.Key("roam-control")).AlignItems(ui.Center).Wrap().Gap(tok.Space3).Margin(0, 0, tok.Space5).Children(func() {
		slider := ui.SliderBase(c.Key("roam-mode"), &value, 0, 2).Step(1).Width(min(156, s.discoveryWidth(c))).Height(36).PaddingX(radius).Cursor(ui.CursorPointer).Label(locales.RoamModeLabel())
		if slider.Changed() {
			selected = int(value)
			s.setRoamMode(roamModes[selected])
		}
		desc := roamModeDesc(roamModes[selected])
		slider.Tooltip(desc)
		ui.Text(c, labels[selected]).FontSize(tok.TypeBody).FontWeight(600).TextColor(k.accent)
		ui.Text(c, desc).FontSize(tok.TypeSmall).TextColor(k.muted).MinWidth(0)
		rtl := c.Direction() == ui.RightToLeft
		slider.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + r.H/2
			track := ui.Rect{X: r.X + 2, Y: y - 12, W: r.W - 4, H: 24}
			p.Fill(track, mixUI(k.bg, k.text, 0.22), 12)
			step := (r.W - 2*radius) / 2
			filled := track
			filled.W = 24 + float32(selected)*step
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
				if i == selected {
					p.Fill(ui.Rect{X: x - radius, Y: y - radius + 1, W: 28, H: 28}, ui.RGBA(0, 0, 0, 0.14), radius)
					p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: 28, H: 28}, ui.RGB(255, 255, 255), radius)
				} else {
					ink := k.muted
					if i < selected {
						ink = k.accentText
					}
					p.Fill(ui.Rect{X: x - 2, Y: y - 2, W: 4, H: 4}, ink, 2)
				}
			}
		})
	})
}

func (s *shell) roamPage(c *ui.Context) {
	k := &s.lk
	s.pageScroll(c, func() {
		start := func() {
			label := locales.RoamStart()
			if s.st.Roaming {
				label = locales.RoamRestart()
			}
			if s.roamContext != nil {
				label = locales.RoamStarting()
			}
			button := s.button(c, "roam-start", label, true).Disabled(s.roamContext != nil)
			if s.phone.on {
				button.AlignSelf(ui.Stretch).Height(52).Margin(0, 0, 20)
			}
			if button.Clicked() {
				s.startPersonalRoam()
			}
		}
		if s.phone.on {
			s.phoneHeading(c, locales.RoamTitle(), func() {
				if s.iconButton(c, "roam-prefs", "settings", locales.RoamPreferences(), false, 22).Size(44, 44).Clicked() {
					s.roamPrefsOpen = true
				}
			})
			s.roamModeSlider(c)
			start()
		} else {
			s.discoveryHeader(c, locales.RoamTitle(), func() {
				start()
				if s.button(c, "roam-prefs", locales.RoamPreferences(), false).Clicked() {
					s.roamPrefsOpen = true
				}
			})
			s.roamModeSlider(c)
		}
		if s.st.Roaming {
			if s.set.Autoplay {
				ui.Text(c, locales.RoamNextBatch()).TextColor(k.muted).FontSize(k.smallSize()).Margin(0, 0, 12)
			}
			s.roamNowCard(c)
			s.roamUpcoming(c)
		} else {
			s.roamPreview(c)
		}
	})
}

func (s *shell) roamPreview(c *ui.Context) {
	version := fmt.Sprint(s.svc.Roam.Mode(), "/", s.svc.Roam.Version(), "/", s.svc.Collection.Version(), "/", s.svc.LocalFiles.Version(), "/", s.a.PluginSources().Revision(), "/", s.set.SourcesOff, s.set.HideExplicit, s.set.SkipDisliked)
	const key = "roam-preview"
	if version != s.roamPreviewVersion {
		s.forget(key)
		s.roamPreviewVersion = version
	}
	s.keepFresh(key, time.Minute)
	res := fetch(s, key, s.svc.Catalog.RoamPreview)
	if !res.done {
		s.loading(c)
		return
	}
	if res.err != nil && len(res.value) == 0 {
		s.problem(c, res.err, func() { s.forget(key) })
		return
	}
	if len(res.value) == 0 {
		ui.Column(c).Gap(s.lk.tokens().Space3).AlignItems(ui.Start).Children(func() {
			s.emptyLine(c, locales.RoamEmpty())
			if s.button(c, "roam-search", locales.SearchTitle(), false).Clicked() {
				if s.phone.on {
					s.focusSearch()
				} else {
					s.navigate("/search")
				}
			}
		})
		return
	}
	s.sectionTitle(c, locales.RoamPreview())
	tok := s.lk.tokens()
	columns := 1
	if s.discoveryWidth(c) >= 2*s.lk.size(23)+tok.Space5 {
		columns = 2
	}
	ui.Grid(c.Key("roam-picks")).Columns(columns).GapX(tok.Space5).GapY(tok.Space1).Children(func() {
		for i, ch := range res.value {
			s.roamSongRow(c, i, ch.Track, localizeRoamReason(ch.Reason), false)
		}
	})
}

func (s *shell) roamUpcoming(c *ui.Context) {
	shown := 0
	for i := s.st.Index + 1; i < len(s.st.Queue) && shown < 6; i++ {
		item := s.st.Queue[i]
		if item.Skip != "" {
			continue
		}
		if shown == 0 {
			s.sectionTitle(c, locales.PanelUpNext())
		}
		s.roamSongRow(c, i, item.Track, s.roamReasonLabel(item.Track.ID), true)
		shown++
	}
}

func (s *shell) roamSongRow(c *ui.Context, index int, t media.Track, reason string, queued bool) {
	k := &s.lk
	tok := k.tokens()
	width := s.discoveryWidth(c)
	inlineReason := queued && width >= k.size(42) && reason != ""
	key := "roam-song-" + count(index) + "-" + t.ID
	row := ui.Row(c.Key(key)).Padding(tok.Space2).Gap(tok.Space3).AlignItems(ui.Center).Radius(tok.RadiusMd)
	play := func() {
		if queued {
			s.playAt(index)
		} else {
			s.playTracks([]media.Track{t}, 0)
		}
	}
	if s.phone.on {
		row.Padding(8, 0).Role(ui.RoleButton).Label(locales.PanelPlayTrack(t.Title))
		if row.Clicked() {
			play()
		}
	}
	if hovers(c, row) {
		row.Background(k.hover)
	}
	row.ContextMenu(func(m *ui.Menu) {
		if queued {
			s.trackMenuAt(m, t, index)
		} else {
			s.trackMenu(m, t)
		}
	})
	row.Children(func() {
		size := float32(64)
		if s.phone.on || inlineReason || width < k.size(20) {
			size = 44
		}
		s.cover(c, key+"-cover", t.Artwork, size, false)
		ui.Column(c).Grow(1).MinWidth(0).Gap(tok.Space1).Children(func() {
			ui.Text(c, t.Title).SingleLine().TextColor(k.text).FontSize(tok.TypeBody).FontWeight(600).Tooltip(t.Title)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				s.sourceMark(c, t.Source, false)
				if artist := names(t.Artists); artist != "" {
					ui.Text(c, artist).SingleLine().MinWidth(0).Grow(1).TextColor(k.muted).FontSize(k.smallSize()).Tooltip(artist)
				}
			})
			if !inlineReason && reason != "" {
				ui.Text(c, reason).TextColor(k.muted).FontSize(k.smallSize()).SingleLine().Tooltip(reason)
			}
		})
		if inlineReason {
			ui.Text(c, reason).Width(width * 0.34).TextColor(k.muted).FontSize(tok.TypeSmall).SingleLine().Tooltip(reason)
		}
		sizeLike := float32(16)
		if s.phone.on {
			sizeLike = 20
		}
		s.likeButton(c, key+"-like", t, sizeLike)
		if !s.phone.on && s.iconButton(c, key+"-play", "play", locales.PanelPlayTrack(t.Title), false, 16).Shrink(0).Clicked() {
			play()
		}
	})
}

// roamNowCard shows the currently playing roam track, its recommendation reason,
// and direct like / not-interested (with undo) / next actions.
func (s *shell) roamNowCard(c *ui.Context) {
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
	card := ui.Row(c.Key("roam-now")).AlignItems(ui.Center).Wrap().Padding(tok.Space4).Gap(tok.Space4).Margin(0, 0, tok.Space5).Radius(tok.RadiusMd).Background(k.surface)
	if !k.tonal {
		card.Border(1, k.border)
	}
	card.Children(func() {
		width := s.discoveryWidth(c)
		ui.Row(c).AlignItems(ui.Center).Gap(tok.Space3).Grow(1).MinWidth(min(width-2*tok.Space4, k.size(20))).Children(func() {
			s.cover(c, "roam-now-cover", t.Artwork, min(88, width*0.2), false)
			ui.Column(c).Grow(1).MinWidth(0).Gap(tok.Space1).Children(func() {
				ui.Text(c, k.words(locales.RoamNowTitle())).FontSize(k.smallSize()).FontWeight(600).TextColor(k.accent)
				ui.Text(c, t.Title).FontSize(tok.TypeSubtitle).FontWeight(600).TextColor(k.text).SingleLine().Tooltip(t.Title)
				if artist := names(t.Artists); artist != "" {
					ui.Text(c, artist).FontSize(k.smallSize()).TextColor(k.muted).SingleLine().Tooltip(artist)
				}
				if reason != "" {
					ui.Text(c, locales.RoamReasonLabel(reason)).FontSize(k.smallSize()).TextColor(k.muted).MaxLines(2).Tooltip(reason)
				}
			})
		})
		ui.Row(c).Gap(tok.Space2).AlignItems(ui.Center).Wrap().Children(func() {
			s.likeButton(c, "roam-now-like", t, 16)
			if s.button(c, "roam-not-interested", locales.RoamNotInterested(), false).Clicked() {
				s.setDisliked(t, true)
			}
			if s.button(c, "roam-next", locales.PlayerNext(), false).Clicked() {
				s.nextTrack()
			}
		})
	})
}

// roamPrefsDialog shows local taste profile management: toggle learning,
// inspect summary entries, forget individual items, export JSON, and clear all.
func (s *shell) roamPrefsDialog(c *ui.Context) {
	if !s.roamPrefsOpen {
		return
	}
	k := &s.lk
	items, tracks, artists, genres := s.roamProfile()
	s.dialog(c, &s.roamPrefsOpen, dialogOptions{key: "roam-prefs", title: locales.RoamPrefsTitle(), width: 560}, func() {
		ui.Text(c, locales.RoamLocalPrivacy()).FontSize(k.smallSize()).TextColor(k.muted)
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			learning := s.st.Learning
			label := locales.RoamLearn()
			if s.switchOf(c.Key("roam-prefs-learn"), &learning).Label(label).Changed() {
				s.setRoamLearning(learning)
			}
			ui.Text(c, label).Grow(1).MinWidth(0).TextColor(k.text)
		})
		if len(items) == 0 {
			ui.Text(c, locales.RoamPrefsEmpty()).FontSize(k.bodySize()).TextColor(k.muted).Padding(8, 0)
			return
		}
		ui.Text(c, locales.RoamLocalSummary(tracks, artists, genres)).FontSize(k.smallSize()).FontWeight(500).TextColor(k.text)
		const maxShown = 50
		limit := min(len(items), maxShown)
		ui.Column(c).Gap(6).Children(func() {
			for i := range limit {
				it := items[i]
				s.roamPrefRow(c, i, it)
			}
		})
	}, func() {
		if s.dialogButton(c, "roam-prefs-export", locales.RoamExport(), false).Clicked() {
			s.exportRoamProfile()
		}
		clearBtn := s.dialogButton(c, "roam-prefs-clear", locales.RoamClear(), false).Disabled(len(items) == 0 && s.st.LearnedPlays == 0)
		if clearBtn.Clicked() {
			s.clearRoamProfile()
		}
		if s.dialogButton(c, "roam-prefs-close", locales.TrackInfoClose(), true).AutoFocus().Clicked() {
			s.roamPrefsOpen = false
		}
	})
}

func (s *shell) roamPrefRow(c *ui.Context, index int, it app.RoamPreference) {
	k := &s.lk
	row := ui.Row(c.Key("roam-pref-"+count(index)+"-"+it.Kind+"-"+it.Key)).
		AlignItems(ui.Center).Gap(10).Padding(8, 10).Radius(k.radiusSm).Background(k.surface2)
	title := it.Key
	if it.Label != "" {
		title = it.Label
	}
	kind := roamKindLabel(it.Kind)
	meta := roamPrefMeta(it)
	row.Children(func() {
		ui.Text(c, kind).FontSize(k.captionSize()).FontWeight(600).TextColor(k.accent).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(k.bodySize()).TextColor(k.text).SingleLine()
			if meta != "" {
				ui.Text(c, meta).FontSize(k.captionSize()).TextColor(k.muted).SingleLine()
			}
		})
		ui.Text(c, fmt.Sprintf("%+.1f", it.Score)).FontSize(k.captionSize()).TextColor(k.muted).FontFeatures("tnum").Shrink(0)
		if s.button(c, "roam-forget-"+count(index)+"-"+it.Kind+"-"+it.Key, locales.RoamForget(), false).Clicked() {
			s.forgetRoamPreference(it)
		}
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
		s.notes = append(s.notes, noticeOf(err))
	}
}

func (s *shell) setRoamLearning(enabled bool) {
	if err := s.svc.Roam.SetLearning(enabled); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
	s.p.SetLearning(enabled)
}

func (s *shell) clearRoamProfile() {
	if err := s.svc.Roam.Clear(); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
	s.p.ClearLearning()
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
		s.notes = append(s.notes, noticeOf(err))
	}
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
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.notes = append(s.notes, notice(locales.RoamExported(filepath.Base(path))))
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
		s.notes = append(s.notes, noticeOf(err))
	case len(tracks) == 0:
		s.notes = append(s.notes, notice(locales.RoamNothing()))
	default:
		s.forget("roam-preview")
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
