package main

import (
	"context"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The groups of Settings › Playback: the Spotify tracks and the sound
// here, the others in their features' files.

// spotifyPlaysHere tells whether MixMusic plays Spotify itself: on Windows
// and macOS, whose webviews decrypt Spotify's audio.
var spotifyPlaysHere = app.SpotifyPlaysHere()

func init() { addSettings("content", 10, (*shell).spotifyTrackSettings) }

// spotifyTrackSettings choose how Spotify tracks play, and where.
func (s *shell) spotifyTrackSettings() {
	k := &s.lk
	sp := s.accounts().Spotify
	signedIn := sp.SignedIn
	s.group(locales.PlaybackSpotifyTracks(), func() {
		here := locales.PlaybackSpotifyHere()
		if !spotifyPlaysHere {
			here = locales.PlaybackSpotifyNoWebKit()
		}
		modes := []settings.SpotifyPlayback{settings.SpotifyPlaybackHere, settings.SpotifyPlaybackConnect, settings.SpotifyPlaybackMatch}
		choices := []choice{
			{k.words(locales.PlaybackFromSpotify()), here, !spotifyPlaysHere},
			{k.words(locales.PlaybackOnConnect()), locales.PlaybackOnConnectDesc(), false},
			{k.words(locales.PlaybackFromYouTube()), locales.PlaybackFromYouTubeDesc(), false},
		}
		if onPhone {
			modes, choices = modes[1:], choices[1:]
		}
		mode := slices.Index(modes, s.set.SpotifyPlayback)
		modeSig := ui.NewSignal(mode)
		modeAt := func(i int) settings.SpotifyPlayback {
			if i >= 0 && i < len(modes) {
				return modes[i]
			}
			return s.set.SpotifyPlayback
		}
		stop := s.a.Watch(func() {
			s.postUI(func() {
				if i := slices.Index(modes, s.set.SpotifyPlayback); i >= 0 && modeSig.Peek() != i {
					modeSig.Set(i)
				}
			})
		})
		ui.OnCleanup(stop)
		s.settingsChoicesWith(modeSig, "spotify-mode", locales.PlaybackHowSpotifyPlays(), choices, func(i int) {
			if i >= 0 && i < len(modes) {
				s.set.SpotifyPlayback = modes[i]
				s.save()
			}
		})
		if !signedIn {
			s.found("", locales.PlaybackSignInSpotify(), func() {
				ui.RichText(func() {
					ui.Text(locales.PlaybackSignInSpotifyLead())
					s.linkOf(locales.SettingsTabAccounts(), "/settings/accounts")
					ui.Text(locales.PlaybackSignInSpotifyTail())
				}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0))
			})
		}
		ui.Show(func() bool {
			return modeSig.Get() == slices.Index(modes, settings.SpotifyPlaybackHere) && signedIn && spotifyPlaysHere && !sp.Streaming
		}, func() {
			busy := s.signingIn == "spotify"
			label := locales.PlaybackSignInAgain()
			if busy {
				label = locales.PlaybackWaitingBrowser()
			}
			title, again := locales.PlaybackSignInAgainTitle(), locales.PlaybackSignInAgainBody()
			s.found(title, again, func() {
				s.alert(title, again, func() {
					s.button("spotify-again", label, true).Disabled(busy).OnClick(func() {
						s.pushNote(notice(locales.PlaybackFinishSignIn()))
						s.account("spotify", locales.PlaybackSignedInSpotify(), func(ctx context.Context) error {
							_, err := s.svc.Accounts.SpotifyLogin(ctx)
							return err
						})
					})
				}).Style(style.Margin(12, 0))
			})
		})
		ui.Show(func() bool {
			return modeSig.Get() == slices.Index(modes, settings.SpotifyPlaybackConnect) && signedIn
		}, func() {
			s.deviceRow()
		})
		s.helpBlock(spotifyLossless(modeAt(mode)), func() {
			ui.Text(func() string {
				return spotifyLossless(modeAt(modeSig.Get()))
			}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Padding(12, 0), style.MaxWidth(720))
		})
	})
}

// spotifyLossless tells how Spotify's lossless audio plays with the way
// Spotify tracks play, mode: Spotify streams it to its own apps and some
// Connect devices alone, so only On Spotify Connect plays it.
func spotifyLossless(mode settings.SpotifyPlayback) string {
	if mode == settings.SpotifyPlaybackConnect {
		return locales.PlaybackLosslessConnect()
	}
	return locales.PlaybackLosslessOther()
}

