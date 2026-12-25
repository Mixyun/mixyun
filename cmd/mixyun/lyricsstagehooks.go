package main

// The shell's retained parts keep some state that shared shell fields still
// write directly: the Now Playing controls shown while the pointer rests, the
// Now Playing queue switch, the settings snapshot our views read, and the
// moving covers and video that are swept after each frame. A root-level
// AfterFrame keeps those plain fields in step with the window's coarse chrome
// revision and runs the per-frame maintenance these pieces used to do in the
// immediate view.

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/romaji"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

type uiFrameSnap struct {
	active, over, visible, expanded bool
	nowQueue                        bool
	wavy                            bool
	lyricsStyle                     settings.LyricStyle
	lyricsSize                      float64
	lyricsBall                      bool
	lyricsBallMotion                settings.LyricBallMotion
	lyricsPlain                     bool
	lyricsOffset                    int
	lyricsTranslateTo               string
	lyricsTranslate                 []string
	lyricsRomanize                  map[string]string
	movingCovers                    bool
	musicVideos                     bool
	showSpectrum                    bool
	spectrumPosition                settings.SpectrumPosition
	coverBackdrop                   bool
	zoom                            float64
}

func (s *shell) frameSnap() uiFrameSnap {
	return uiFrameSnap{
		active: s.nowControls.active, over: s.nowControls.over,
		visible: s.nowControls.visible, expanded: s.nowControls.expanded,
		nowQueue: s.nowQueue, wavy: s.set.WavyProgress,
		lyricsStyle: s.set.LyricsStyle, lyricsSize: s.set.LyricsSize,
		lyricsBall: s.set.LyricsBall, lyricsBallMotion: s.set.LyricsBallMotion,
		lyricsPlain: s.set.LyricsPlain, lyricsOffset: s.set.LyricsOffset,
		lyricsTranslateTo: s.set.LyricsTranslateTo,
		lyricsTranslate:   slices.Clone(s.set.LyricsTranslate),
		lyricsRomanize:    maps.Clone(s.set.LyricsRomanize),
		movingCovers:      s.set.MovingCovers, musicVideos: s.set.MusicVideos,
		showSpectrum: s.set.ShowSpectrum, spectrumPosition: s.set.SpectrumPosition,
		coverBackdrop: s.set.CoverBackdrop,
		zoom:          s.set.Zoom,
	}
}

// settingsSame reports whether the settings and look snapshots a and b
// agree, leaving aside the pointer's controls and timer state.
func (a uiFrameSnap) settingsSame(b uiFrameSnap) bool {
	return a.nowQueue == b.nowQueue && a.wavy == b.wavy &&
		a.lyricsStyle == b.lyricsStyle && a.lyricsSize == b.lyricsSize &&
		a.lyricsBall == b.lyricsBall && a.lyricsBallMotion == b.lyricsBallMotion &&
		a.lyricsPlain == b.lyricsPlain && a.lyricsOffset == b.lyricsOffset &&
		a.lyricsTranslateTo == b.lyricsTranslateTo &&
		slices.Equal(a.lyricsTranslate, b.lyricsTranslate) &&
		maps.Equal(a.lyricsRomanize, b.lyricsRomanize) &&
		a.movingCovers == b.movingCovers && a.musicVideos == b.musicVideos &&
		a.showSpectrum == b.showSpectrum && a.spectrumPosition == b.spectrumPosition &&
		a.coverBackdrop == b.coverBackdrop && a.zoom == b.zoom
}

func (a *uiFrameSnap) takeSettings(b uiFrameSnap) {
	a.nowQueue, a.wavy = b.nowQueue, b.wavy
	a.lyricsStyle, a.lyricsSize = b.lyricsStyle, b.lyricsSize
	a.lyricsBall, a.lyricsBallMotion = b.lyricsBall, b.lyricsBallMotion
	a.lyricsPlain, a.lyricsOffset = b.lyricsPlain, b.lyricsOffset
	a.lyricsTranslateTo, a.lyricsTranslate = b.lyricsTranslateTo, b.lyricsTranslate
	a.lyricsRomanize = b.lyricsRomanize
	a.movingCovers, a.musicVideos = b.movingCovers, b.musicVideos
	a.showSpectrum, a.spectrumPosition = b.showSpectrum, b.spectrumPosition
	a.coverBackdrop = b.coverBackdrop
	a.zoom = b.zoom
}

func (a uiFrameSnap) same(b uiFrameSnap) bool {
	return a.nowQueue == b.nowQueue && a.wavy == b.wavy &&
		a.lyricsStyle == b.lyricsStyle && a.lyricsSize == b.lyricsSize &&
		a.lyricsBall == b.lyricsBall && a.lyricsBallMotion == b.lyricsBallMotion &&
		a.lyricsPlain == b.lyricsPlain && a.lyricsOffset == b.lyricsOffset &&
		a.lyricsTranslateTo == b.lyricsTranslateTo &&
		slices.Equal(a.lyricsTranslate, b.lyricsTranslate) &&
		maps.Equal(a.lyricsRomanize, b.lyricsRomanize) &&
		a.movingCovers == b.movingCovers && a.musicVideos == b.musicVideos &&
		a.showSpectrum == b.showSpectrum && a.spectrumPosition == b.spectrumPosition &&
		a.coverBackdrop == b.coverBackdrop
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
	s.art.startFrame()
	s.moving.frameAt = s.moving.clock()
	s.followDarkModeSchedule()
	s.followArtwork()
	s.keepYouTubePlaylists()
	s.keepSpotifyPlaylists()
	s.keepYouTubeSongs()
	if s.desktopPlaying() && !s.stageOpenSignal().Peek() {
		s.nowControls.active = true
	}
	snap := s.frameSnap()
	stored := &s.lyricsView.frameSnap
	// The playback controls the pointer shows are remade after the pointer
	// rests a moment, so a click that moved it finishes before its button is
	// made again.
	activeChanged := snap.active != stored.active
	expandedChanged := snap.expanded != stored.expanded
	stored.active, stored.over, stored.visible, stored.expanded =
		snap.active, snap.over, snap.visible, snap.expanded
	if activeChanged || expandedChanged {
		s.refreshChromeLater()
	}
	s.sweepMovingCovers()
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
