package main

import (
	"encoding/json"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The main window comes back to the page it showed, scrolled as far, after
// the system ended MixMusic in the background (#886): a phone ends apps
// there without a word, and its user comes back to them as they left
// them. MyGo asks what to keep as the app goes to the background
// (App.OnSaveState), and gives it back at the next start
// (App.RestoredState), unless the user meant to leave. Desktops never ask.

// place is where the main window was: the router's location, with its
// query, and how far the page scrolled.
type place struct {
	Location string  `json:"location"`
	Y        float32 `json:"y,omitempty"`
}

// placeWait is how long a page that comes back has to load as far as it
// scrolled: until then it shows from its top, and after, it goes as far
// as it can.
const placeWait = 10 * time.Second

// saveState and restoredState are MyGo's, which tests replace.
var (
	saveState     = func(fn func() []byte) { mygo.App.OnSaveState(fn) }
	restoredState = func() []byte { return mygo.App.RestoredState() }
)

// keepPlace has the main window keep its place as MixMusic goes to the
// background, and come back to the place kept, if the system ended it
// there.
func (s *shell) keepPlace() {
	saveState(s.place)
	if data := restoredState(); data != nil {
		s.comeBack(data)
	}
}

// place is where the main window is, as JSON. MyGo asks on the main
// thread, which builds the window.
func (s *shell) place() []byte {
	data, err := json.Marshal(place{Location: s.router.Location(), Y: s.pageY()})
	if err != nil {
		return nil
	}
	return data
}

// backTo is the scroll of the page that comes back, until it applies.
type backTo struct {
	place
	until time.Time
}

// comeBack shows the page of data, a place kept, and has it scroll as far
// once it loaded as far (scrollBack).
func (s *shell) comeBack(data []byte) {
	var p place
	if json.Unmarshal(data, &p) != nil || p.Location == "" {
		return
	}
	if p.Location != s.router.Location() {
		s.router.Replace(p.Location)
	}
	if p.Y > 0 {
		s.back = &backTo{place: p}
	}
}

// scrollBack scrolls the page shown, which sc keeps, as far as it was
// before the system ended MixMusic, once the page is that tall: not once
// another page shows, nor once the user scrolled it. After placeWait, it
// goes as far as it can. The scroll state's MaxY is reactive, so the page
// loads and grows without polling or asking for frames.
func (s *shell) scrollBack(sc *ui.ScrollState) {
	c := ui.Current()
	b := s.back
	if b == nil {
		return
	}
	if b.until.IsZero() {
		b.until = c.Now().Add(placeWait)
	}
	apply := func() bool {
		if s.back != b {
			return true
		}
		if s.router.Location() != b.Location || sc.Y() > 0 {
			s.back = nil
			return true
		}
		if sc.MaxY() >= b.Y {
			s.back = nil
			sc.ScrollTo(0, b.Y)
			return true
		}
		if !c.Now().Before(b.until) {
			s.back = nil
			sc.ScrollTo(0, sc.MaxY())
			return true
		}
		return false
	}
	if apply() {
		return
	}
	ui.Watch(func() [2]float32 { return [2]float32{sc.Y(), sc.MaxY()} }, func(pos, _ [2]float32) {
		if apply() || pos[1] >= b.Y {
			if s.back == b {
				s.back = nil
				sc.ScrollTo(0, b.Y)
			}
		}
	})
	c.After(max(b.until.Sub(c.Now()), 0), func() {
		if s.back == b && s.router.Location() == b.Location {
			s.back = nil
			sc.ScrollTo(0, sc.MaxY())
		}
	})
}
