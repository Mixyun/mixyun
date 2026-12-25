package main

import (
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/brand"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// navItem is a page of the rail.
type navItem struct {
	id    string
	label func() string
	icon  string
	path  string
}

var nav = []navItem{
	{"home", locales.RailHome, "home", "/"},
	{"search", locales.RailSearch, "search", "/search"},
	{"explore", locales.ExploreTitle, "compass", "/explore"},
	{"roam", locales.RoamTitle, "shuffle", "/roam"},
	{"library", locales.RailLibrary, "library", "/library"},
	{"stats", locales.RailStats, "stats", "/stats"},
	{"marketplace", locales.RailMarketplace, "store", "/marketplace"},
	{"settings", locales.RailSettings, "settings", "/settings"},
}

// section is the rail's item of path: its first part, with a mood's page
// in explore's.
func section(path string) string {
	first, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	switch first {
	case "":
		return "home"
	case "mood":
		return "explore"
	}
	return first
}

// narrowWidth is the widest window whose rail folds to its icons.
const narrowWidth = 1180

// Keep enough space for the transport and song when the sidebar unfolds.
func (s *shell) canExpandRail() bool {
	c := ui.Current()
	w := c.Size().Peek().Width
	return w-s.lk.rail-2*s.lk.gutter >= 440
}

// railFolded tells whether the rail shows its icons only: as the user
// chose, or in a narrow window, unless the user unfolded it there.
func (s *shell) railFolded() bool {
	if s.nowControls.active {
		return !s.nowControls.expanded
	}
	if s.narrowFold != nil {
		return *s.narrowFold
	}
	return s.set.SidebarCollapsed || s.narrow
}

// railWidth is the rail's width, folded or not, and 0 in the phone's
// layout, which has none.
func (s *shell) railWidth() float32 {
	if s.phone.on {
		return 0
	}
	if s.railFolded() {
		return foldedRailWidth
	}
	return s.lk.rail
}

const foldedRailWidth = 76

// toggleRail folds or unfolds the rail: in the settings, or in a narrow
// window until it widens.
func (s *shell) toggleRail() {
	if s.nowControls.active {
		s.nowControls.expanded = !s.nowControls.expanded
		return
	}
	folded := !s.railFolded()
	if s.narrow {
		s.narrowFold = &folded
		return
	}
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SidebarCollapsed = folded }); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}

// The rail's parts are railGap apart,
// and the mixes take mixesLeast at least: their title and a mix and a
// half. In a short window the entries of tonal controls tighten as far as
// tightEntry, the least height Apple's guidelines give what is clicked.
const (
	railGap    = 24
	mixesLeast = 88
	tightEntry = 44
)

// rail is the sidebar with navigation and the user's mixes.
func (s *shell) rail(edges playbackEdges) {
	c := ui.Current()
	k := &s.lk
	collapsed := s.railFolded()
	path := s.router.Path()
	current := section(path)
	pad := float32(16)
	if collapsed {
		pad = 17
	}
	items := s.plugins.SidebarItems()
	pages := s.railPages()
	// Settings stays outside the scrolling pages, level with the player.
	entries := float32(len(pages) - 1 + len(items))
	navLeast := entries*s.leastEntry() + (entries-1)*4
	railGround := k.bg
	if edges.active && !collapsed {
		// The expanded playlist labels overlap the artwork.
		railGround = withAlpha(k.bg, 0.96)
	} else if edges.active || s.onBackdrop() {
		railGround = style.Color{} // the cover's backdrop shows through
	}
	extra := s.playerExtra()
	railAttrs := []style.Attr{style.Width(s.railWidth()), style.NoShrink(true), style.Background(railGround), style.Overflow(style.Clip), style.Padding(0, pad, k.barRoom()-k.player)}
	if edges.active {
		railAttrs = append(railAttrs, style.Position(style.Absolute), style.Top(0), style.Left(0), style.Bottom(0), style.ZIndex(2))
	}
	rail := ui.Column().Style(railAttrs...)
	edges.slide(rail, s.railWidth(), 0)
	rail.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Gap(railGap)).Children(func() {
			least := s.brand(collapsed, s.railWidth()-2*pad) + railGap + navLeast
			h := c.Size().Peek().Height
			if !collapsed {
				least += railGap + mixesLeast
			}
			// Where the rail is short, and only there, as the mixes grow from
			// nothing into the rest, the entries give some of their height.
			var reveal bool
			buildEntries := func() {
				for _, n := range pages {
					if n.id == "settings" {
						continue
					}
					s.navEntry("nav-"+n.id, k.words(n.label()), icon(n.icon), n.path, n.id == current, reveal)
				}
				for _, it := range items {
					s.navEntry("plugin-"+it.ID, k.words(it.Label), s.svgOf(it.Icon), it.Path, path == it.Path, reveal)
				}
			}
			// Keep the brand fixed and the mixes reachable even with extra plugin
			// entries. Only introduce a scroll area when the minimum heights overflow.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if h-k.barRoom()-extra < least {
				scroll := ui.ScrollView().Key("rail-pages").Style(style.Grow(1), style.MinHeight(0))
				// TODO(mygo 1.0): route changes need a shared signal to reveal/focus the current nav entry after navigation.
				reveal = false
				scroll.Children(func() {
					ui.Column().Style(style.Gap(4)).Children(buildEntries)
				})
				if !collapsed {
					ui.Column().Style(style.Height(mixesLeast), style.NoShrink(true)).Children(func() { s.mixes(path) })
				}
				return
			}
			// TODO(mygo 1.0): .MinHeight(navLeast) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Gap(4), style.MinHeight(navLeast)).Children(buildEntries)
			if !collapsed {
				s.mixes(path)
			}
		})
		// TODO(mygo 1.0): .Height(k.player + extra) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Height(k.player+extra), style.NoShrink(true), style.Justify(style.Center)).Children(func() {
			s.navEntry("nav-settings", k.words(locales.RailSettings()), icon("settings"), "/settings", current == "settings", false)
		})
	})
}

