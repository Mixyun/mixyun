package main

import (
	"math"
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/brand"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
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
	{"roam", locales.RoamTitle, "shuffle", "/roam"},
	{"library", locales.RailLibrary, "library", "/library"},
	{"wall", locales.RailRecordWall, "disc", "/wall"},
	{"stats", locales.RailStats, "stats", "/stats"},
	{"marketplace", locales.RailMarketplace, "store", "/marketplace"},
	{"settings", locales.RailSettings, "settings", "/settings"},
}

// section is the rail's item of path: its first part.
func section(path string) string {
	first, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	if first == "" {
		return "home"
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
	defer s.refreshChrome()
	if s.nowControls.active {
		s.nowControls.expanded = !s.nowControls.expanded
		return
	}
	folded := !s.railFolded()
	if s.narrow {
		s.narrowFold = &folded
		return
	}
	saved, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SidebarCollapsed = folded })
	if err != nil {
		s.pushNote(noticeOf(err))
		return
	}
	s.set.SidebarCollapsed = saved.SidebarCollapsed
	s.base.SidebarCollapsed = saved.SidebarCollapsed
}

// The folded rail uses navGap throughout its icon column. The expanded
// rail reserves room for the mixes heading and a mix and a half.
const (
	railPadding      = 16
	railGap          = 16
	navGap           = 4
	railSearchHeight = 34
	mixesLeast       = 88
	tightEntry       = 44
)

// rail is the sidebar with navigation and the user's mixes.
func (s *shell) rail(edges playbackEdges) {
	ui.DynamicOn(func() uint64 {
		if s.pluginsRev != nil {
			return s.pluginsRev.Get()
		}
		return 0
	}, func(_ uint64) {
		s.railContent(edges)
	})
}

func (s *shell) railContent(edges playbackEdges) {
	c := ui.Current()
	k := &s.lk
	collapsed := s.railFolded()
	path := ui.Untrack(s.router.Path)
	current := section(path)
	pad := float32(railPadding)
	gap := float32(railGap)
	controlsHeight := float32(railSearchHeight + mixesLeast)
	if collapsed {
		pad = 17
		gap = navGap
		controlsHeight = 2 * k.entryHeight()
	}
	items := s.plugins.SidebarItems()
	pages := s.railPages()
	// Settings stays outside the scrolling pages, level with the player.
	entries := float32(len(pages) - 1 + len(items))
	navLeast := entries*s.leastEntry() + (entries-1)*navGap
	extra := s.playerExtra()
	railAttrs := []style.Attr{style.Width(s.railWidth()), style.NoShrink(true), style.Padding(0, pad, k.barRoom()-k.player)}
	// Draw above the wall and let a focused search extend past the folded rail.
	wall := path == "/wall"
	if collapsed || wall {
		railAttrs = append(railAttrs, style.ZIndex(1))
	}
	if !collapsed {
		railAttrs = append(railAttrs, style.Overflow(style.Clip))
	}
	if edges.active {
		if !collapsed {
			// Expanded playlist labels overlap the sleeve.
			railAttrs = append(railAttrs, style.Background(withAlpha(k.bg, 0.96)))
		}
		railAttrs = append(railAttrs, style.Position(style.Absolute), style.Top(0), style.Left(0), style.Bottom(0), style.ZIndex(2))
	}
	rail := ui.Column().Style(railAttrs...)
	edges.slide(rail, s.railWidth(), 0, s.searchFocused)
	rail.Children(func() {
		// The player's icons float directly over the lyrics backdrop.
		if path != "/now-playing" {
			s.railGlass(wall)
		}
		ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Gap(gap)).Children(func() {
			brandHeight := s.brand(collapsed, s.railWidth()-2*pad)
			least := brandHeight + 3*gap + controlsHeight + navLeast
			if collapsed {
				s.foldedSearch(current == "search")
			} else {
				s.searchField()
			}
			h := c.Size().Peek().Height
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
			// Keep the brand, search and mixes fixed. Scroll only the pages
			// when their minimum heights overflow.
			short := h-k.barRoom()-extra < least
			if short {
				scroll := ui.ScrollView().Key("rail-pages").TrackScroll(s.visitScroll("rail-pages")).Style(style.Grow(1), style.MinHeight(0))
				reveal = false
				scroll.Children(func() {
					ui.Column().Style(style.Gap(navGap)).Children(buildEntries)
				})
			} else {
				ui.Column().Style(style.Gap(navGap), style.MinHeight(navLeast)).Children(buildEntries)
			}
			switch {
			case collapsed:
				s.mixesButton(path)
			case short:
				ui.Column().Style(style.Height(mixesLeast), style.NoShrink(true)).Children(func() { s.mixes(path) })
			default:
				s.mixes(path)
			}
		})
		ui.Column().Style(style.Height(k.player+extra), style.NoShrink(true), style.Justify(style.Center)).Children(func() {
			s.navEntry("nav-settings", k.words(locales.RailSettings()), icon("settings"), "/settings", current == "settings", false)
		})
	})
}

