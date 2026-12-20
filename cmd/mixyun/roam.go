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

// roamPage shows the built-in tags by era, language and genre; a tag plays
// candidates from every enabled source, ranked by the selected roam mode and
// local taste profile.
func (s *shell) roamPage(c *ui.Context) {
	k := &s.lk
	s.pageScroll(c, func() {
		s.pageHeader(c, locales.RoamTitle(), nil, nil)
		compact := s.paneWidth(c) < 720

		// Mode switcher (Familiar / Balanced / Explore), persisted locally.
		mode := s.svc.Roam.Mode()
		modeIdx := roamModeIndex(mode)
		ui.Column(c).Gap(6).Margin(0, 0, 16).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Wrap().Children(func() {
				ui.Text(c, locales.RoamModeLabel()).FontSize(k.smallSize()).TextColor(k.muted)
				if s.segmented(c, "roam-mode", locales.RoamModeLabel(), &modeIdx,
					locales.RoamModeFamiliar(), locales.RoamModeBalanced(), locales.RoamModeExplore()) {
					if modeIdx >= 0 && modeIdx < len(roamModes) {
						s.setRoamMode(roamModes[modeIdx])
					}
				}
			})
			ui.Text(c, roamModeDesc(mode)).FontSize(k.smallSize()).TextColor(k.muted)
		})

		actions := func() {
			if s.button(c, "roam-prefs", locales.RoamPreferences(), false).Clicked() {
				s.roamPrefsOpen = true
			}
			if s.button(c, "roam-styles", locales.RoamStyles(), false).Clicked() {
				s.navigate("/roam/styles")
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(12).Margin(0, 0, 12).Children(func() {
			learning := s.st.Learning
			label := locales.RoamLearn()
			if s.switchOf(c.Key("roam-learn"), &learning).Label(label).Changed() {
				s.setRoamLearning(learning)
			}
			ui.Text(c, label).Grow(1).MinWidth(0).TextColor(k.text)
			if !compact {
				ui.Row(c).Gap(8).Shrink(0).Children(actions)
			}
		})
		if compact {
			ui.Row(c).Gap(8).Wrap().Margin(0, 0, 12).Children(actions)
		}

		_, tracks, artists, genres := s.roamProfile()
		hasPrefs := tracks+artists+genres > 0
		if s.st.Learning || s.st.LearnedPlays > 0 || hasPrefs {
			summaryText := locales.RoamLocal() + " · " + count(s.st.LearnedPlays)
			if hasPrefs {
				summaryText = locales.RoamLocalSummary(tracks, artists, genres)
			}
			ui.Row(c).AlignItems(ui.Center).Gap(10).Wrap().Margin(0, 0, 16).Children(func() {
				ui.Text(c, summaryText).Grow(1).MinWidth(0).TextColor(k.muted)
				if s.button(c, "roam-export", locales.RoamExport(), false).Clicked() {
					s.exportRoamProfile()
				}
				if s.button(c, "roam-clear", locales.RoamClear(), false).Clicked() {
					s.clearRoamProfile()
				}
			})
		}

		s.roamNowCard(c)
		s.roamTags(c)
		s.pluginRoamTags(c)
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
	card := ui.Column(c.Key("roam-now")).Padding(14).Gap(10).Margin(0, 0, 20).Radius(k.radius).Background(k.surface)
	if !k.tonal {
		card.Border(1, k.border)
	}
	card.Children(func() {
		ui.Text(c, k.words(locales.RoamNowTitle())).FontSize(k.smallSize()).FontWeight(600).TextColor(k.accent)
		ui.Row(c).AlignItems(ui.Center).Gap(12).Wrap().Children(func() {
			s.cover(c, "roam-now-cover", t.Artwork, 44, false)
			ui.Column(c).Grow(1).MinWidth(120).Gap(2).Children(func() {
				ui.Text(c, t.Title).FontSize(k.bodySize()).FontWeight(500).TextColor(k.text).SingleLine()
				if artist := names(t.Artists); artist != "" {
					ui.Text(c, artist).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
				}
				if reason != "" {
					ui.Text(c, locales.RoamReasonLabel(reason)).FontSize(k.smallSize()).TextColor(k.muted).MaxLines(2)
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				s.likeButton(c, "roam-now-like", t, 16)
				if s.button(c, "roam-not-interested", locales.RoamNotInterested(), false).Clicked() {
					s.setDisliked(t, true)
				}
				if s.button(c, "roam-next", locales.PlayerNext(), false).Clicked() {
					s.nextTrack()
				}
			})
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
	case "a balanced pick":
		return locales.RoamReasonBalanced()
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

func (s *shell) roamTags(c *ui.Context) {
	titles := [3]string{locales.RoamByEra(), locales.RoamByLanguage(), locales.RoamByGenre()}
	s.sectionTitle(c, locales.RoamForYou())
	ui.Grid(c.Key("roam-you")).Columns(s.moodColumns(c)).GapX(10).GapY(10).Margin(0, 0, 48).Children(func() {
		if name := locales.RoamLiked(); s.roamTile(c, "roam-liked", app.RoamLiked, name, locales.RoamStarting(name)) {
			s.roam(app.RoamLiked, name)
		}
	})
	for gi, tags := range app.RoamTags {
		s.sectionTitle(c, titles[gi])
		ui.Grid(c.Key("roam-"+count(gi))).Columns(s.moodColumns(c)).GapX(10).GapY(10).Margin(0, 0, 48).Children(func() {
			for ti, tag := range tags {
				if s.roamTile(c, "roam-"+count(gi)+"-"+count(ti), tag, tag, locales.RoamStarting(tag)) {
					s.roam(tag, tag)
				}
			}
		})
	}
}

func (s *shell) roamTile(c *ui.Context, key, tag, title, label string) bool {
	k := &s.lk
	t := s.buttonBase(c.Key(key)).Height(104).Padding(14).AlignItems(ui.Start).Justify(ui.Start).
		Radius(k.radius).Label(label).Cursor(ui.CursorPointer).Clip()
	if k.moves() {
		s.pressMotion(t, 0.97)
	} else if t.Pressed() {
		t.Scale(0.97, 0.97)
	}
	bg, ink := k.roamTileColors(tag, hovers(c, t))
	t.Background(bg).Children(func() {
		ui.Text(c, k.words(title)).FontSize(k.size(1.375)).FontWeight(max(k.titleWeight(), 500)).
			Font(k.display).TextColor(ink).MaxLines(2)
	})
	return t.Clicked()
}

func (k *look) roamTileColors(tag string, hovered bool) (bg, ink ui.Color) {
	accent := roamAccent(tag, k.fx.phosphor)
	if accent.A == 0 {
		accent = k.accent
	}
	strength := 0.29
	if hovered {
		strength = 0.39
	}
	bg = mixUI(k.bg, accent, strength)
	return bg, col(readableAt(nrgba(k.text), nrgba(bg), 4.5))
}

// roam plays the songs of a tag, shuffled; name is the tag as its tile
// names it.
func (s *shell) roam(tag, name string) {
	s.notes = append(s.notes, notice(locales.RoamStarting(name)))
	ctx := s.startRoamRequest()
	go func() {
		tracks, err := s.svc.Catalog.Roam(ctx, tag)
		s.update(func() { s.finishRoam(ctx, tag, name, tracks, err) })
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

func (s *shell) finishRoam(ctx context.Context, tag, name string, tracks []media.Track, err error) {
	// A response may already be waiting on the UI thread when another tile wins.
	if ctx != s.roamContext {
		return
	}
	s.stopRoamRequest()
	switch {
	case err != nil:
		s.notes = append(s.notes, noticeOf(err))
	case len(tracks) == 0:
		s.notes = append(s.notes, notice(locales.RoamNothing(name)))
	default:
		s.playEndless(tracks, func(ctx context.Context) ([]media.Track, error) {
			queue := s.p.State().Queue
			queued := make([]media.Track, len(queue))
			for i, item := range queue {
				queued[i] = item.Track
			}
			return s.svc.Catalog.RoamBatch(ctx, tag, queued)
		})
	}
}

func (s *shell) pluginRoamTags(c *ui.Context) {
	seen := map[string]bool{}
	for _, group := range app.RoamTags {
		for _, tag := range group {
			seen[strings.ToLower(tag)] = true
		}
	}
	var tags []string
	for _, entry := range s.a.PluginSources().List() {
		if !entry.RoamTags || !s.sourceOn(entry.Source) {
			continue
		}
		key := "plugin-roam-tags:" + string(entry.Source)
		s.keepFresh(key, 24*time.Hour)
		res := fetch(s, key, func(ctx context.Context) ([]string, error) {
			return s.a.PluginSources().Tags(ctx, entry.Source)
		})
		for _, tag := range res.value {
			key := strings.ToLower(tag)
			if !seen[key] {
				seen[key] = true
				tags = append(tags, tag)
			}
		}
	}
	if len(tags) == 0 {
		return
	}
	s.sectionTitle(c, locales.RoamPluginTags())
	ui.Grid(c.Key("roam-plugin-tags")).Columns(s.moodColumns(c)).GapX(10).GapY(10).Children(func() {
		for _, tag := range tags {
			if s.roamTile(c, "roam-plugin-tag-"+tag, tag, tag, locales.RoamStarting(tag)) {
				s.roam(tag, tag)
			}
		}
	})
}