// brandMark is Mixyun's cloud-and-headphones mark.
var (
	brandMark      = mustSVG(brand.Mark)
	brandRailImage = ui.NewBitmap(brandMark.Image(104, 104, nil))
)

// mustSVG parses an SVG MixMusic ships.
func mustSVG(data []byte) *ui.SVG {
	svg, err := ui.ParseSVG(data)
	if err != nil {
		panic(err)
	}
	return svg
}

// brand is MixMusic's mark and name, where the window drags under a
// hidden title bar, and the button that collapses the rail, in inner DIPs,
// the rail's width inside its padding. On macOS the window's buttons take
// the left of that row, where the name doesn't fit beside them, nor the
// button in the folded rail (#247): the row keeps them, and the button
// where it fits, and the mark and name go under it. It tells its height.
func (s *shell) brand(collapsed bool, inner float32) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): TitleBar changes with window style; use a binding when the shell exposes it reactively.
	bar := c.TitleBar().Peek()
	tall := max(bar.Height, 48)
	band := func(children func()) {
		// TODO(mygo 1.0): .Height(tall) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(bar.Left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.Row().Style(style.Height(tall), style.NoShrink(true), style.Padding(0, 0, 0, bar.Left), style.Gap(12))
		if bar.Height > 0 {
			row.DragWindow()
		}
		row.Children(children)
	}
	if bar.Left == 0 {
		band(func() {
			if !collapsed {
				// The mark, the two gaps and the button leave the name the
				// rest.
				s.logo(inner - 26 - 2*12 - 32)
			}
			s.railButton(collapsed)
		})
		return tall
	}
	beside := inner-bar.Left >= 12+32
	ui.Column().Style(style.NoShrink(true)).Children(func() {
		band(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if beside {
				ui.Spacer()
				s.railButton(collapsed)
			}
		})
		if collapsed && beside {
			return
		}
		ui.Row().Style(style.Height(40), style.NoShrink(true), style.Gap(12)).Children(func() {
			if !collapsed {
				room := inner - 26 - 12
				if !beside {
					room -= 12 + 32
				}
				s.logo(room)
			}
			if !beside {
				s.railButton(collapsed)
			}
		})
	})
	if collapsed && beside {
		return tall
	}
	return tall + 40
}

// logo is MixMusic's mark, and its name in what is left of room DIPs.
func (s *shell) logo(room float32) {
	k := &s.lk
	// The mark keeps its pink in every theme, as the app's icon does.
	ui.Image(brandRailImage).Style(style.Width(26), style.Height(26), style.NoShrink(true))
	size := s.wordmarkSize(room)
	// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .LetterSpacing(k.tracking(-0.03, size)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("mixyun").Style(style.FontSize(size), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.LetterSpacing(k.tracking(-0.03, size)), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
}

// railButton folds or unfolds the rail.
func (s *shell) railButton(collapsed bool) {
	if collapsed && !s.canExpandRail() {
		return
	}
	label := locales.RailCollapse()
	if collapsed {
		label = locales.RailExpand()
	}
	s.iconButton("collapse", "sidebar", label, false, 18).OnClick(func() {
		s.toggleRail()
	})
}

