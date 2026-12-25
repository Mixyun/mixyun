package main

import (
	"context"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lyricsChoiceView is the per-track lyrics candidate, recording confirmation
// and timing dialog: whether it is open, the track it opened for, and any
// matched recordings rejected during this session.
type lyricsChoiceView struct {
	open     *ui.Signal[bool]
	track    media.Track
	rejected map[string]map[string]bool
}

func (v *lyricsChoiceView) openSignal() *ui.Signal[bool] {
	if v.open == nil {
		v.open = ui.NewSignal(false)
	}
	return v.open
}

func lyricsCandidatesKey(t media.Track) string { return "lyrics-candidates:" + t.ID }

// openLyricsChoice opens the lyrics source & timing dialog for t.
func (s *shell) openLyricsChoice(t media.Track) {
	if t.IsEpisode() {
		s.notes = append(s.notes, notice(locales.LyricsStagePodcast()))
		return
	}
	s.lyricsChoice.openSignal().Set(true)
	s.lyricsChoice.track = t
}

// openCurrentLyricsChoice opens the lyrics choice dialog for the track
// currently playing, or notifies the user why there are none.
func (s *shell) openCurrentLyricsChoice() {
	cur, ok := s.currentTrack()
	switch {
	case !ok:
		s.notes = append(s.notes, notice(locales.CmdPlayFirst()))
	case cur.IsEpisode():
		s.notes = append(s.notes, notice(locales.LyricsStagePodcast()))
	default:
		s.openLyricsChoice(cur)
	}
}

// hasLyricsChoice reports whether t has a saved lyrics preference or an active
// per-track lyrics timing offset.
func (s *shell) hasLyricsChoice(t media.Track) bool {
	if !s.svc.Catalog.LyricsPreference(t).Empty() {
		return true
	}
	if l, ok := s.loads["lyrics:"+t.ID].(*loaded[lyrics.Lyrics]); ok && l.done && l.err == nil {
		return s.svc.Catalog.LyricsOffset(t, l.value) != 0
	}
	return false
}

// lyricsChoiceButton draws the icon button that opens the lyrics choice
// dialog for t.
func (s *shell) lyricsChoiceButton(t media.Track, where string, size float32) {
	if t.IsEpisode() {
		return
	}
	s.iconButton("lyrics-choice-"+where, "disc", locales.LyricsChoiceOpen(), s.hasLyricsChoice(t), size).OnClick(func() {
		s.openLyricsChoice(t)
	})
}

// lyricsChoiceDialog shows the ranked lyrics candidates for v.track, allows
// picking a source, confirming or rejecting a matched recording, adjusting
// timing offset, picking a translation source, and resetting to default.
func (s *shell) lyricsChoiceDialog() {
	v := &s.lyricsChoice
	s.dialog(v.openSignal(), dialogOptions{key: "lyrics-choice", title: locales.LyricsChoiceTitle(), width: 640}, func() {
		s.lyricsChoiceBody()
	}, func() {
		s.lyricsChoiceActions()
	})
}

func (s *shell) lyricsChoiceBody() {
	v := &s.lyricsChoice
	t := v.track
	k := &s.lk
	candsKey := lyricsCandidatesKey(t)
	candsLoad := fetch(s, candsKey, func(ctx context.Context) ([]lyricssources.Candidate, error) {
		return s.svc.Catalog.LyricsCandidates(ctx, t)
	})
	pref := s.svc.Catalog.LyricsPreference(t)
	lyLoad := fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) {
		return s.svc.Catalog.Lyrics(ctx, t)
	})
	var activeLY *lyrics.Lyrics
	if lyLoad.done && lyLoad.err == nil {
		ly := lyLoad.value
		activeLY = &ly
	}
	ui.Column().Style(style.Gap(4)).Children(func() {
		ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))).Selectable()
		if by := trackByline(t); by != "" {
			ui.Text(by).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Selectable()
		}
		ui.Text(locales.LyricsChoiceAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(4, 0, 0))
		ui.Text(s.activeLyricsSummary(pref, activeLY)).Style(style.FontSize(k.smallSize()), style.TextColor(k.accent), style.Margin(4, 0, 0))
	})

	s.lyricsChoiceSectionLabel(locales.LyricsChoiceCandidates())
	// TODO(mygo 1.0): fetch loads are not reactive; migrate this switch to
	// ui.Async/ui.Show once lyrics data loads are signals.
	switch {
	case !candsLoad.done:
		ui.Text(locales.LyricsChoiceLoading()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	case candsLoad.err != nil:
		ui.Text(candsLoad.err.Error()).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
	case len(candsLoad.value) == 0:
		ui.Text(locales.LyricsChoiceEmpty()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	default:
		ui.Column().Style(style.Gap(8)).Children(func() {
			for i, cand := range candsLoad.value {
				s.lyricsCandidateRow(t, i, cand, candsLoad.value, pref, activeLY)
			}
		})
	}

	s.lyricsChoiceSectionLabel(locales.LyricsChoiceTiming())
	if activeLY != nil && activeLY.Synced {
		s.songTimingOf(t, *activeLY, "dialog")
	} else {
		ui.Text(locales.LyricsChoiceTimingUnavailable()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}

	s.lyricsChoiceSectionLabel(locales.LyricsChoiceTranslation())
	s.lyricsTranslationSelect(t, pref)
}

func (s *shell) lyricsChoiceActions() {
	v := &s.lyricsChoice
	t := v.track
	lyLoad := fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) {
		return s.svc.Catalog.Lyrics(ctx, t)
	})
	var activeLY *lyrics.Lyrics
	if lyLoad.done && lyLoad.err == nil {
		ly := lyLoad.value
		activeLY = &ly
	}
	pref := s.svc.Catalog.LyricsPreference(t)
	canReset := !pref.Empty() || s.trackOffset(t, activeLY) != 0 || len(v.rejected[t.ID]) > 0
	reset := s.dialogButton("lyrics-choice-reset", locales.LyricsChoiceReset(), false).Disabled(!canReset)
	reset.OnClick(func() {
		if canReset {
			s.resetLyricsChoice(t, activeLY)
		}
	})
	s.dialogButton("lyrics-choice-refresh", locales.LyricsChoiceRefresh(), false).OnClick(func() {
		s.forget(lyricsCandidatesKey(t))
	})
	s.dialogButton("lyrics-choice-close", locales.LyricsChoiceClose(), true).AutoFocus().OnClick(func() {
		v.openSignal().Set(false)
	})
}

