package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/romaji"
	"github.com/fzn0x/mixmusic/lyrics"
)

// Compare only the two pointer flags that affect the retained chrome.
// Copying lyrics settings here used to allocate on every playback frame.
type uiFrameSnap struct{ active, expanded bool }

func (s *shell) frameSnap() uiFrameSnap {
	return uiFrameSnap{active: s.nowControls.active, expanded: s.nowControls.expanded}
}

// hookFrame installs this window's root frame hook and long-lived wave value.
func (s *shell) hookFrame() {
	c := ui.Current()
	if !s.lyricsView.frameSeeded {
		s.lyricsView.frameSeeded = true
		s.lyricsView.frameSnap = s.frameSnap()
	}
	if s.video.statusSig == nil {
		s.video.statusSig = ui.NewSignal(s.video.status)
	}
	wave := s.waveProgress()
	ui.AfterFrame(func() { s.frameTick() })
	ui.OnCleanup(func() {
		if s.lyricsView.waveByWindow[c] == wave {
			delete(s.lyricsView.waveByWindow, c)
		}
		if cancel := s.lyricsView.ptrCancel[c]; cancel != nil {
			cancel()
			delete(s.lyricsView.ptrCancel, c)
		}
	})
}

func (s *shell) refreshChromeLater() {
	if s.post != nil {
		s.post(func() { s.refreshChrome() })
		return
	}
	s.refreshChrome()
}

func (s *shell) frameTick() {
	s.followDarkModeSchedule()
	s.followArtwork()
	if s.desktopPlaying() && !s.stageOpenSignal().Peek() {
		s.nowControls.active = true
	}
	snap := s.frameSnap()
	stored := &s.lyricsView.frameSnap
	// The playback controls the pointer shows are remade after the pointer
	// rests a moment, so a click that moved it finishes before its button is
	// made again.
	if snap != *stored {
		*stored = snap
		s.refreshChromeLater()
	}
	s.followVideo()
}

// waveProgress returns this window's persistent wave rise animation, making
// it if the frame hook has not run yet (as in isolated component tests).
func (s *shell) waveProgress() *ui.Animated {
	c := ui.Current()
	if s.lyricsView.waveByWindow == nil {
		s.lyricsView.waveByWindow = map[*ui.Context]*ui.Animated{}
	}
	if a := s.lyricsView.waveByWindow[c]; a != nil {
		return a
	}
	a := ui.AnimateTo(func() float32 {
		// The chrome revision follows settings changes made outside signals.
		s.chromeRev.Get()
		on := s.set.WavyProgress
		if s.playback != nil {
			on = on && s.playback.Playing.Get() && !s.playback.Loading.Get() && !s.playback.Buffering.Get()
		} else {
			on = on && s.st.Playing && !s.st.Loading
		}
		if on {
			return 1
		}
		return 0
	}, ui.Animation{Duration: waveEase})
	s.lyricsView.waveByWindow[c] = a
	return a
}

// stageLoadSig describes the loads the full-screen lyrics read for track id,
// so a stage left built sees them finish or ask again, while a setting that
// changes only the motion of the ball leaves it alone.
func (s *shell) stageLoadSig(id string) string {
	if id == "" {
		return ""
	}
	var b strings.Builder
	if l, ok := s.loads["lyrics:"+id].(*loaded[lyrics.Lyrics]); ok && l != nil {
		fmt.Fprintf(&b, "lyrics:%p:%v:%v:%v:%d:%d;", l, l.done, l.err, l.again, l.asks, l.answers)
	}
	if l, ok := s.loads["lyrics-romaji:"+id].(*loaded[romaji.Lines]); ok && l != nil {
		fmt.Fprintf(&b, "romaji:%p:%v:%v:%v:%d:%d:%v;", l, l.done, l.err, l.again, l.asks, l.answers, l.value.Readings)
	}
	prefixes := []string{"lyrics-translation:" + id + ":", "lyrics-romanized:" + id + ":"}
	for _, prefix := range prefixes {
		var keys []string
		for k := range s.loads {
			if strings.HasPrefix(k, prefix) {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		for _, k := range keys {
			switch v := s.loads[k].(type) {
			case *loaded[translated]:
				fmt.Fprintf(&b, "%s:%p:%v:%v:%v:%d:%d;", k, v, v.done, v.err, v.again, v.asks, v.answers)
			case *loaded[romanizedLines]:
				fmt.Fprintf(&b, "%s:%p:%v:%v:%v:%d:%d;", k, v, v.done, v.err, v.again, v.asks, v.answers)
			default:
				fmt.Fprintf(&b, "%s:%p;", k, v)
			}
		}
	}
	return b.String()
}
