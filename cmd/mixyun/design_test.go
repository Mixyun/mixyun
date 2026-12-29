package main

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// themed is a shell in the built-in theme id and the layout design given,
// playing, and its window.
func themed(t *testing.T, id string, layout settings.Layout) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.FollowSystem, st.Theme, st.Layout, st.Panel = false, id, layout, "none"
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.panel = ""
	s.refreshChrome()
	// Tall enough for the shelves under the home's tiles.
	tt := testerOf(t, s, 1280, 1400)
	s.p.PlayTracks(testTracks, 1)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt.Frame()
	return s, tt
}

// at is the colour of img at (x, y), in DIPs of a window of scale 1.
func at(img *image.RGBA, x, y int) style.Color {
	c := img.RGBAAt(x, y)
	return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// TestLayoutDesignsLayOut checks that each layout design lays the window
// out as it says, and Tiles as before, in themes of their own: the rows'
// height, the covers' size, the player bar docked or floating, and the
// pages' titles and pivots.
func TestLayoutDesignsLayOut(t *testing.T) {
	for _, c := range []struct {
		layout              settings.Layout
		theme, title, pivot string
		row, tile           float32
		floating            bool
	}{
		{settings.LayoutTiles, "mix", "home", "everything", 52, 172, false},
		{settings.LayoutExpressive, "material", "Home", "Everything", 64, 176 + 2*12, true},
		{settings.LayoutCrate, "walnut", "Home", "Everything", 48, 196 + 2*9, false},
		{settings.LayoutBlend, "mix", "Home", "Everything", 56, 188 + 2*10.5, true},
		{settings.LayoutCrate, "sakura", "Home", "Everything", 48, 196 + 2*9, false},
	} {
		t.Run(string(c.layout)+"-"+c.theme, func(t *testing.T) {
			s, tt := themed(t, c.theme, c.layout)
			s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(1, 4)}
			show(s, tt, "/")
			if !tt.HasText(c.title) || !tt.HasText(c.pivot) {
				t.Errorf("the home page doesn't say %q and %q: %q", c.title, c.pivot, tt.Texts())
			}
			// Home fits a whole row to the pane. Explore keeps the design's native cover size.
			if r, ok := tt.Find("Album 0"); !ok || r.W < 144 || r.W > c.tile {
				t.Errorf("Home tile width %v outside [144, %v]", r.W, c.tile)
			}
			s.loads["explore"] = &loaded[[]media.Shelf]{done: true, value: shelves(1, 4)}
			show(s, tt, "/explore")
			if r, ok := tt.Find("Album 0"); !ok || r.W != c.tile {
				t.Errorf("a cover's tile is %v wide, want %v", r.W, c.tile)
			}
			// Check the actual bottom edge. Artwork, shadows and the blurred
			// list can all change the color of individual pixels in the bar.
			bar := s.move.bar.Bounds()
			bottom := float32(tt.Image().Bounds().Dy())
			if c.floating {
				bottom -= floatMargin
			}
			if bar.H != s.lk.player || bar.Y+bar.H != bottom {
				t.Errorf("bar at %v, want height %v ending at %v", bar, s.lk.player, bottom)
			}
			// The song liked last comes first.
			for _, tr := range testTracks[2:5] {
				if err := s.svc.Collection.SetLiked(t.Context(), tr, true); err != nil {
					t.Fatal(err)
				}
			}
			show(s, tt, "/library/liked")
			a, okA := tt.Find(testTracks[4].Title)
			b, okB := tt.Find(testTracks[3].Title)
			if !okA || !okB || b.Y-a.Y != c.row {
				t.Errorf("rows %v apart, want %v", b.Y-a.Y, c.row)
			}
		})
	}
}