// wordmarkFit is the size of MixMusic's name in the rail, the face, weight
// and room it was measured for, and its width at 24.
type wordmarkFit struct {
	font   string
	weight int
	room   float32
	size   float32
	width  float32
}

// wordmarkSize is the size of MixMusic's name in room DIPs: 24, or less
// when the theme's face is too wide for it there, as Sakura's Georgia is,
// so that the name never shows cut. It measures the name once for each
// face, weight and room, not every frame.
func (s *shell) wordmarkSize(room float32) float32 {
	c := ui.Current()
	k := &s.lk
	f := wordmarkFit{font: k.display, weight: k.displayWeight(), room: room}
	if s.wordmark.size > 0 && s.wordmark.font == f.font && s.wordmark.weight == f.weight && s.wordmark.room == f.room {
		return s.wordmark.size
	}
	layout := c.ShapeText("mixyun", style.Of(style.Font(f.font), style.FontSize(24), style.FontWeight(style.Weight(f.weight)), style.LetterSpacing(k.tracking(-0.03, 24))), 1e9)
	f.width = layout.Width
	f.size = fitSize(24, f.width, room)
	s.wordmark = f
	return f.size
}

// fitSize is the size of a text that measures w at size, to fit in room:
// size when it fits, else smaller by halves of a DIP, but never below
// two thirds of size, where a name stops reading as a name.
func fitSize(size, w, room float32) float32 {
	if w <= room || w <= 0 {
		return size
	}
	fit := float32(math.Floor(float64(size*room/w)*2)) / 2
	return max(fit, float32(math.Round(float64(size)*2/3)))
}

// navEntry is an outlined box of an icon with its lowercase label; the
// current page floods its box with the accent. Tonal controls show it as
// an icon and its label on an indicator (tonalNav).
func (s *shell) navEntry(key, label string, svg *ui.SVG, path string, current, reveal bool) {
	k := &s.lk
	row := s.buttonBase().Label(label).Style(style.Cursor(style.CursorPointer))
	if current && reveal {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
	if k.tonal {
		s.tonalNav(row, label, svg, path, current)
		return
	}
	rowAttrs := []style.Attr{style.Cursor(style.CursorPointer), style.Gap(12), style.Justify(style.Start)}
	row.Style(rowAttrs...)
	if s.railFolded() {
		row.Tooltip(label)
	}
	row.OnClick(func() {
		s.navigate(path)
	})
	row.Children(func() {
		boxAttrs := []style.Attr{style.Width(42), style.Height(42), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(k.radiusSm), style.BorderWidth(2), style.BorderColor(k.outline)}
		ink := k.text
		if current {
			boxAttrs = append(boxAttrs, style.Background(k.accent), style.BorderColor(k.accent))
			ink = k.accentText
		} else {
			boxAttrs = append(boxAttrs,
				style.Hover(style.Background(k.hover), style.BorderColor(k.outline)),
				style.Pressed(style.Background(k.text), style.BorderColor(k.text), style.TextColor(k.bg)),
			)
		}
		box := ui.Box().Style(boxAttrs...).Style(style.TextColor(ink))
		box.Children(func() {
			ui.Icon(svg).Style(style.FontSize(20))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !s.railFolded() {
			ink := k.text
			if current {
				ink = k.accent
			}
			// Selawik's labels weigh 350, in a family of their own; a
			// theme's face of its own sets them at its regular weight.
			font := faceSemilight
			if k.body != face {
				font = k.body
			}
			// TODO(mygo 1.0): .FontSize(17 * k.scale) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(17*k.scale), style.Font(font), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0)).Tooltip(label)
		}
	})
}

// tonalEntry is the height of a page's entry in the rail of tonal
// controls.
func (k *look) tonalEntry() float32 { return min(56, k.row-8) }

// leastEntry is the least height of a page's entry in the rail: a tonal
// one tightens to tightEntry in a short window, and an outlined one keeps
// its box.
func (s *shell) leastEntry() float32 {
	if s.lk.tonal {
		return min(s.lk.tonalEntry(), tightEntry)
	}
	return 42
}

// tonalNav is a page of the rail as tonal controls show it: its icon and
// label, the current one on an indicator in the fill of what is chosen,
// which grows from the middle on the theme's spring as it becomes current.
func (s *shell) tonalNav(row ui.Element, label string, svg *ui.SVG, path string, current bool) {
	k := &s.lk
	folded := s.railFolded()
	h := k.tonalEntry()
	rowAttrs := []style.Attr{style.Height(h), style.MinHeight(s.leastEntry()), style.Shrink(1), style.Gap(14), style.Padding(0, 16), style.Justify(style.Start), style.Radius(k.round(h))}
	if folded {
		rowAttrs = append(rowAttrs, style.Padding(0), style.Justify(style.Center))
		row.Tooltip(label)
	}
	if !current {
		rowAttrs = append(rowAttrs,
			style.Hover(style.Background(k.hover)),
			style.Pressed(style.Background(k.press)),
		)
	}
	row.Style(rowAttrs...)
	row.OnClick(func() {
		s.navigate(path)
	})
	grown := float32(0)
	if current {
		grown = 1
	}
	if grown > 0.01 {
		// TODO(mygo 1.0): route/current change is plain shell state; animate the indicator from a shared route signal.
		fill, radius := k.selected, k.round(h)
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W * (0.5 + 0.5*grown)
			p.Fill(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y, W: w, H: r.H}, withAlpha(fill, float64(min(1, 2*grown))), min(radius, w/2))
		})
	}
	ink := k.text
	if current {
		ink = k.selectedText
	}
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(svg).Style(style.FontSize(22), style.TextColor(ink), style.NoShrink(true))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !folded {
			// TODO(mygo 1.0): .FontSize(k.size(0.875)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			t := ui.Text(label).Style(style.FontSize(k.size(0.875)), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0)).Tooltip(label)
			k.labelWeight(t)
		}
	})
}

