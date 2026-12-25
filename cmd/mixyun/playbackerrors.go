package main

import (
	"os"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// The details of the tracks that couldn't play (#351): the toast that
// tells of one has Details, which shows them in a dialog, with Copy, and
// Settings › About lists the last few, until MixMusic closes. The text of
// the details is failurereport.go's.

// failureView is the dialog of a failure's details: whether it shows, and
// the failure's ID, as the player keeps it.
type failureView struct {
	open bool
	id   int
}

// failureToastTime is how long the toast of a failure shows, for its
// Details to be reached: as long as MyGo shows a toast with an action.
const failureToastTime = 8 * time.Second

// failureToast tells of a track that couldn't play, as the player's
// notice n does, with Details, which Tab reaches.
func (s *shell) failureToast(n player.Notice) {
	c := ui.Current()
	id := n.Failure
	c.AddToast(ui.Toast{ID: n.Message, Title: n.Message, Type: "error", Timeout: failureToastTime,
		Action: "details", OnAction: func() { s.showFailure(id) }})
}

// showFailure shows the details of the failure id.
func (s *shell) showFailure(id int) { s.failure = failureView{open: true, id: id} }

// failureDialog shows the details of the failure the window shows, over
// it, with Copy, which has the focus as it opens.
func (s *shell) failureDialog() {
	if !s.failure.open {
		return
	}
	f, ok := s.p.FailureOf(s.failure.id)
	if !ok {
		s.failure.open = false
		return
	}
	s.dialog(&s.failure.open, dialogOptions{key: "failure", title: locales.FailureTitle(), width: 560}, func() {
		s.failureDetails(f).AutoFocus()
	}, func() {
		// TODO(mygo 1.0): this handler changes s.failure.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("failure-close", locales.FailureClose(), false).OnClick(func() {
			s.failure.open = false
		})
	})
}

// failureDetails shows the details of a track that couldn't play: the
// track, where it comes from and when it failed, what was tried, in turn,
// and why each try failed, and Copy, which puts them on the clipboard as
// text for an issue, and which it returns. It shows them wherever it's
// built, as in the dialog of the toast's Details.
func (s *shell) failureDetails(f player.Failure) ui.Element {
	c := ui.Current()
	k := &s.lk
	pr := s.privacy()
	var copied ui.Element
	ui.Column().Key("failure-view-"+strconv.Itoa(f.ID)).Style(style.Gap(16), style.MaxWidth(720)).Children(func() {
		ui.Column().Style(style.Gap(4)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(pr.clean(failureTrack(f.Track))).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))).Selectable()
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.FailureFromWhen(sentenceStart(failureFrom(f.Track, pr)), failureWhen(f.At, c.Now()))).
				Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Selectable()
			if r := f.Recording; r.ID != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.FailurePlayedAs(pr.clean(failureTrack(r)), failureFrom(r, pr))).
					Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Selectable()
			}
		})
		ui.Column().Style(style.Gap(6)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.FailureTried()).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())))
			for i, st := range f.Steps {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.FailureStepNumbered(i+1, failureStep(st, pr))).Style(style.FontSize(k.smallSize())).Selectable()
			}
			if f.Stopped {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.FailureStopped()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
		})
		copied = s.button("failure-copy-"+strconv.Itoa(f.ID), locales.OverlayCopy(), false).Label(locales.FailureCopyLabel())
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		copied.OnClick(func() {
			copyText(failureReport(f, s.svc.System.Info(), pr))
			s.notes = append(s.notes, notice(locales.FailureCopied()))
		})
	})
	return copied
}

// privacy is what the details of failures leave out: the names of the
// accounts the user signed in to, and their home folder.
func (s *shell) privacy() privacy {
	home, _ := os.UserHomeDir()
	return privacyOf(s.accounts(), home)
}

func init() { addSettings("about", 25, (*shell).playbackErrorSettings) }

// playbackErrorSettings list the tracks that couldn't play since MixMusic
// started, the latest first, each with its details: Settings › About ›
// Recent playback errors.
func (s *shell) playbackErrorSettings() {
	c := ui.Current()
	failures := s.p.Failures()
	s.group(locales.PlaybackErrorsGroup(), func() {
		if len(failures) == 0 {
			s.hint(locales.PlaybackErrorsNone())
			return
		}
		pr := s.privacy()
		for _, f := range failures {
			title := pr.clean(failureTrack(f.Track))
			line := failureWhen(f.At, c.Now())
			if n := len(f.Steps); n > 0 {
				line += " · " + pr.clean(f.Steps[n-1].Why)
			}
			s.row(title, line, func() {
				s.button("failure-details-"+strconv.Itoa(f.ID), locales.PlaybackErrorsDetails(), false).Label(locales.PlaybackErrorsDetailsOf(title)).OnClick(func() {
					s.showFailure(f.ID)
				})
			}, "playback errors failed couldn't play details copy report")
		}
	})
}