func (s *shell) lyricsChoiceSectionLabel(text string) {
	k := &s.lk
	ui.Text(k.sentence(text)).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.Margin(6, 0, 0))
}

func (s *shell) activeLyricsSummary(pref app.LyricsPreference, activeLY *lyrics.Lyrics) string {
	switch {
	case pref.SourceName != "":
		return locales.LyricsChoiceChosenSource(pref.SourceName)
	case pref.SourceKey != "":
		return locales.LyricsChoiceChosenSource(pref.SourceKey)
	case activeLY != nil && activeLY.Source != "":
		return locales.LyricsChoiceAutomaticSource(activeLY.Source)
	default:
		return locales.LyricsChoiceAutomatic()
	}
}

func (s *shell) trackOffset(t media.Track, activeLY *lyrics.Lyrics) int64 {
	if activeLY == nil {
		return 0
	}
	return int64(s.svc.Catalog.LyricsOffset(t, *activeLY))
}

func (s *shell) lyricsCandidateRow(t media.Track, idx int, cand lyricssources.Candidate, cands []lyricssources.Candidate, pref app.LyricsPreference, activeLY *lyrics.Lyrics) {
	k := &s.lk
	picked := candMatchesPref(cand, pref)
	active := picked || (pref.SourceKey == "" && pref.SourceName == "" && activeLY != nil && candMatchesActiveLyrics(cand, *activeLY))
	confirmed := candIsConfirmed(cand, pref)
	rejected := s.isLyricsRejected(t.ID, cand)

	row := ui.Row().Key("lyrics-cand-"+count(idx)).Style(style.Gap(12), style.Padding(10, 12), style.Radius(k.radiusSm), style.Background(k.surface2), style.Align(style.Center))
	if active {
		row.Style(style.BorderWidth(1.5), style.BorderColor(k.accent))
	} else {
		row.Style(style.BorderWidth(1), style.BorderColor(k.border))
	}
	row.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
				ui.Text(candDisplaySource(cand)).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())), style.SingleLine(true))
				if picked {
					s.lyricsChoicePill(locales.LyricsChoiceChosen(), true)
				} else if active {
					s.lyricsChoicePill(locales.LyricsChoiceActive(), true)
				}
				if confirmed {
					s.lyricsChoicePill(locales.LyricsChoiceConfirmed(), true)
				}
				if rejected {
					s.lyricsChoicePill(locales.LyricsChoiceRejected(), false)
				}
			})

			ui.Row().Style(style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
				s.lyricsChoiceMetaText(timelineLabel(cand.Timeline))
				if cand.Language != "" {
					s.lyricsChoiceMetaText(languageName(cand.Language))
				}
				if cand.Lines > 0 {
					s.lyricsChoiceMetaText(locales.LyricsChoiceLines(cand.Lines))
				}
				if cand.HasTranslation {
					s.lyricsChoiceMetaText(locales.LyricsChoiceHasTranslation())
				}
				if cand.HasRomanization {
					s.lyricsChoiceMetaText(locales.LyricsChoiceHasRomanization())
				}
			})

			ui.Row().Style(style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
				ui.Text(matchConfidenceText(cand)).Style(style.FontSize(k.captionSize()), style.TextColor(matchVerdictColor(k, cand.Match)))
				if cand.Version != "" {
					s.lyricsChoiceMetaText(locales.LyricsChoiceVersion(versionLabel(cand.Version)))
				}
			})

			if info := matchedRecordingInfo(cand); info != "" {
				ui.Text(info).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted)).Selectable()
			}
		})

		ui.Row().Style(style.Gap(6), style.NoShrink(true), style.Wrap(true), style.Align(style.Center)).Children(func() {
			useLabel := locales.LyricsChoiceUse()
			if picked {
				useLabel = locales.LyricsChoiceUsing()
			}
			use := s.button("lyrics-cand-use-"+count(idx), useLabel, false).
				Label(locales.LyricsChoiceUseLabel(candDisplaySource(cand))).
				Disabled(picked)
			use.OnClick(func() {
				if !picked {
					s.pickLyricsCandidate(t, cand)
				}
			})
			if candHasMatchInfo(cand) {
				if !confirmed {
					confirm := s.button("lyrics-cand-confirm-"+count(idx), locales.LyricsChoiceConfirm(), false).
						Label(locales.LyricsChoiceConfirmLabel(candDisplaySource(cand)))
					confirm.OnClick(func() {
						s.confirmLyricsCandidate(t, cand)
					})
				}
				if !rejected {
					reject := s.button("lyrics-cand-reject-"+count(idx), locales.LyricsChoiceReject(), false).
						Label(locales.LyricsChoiceRejectLabel(candDisplaySource(cand)))
					reject.OnClick(func() {
						s.rejectLyricsCandidate(t, cand, cands, activeLY)
					})
				}
			}
		})
	})
}

