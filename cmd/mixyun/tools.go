package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

// toolStatus is what MixMusic knows of yt-dlp and the JavaScript runtime,
// kept until an install changes it.
func (s *shell) toolStatus() *loaded[tools.Status] {
	return fetch(s, "tools", func(ctx context.Context) (tools.Status, error) { return s.svc.System.Tools(ctx), nil })
}

// outdated tells whether yt-dlp is the user's own, and older than the
// latest release.
func outdated(t tools.Tool) bool { return t.Found && !t.Managed && t.Latest != "" }

// installButton installs the latest yt-dlp, and shows how far it came.
func (s *shell) installButton(key, label string) {
	k := &s.lk
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.installing {
		ui.Row().Style(style.Gap(12)).Children(func() {
			v := -1.0
			if s.installTotal > 0 {
				v = float64(s.installDone) / float64(s.installTotal)
			}
			ui.ProgressBar(v).Style(style.Width(200))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.sentence(locales.ToolsInstalling())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		return
	}
	// TODO(mygo 1.0): this handler changes s.installing, s.installDone, s.installTotal, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	s.button(key, label, true).OnClick(func() {
		s.installing, s.installDone, s.installTotal = true, 0, 0
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			st, err := s.a.InstallYTDLP(ctx, func(done, total int64) {
				s.update(func() { s.installDone, s.installTotal = done, total })
			})
			s.update(func() {
				s.installing = false
				s.forget("tools")
				if err != nil {
					s.notes = append(s.notes, noticeOf(errors.New(locales.ToolsInstallFailed(err.Error()))))
					return
				}
				if s.set.YTDLPPath != "" {
					// The yt-dlp the user chose would go on running instead.
					s.set.YTDLPPath = ""
					s.save()
				}
				s.notes = append(s.notes, notice(locales.ToolsReady(st.YTDLP.Version)))
			})
		}()
	})
}

// Home only offers updates for an existing user-managed yt-dlp.
func (s *shell) toolProblems() {
	if onPhone {
		return
	}
	st := s.toolStatus()
	if !st.done {
		return
	}
	y := st.value.YTDLP
	if !outdated(y) || s.set.SkippedYTDLP == y.Latest {
		return
	}
	how := locales.ToolsHowInstalled()
	if y.UpdateCommand != "" {
		how = locales.ToolsHowWithCommand(y.UpdateCommand)
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	s.alert(locales.ToolsOutdatedTitle(), locales.ToolsOutdatedMessage(y.Version, y.Latest, how), func() {
		s.installButton("use-ours", locales.ToolSettingsUseOurs())
		// TODO(mygo 1.0): this handler changes s.set.SkippedYTDLP, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("not-now", locales.ToolsNotNow(), false).OnClick(func() {
			s.set.SkippedYTDLP = y.Latest
			s.save()
		})
	}).Margin(0, 0, 32)
}

func init() { addSettings("storage", 40, (*shell).toolSettings) }

// toolSettings show the tools MixMusic runs, and install yt-dlp. Phones
// have none of them: YouTube's player API alone finds the streams there
// (#887).
func (s *shell) toolSettings() {
	if onPhone {
		return
	}
	k := &s.lk
	s.group(locales.ToolSettingsGroup(), func() {
		st := s.toolStatus()
		if !st.done {
			// The search of the settings finds the tools once known.
			if !s.find.on() {
				s.loading()
			}
			return
		}
		y, js := st.value.YTDLP, st.value.JSRuntime
		desc := locales.ToolSettingsNotFound()
		if y.Found {
			desc = locales.ToolSettingsFound(y.Version, y.Path, yesNo(y.Managed), yesNo(y.Bundled), yesNo(outdated(y)), y.Latest)
		}
		s.row("yt-dlp", desc, func() {
			switch {
			case !y.Found:
				s.installButton("install-ytdlp-settings", locales.ToolSettingsInstall())
			case y.Managed:
				s.installButton("update-ytdlp", locales.ToolSettingsUpdate())
			case outdated(y):
				s.installButton("use-ours-settings", locales.ToolSettingsUseOurs())
			}
		})
		flatpak := s.svc.System.Info().Flatpak
		s.row(locales.ToolSettingsJSRuntime(), jsRuntimeHelp(js, flatpak), func() {
			ids := []string{"", "deno", "node", "bun", "quickjs"}
			labels := []string{locales.ToolSettingsFindOne(), "Deno", "Node.js", "Bun", "QuickJS"}
			chosen := s.set.JSRuntime
			if i := slices.Index(ids, s.set.JSRuntime); i >= 0 {
				chosen = labels[i]
			}
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.selectOf(&chosen, labels).Style(style.Width(160)).Label(locales.ToolSettingsJSRuntime()).Changed() {
				if i := slices.Index(labels, chosen); i >= 0 {
					s.set.JSRuntime = ids[i]
					s.save()
					// The tools stay shown until the answer comes.
					s.refetch("tools")
				}
			}
		}, "Deno Node.js Bun QuickJS")
		s.row(locales.ToolSettingsOwn(), ownYTDLPHelp(flatpak), func() {
			in, _ := s.settingInput("ytdlp-path", s.set.YTDLPPath, func(path string) {
				s.set.YTDLPPath = path
				s.save()
				s.refetch("tools")
			})
			in.Placeholder(locales.ToolSettingsOwnPath()).Width(260).Label(locales.ToolSettingsOwn())
		}, "path to yt-dlp")
		_ = k
	})
}