func TestPlayerBarAlignment(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutBlend)
	for _, width := range []int{1536, 1280, 1180, 1067, 960, 900, 800, 720, 600} {
		tt.Resize(float32(width), 800)
		show(s, tt, "/")
		left, right := s.railWidth()+s.lk.gutter, float32(width)-s.lk.gutter
		if width == 600 && tt.HasText("Expand the sidebar") {
			t.Error("sidebar offered to expand over the playback controls")
		}
		end := left
		for _, label := range []string{"Open now playing", "Shuffle", "Pause", "Repeat: off", "Seek", "Queue", "Mute", "Volume", "Open the floating window"} {
			if label == "Seek" || label == "Queue" && right-left < stackedPlayerWidth {
				end = left
			}
			r, ok := tt.Find(label)
			if !ok || r.W <= 0 || r.X < end-1 || r.X+r.W > right+1 {
				t.Errorf("%d: %s at %+v, want between %v and %v", width, label, r, end, right)
			}
			if label == "Pause" && right-left >= 900 {
				if d := r.X + r.W/2 - (left+right)/2; d < -1 || d > 1 {
					t.Errorf("%d: pause off center by %v", width, d)
				}
			}
			end = r.X + r.W
		}
	}
}

func TestShortRailKeepsMixes(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutBlend)
	tt.Resize(1280, 540)
	show(s, tt, "/settings/general")
	entry, ok := tt.Find("Settings")
	liked, found := tt.Find("Liked songs")
	if !ok || !found || entry.H == 0 || liked.H == 0 || entry.X >= s.railWidth() || entry.Y < 540-s.lk.barRoom() || liked.Y+liked.H > 540-s.lk.barRoom() {
		t.Fatalf("short sidebar: settings %v, liked songs %v", entry, liked)
	}
	click(t, s, tt, "Liked songs")
	if s.router.Path() != "/library/liked" {
		t.Fatalf("liked songs opened %q", s.router.Path())
	}
}

// TestHomeTilesLayOut checks that the user's own tiles on Home follow the
// layout design: flat fields of the tile colours in Tiles, and cards on
// the surface, as the covers', in the others.
func TestHomeTilesLayOut(t *testing.T) {
	for _, layout := range settings.Layouts {
		t.Run(string(layout), func(t *testing.T) {
			s, tt := themed(t, "mix", layout)
			show(s, tt, "/")
			r, ok := tt.Find("0 tracks")
			if !ok {
				t.Fatalf("no tile of liked songs: %q", tt.Texts())
			}
			// Left of the caption, in the tile's padding.
			fill := s.lk.surface
			if layout == settings.LayoutTiles {
				fill = s.lk.tile(1)
			}
			want := col(over(nrgba(fill), nrgba(s.lk.bg)))
			if got := at(tt.Image(), int(r.X)-6, int(r.Y+r.H/2)); got != want {
				t.Errorf("the tile of liked songs is %v, want %v", got, want)
			}
		})
	}
}

// indicatorWidth is how wide the indicator of the rail's entry of label
// shows, on a line across the entry over its icon and label.
func indicatorWidth(t *testing.T, s *shell, tt *ui.Tester, label string) int {
	t.Helper()
	entry, ok := tt.AccessByRole(ui.RoleButton, label)
	r := entry.Bounds
	if !ok || r.X > s.railWidth() {
		t.Fatalf("no %q in the rail: %v, %q", label, r, tt.Texts())
	}
	img := tt.Image()
	y, n := int(r.Y+6), 0
	for x := range int(s.railWidth()) {
		if at(img, x, y) != s.lk.bg {
			n++
		}
	}
	return n
}

// TestExpressiveIndicator checks that Expressive's rail shows the current
// page on an indicator that grows from the middle on a spring, at once
// while the computer asks for less motion, and that the window settles
// once it has grown.
func TestExpressiveIndicator(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprint("reduce motion ", reduce), func(t *testing.T) {
			s, tt := themed(t, "material", settings.LayoutExpressive)
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
			show(s, tt, "/")
			tt.Advance(time.Second)
			full := indicatorWidth(t, s, tt, "Home")
			if full < 100 {
				t.Fatalf("the current page's indicator is %d wide", full)
			}
			click(t, s, tt, "Stats")
			tt.Advance(40 * time.Millisecond)
			grown := indicatorWidth(t, s, tt, "Stats")
			switch {
			case reduce && grown != full:
				t.Errorf("with less motion, the indicator is %d wide at once, want %d", grown, full)
			case !reduce && (grown == 0 || grown >= full):
				t.Errorf("40 ms in, the indicator is %d wide, of %d", grown, full)
			}
			tt.Advance(2 * time.Second)
			if got := indicatorWidth(t, s, tt, "Stats"); got != full {
				t.Errorf("once grown, the indicator is %d wide, want %d", got, full)
			}
			if indicatorWidth(t, s, tt, "Home") != 0 {
				t.Error("the page left keeps its indicator")
			}
			settled(t, tt)
		})
	}
}