func (s *shell) lyricsChoicePill(text string, accent bool) {
	k := &s.lk
	ink, border := k.muted, k.border
	if accent {
		ink, border = k.accent, k.accent
	}
	ui.Text(k.sentence(text)).Style(style.FontSize(k.captionSize()), style.TextColor(ink), style.Padding(1, 6), style.BorderWidth(1), style.BorderColor(border), style.Radius(k.radiusSm), style.NoShrink(true))
}

func (s *shell) lyricsChoiceMetaText(text string) {
	k := &s.lk
	ui.Text(text).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.Padding(1, 5), style.Background(k.surface3), style.Radius(k.radiusSm), style.NoShrink(true))
}

func (s *shell) lyricsTranslationSelect(t media.Track, pref app.LyricsPreference) {
	type trOpt struct {
		code  string
		label string
	}
	opts := []trOpt{{app.TranslationAuto, locales.LyricsChoiceTranslationAuto()}}
	opts = append(opts, trOpt{app.TranslationUnison, "Unison"})
	if s.set.LLM() || pref.TranslationSource == app.TranslationLLM {
		opts = append(opts, trOpt{app.TranslationLLM, locales.LyricsChoiceTranslationLLM()})
	}
	labels := make([]string, len(opts))
	chosen := opts[0].label
	cur := pref.TranslationSource
	if cur == "" {
		cur = app.TranslationAuto
	}
	for i, o := range opts {
		labels[i] = o.label
		if o.code == cur {
			chosen = o.label
		}
	}
	chosenSig := ui.NewSignal(chosen)
	s.pointerKeys(ui.Select(chosenSig, labels)).Style(style.Width(220)).Label(locales.LyricsChoiceTranslation()).OnChange(func() {
		if idx := slices.Index(labels, chosenSig.Peek()); idx >= 0 {
			s.setLyricsTranslationSource(t, opts[idx].code)
		}
	})
}