// railGlass sits behind the controls so the folded search can still extend
// past the rail. On ordinary pages the ground can be a solid colour, so
// reuse the player thumbnail as the light behind the glass.
func (s *shell) railGlass(wall bool) {
	c := ui.Current()
	k := &s.lk
	ui.Dynamic(func() {
		layer := func() ui.Element {
			return ui.Box().Style(style.Position(style.Absolute), style.Insets(0)).PassThrough(true)
		}
		if c.Preferences().ReduceTransparency {
			layer().Style(style.Background(k.bg))
			return
		}
		radius, opacity := float32(32), float32(0.78)
		if wall {
			// Let the outlines of the moving sleeves show through the rail.
			radius, opacity = 20, 0.66
		} else {
			var cover *ui.Bitmap
			if track, ok := s.currentTrack(); ok {
				size := k.playerArtSize()
				cover = s.art.watch(s.artAt(track.Artwork, size), s.artPixels(size))
			}
			if cover != nil {
				layer().Draw(func(p *ui.Painter, r ui.Rect) { p.Image(cover, r, ui.Cover) })
			} else {
				layer().Style(ui.GradientFill(ui.LinearGradient{From: k.accent.Alpha(0.65), To: k.surface2, Angle: 155}))
			}
		}
		tint := k.surface2.Alpha(0.24).Over(k.bg)
		layer().Material(frost{glass.Blur{Radius: radius}, tint.Alpha(opacity)}).
			Style(style.BorderWidth(0, 1, 0, 0), style.BorderColor(k.text.Alpha(0.1)))
	})
}

// brandMark is MixYun's cloud-and-headphones mark.
var (
	brandMark      = mustSVG(brand.Mark)
	brandRailImage = ui.NewBitmap(brandMark.Image(104, 104, nil))
)

// mustSVG parses an SVG MixYun ships.
func mustSVG(data []byte) *ui.SVG {
	svg, err := ui.ParseSVG(data)
	if err != nil {
		panic(err)
	}
	return svg
}

// brand is MixYun's mark and name, where the window drags under a
// hidden title bar, and the button that collapses the rail, in inner DIPs,
// the rail's width inside its padding. On macOS the window's buttons take
// the left of that row, where the name doesn't fit beside them, nor the
// button in the folded rail (#247): the row keeps them, and the button
// where it fits, and the mark and name go under it. It tells its height.
func (s *shell) brand(collapsed bool, inner float32) float32 {
	c := ui.Current()
	bar := c.TitleBar().Peek()
	tall := max(bar.Height, 48)
	band := func(children func()) {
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

// logo is MixYun's mark, and its name in what is left of room DIPs.
func (s *shell) logo(room float32) {
	k := &s.lk
	// The mark keeps its pink in every theme, as the app's icon does.
	ui.Image(brandRailImage).Style(style.Width(26), style.Height(26), style.NoShrink(true))
	size := s.wordmarkSize(room)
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

// wordmarkFit is the size of MixYun's name in the rail, the face, weight
// and room it was measured for, and its width at 24.
type wordmarkFit struct {
	font   string
	weight int
	room   float32
	size   float32
	width  float32
}

// wordmarkSize is the size of MixYun's name in room DIPs: 24, or less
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

func (s *shell) navEntry(key, label string, svg *ui.SVG, path string, current, reveal bool) {
	row := s.navButton(key, label, svg, current)
	row.OnClick(func() { s.navigate(path) })
	if current && reveal {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
}

// navButton shares the rail's icon, hit area and feedback between pages
// and the folded rail's search and playlist controls.
func (s *shell) navButton(key, label string, svg *ui.SVG, current bool) ui.Element {
	k := &s.lk
	row := s.buttonBase().Key(key).Label(label).Style(style.Cursor(style.CursorPointer))
	if s.railFolded() {
		row.Tooltip(label)
	}
	if k.tonal {
		s.tonalNav(row, label, svg, current)
		return row
	}
	row.Style(style.Gap(12), style.Justify(style.Start))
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
			ui.Text(label).Style(style.FontSize(17*k.scale), style.Font(font), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0)).Tooltip(label)
		}
	})
	return row
}

func (k *look) entryHeight() float32 {
	if k.tonal {
		return min(56, k.row-8)
	}
	return 42
}

// leastEntry is the least height of a page's entry in the rail: a tonal
// one tightens to tightEntry in a short window, and an outlined one keeps
// its box.
func (s *shell) leastEntry() float32 {
	return min(s.lk.entryHeight(), tightEntry)
}