// TestSpringsSettle presses, hovers and leaves the controls of the layout
// designs that move on springs, in light and dark themes: once still, the
// window asks for no more frames.
func TestSpringsSettle(t *testing.T) {
	for _, c := range []struct {
		layout settings.Layout
		theme  string
	}{
		{settings.LayoutExpressive, "material"}, {settings.LayoutExpressive, "material-dark"},
		{settings.LayoutCrate, "walnut"}, {settings.LayoutCrate, "walnut-light"},
		{settings.LayoutBlend, "mix"}, {settings.LayoutBlend, "daylight"},
	} {
		t.Run(string(c.layout)+"-"+c.theme, func(t *testing.T) {
			s, tt := themed(t, c.theme, c.layout)
			s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(1, 4)}
			show(s, tt, "/")
			r, ok := tt.Find("Album 1")
			if !ok {
				t.Fatalf("no tile: %q", tt.Texts())
			}
			tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/3})
			tt.Advance(50 * time.Millisecond)
			if !tt.HasText("Album 1") {
				t.Fatal("the tile went")
			}
			tt.MoveTo(ui.Point{X: 5, Y: 5})
			// Each press waits for the player to do it, on its own
			// goroutine: on a busy runner, a track still loading showed no
			// Pause, and one that came after the window was still asked for
			// a frame. Pause waits for the track to have loaded, as a track
			// loading plays on.
			press := func(label string, done func(player.State) bool) {
				t.Helper()
				click(t, s, tt, label)
				s.settle(t, done)
				tt.Frame()
			}
			at := s.p.State().Index
			press("Next", func(st player.State) bool { return st.Index == at+1 && st.Playing && !st.Loading })
			press("Previous", func(st player.State) bool { return st.Index == at && st.Playing && !st.Loading })
			press("Pause", func(st player.State) bool { return !st.Playing })
			tt.Advance(3 * time.Second)
			settled(t, tt)
		})
	}
}

// TestFloatingPanelRoom checks that the main pane's width, which the
// pages' titles and shelves fit, leaves room for the margin of a floating
// side panel.
func TestFloatingPanelRoom(t *testing.T) {
	for _, c := range []struct {
		layout settings.Layout
		margin float32
	}{{settings.LayoutTiles, 0}, {settings.LayoutCrate, 0}, {settings.LayoutExpressive, floatMargin}, {settings.LayoutBlend, floatMargin}} {
		s, tt := themed(t, "mix", c.layout)
		s.panel = "queue"
		s.refreshChrome()
		var got, want float32
		tt = ui.NewTester(func() {
			s.view()
			got = s.paneWidth()
			want = 1280 - s.railWidth() - s.panelWidth() - c.margin
		}, 1280, 820)
		tt.Frame()
		if got != want {
			t.Errorf("%s: the pane is %v wide, want %v", c.layout, got, want)
		}
	}
}