func candDisplaySource(c lyricssources.Candidate) string {
	if c.Source != "" {
		return c.Source
	}
	return c.Key
}

func candSignature(c lyricssources.Candidate) string {
	return c.Key + "\x00" + c.Source + "\x00" + c.RecordingID + "\x00" + string(c.Timeline) + "\x00" + c.Version
}

func candMatchesPref(c lyricssources.Candidate, pref app.LyricsPreference) bool {
	if pref.SourceKey == "" && pref.SourceName == "" {
		return false
	}
	if pref.SourceKey != "" && c.Key != pref.SourceKey {
		return false
	}
	if pref.SourceName != "" && candDisplaySource(c) != pref.SourceName {
		return false
	}
	if pref.RecordingID != "" && c.RecordingID != "" && c.RecordingID != pref.RecordingID {
		return false
	}
	return true
}

func candMatchesActiveLyrics(c lyricssources.Candidate, ly lyrics.Lyrics) bool {
	if ly.Source == "" {
		return false
	}
	if c.Source != ly.Source && c.Key != ly.Source {
		return false
	}
	if ly.MatchedTitle != "" && c.Lyrics.MatchedTitle != "" && ly.MatchedTitle != c.Lyrics.MatchedTitle {
		return false
	}
	return true
}

func candIsConfirmed(c lyricssources.Candidate, pref app.LyricsPreference) bool {
	return pref.VersionConfirmed && candMatchesPref(c, pref)
}

func candHasMatchInfo(c lyricssources.Candidate) bool {
	return c.Lyrics.Matched() || c.RecordingID != "" || c.Match != lyricssources.VerdictUnknown
}

func timelineLabel(tl lyricssources.Timeline) string {
	switch tl {
	case lyricssources.TimelineWord:
		return locales.LyricsChoiceTimelineWord()
	case lyricssources.TimelineLine:
		return locales.LyricsChoiceTimelineLine()
	case lyricssources.TimelineInstrumental:
		return locales.LyricsChoiceTimelineInstrumental()
	default:
		return locales.LyricsChoiceTimelinePlain()
	}
}

func languageName(code string) string {
	norm := strings.TrimSpace(code)
	if strings.EqualFold(norm, "zh") || strings.EqualFold(norm, "zh-Hans") {
		return locales.LyricsLangChineseSimplified()
	}
	for _, l := range translateLanguages {
		if strings.EqualFold(l.code, norm) {
			return l.name()
		}
	}
	return code
}

func versionLabel(version string) string {
	switch strings.ToLower(strings.TrimSpace(version)) {
	case lyricssources.VersionStudio:
		return locales.LyricsChoiceVersionStudio()
	case lyricssources.VersionLive:
		return locales.LyricsChoiceVersionLive()
	case lyricssources.VersionInstrumental:
		return locales.LyricsChoiceVersionInstrumental()
	case lyricssources.VersionRemix:
		return locales.LyricsChoiceVersionRemix()
	case lyricssources.VersionAcoustic:
		return locales.LyricsChoiceVersionAcoustic()
	case lyricssources.VersionCover:
		return locales.LyricsChoiceVersionCover()
	case lyricssources.VersionDemo:
		return locales.LyricsChoiceVersionDemo()
	case lyricssources.VersionAltered:
		return locales.LyricsChoiceVersionAltered()
	default:
		return version
	}
}