// deviceRow chooses the Spotify Connect device that plays Spotify tracks.
func (s *shell) deviceRow() {
	rev := ui.NewSignal(0)
	ui.DynamicOn(rev.Get, func(_ int) {
		s.deviceRowBody(rev)
	})
}

func (s *shell) deviceRowBody(rev *ui.Signal[int]) {
	s.helpRow(locales.PlaybackDevice(), locales.PlaybackDeviceDesc(), func() {
		devices := fetch(s, "devices", s.svc.Player.Devices)
		labels, ids := []string{locales.PlaybackActiveDevice()}, []string{""}
		for _, d := range devices.value {
			labels, ids = append(labels, d.Name), append(ids, d.ID)
		}
		chosen := locales.PlaybackDeviceMissing()
		if i := slices.Index(ids, s.set.SpotifyDevice); i >= 0 {
			chosen = labels[i]
		}
		sig := ui.NewSignal(chosen)
		sel := s.pointerKeys(ui.Select(sig, labels))
		sel.Style(style.Width(220)).Label(locales.PlaybackDevice())
		sel.OnChange(func() {
			if i := slices.Index(labels, sig.Peek()); i >= 0 {
				s.setDevice(ids[i])
			}
		})
		s.iconButton("devices-again", "refresh", locales.PlaybackLookAgain(), false, 16).OnClick(func() {
			s.forget("devices")
			rev.Set(rev.Peek() + 1)
		})
	})
}

// soundRows are the rows of Settings › Playback › Sound, which register
// from their features' files.
const soundRows = "playback › Sound"

func init() { addSettings("playback", 20, (*shell).soundSettings) }

// soundSettings show the rows of the sound.
func (s *shell) soundSettings() {
	s.group(locales.PlaybackSound(), func() { s.settingsOf(soundRows) })
}

func init() { addSettings(soundRows, 10, (*shell).qualityRow) }

// qualityRow chooses between the best audio and smaller streams.
func (s *shell) qualityRow() {
	s.qualitySetting(locales.PlaybackQuality(), locales.PlaybackQualityDesc(), &s.set.Quality)
}

func (s *shell) qualitySetting(title, desc string, quality *settings.Quality) {
	s.plainRow(title, desc, func() {
		saver := 0
		if *quality == settings.QualitySaver {
			saver = 1
		}
		s.settingsSegmented(saver, title, []string{locales.PlaybackQualityBest(), locales.PlaybackQualitySaver()}, func(i int) {
			*quality = settings.QualityBest
			if i == 1 {
				*quality = settings.QualitySaver
			}
			s.save()
		})
	}, "best bitrate")
}

func init() { addSettings(soundRows, 11, (*shell).sourceFallbackRow) }

func (s *shell) sourceFallbackRow() {
	s.row(locales.PlaybackAutoSource(), locales.PlaybackAutoSourceDesc(), func() {
		s.settingsSwitch(&s.set.AutoSourceFallback, locales.PlaybackAutoSource(), s.save)
	})
}

func init() { addSettings(soundRows, 12, (*shell).saverOnMobileRow) }

// saverOnMobileRow, on a phone or a tablet, streams at data saver's
// quality over mobile data (#914), as the user asks: a computer's Quality
// alone says.
func (s *shell) saverOnMobileRow() {
	if !onPhone {
		return
	}
	s.helpRow(locales.PlaybackSaverOnMobile(), locales.PlaybackSaverOnMobileDesc(), func() {
		s.settingsSwitch(&s.set.SaverOnMetered, locales.PlaybackSaverOnMobile(), s.save)
	}, "cellular metered")
}

func init() { addSettings(soundRows, 55, (*shell).autoPauseRow) }

func (s *shell) autoPauseRow() {
	s.row(locales.PlaybackAutoPause(), locales.PlaybackAutoPauseDesc(), func() {
		s.settingsSwitch(&s.set.AutoPause, locales.PlaybackAutoPause(), s.save)
	})
}

func init() { addSettings(soundRows, 60, (*shell).autoplayRow) }

// autoplayRow carries on with a radio as the queue runs out.
func (s *shell) autoplayRow() {
	s.plainRow(locales.PlaybackAutoplay(), locales.PlaybackAutoplayDesc(), func() {
		s.settingsSwitch(&s.set.Autoplay, locales.PlaybackAutoplay(), s.save)
	})
}
