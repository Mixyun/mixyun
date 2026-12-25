package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// remotePage is the page of the computer id, with MixMusic's remote control
// on: it pairs with it, by the code it shows, then shows what plays there,
// with play, pause, next, previous, seeking, the volume and the tracks
// after it.
func (s *shell) remotePage(id string) {
	// TODO(mygo 1.0): cross-file blocker: remote control's view and its
	// state come from internal/app's OnRemote updates; their signals are
	// needed to follow pairing, connection and playback changes here.
	k := &s.lk
	rc := s.a.Remote()
	v := rc.View(id)
	name := v.Computer.Name
	s.pageScroll(func() {
		s.pageHeader(name, nil, nil)
		ui.Column().Style(style.MaxWidth(720), style.Gap(16)).Children(func() {
			say := func(text string) {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(text).Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if v.Problem != "" {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(v.Problem).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
			}
			switch v.Step {
			case app.RemoteAway:
				say(locales.RemotePageAway(name))
			case app.RemoteUnpaired:
				say(locales.RemotePageAskPair(name))
				s.button("remote-pair", locales.RemotePagePair(), true).OnClick(func() {
					rc.Pair(id)
				})
			case app.RemotePairing:
				say(locales.RemotePageAsking(name))
				s.remoteCancel(id)
			case app.RemoteCodeAsked:
				s.remoteCodeEntry(id, name)
			case app.RemoteChecking:
				say(locales.RemotePageChecking(name))
			case app.RemoteConnecting:
				say(locales.RemotePageConnecting(name))
			case app.RemoteConnected:
				if !v.HasState {
					say(locales.RemotePageConnecting(name))
					return
				}
				s.remotePlayer(id, v)
			}
		})
	})
}

// remoteCancel is the button that ends a pairing under way.
func (s *shell) remoteCancel(id string) {
	s.button("remote-cancel", locales.ShortcutsCancel(), false).OnClick(func() {
		s.a.Remote().CancelPairing(id)
		s.remote.code = ""
		if s.remote.codeSig != nil {
			s.remote.codeSig.Set("")
		}
	})
}

// remoteCodeEntry asks for the code the computer named name shows.
func (s *shell) remoteCodeEntry(id, name string) {
	k := &s.lk
	ui.Text(locales.RemotePageTypeCode(name)).Style(style.FontSize(k.bodySize()))
	v := &s.remote
	if v.codeSig == nil {
		v.codeSig = ui.NewSignal(v.code)
	}
	code := v.codeSig
	submit := func() {
		value := code.Peek()
		if _, ok := remote.CodeValue(value); !ok {
			return
		}
		s.a.Remote().EnterCode(id, value)
		v.code = ""
		code.Set("")
	}
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		keyboard(ui.TextInput(code), fieldDigits).OnSubmit(submit).Key("remote-code").Style(style.Width(160)).Label(locales.RemotePageCode()).Placeholder("000 000").AutoFocus()
		s.button("remote-code-pair", locales.RemotePagePair(), true).Disabled(func() bool {
			_, ok := remote.CodeValue(code.Get())
			return !ok
		}).OnClick(submit)
		s.remoteCancel(id)
	})
}

// remotePlayer shows what plays on the computer id, as v's state tells,
// with its controls: the cover, the title and the artists, where the track
// is, which moves on as it plays, the transport, the volume, what plays
// here, to move there (remotehandover.go), and the tracks after it
// (remotequeue.go).
func (s *shell) remotePlayer(id string, v app.RemoteView) {
	k := &s.lk
	st := v.State
	if st.Track == nil {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RemotePageNothing(v.Computer.Name)).Style(style.FontSize(k.bodySize()))
	} else {
		t := *st.Track
		ui.Row().Style(style.Gap(20), style.Align(style.Center)).Children(func() {
			var art []media.Image
			if t.Artwork != "" {
				art = []media.Image{{URL: t.Artwork}}
			}
			s.cover("remote-cover", art, 120, false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
				line := strings.Join(t.Artists, ", ")
				if t.Album != "" {
					line += " · " + t.Album
				}
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
		})
	}
	s.remoteProgress(id, v)
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		has := st.Track != nil
		s.roundButton("remote-previous", "previous", locales.PlayerPrevious(), false, !has).OnClick(func() {
			s.remoteDo(id, remote.Command{Op: remote.OpPrevious})
		})
		name, label, op := "play", locales.PlayerPlay(), remote.OpPlay
		if st.Playing {
			name, label, op = "pause", locales.PlayerPause(), remote.OpPause
		}
		s.roundButton("remote-toggle", name, label, true, !has || st.Loading).OnClick(func() {
			s.remoteDo(id, remote.Command{Op: op})
		})
		s.roundButton("remote-next", "next", locales.PlayerNext(), false, !has).OnClick(func() {
			s.remoteDo(id, remote.Command{Op: remote.OpNext})
		})
		ui.Box().Style(style.Width(24))
		s.remoteVolume(id, st)
	})
	s.remoteHandOver(id, v)
	s.remoteQueue(id, v)
	s.remoteOlder(v)
}