func matchConfidenceText(c lyricssources.Candidate) string {
	pct := int(math.Round(c.Quality * 100))
	switch c.Match {
	case lyricssources.VerdictSame:
		return locales.LyricsChoiceMatchSame(pct)
	case lyricssources.VerdictUncertain:
		return locales.LyricsChoiceMatchUncertain(pct)
	case lyricssources.VerdictDifferent:
		return locales.LyricsChoiceMatchDifferent(pct)
	default:
		return locales.LyricsChoiceMatchUnknown()
	}
}

func matchVerdictColor(k *look, v lyricssources.MatchVerdict) style.Color {
	switch v {
	case lyricssources.VerdictSame:
		return k.text
	case lyricssources.VerdictUncertain, lyricssources.VerdictDifferent:
		return k.danger
	default:
		return k.muted
	}
}

func matchedRecordingInfo(c lyricssources.Candidate) string {
	var parts []string
	if c.Lyrics.MatchedTitle != "" {
		parts = append(parts, c.Lyrics.MatchedTitle)
	}
	if c.Lyrics.MatchedArtist != "" {
		parts = append(parts, c.Lyrics.MatchedArtist)
	}
	line := strings.Join(parts, " — ")
	if c.Lyrics.MatchedDurationMs > 0 {
		dur := clockLength(ms(c.Lyrics.MatchedDurationMs))
		if line != "" {
			line += " · " + dur
		} else {
			line = dur
		}
	}
	return line
}

func (s *shell) isLyricsRejected(trackID string, c lyricssources.Candidate) bool {
	return s.lyricsChoice.rejected[trackID][candSignature(c)]
}

func (s *shell) setLyricsRejected(trackID string, c lyricssources.Candidate, rejected bool) {
	if rejected {
		if s.lyricsChoice.rejected == nil {
			s.lyricsChoice.rejected = map[string]map[string]bool{}
		}
		if s.lyricsChoice.rejected[trackID] == nil {
			s.lyricsChoice.rejected[trackID] = map[string]bool{}
		}
		s.lyricsChoice.rejected[trackID][candSignature(c)] = true
		return
	}
	delete(s.lyricsChoice.rejected[trackID], candSignature(c))
}

func (s *shell) saveLyricsPreference(t media.Track, pref app.LyricsPreference) {
	if err := s.svc.Catalog.SetLyricsPreference(t, pref); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}

func (s *shell) invalidateTrackLyrics(t media.Track) {
	s.forget("lyrics:" + t.ID)
	s.forgetTrackLyricsExtras(t.ID)
	s.lyricsView.page.scrolled = -1
	s.lyricsView.stage.scrolled = -1
	if s.lyricPick.picking(t.ID) {
		s.lyricPick.reset()
	}
}

func (s *shell) forgetTrackLyricsExtras(trackID string) {
	s.forget("lyrics-romaji:" + trackID)
	translation := "lyrics-translation:" + trackID + ":"
	romanized := "lyrics-romanized:" + trackID + ":"
	for k := range s.loads {
		if strings.HasPrefix(k, translation) || strings.HasPrefix(k, romanized) {
			delete(s.loads, k)
		}
	}
}

// Refreshes keep the previous lyrics while waiting. Once the new lyrics
// arrive, discard any text derived from different lines or timings.
func (s *shell) updateTrackLyricsExtras(trackID string, before, after any) {
	old, oldOK := before.(lyrics.Lyrics)
	next, nextOK := after.(lyrics.Lyrics)
	if !oldOK || !nextOK {
		return
	}
	if old.Language != next.Language || !slices.EqualFunc(old.Lines, next.Lines, func(a, b lyrics.Line) bool {
		return a.TimeMs == b.TimeMs && a.Text == b.Text && a.Translation == b.Translation && slices.Equal(a.Words, b.Words)
	}) {
		s.forgetTrackLyricsExtras(trackID)
	}
}