// yesNo is the word of a flag, for the messages that take one.
func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// jsRuntimeHelp describes yt-dlp's JavaScript runtime, js, or tells how to
// get one. A Flatpak's sandbox has Node.js of its own, and sees no other:
// one chosen in settings brought over from another copy isn't there.
func jsRuntimeHelp(js tools.Tool, flatpak bool) string {
	switch {
	case js.Found:
		return locales.ToolSettingsJSRuntimeFound(js.Name, js.Version)
	case flatpak:
		return locales.ToolSettingsJSRuntimeFlatpak(locales.ToolSettingsFindOne())
	}
	return locales.ToolSettingsJSRuntimeNone()
}

// ownYTDLPHelp describes the setting of a yt-dlp of the user's own, which
// a Flatpak finds only in its own folders.
func ownYTDLPHelp(flatpak bool) string {
	if flatpak {
		return locales.ToolSettingsOwnFlatpak()
	}
	return locales.ToolSettingsOwnHelp()
}

func init() { addSettings("storage", 20, (*shell).cacheSettings) }

// cacheRows are the rows of Settings › Storage › Offline cache that
// register from their features' files, between the covers kept and the
// cache's size.
const cacheRows = "playback › Offline cache"

// cacheSettings show what the offline cache holds, and bound it.
func (s *shell) cacheSettings() {
	k := &s.lk
	s.group(locales.CacheSettingsGroup(), func() {
		// The cache's folder is read for what it holds in every frame the
		// row shows: the search of the settings finds the row by what it
		// always says, without reading it.
		kept := locales.CacheSettingsKept()
		if s.findable(locales.CacheSettingsTracks(), kept) {
			use := s.svc.System.CacheUsage()
			s.row(locales.CacheSettingsTracks(), locales.CacheSettingsTracksLine(use.Tracks, byteSize(use.Bytes)), func() {
				// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("clear-cache", locales.CacheSettingsClear(), false).Label(locales.CacheSettingsClearTracks()).Disabled(use.Tracks == 0).OnClick(func() {
					if err := s.svc.System.ClearCache(); err != nil {
						s.notes = append(s.notes, noticeOf(err))
					} else {
						s.notes = append(s.notes, notice(locales.CacheSettingsCleared()))
					}
				})
			})
		}
		covers := s.svc.System.ArtworkUsage()
		s.row(locales.CacheSettingsCovers(), locales.CacheSettingsCoversLine(covers.Images, byteSize(covers.Bytes)), func() {
			// TODO(mygo 1.0): this handler changes s.clearingCovers, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("clear-covers", locales.CacheSettingsClear(), false).Label(locales.CacheSettingsClearCovers()).Disabled(covers.Images == 0 || s.clearingCovers).OnClick(func() {
				// Thousands of files may go: beside the main thread.
				s.clearingCovers = true
				go func() {
					err := s.svc.System.ClearArtwork()
					s.update(func() {
						s.clearingCovers = false
						if err != nil {
							s.notes = append(s.notes, noticeOf(err))
						} else {
							s.notes = append(s.notes, notice(locales.CacheSettingsCoversCleared()))
						}
					})
				}()
			})
		})
		s.settingsOf(cacheRows)
		// The sizes the web interface offered, and one of the user's own.
		sizes := cacheSizes
		if !slices.Contains(sizes, s.set.CacheSizeMB) {
			sizes = append(slices.Clone(cacheSizes), s.set.CacheSizeMB)
			slices.Sort(sizes)
		}
		labels := make([]string, len(sizes))
		for i, mb := range sizes {
			labels[i] = cacheSizeLabel(mb)
		}
		chosen := cacheSizeLabel(s.set.CacheSizeMB)
		what := locales.CacheSettingsOff()
		if s.set.CacheSizeMB > 0 {
			what = locales.CacheSettingsLimit(chosen)
		}
		s.row(locales.CacheSettingsSize(), what, func() {
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.selectOf(&chosen, labels).Style(style.Width(160)).Label(locales.CacheSettingsSizeLabel()).Changed() {
				if i := slices.Index(labels, chosen); i >= 0 {
					s.set.CacheSizeMB = sizes[i]
					s.save()
				}
			}
		}, "storage disk")
	})
	_ = k
}

// cacheSizes are the sizes the offline cache takes, in MB: 0 turns it off.
var cacheSizes = []int{0, 512, 1024, 4096, 16384}

// cacheSizeLabel names a size of the cache.
func cacheSizeLabel(mb int) string {
	switch {
	case mb == 0:
		return locales.CacheSettingsSizeOff()
	case mb%1024 == 0:
		return locales.CacheSizeGB(mb / 1024)
	}
	return locales.CacheSizeMB(mb)
}