// mixes lists liked songs and the user's mixes, with their counts.
func (s *shell) mixes(path string) {
	k := &s.lk
	ui.Column().Style(style.Grow(1), style.MinHeight(mixesLeast)).Children(func() {
		ui.Row().Style(style.Justify(style.SpaceBetween), style.Margin(0, 0, 8)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.RailYourMixes())).Style(style.FontSize(k.bodySize()), style.TextColor(k.accent))
			s.iconButton("new-mix", "plus", locales.RailNewMix(), false, 18).OnClick(func() {
				s.newMix()
			})
		})
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			s.sideLink("liked", k.words(locales.RailLikedSongs()), len(s.svc.Collection.Liked()), "/library/liked", path)
			if s.kept.Any() {
				s.sideLink("downloads", k.words(locales.RailDownloads()), s.kept.Status().Tracks, "/library/downloads", path)
			}
			for _, m := range s.svc.Collection.Playlists() {
				s.sideLink("mix-"+m.ID, m.Title, m.TrackCount, playlistPath(m.ID), path)
			}
		})
	})
}

func (s *shell) sideLink(key, title string, n int, to, path string) {
	k := &s.lk
	tok := k.tokens()
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Gap(tok.Space2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(tok.Space2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(tok.RadiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	linkAttrs := []style.Attr{style.Justify(style.SpaceBetween), style.Gap(tok.Space2), style.Padding(tok.Space2), style.Radius(tok.RadiusSm), style.Cursor(style.CursorPointer)}
	ink, sub := k.text, k.muted
	if path == to {
		linkAttrs = append(linkAttrs, style.Background(k.selected))
		ink, sub = k.selectedText, k.selectedSub
	} else {
		linkAttrs = append(linkAttrs,
			style.Hover(style.Background(k.hover)),
			style.Pressed(style.Background(k.press)),
		)
	}
	link := s.buttonBase().Style(linkAttrs...).Label(title).Tooltip(title)
	link.OnClick(func() {
		s.navigate(to)
	})
	link.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		// TODO(mygo 1.0): .FontSize(tok.TypeSmall) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(count(n)).Style(style.FontSize(tok.TypeSmall), style.TextColor(sub), style.FontFeatures("tnum"), style.NoShrink(true))
	})
}

// newMix asks for the name of a mix, makes it and opens it.
func (s *shell) newMix() {
	s.promptName(locales.RailNewMix(), locales.RailName(), "", locales.RailCreate(), func(name string) {
		p, err := s.svc.Collection.CreatePlaylist(name, "", nil)
		if err != nil {
			s.notes = append(s.notes, noticeOf(err))
			return
		}
		s.notes = append(s.notes, player.Notice{Message: locales.RailMixCreated(p.Title)})
		s.navigate(playlistPath(p.ID))
	})
}

// noticeOf tells an error as a notice.
func noticeOf(err error) player.Notice { return player.Notice{Message: err.Error(), Error: true} }

// notice tells something that went well.
func notice(message string) player.Notice { return player.Notice{Message: message} }
