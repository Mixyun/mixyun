package main

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// The groups of Settings › About: this copy of MixMusic and its licenses
// here, the updates in desktop.go.

func init() { addSettings("about", 10, (*shell).mixmusicSettings) }

// mixmusicSettings tell of this copy of MixMusic, and of a newer one.
func (s *shell) mixmusicSettings() {
	k := &s.lk
	info := s.svc.System.Info()
	u := s.svc.System.Updates()
	s.group("Mixyun", func() {
		version := "Mixyun " + info.Version + " · " + info.Platform + " " + info.Arch
		if build, ok := buildName(u.Kind); ok {
			version += " · " + build
		}
		s.row(locales.AboutVersion(), version, func() {})
		s.releaseRow(u)
		// Its links go under it, as they are many.
		about := locales.AboutDescription(info.DataDir)
		s.found("Mixyun", about+" source code, original project, upstream, contribute, report a problem, a bug, open logs folder", func() {
			ui.Column().Style(style.Gap(4), style.Padding(14, 0)).Children(func() {
				ui.Text(about).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Hidden(s.helpHidden)
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
					// Mixyun's, and MixMusic, which it comes from and credits.
					const repo, upstream = "https://github.com/Mixyun/mixyun", "https://github.com/fzn0x/mixmusic"
					s.button("source", locales.AboutSourceCode(), false).OnClick(func() {
						go s.svc.System.OpenExternal(repo)
					})
					s.button("upstream", locales.AboutUpstream(), false).OnClick(func() {
						go s.svc.System.OpenExternal(upstream)
					})
					s.button("contribute", locales.AboutContribute(), false).OnClick(func() {
						go s.svc.System.OpenExternal(repo + "/blob/main/CONTRIBUTING.md")
					})
					s.button("report", locales.AboutReport(), false).OnClick(func() {
						go func() { _ = s.svc.System.OpenExternal(s.svc.System.ReportURL(context.Background())) }()
					})
					if opensFolders() {
						s.button("logs", locales.AboutOpenLogs(), false).OnClick(func() {
							if err := s.svc.System.OpenLogsFolder(); err != nil {
								s.pushNote(noticeOf(err))
							}
						})
					}
				})
			})
		})
	})
}

func init() { addSettings("about", 30, (*shell).licenseSettings) }

// licenseSettings show the licenses of what MixMusic is made of: on a
// phone, under a row that unfolds them, unless the search looks in them.
func (s *shell) licenseSettings() {
	k := &s.lk
	pg := s.find.building
	shown := ui.NewSignal(s.licensesShown)
	open := ui.NewSignal(s.licenseOpen)
	searching := func() bool {
		if pg == nil {
			return false
		}
		return pg.searchingQ(pg.query.Get())
	}
	s.group(locales.AboutLicenses(), func() {
		if onPhone {
			s.row(locales.AboutLicenses(), "", func() {
				label := func() string {
					if shown.Get() {
						return locales.AboutHide()
					}
					return locales.AboutShow()
				}
				s.button("licenses", "", false).Label(func() string { return label() }).OnClick(func() {
					next := !shown.Peek()
					shown.Set(next)
					s.licensesShown = next
				}).Children(func() {
					ui.Text(label()).Style(style.FontSize(k.bodySize()))
				})
			})
		}
		list := ui.Column()
		list.Children(func() {
			for i, n := range append(s.svc.System.Notices(), fontNotices()...) {
				i, n := i, n
				name := noticeName(n)
				s.found(name, "", func() {
					s.row(name, "", func() {
						label := func() string {
							if open.Get() == i {
								return locales.AboutHide()
							}
							return locales.AboutShow()
						}
						s.button("license-"+count(i), "", false).Label(func() string { return label() }).OnClick(func() {
							if open.Peek() == i {
								open.Set(-1)
								s.licenseOpen = -1
							} else {
								open.Set(i)
								s.licenseOpen = i
							}
						}).Children(func() {
							ui.Text(label()).Style(style.FontSize(k.bodySize()))
						})
					})
					ui.Show(func() bool { return open.Get() == i }, func() {
						ui.Text(n.Text).Style(
							style.FontSize(k.captionSize()), style.Font(monospace()),
							style.TextColor(k.muted), style.Padding(8, 0, 8, 0),
						).Selectable()
					})
				})
			}
		})
		if onPhone {
			list.Hidden(func() bool { return !shown.Get() && !searching() })
		}
	})
}

// noticeNames say the names of the notices of internal/app, which are
// English there, in the catalogs.
var noticeNames = map[string]func() string{
	"libopus, which decodes Opus audio":                                                          locales.AboutNoticeOpus,
	"SharpJaad, which decodes AAC audio":                                                         locales.AboutNoticeAac,
	"go-mp3, which decodes the MP3 files on this computer":                                       locales.AboutNoticeMp3,
	"mp3-decoder by Nicholas Fedor, which scans MP3 files for audio analysis":                    locales.AboutNoticeMp3Scan,
	"jfreymuth/vorbis, which decodes the Vorbis files on this computer":                          locales.AboutNoticeVorbis,
	"Chromium's Web Audio, which shapes the sound":                                               locales.AboutNoticeWebAudio,
	"Material Color Utilities, which make the Material themes' colours":                          locales.AboutNoticeMaterialColor,
	"SponsorBlock's data, the parts of videos Mixyun skips":                                      locales.AboutNoticeSponsorBlock,
	"Unihan, whose readings of Chinese characters write Chinese lyrics in pinyin":                locales.AboutNoticeUnihan,
	"pinyin-data and phrase-pinyin-data, the readings of Chinese characters and words in pinyin": locales.AboutNoticePinyin,
	"kagome, which reads the kanji of Japanese lyrics for their romaji":                          locales.AboutNoticeKagome,
	"The IPA dictionary (mecab-ipadic), which romaji downloads the first time it's turned on":    locales.AboutNoticeIpadic,
}

// noticeName is a notice's name in the language shown, or as it's given.
func noticeName(n app.Notice) string {
	if say, ok := noticeNames[n.Name]; ok {
		return say()
	}
	return n.Name
}