// TestRailLayout checks navigation and mixes at different window heights
// and keeps the now playing shortcut in the player bar alone.
func TestRailLayout(t *testing.T) {
	for _, layout := range settings.Layouts {
		t.Run(string(layout), func(t *testing.T) {
			s, _ := themed(t, "mix", layout)
			for i := range 20 {
				if _, err := s.svc.Collection.CreatePlaylist(fmt.Sprint("Mix ", i), "", nil); err != nil {
					t.Fatal(err)
				}
			}
			tt := testerOf(t, s, 1536, 910)
			natural := s.lk.entryHeight()
			for _, folded := range []bool{false, true} {
				st := s.svc.Preferences.Get()
				st.SidebarCollapsed = folded
				if _, err := s.svc.Preferences.Set(st); err != nil {
					t.Fatal(err)
				}
				s.refresh()
				for _, bar := range []ui.TitleBar{{}, macTitleBar} {
					tt.SetTitleBar(bar)
					for _, size := range [][2]int{{1536, 910}, {1280, 812}, {1280, 787}, {1280, 772}, {1280, 757}, {1280, 720}, {1280, 700}, {1280, 650}} {
						w, h := size[0], size[1]
						tt.Resize(float32(w), float32(h))
						show(s, tt, "/")
						what := fmt.Sprintf("%dx%d, folded %v, macOS %v", w, h, folded, bar.Left > 0)
						top := float32(h) - s.lk.barRoom()
						if r, ok := tt.Find("Open now playing"); !ok || r.H == 0 || r.Y < top {
							t.Errorf("%s: expected now playing in the player bar below %v, got %+v", what, top, r)
						}
						search, found := tt.Find("Search")
						homeEntry, ok := tt.AccessByRole(ui.RoleButton, s.lk.words("Home"))
						home := homeEntry.Bounds
						if !found || !ok || search.X < 0 || search.X+search.W > s.railWidth() || search.Y+search.H > home.Y {
							t.Errorf("%s: expected search %v in the rail above home %v", what, search, home)
						}
						entry, _ := tt.Find(s.lk.words("Settings"))
						if h == 910 && entry.H != natural {
							t.Errorf("%s: the entries are %v tall, want %v", what, entry.H, natural)
						}
						if d := entry.Y + entry.H/2 - (top + s.lk.player/2); d < -1 || d > 1 {
							t.Errorf("%s: settings off center by %v", what, d)
						}
						if folded {
							mixes, found := tt.Find("Your mixes")
							if !found || mixes.Y+mixes.H > top || mixes.W != home.W || search.W != home.W || mixes.X != home.X || search.X != home.X {
								t.Errorf("%s: misaligned rail buttons: search %v, home %v, mixes %v", what, search, home, mixes)
							}
							if h == 910 && (search.H != home.H || mixes.H != home.H || home.Y-search.Y-search.H != navGap) {
								t.Errorf("%s: uneven rail buttons: search %v, home %v, mixes %v", what, search, home, mixes)
							}
						} else if mixes, ok := tt.Find(s.lk.words("Your mixes")); !ok || mixes.H == 0 || mixes.Y+mixes.H > top {
							t.Errorf("%s: the mixes at %+v run into the entries, to %+v", what, mixes, entry)
						}
					}
				}
			}
		})
	}
}

// The player must sample the scrolling page and leave its last row reachable.
func TestFloatingPlayerBar(t *testing.T) {
	for _, width := range []float32{1280, 720} {
		s, tt := themed(t, "sakura", settings.LayoutBlend)
		defer tt.Close()
		tt.Resize(width, 760)
		p := longPlaylist(s, "yt:PLglass", "Player bar", 80)
		show(s, tt, playlistPath(p.ID))
		bar := s.move.bar.Bounds()
		// The padding has no controls. With transparency reduced, the
		// material paints a solid surface in place of the blurred rows.
		sample := func() style.Color { return at(tt.Image(), int(bar.X+7), int(bar.Y+bar.H/2)) }
		glass := sample()
		tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
		tt.Advance(time.Second)
		if solid := sample(); solid == glass {
			t.Errorf("width %g: identical glass and solid surfaces: %v", width, solid)
		}
		sc := s.pageScrolled()
		sc.ScrollTo(0, sc.MaxY())
		tt.Frame()
		tt.Advance(time.Second)
		last, ok := tt.Find(p.Tracks[len(p.Tracks)-1].Title)
		if !ok || last.Y < 0 || last.Y+last.H > bar.Y {
			t.Errorf("width %g: last row %v, bar %v", width, last, bar)
		}
		tt.ClickAt(ui.Point{X: bar.X + 7, Y: bar.Y + bar.H/2})
		tt.Frame()
		if !s.desktopPlaying() || s.move.origin != bar {
			t.Fatalf("width %g: opening from %v instead of %v", width, s.move.origin, bar)
		}
		tt.Advance(60 * time.Millisecond)
		if v := s.move.coverAnim.Peek(); v <= 0 || v >= 1 {
			t.Fatalf("surface did not expand: %v", v)
		}
		tt.Advance(time.Second)
		s.refreshChrome()
		tt.Frame()
		if s.move.fromBar || s.move.coverAnim.Peek() != 1 {
			t.Fatal("rebuilding restarted the transition")
		}
		tt.Key(0, ui.KeyBack)
		tt.Frame()
		tt.Advance(time.Second)
		if s.move.library != "" || s.move.coverAnim.Peek() != 0 || s.move.bar.Bounds() != bar {
			t.Fatalf("player failed to return to %v: %v", bar, s.move.bar.Bounds())
		}
	}
}
