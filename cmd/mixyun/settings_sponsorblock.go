package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/sponsorblock"
	"github.com/fzn0x/mixmusic/locales"
)

// The group of Settings › Playback that skips the parts of videos
// SponsorBlock marks (#548): the switch, the kinds of parts skipped, the
// highlight, the server, and SponsorBlock's credit.

func init() { addSettings("playback", 75, (*shell).skipPartsSettings) }

// partRows are the rows of Settings › Playback › Skip parts of videos,
// which register from their features' files.
const partRows = "playback › Skip parts of videos"

// skipPartsSettings show the rows of skipping parts of videos.
func (s *shell) skipPartsSettings() {
	s.group(locales.SkipPartsGroup(), func() { s.settingsOf(partRows) })
}

func init() { addSettings(partRows, 10, (*shell).skipPartsRow) }

// skipPartsRow turns the skipping on.
func (s *shell) skipPartsRow() {
	s.row(locales.SkipPartsTitle(), locales.SkipPartsAbout(), func() {
		sig := s.settingsFlag("skip-parts", s.set.SkipParts.On)
		el := s.pointerKeys(ui.Switch(sig, "").Label(locales.SkipPartsSwitchLabel()))
		el.OnChange(func() {
			s.set.SkipParts.On = sig.Peek()
			s.save()
		})
	}, "sponsorblock sponsor intro outro segments")
}

// partKindAbout tells what each kind of part holds.
func partKindAbout(kind sponsorblock.Kind) string {
	switch kind {
	case sponsorblock.NonMusic:
		return locales.SkipPartsKindNonMusic()
	case sponsorblock.Sponsor:
		return locales.SkipPartsKindSponsor()
	case sponsorblock.SelfPromo:
		return locales.SkipPartsKindSelfPromo()
	case sponsorblock.Interaction:
		return locales.SkipPartsKindInteraction()
	case sponsorblock.Intro:
		return locales.SkipPartsKindIntro()
	case sponsorblock.Outro:
		return locales.SkipPartsKindOutro()
	case sponsorblock.Preview:
		return locales.SkipPartsKindPreview()
	case sponsorblock.Hook:
		return locales.SkipPartsKindHook()
	case sponsorblock.Filler:
		return locales.SkipPartsKindFiller()
	}
	return ""
}

func init() { addSettings(partRows, 20, (*shell).partKindRows) }

// partKindRows tick the kinds of parts skipped, each in a row of its own,
// while parts are skipped.
func (s *shell) partKindRows() {
	sig := s.settingsFlag("skip-parts", s.set.SkipParts.On)
	ui.Show(sig, func() {
		for _, kind := range sponsorblock.Kinds {
			kind := kind
			on := s.set.SkipParts.Skips(kind)
			description := ""
			if kind == sponsorblock.Filler {
				description = partKindAbout(kind) // Warn about skipping large parts of the video.
			}
			s.row(partKindName(kind), description, func() {
				csig := ui.NewSignal(on)
				box := s.pointerKeys(ui.Checkbox(csig, "").Key("skip-part-" + string(kind))).Label(locales.SkipPartsKindSkip(partKindName(kind)))
				box.OnChange(func() {
					kinds := slices.DeleteFunc(slices.Clone(s.set.SkipParts.Kinds), func(k sponsorblock.Kind) bool { return k == kind })
					if csig.Peek() {
						kinds = append(kinds, kind)
					}
					s.set.SkipParts.Kinds = kinds
					s.save()
				})
			}, "sponsorblock skip part", partKindAbout(kind))
		}
	})
}

func init() { addSettings(partRows, 30, (*shell).highlightRow) }

// highlightRow marks the highlight SponsorBlock tells of a video, while
// parts are skipped.
func (s *shell) highlightRow() {
	sig := s.settingsFlag("skip-parts", s.set.SkipParts.On)
	ui.Show(sig, func() {
		s.helpRow(locales.SkipPartsHighlightTitle(), locales.SkipPartsHighlightAbout(), func() {
			on := s.set.SkipParts.Highlight
			csig := ui.NewSignal(on)
			box := s.pointerKeys(ui.Checkbox(csig, "").Key("part-highlight")).Label(locales.SkipPartsHighlightMark())
			box.OnChange(func() {
				s.set.SkipParts.Highlight = csig.Peek()
				s.save()
			})
		}, "sponsorblock highlight jump")
	})
}

func init() { addSettings(partRows, 40, (*shell).partServerRow) }

// partServerRow names the mirror of SponsorBlock to ask in its place,
// while parts are skipped.
func (s *shell) partServerRow() {
	sig := s.settingsFlag("skip-parts", s.set.SkipParts.On)
	ui.Show(sig, func() {
		s.helpRow(locales.SkipPartsServerTitle(), locales.SkipPartsServerAbout(), func() {
			in, _ := s.settingInput("part-server", s.set.SkipParts.Server, func(address string) {
				server := sponsorblock.Server(address)
				if address != "" && server == "" {
					s.pushNote(notice(locales.SkipPartsServerUse(sponsorblock.ServerURL)))
					return
				}
				s.set.SkipParts.Server = server
				s.save()
			})
			in.Placeholder(sponsorblock.ServerURL).Style(style.Width(260)).Label(locales.SkipPartsServerLabel())
		}, "sponsorblock mirror address")
	})
}

func init() { addSettings(partRows, 50, (*shell).partCredit) }

// partCredit credits SponsorBlock's data, as its license asks.
func (s *shell) partCredit() {
	k := &s.lk
	s.found("", sponsorblock.Credit, func() {
		ui.RichText(func() {
			ui.Text(locales.SkipPartsCreditBefore())
			s.linkOf("CC BY-NC-SA 4.0", "https://creativecommons.org/licenses/by-nc-sa/4.0/")
			ui.Text(locales.SkipPartsCreditBetween())
			s.linkOf("https://sponsor.ajay.app/", "https://sponsor.ajay.app/")
			ui.Text(locales.SkipPartsCreditAfter())
		}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0), style.MaxWidth(720))
	})
}

// partKindName is the kind's name, as the settings and the seek bar show
// it, in the language shown.
func partKindName(kind sponsorblock.Kind) string {
	switch kind {
	case sponsorblock.NonMusic:
		return locales.SkipPartsNameNonMusic()
	case sponsorblock.Sponsor:
		return locales.SkipPartsNameSponsor()
	case sponsorblock.SelfPromo:
		return locales.SkipPartsNameSelfPromo()
	case sponsorblock.Interaction:
		return locales.SkipPartsNameInteraction()
	case sponsorblock.Intro:
		return locales.SkipPartsNameIntro()
	case sponsorblock.Outro:
		return locales.SkipPartsNameOutro()
	case sponsorblock.Preview:
		return locales.SkipPartsNamePreview()
	case sponsorblock.Hook:
		return locales.SkipPartsNameHook()
	case sponsorblock.Filler:
		return locales.SkipPartsNameFiller()
	case sponsorblock.Highlight:
		return locales.SkipPartsNameHighlight()
	}
	return kind.Name()
}