func (s *shell) forgetTrackTranslations(t media.Track) {
	prefix := "lyrics-translation:" + t.ID + ":"
	for k := range s.loads {
		if strings.HasPrefix(k, prefix) {
			delete(s.loads, k)
		}
	}
}

func (s *shell) pickLyricsCandidate(t media.Track, cand lyricssources.Candidate) {
	pref := s.svc.Catalog.LyricsPreference(t)
	same := candMatchesPref(cand, pref)
	pref.SourceKey = cand.Key
	pref.SourceName = candDisplaySource(cand)
	pref.RecordingID = cand.RecordingID
	if !same {
		pref.OffsetMs = 0
		pref.VersionConfirmed = false
		pref.RecordingVersion = ""
	}
	s.setLyricsRejected(t.ID, cand, false)
	s.saveLyricsPreference(t, pref)
	s.invalidateTrackLyrics(t)
}

func (s *shell) confirmLyricsCandidate(t media.Track, cand lyricssources.Candidate) {
	pref := s.svc.Catalog.LyricsPreference(t)
	same := candMatchesPref(cand, pref)
	pref.SourceKey = cand.Key
	pref.SourceName = candDisplaySource(cand)
	pref.RecordingID = cand.RecordingID
	pref.VersionConfirmed = true
	pref.RecordingVersion = cand.Version
	if !same {
		pref.OffsetMs = 0
	}
	s.setLyricsRejected(t.ID, cand, false)
	s.saveLyricsPreference(t, pref)
	s.invalidateTrackLyrics(t)
}

func (s *shell) rejectLyricsCandidate(t media.Track, cand lyricssources.Candidate, cands []lyricssources.Candidate, activeLY *lyrics.Lyrics) {
	s.setLyricsRejected(t.ID, cand, true)
	pref := s.svc.Catalog.LyricsPreference(t)
	isPicked := candMatchesPref(cand, pref)
	isAutoActive := pref.SourceKey == "" && pref.SourceName == "" && activeLY != nil && candMatchesActiveLyrics(cand, *activeLY)
	if !isPicked && !isAutoActive {
		return
	}
	pref.VersionConfirmed = false
	pref.RecordingVersion = ""
	pref.OffsetMs = 0
	var next *lyricssources.Candidate
	for i := range cands {
		if !s.isLyricsRejected(t.ID, cands[i]) && cands[i].AutoEligible() {
			next = &cands[i]
			break
		}
	}
	if next == nil {
		for i := range cands {
			if !s.isLyricsRejected(t.ID, cands[i]) {
				next = &cands[i]
				break
			}
		}
	}
	if next != nil {
		pref.SourceKey = next.Key
		pref.SourceName = candDisplaySource(*next)
		pref.RecordingID = next.RecordingID
		s.saveLyricsPreference(t, pref)
	} else {
		pref.SourceKey = ""
		pref.SourceName = ""
		pref.RecordingID = ""
		if pref.Empty() {
			if err := s.svc.Catalog.ClearLyricsPreference(t); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		} else {
			s.saveLyricsPreference(t, pref)
		}
	}
	s.invalidateTrackLyrics(t)
}

func (s *shell) setLyricsTranslationSource(t media.Track, src string) {
	pref := s.svc.Catalog.LyricsPreference(t)
	pref.TranslationSource = src
	s.saveLyricsPreference(t, pref)
	s.forgetTrackTranslations(t)
}

func (s *shell) resetLyricsChoice(t media.Track, activeLY *lyrics.Lyrics) {
	delete(s.lyricsChoice.rejected, t.ID)
	if activeLY != nil {
		s.svc.Catalog.SetLyricsOffset(t, *activeLY, 0)
	}
	if err := s.svc.Catalog.ClearLyricsPreference(t); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
	s.invalidateTrackLyrics(t)
}