// tonalNav is a page of the rail as tonal controls show it: its icon and
// label, the current one on an indicator in the fill of what is chosen,
// which grows from the middle on the theme's spring as it becomes current.
func (s *shell) tonalNav(row ui.Element, label string, svg *ui.SVG, current bool) {
	k := &s.lk
	folded := s.railFolded()
	h := k.entryHeight()
	rowAttrs := []style.Attr{style.Height(h), style.MinHeight(s.leastEntry()), style.Shrink(1), style.Gap(14), style.Padding(0, 16), style.Justify(style.Start), style.Radius(k.round(h))}
	if folded {
		rowAttrs = append(rowAttrs, style.Padding(0), style.Justify(style.Center))
	}
	if !current {
		rowAttrs = append(rowAttrs,
			style.Hover(style.Background(k.hover)),
			style.Pressed(style.Background(k.press)),
		)
	}
	row.Style(rowAttrs...)
	if current {
		fill, radius := k.selected, k.round(h)
		if s.move.posing {
			grow := ui.NewAnimated(0, k.spring(true))
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				grown := grow.Peek()
				w := r.W * (0.5 + 0.5*grown)
				p.Fill(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y, W: w, H: r.H}, withAlpha(fill, float64(min(1, 2*grown))), min(radius, w/2))
			})
			ui.Effect(func() {
				grow.Get()
				row.Repaint()
			})
			ui.AfterFrame(func() { grow.Set(1) })
		} else {
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, fill, radius)
			})
		}
	}
	ink := k.text
	if current {
		ink = k.selectedText
	}
	row.Children(func() {
		ui.Icon(svg).Style(style.FontSize(22), style.TextColor(ink), style.NoShrink(true))
		if !folded {
			t := ui.Text(label).Style(style.FontSize(k.size(0.875)), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0)).Tooltip(label)
			k.labelWeight(t)
		}
	})
}

// Keep the same slot when the search field opens over the page.
func (s *shell) foldedSearch(current bool) {
	ui.Column().Style(style.Height(s.lk.entryHeight()), style.NoShrink(true), style.Justify(style.Center)).Children(func() {
		ui.Show(s.searchFocused, s.searchField, func() {
			s.navButton("search", locales.TopbarSearch(), icon("search"), current).OnClick(func() {
				show := true
				s.showSuggestions = &show
				s.focusSearch()
			})
		})
	})
}

// mixesButton keeps playlists reachable below the folded navigation.
func (s *shell) mixesButton(path string) {
	current := strings.HasPrefix(path, playlistPath(media.ID(media.SourceLocal, "")))
	b := s.navButton("rail-mixes", locales.RailYourMixes(), icon("mixes"), current).Style(style.NoShrink(true))
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.Item(locales.RailNewMix()).OnClick(s.newMix)
		m.Separator()
		link := func(title, to string) {
			m.Item(title).Checked(path == to).OnClick(func() { s.navigate(to) })
		}
		link(locales.RailLikedSongs(), "/library/liked")
		if s.kept.Any() {
			link(locales.RailDownloads(), "/library/downloads")
		}
		for _, mix := range s.svc.Collection.Playlists() {
			link(mix.Title, playlistPath(mix.ID))
		}
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideRight}})
}

// mixes lists liked songs and the user's mixes, with their counts.
func (s *shell) mixes(path string) {
	k := &s.lk
	ui.Column().Style(style.Grow(1), style.MinHeight(mixesLeast)).Children(func() {
		ui.Row().Style(style.Justify(style.SpaceBetween), style.Margin(0, 0, 8)).Children(func() {
			ui.Text(k.words(locales.RailYourMixes())).Style(style.FontSize(k.bodySize()), style.TextColor(k.accent))
			s.iconButton("new-mix", "plus", locales.RailNewMix(), false, 18).OnClick(func() {
				s.newMix()
			})
		})
		ui.ScrollView().TrackScroll(s.visitScroll("rail-mixes")).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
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
		ui.Text(title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		ui.Text(count(n)).Style(style.FontSize(tok.TypeSmall), style.TextColor(sub), style.FontFeatures("tnum"), style.NoShrink(true))
	})
}

// newMix asks for the name of a mix, makes it and opens it.
func (s *shell) newMix() {
	s.promptName(locales.RailNewMix(), locales.RailName(), "", locales.RailCreate(), func(name string) {
		p, err := s.svc.Collection.CreatePlaylist(name, "", nil)
		if err != nil {
			s.pushNote(noticeOf(err))
			return
		}
		s.pushNote(player.Notice{Message: locales.RailMixCreated(p.Title)})
		s.navigate(playlistPath(p.ID))
	})
}

// noticeOf tells an error as a notice.
func noticeOf(err error) player.Notice { return player.Notice{Message: err.Error(), Error: true} }

// notice tells something that went well.
func notice(message string) player.Notice { return player.Notice{Message: message} }