// remoteHold is how long the page shows a seek or a volume the user set,
// before the state of the other computer, which tells it a moment after.
const remoteHold = 1500 * time.Millisecond

// remotePosition is where the track that plays there is now, as the state
// that came at at tells, moving on while it plays.
func remotePosition(st remote.State, at, now time.Time) time.Duration {
	pos := time.Duration(st.PositionMs) * time.Millisecond
	if st.Playing && !st.Loading && !at.IsZero() && now.After(at) {
		pos += now.Sub(at)
	}
	if d := time.Duration(st.DurationMs) * time.Millisecond; d > 0 && pos > d {
		pos = d
	}
	return pos
}

// remoteProgress shows where the track that plays there is, and seeks once
// the user lets go; it moves on each second while the track plays.
func (s *shell) remoteProgress(id string, v app.RemoteView) {
	c := ui.Current()
	k := &s.lk
	st := v.State
	r := &s.remote
	now := c.Now()
	dur := time.Duration(st.DurationMs) * time.Millisecond
	initial := r.seekTo
	// A seek shows where it went until the state of it comes.
	if !r.seeking && now.Sub(r.seekAt) > remoteHold {
		initial = remotePosition(st, v.At, now).Seconds()
	}
	if initial < 0 {
		initial = 0
	}
	r.seekTo = initial
	seekSig := ui.NewSignal(initial)
	r.seekSig = seekSig
	seeking := ui.NewSignal(r.seeking)
	var cancel func()
	var schedule func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	schedule = func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if !st.Playing || r.seeking {
			return
		}
		delay := time.Second - time.Duration(seekSig.Peek()*float64(time.Second))%time.Second
		cancel = c.After(delay, func() {
			cancel = nil
			if r.seeking {
				return
			}
			at := c.Now()
			if at.Sub(r.seekAt) > remoteHold {
				pos := remotePosition(st, v.At, at).Seconds()
				r.seekTo = pos
				seekSig.Set(pos)
			}
			schedule()
		})
	}
	schedule()
	send := func() {
		if st.Track == nil || st.Live || dur <= 0 {
			return
		}
		pos := seekSig.Peek()
		r.seekTo = pos
		r.seekAt = c.Now()
		s.remoteDo(id, remote.Command{Op: remote.OpSeek, PositionMs: int64(pos * 1000)})
	}
	ui.Row().Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
		ui.Text(func() string {
			return clock(time.Duration(seekSig.Get() * float64(time.Second)))
		}).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(44), style.TextAlign(style.End))
		label := locales.PlayerSeek()
		if st.Live {
			label = locales.PlayerNoSeeking()
		}
		ui.Slider(seekSig, 0, max(dur.Seconds(), 1)).Key("remote-seek").Style(style.Grow(1), style.MinWidth(0)).KeepFocus().
			Label(label).Disabled(st.Track == nil || st.Live || dur <= 0).
			OnChange(func() {
				r.seekTo = seekSig.Peek()
				if !seeking.Peek() {
					send()
				}
			}).
			OnPress(func(down bool) {
				r.seeking = down
				seeking.Set(down)
				if down {
					if cancel != nil {
						cancel()
						cancel = nil
					}
					return
				}
				send()
				schedule()
			})
		ui.Text(clockLength(dur)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(44))
	})
}

// remoteVolume shows the volume there, and sets it.
func (s *shell) remoteVolume(id string, st remote.State) {
	c := ui.Current()
	r := &s.remote
	initial := r.volume
	// The volume the user sets shows until the state of it comes.
	if now := c.Now(); now.Sub(r.volumeAt) > remoteHold {
		initial = st.Volume
		if st.Muted {
			initial = 0
		}
	}
	r.volume = initial
	volumeSig := ui.NewSignal(initial)
	r.volumeSig = volumeSig
	var cancelHold func()
	ui.OnCleanup(func() {
		if cancelHold != nil {
			cancelHold()
		}
	})
	ui.Row().Style(style.Gap(4), style.Width(180), style.Align(style.Center)).Children(func() {
		name := "volume"
		if st.Muted || st.Volume == 0 {
			name = "volumeMute"
		}
		ui.Icon(icon(name)).Style(style.FontSize(18), style.TextColor(s.lk.muted))
		ui.Slider(volumeSig, 0, 1).Key("remote-volume").Style(style.Grow(1), style.MinWidth(0)).KeepFocus().Label(locales.PlayerVolume()).OnChange(func() {
			value := volumeSig.Peek()
			r.volume = value
			s.remoteDo(id, remote.Command{Op: remote.OpVolume, Volume: value})
			r.volumeAt = c.Now()
			if cancelHold != nil {
				cancelHold()
			}
			cancelHold = c.After(remoteHold, func() {
				cancelHold = nil
				next := st.Volume
				if st.Muted {
					next = 0
				}
				r.volume = next
				volumeSig.Set(next)
			})
		})
	})
}
