// Adapted from fzn0x/mixmusic at c2fcd83c19a5.
// Copyright (c) 2026 MixMusic contributors. See LICENSE-MIT.

package main

// The taste map of Stats (#665): the artists of a range or a period, up to
// sixty, as stars sized by their plays and joined when they share a track
// or play in one sitting, in constellations coloured alike, with the list
// of the constellations beside it. internal/taste builds and lays it out
// on a background goroutine, once per span and change of the library; the
// page only draws it.

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/taste"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// tasteLabels is how many names show on the map at most.
	tasteLabels = 12
	// tasteListed is how many constellations the list beside the map shows
	// at most, besides the groups of one artist, which it leaves out.
	tasteListed = 8
	// tasteNames is how many of a constellation's artists, after its most
	// played, its row names.
	tasteNames = 3
	// tasteReveal is how long the map takes to reveal itself.
	tasteReveal = 1200 * time.Millisecond
)

// tasteState belongs to one range and library revision. Its signal is local
// to the section, so finishing a layout doesn't rebuild the stats page.
type tasteState struct {
	span                            library.TasteRange
	version                         uint64
	minute                          int64
	m                               *taste.Map
	ready                           *ui.Signal[bool]
	since                           time.Time
	over, focus, group, hover, edge *ui.Signal[int]
	list                            *ui.Signal[bool]
	names                           []taste.Label
	namesFor                        ui.Rect
	namesSize                       float32
}

func (s *shell) tasteOf(span library.TasteRange) *tasteState {
	version := s.svc.Collection.Version()
	var minute int64
	if span.Days > 0 {
		minute = time.Now().Unix() / 60
	}
	if t := s.taste; t != nil && t.span == span && t.minute == minute && t.version == version {
		return t
	}
	t := &tasteState{
		span: span, minute: minute, version: version,
		ready: ui.NewSignal(false), list: ui.NewSignal(false),
		over: ui.NewSignal(0), focus: ui.NewSignal(0),
		group: ui.NewSignal(0), hover: ui.NewSignal(0), edge: ui.NewSignal(0),
	}
	s.taste = t
	go func() {
		m := s.svc.Collection.TasteMap(span)
		s.postUI(func() {
			if s.taste != t {
				return
			}
			if s.svc.Collection.Version() != version {
				s.refreshPageView()
				return
			}
			t.m = &m
			t.ready.Set(true)
		})
	}()
	return t
}

// Use the theme accent and soften the secondary tile colours towards it.
func (k *look) constellation(g int) style.Color {
	c := k.accent
	if g%4 != 0 {
		c = k.tile(g).Mix(k.accent, .28)
	}
	if g%8 >= 4 {
		c = c.Mix(k.muted, .35)
	}

	return c.Mix(k.text, .28)
}

// tasteGroupName names a constellation after its most played artist.
func tasteGroupName(m *taste.Map, g int) string {
	return locales.StatsTasteGroup(m.Stars[m.Groups[g].Members[0]].Artist.Name)
}

// tasteTip tells an artist's star: its plays and minutes, and the artists
// it is most linked with.
func tasteTip(m *taste.Map, i int) (line, linked string) {
	st := m.Stars[i]
	line = locales.StatsTasteTip(st.Artist.Name, st.Plays, st.Minutes)
	switch len(st.Linked) {
	case 1:
		linked = locales.StatsTasteLinked(1, m.Stars[st.Linked[0]].Artist.Name, "")
	case 2:
		linked = locales.StatsTasteLinked(2, m.Stars[st.Linked[0]].Artist.Name, m.Stars[st.Linked[1]].Artist.Name)
	}
	// A language with one plural case leaves {second} empty for one.
	return line, strings.TrimSpace(linked)
}

// statsTaste shares the same section between rolling ranges and Your year.
func (s *shell) statsTaste(span library.TasteRange) {
	k := &s.lk
	t := s.tasteOf(span)
	ui.DynamicOn(t.ready.Get, func(ok bool) {
		if !ok {
			ui.Box().Style(style.Height(120))
			return
		}
		m := t.m
		if len(m.Stars) < 3 {
			s.sectionTitle(locales.StatsTasteTitle())
			ui.Text(locales.StatsTasteFew()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 40))
			return
		}
		s.sectionHead(locales.StatsTasteTitle(), func() {
			ui.DynamicOn(t.list.Get, func(list bool) {
				label := locales.StatsTasteShowList()
				if list {
					label = locales.StatsTasteMap()
				}
				s.link("stats-taste-list", label).OnClick(func() { t.list.Set(!list) })
			})
		})
		ui.DynamicOn(t.list.Get, func(list bool) {
			if list {
				s.tasteListing(t)
				return
			}
			// The plot and the group key share a surface. Stack them when the
			// available pane is narrow, including in a split desktop window.
			ui.DynamicOn(func() bool { return s.paneWidth()-2*k.gutter < 680 }, func(narrow bool) {
				axis := style.Horizontal
				if narrow {
					axis = style.Vertical
				}
				ui.Box().Style(style.Direction(axis), style.Align(style.Stretch), style.Background(k.surface), style.Radius(k.radiusSm), style.Margin(0, 0, 36)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() { s.tasteMap(t) })
					if len(m.Groups[0].Members) > 1 {
						side := ui.Column().Style(style.MinWidth(0), style.Padding(16), style.Gap(4), style.BorderColor(k.border))
						if narrow {
							side.Style(style.BorderWidth(1, 0, 0, 0), style.Padding(12, 8, 8))
						} else {
							side.Style(style.Width(276), style.NoShrink(true), style.BorderWidth(0, 0, 0, 1))
						}
						side.Children(func() { s.tasteGroups(t) })
					}
				})
			})
		})
	})
}

// tasteMap draws the map: its links, then its stars, with the tip of the
// star the pointer is on or the keys went to.
func (s *shell) tasteMap(t *tasteState) {
	c := ui.Current()
	m := t.m
	over, focus, group, hover := t.over, t.focus, t.group, t.hover
	n := len(m.Stars)
	keys := locales.StatsTasteKeys()
	// The map reads left to right in every language, as it draws.
	// Sparse histories need less vertical space than a full field.
	ratio, low, high := float32(taste.FieldW)/taste.FieldH, float32(290), float32(500)
	if n <= 8 {
		ratio, low, high = 2.5, 204, 300
	}
	plot := ui.Box().Key("stats-taste").Direction(ui.LeftToRight).Style(style.Width(style.Fill), style.AspectRatio(ratio), style.MinHeight(low), style.MaxHeight(high), style.Grow(1)).
		Label(locales.StatsTasteLabel(n)).Description(locales.StatsTasteHint() + " " + keys).Focusable()
	var covers []*ui.Bitmap
	s.tasteCovers(plot, m, func(cs []*ui.Bitmap) { covers = cs; plot.Repaint() })
	lit := func() int {
		if g := group.Peek(); g > 0 {
			return g - 1
		}
		return hover.Peek() - 1
	}
	plot.Draw(func(p *ui.Painter, r ui.Rect) {
		keyed := focus.Peek()
		s.paintTaste(p, r, t, covers, p.Preferences().ReduceMotion, lit(), over.Peek(), keyed)
	})
	ui.Effect(func() {
		over.Get()
		focus.Get()
		group.Get()
		hover.Get()
		t.edge.Get()
		plot.Repaint()
	})
	// told reads the star the keys went to out.
	told := func(i int) {
		line, linked := tasteTip(m, i)
		if linked != "" {
			line += ". " + linked
		}
		c.Announce(line)
	}

	// The map's own keys, which go before the window's arrows.
	for _, nav := range []struct {
		key    ui.Key
		dx, dy float32
	}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
		plot.OnShortcut(0, nav.key, func() {
			from := focus.Peek() - 1
			if from < 0 {
				from = 0
			} else if to := m.Near(from, nav.dx, nav.dy); to >= 0 {
				from = to
			}
			t.clear()
			focus.Set(from + 1)
			told(from)
		})
	}
	plot.OnShortcut(0, ui.KeyEscape, func() {
		t.clear()
	})
	// Enter opens the star chosen, and goes on while none is.
	plot.OnKey(func(ev ui.KeyEvent) bool {
		f := focus.Peek()
		if ev.Key != ui.KeyEnter || ev.Mods != 0 || f <= 0 {
			return false
		}
		s.openTasteStar(m, f-1)
		return true
	})
	// Record the press in local coordinates. Only a completed click selects
	// it; a vertical drag remains the page's scroll gesture on a phone.
	hit := func(x, y float32) (int, int) {
		r := plot.LayoutBounds()
		return tasteHit(m, r.W, r.H, x, y)
	}
	var artist, edge int
	plot.DragAxis(style.Horizontal).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			artist, edge = hit(ev.X, ev.Y)
		}
	}).OnPointerMove(func(x, y float32) { i, _ := hit(x, y); over.Set(i) }).OnHover(func(in bool) {
		if !in {
			over.Set(0)
		}
	})
	plot.OnClick(func() {
		t.clear()
		focus.Set(artist)
		t.edge.Set(edge)
		if artist > 0 {
			told(artist - 1)
		}
	})
	plot.OnFocus(func(on bool) {
		if on && focus.Peek() == 0 && plot.FocusVisible() {
			focus.Set(1)
			told(0)
		}
	})
	s.tasteDetails(t)
}

func (t *tasteState) clear() {
	t.focus.Set(0)
	t.over.Set(0)
	t.edge.Set(0)
	t.group.Set(0)
	t.hover.Set(0)
}

// tasteHit picks a star before a line, and the closest visible segment
// at a crossing. A tie keeps the stronger link, which comes first.
func tasteHit(m *taste.Map, w, h, x, y float32) (artist, edge int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	sx, sy := w/taste.FieldW, h/taste.FieldH
	nearest := math.Inf(1)
	for i, st := range m.Stars {
		d := math.Hypot(float64(st.X*sx-x), float64(st.Y*sy-y))
		if d < nearest && d <= float64(max(14, st.Pixels(sx, sy)+3)) {
			artist, nearest = i+1, d
		}
	}
	if artist != 0 {
		return artist, 0
	}
	nearest = 7
	for i, l := range m.Links {
		a, b := m.Stars[l.A], m.Stars[l.B]
		dx, dy := (b.X-a.X)*sx, (b.Y-a.Y)*sy
		u, v := x-a.X*sx, y-a.Y*sy
		f := min(1, max(0, (u*dx+v*dy)/max(.001, dx*dx+dy*dy)))
		if d := math.Hypot(float64(u-f*dx), float64(v-f*dy)); d < nearest {
			edge, nearest = i+1, d
		}
	}
	return 0, edge
}

func tasteReason(l taste.Link) string {
	var parts []string
	if l.Together > 0 {
		parts = append(parts, locales.StatsTasteTogether(l.Together))
	}
	if l.Consecutive > 0 {
		parts = append(parts, locales.StatsTasteConsecutive(l.Consecutive))
	}
	return strings.Join(parts, " · ")
}

// Show a sample of each type of link in the space used by the selection.
func (s *shell) tasteLegend() {
	k := &s.lk
	ui.Row().Style(style.Gap(16), style.Wrap(true)).Children(func() {
		for i, label := range []string{locales.StatsTasteShared(), locales.StatsTasteAdjacent()} {
			ui.Row().Style(style.Gap(6)).Children(func() {
				ui.Box().Style(style.Width(22), style.Height(12), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
					var path ui.Path
					path.MoveTo(r.X, r.Y+6).LineTo(r.X+r.W, r.Y+6)
					if i == 1 {
						path.Dash(0, 4, 3)
					}
					p.StrokePath(&path, 1.5, k.muted)
				})
				ui.Text(label).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
		}
		ui.Text(locales.StatsTasteLegend()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	})
}

func (s *shell) tasteDetails(t *tasteState) {
	m, k := t.m, &s.lk
	ui.Column().Style(style.Padding(10, 16), style.Gap(6), style.MinHeight(66), style.Justify(style.Center), style.BorderColor(k.border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Dynamic(func() {
			at, edge, g := t.over.Get(), t.edge.Get(), t.group.Get()
			if at == 0 {
				at = t.focus.Get()
			}
			if at == 0 && edge == 0 && g == 0 {
				s.tasteLegend()
				return
			}
			var line, note string
			if at > 0 {
				line, note = tasteTip(m, at-1)
			} else if edge > 0 {
				l := m.Links[edge-1]
				line = m.Stars[l.A].Artist.Name + " × " + m.Stars[l.B].Artist.Name
				note = tasteReason(l)
			} else {
				line = tasteGroupName(m, g-1) + " · " + locales.StatsTasteMembers(len(m.Groups[g-1].Members))
				var names []string
				for _, idx := range m.Groups[g-1].Members {
					names = append(names, m.Stars[idx].Artist.Name)
				}
				note = strings.Join(names, ", ")
			}
			ui.Row().Style(style.Gap(12), style.Wrap(true)).Children(func() {
				ui.Column().Style(style.Grow(1), style.Basis(210), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Text(line).Style(style.FontSize(k.bodySize()), style.FontWeight(600)).Tooltip(line)
					if note != "" {
						ui.Text(note).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(g > 0)).Tooltip(note)
					}
				})
				if at > 0 && at == t.focus.Get() && m.Stars[at-1].Artist.ID != "" {
					s.link("taste-open", locales.StatsTasteOpen()).OnClick(func() { s.openTasteStar(m, at-1) })
				}
				if t.focus.Get() > 0 || edge > 0 || g > 0 {
					s.link("taste-clear", locales.StatsTasteClear()).OnClick(t.clear)
				}
			})
			if edge > 0 && at == 0 {
				l := m.Links[edge-1]
				ui.Row().Style(style.Gap(16), style.Wrap(true)).Children(func() {
					for _, i := range []int{l.A, l.B} {
						s.link("taste-end-"+count(i), m.Stars[i].Artist.Name).Style(style.MaxWidth(style.Fill), style.MinWidth(0), style.SingleLine(true)).OnClick(func() { t.clear(); t.focus.Set(i + 1) })
					}
				})
			}
		})
	})
}

// openTasteStar opens the artist page of star i, when the artist has an
// ID.
func (s *shell) openTasteStar(m *taste.Map, i int) {
	if id := m.Stars[i].Artist.ID; id != "" {
		s.navigate(artistPath(id))
	}
}

// reveal returns how far the map has revealed itself, from 0 to 1: at
// once for a map that moves not, else over tasteReveal from the first
// time it drew, which asks for frames while it goes.
func (t *tasteState) reveal(p *ui.Painter, still bool) float32 {
	if still {
		return 1
	}
	if t.since.IsZero() {
		t.since = p.Now()
	}
	f := float32(p.Now().Sub(t.since)) / float32(tasteReveal)
	if f >= 1 {
		return 1
	}
	p.AnimationFrame()
	return f * f * (3 - 2*f)
}

// paintTaste draws the map in r: the links, then the stars, whose names
// show for the most played that fit. A constellation lit, by a click or
// the pointer on its row, keeps its stars and links bright and dims the
// rest.
func (s *shell) paintTaste(p *ui.Painter, r ui.Rect, t *tasteState, covers []*ui.Bitmap, still bool, lit, over, keyed int) {
	k := &s.lk
	m := t.m

	shown := t.reveal(p, still)
	at := func(i int) (float32, float32) {
		return r.X + m.Stars[i].X*r.W/taste.FieldW, r.Y + m.Stars[i].Y*r.H/taste.FieldH
	}
	radius := func(i int) float32 { return m.Stars[i].Pixels(r.W/taste.FieldW, r.H/taste.FieldH) }
	selected := over
	if selected == 0 {
		selected = keyed
	}
	edge := t.edge.Peek()
	var bright [taste.MaxStars]bool
	if selected > 0 {
		bright[selected-1] = true
		for _, l := range m.Links {
			if l.A == selected-1 || l.B == selected-1 {
				bright[l.A], bright[l.B] = true, true
			}
		}
	} else if edge > 0 {
		l := m.Links[edge-1]
		bright[l.A], bright[l.B] = true, true
	}
	dim := func(i int) float32 {
		if lit >= 0 {
			if m.Stars[i].Group != lit {
				return .18
			}
		} else if (selected > 0 || edge > 0) && !bright[i] {
			return .18
		}
		return 1
	}
	p.Clip(r, k.radiusSm, func() {
		for index, l := range m.Links {
			a, b := m.Stars[l.A], m.Stars[l.B]
			ink := k.muted
			alpha := 0.20 + 0.5*float32(math.Sqrt(float64(l.Strength)))
			if a.Group == b.Group {
				ink = k.constellation(a.Group)
				alpha = max(alpha, 0.32)
			}
			alpha *= min(1, max(0, (shown-0.4)/0.6))
			if lit >= 0 && (a.Group != lit || b.Group != lit) {
				alpha *= 0.15
			}
			x0, y0 := at(l.A)
			x1, y1 := at(l.B)
			width := float32(1.25)
			if lit < 0 && (selected > 0 || edge > 0) {
				if selected > 0 && (l.A == selected-1 || l.B == selected-1) || selected == 0 && edge == index+1 {
					alpha, width = .95, 2.3
				} else {
					alpha *= .15
				}
			}
			if l.Together > 0 {
				p.StrokePolyline([][2]float32{{x0, y0}, {x1, y1}}, width, ink.Alpha(alpha))
			} else {
				var path ui.Path
				path.MoveTo(x0, y0).LineTo(x1, y1).Dash(0, 5, 4)
				p.StrokePath(&path, width, ink.Alpha(alpha))
			}
		}
		n := float32(len(m.Stars))
		// The least played draw first, under the most played.
		for i := len(m.Stars) - 1; i >= 0; i-- {
			st := m.Stars[i]
			x, y := at(i)
			// Each star reveals in its turn, the most played first.
			grow := min(1, max(0, (shown*1.6-float32(i)/n*0.6)))
			rad := radius(i) * grow
			ink := k.constellation(st.Group)
			fade := dim(i)
			if rad <= 0 {
				continue
			}
			// Leave an air gap around covers and a thin outline in the group
			// colour. Uncached artists use the same geometry, with a single dot
			// for small stars and a tinted disc for the larger ones.
			circle := func(v float32) ui.Rect { return ui.Rect{X: x - v, Y: y - v, W: 2 * v, H: 2 * v} }
			p.Fill(circle(rad+2), k.surface, rad+2)
			if selected == i+1 {
				p.Border(circle(rad+4), k.text, 1.5, rad+4)
			}
			if i < len(covers) && covers[i] != nil && rad >= 6 {
				inner := rad - 3
				box := circle(inner)
				p.Clip(box, inner, func() { p.Image(covers[i], box, ui.Cover) })
				if fade < 1 {
					p.Fill(box, k.surface.Alpha(.8), inner)
				}
				p.Border(circle(rad), ink.Alpha(.9*fade), 1.3, rad)
			} else if rad >= 10 {
				p.Fill(circle(rad), ink.Alpha(.15*fade), rad)
				p.Border(circle(rad), ink.Alpha(.72*fade), 1.25, rad)
				if shown >= 1 {
					initial, _ := utf8.DecodeRuneInString(strings.TrimSpace(st.Artist.Name))
					text := p.ShapeText(strings.ToUpper(string(initial)), style.Of(style.FontWeight(600), style.FontSize(min(rad*1.08, k.subtitleSize()))), 0)
					p.Text(text, x-text.Width/2, y-text.Height/2, ink.Mix(k.text, .26).Alpha(fade))
				}
			} else {
				p.Fill(circle(rad), ink.Alpha(fade), rad)
			}
		}
		if shown < 1 {
			return
		}
		size := k.smallSize()
		key := ui.Rect{W: r.W, H: r.H}
		labelStyle := style.Of(style.FontSize(size), style.FontWeight(500), style.SingleLine(true))
		maxWidth := min(136, r.W*.26)
		if t.names == nil || t.namesFor != key || t.namesSize != size {
			limit := min(tasteLabels, max(5, int(r.W/56)))
			width := func(name string) float32 { return min(maxWidth, p.ShapeText(name, labelStyle, 0).Width) + 6 }
			t.names, t.namesFor, t.namesSize = m.Labelled(limit, r.W/taste.FieldW, r.H/taste.FieldH, width, size*1.4), key, size
		}
		for _, l := range t.names {
			if dim(l.Star) < 1 {
				continue
			}
			text := p.ShapeText(m.Stars[l.Star].Artist.Name, labelStyle, maxWidth)
			x, y := r.X+l.X, r.Y+l.Y
			p.Fill(ui.Rect{X: x, Y: y, W: text.Width + 6, H: text.Height}, k.surface, 3)
			p.Text(text, x+3, y, k.text)
		}
	})
}

// tasteGroups lists the constellations of two or more artists, the biggest
// first: each named after its most played artist, with the three after
// that and the count. The pointer on a row lights its constellation, a
// click focuses it, and a second click clears it.
func (s *shell) tasteGroups(t *tasteState) {
	k := &s.lk
	m := t.m
	ui.Row().Style(style.Margin(0, 10, 8)).Children(func() {
		ui.Text(locales.StatsTasteConstellations()).Style(style.FontSize(k.bodySize()), style.FontWeight(600), style.Grow(1))
		ui.Text(locales.StatsTasteMembers(len(m.Stars))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
	})
	shown := 0
	for g, grp := range m.Groups {
		if len(grp.Members) < 2 || shown == tasteListed {
			continue
		}
		shown++
		var more []string
		for _, i := range grp.Members[1:min(len(grp.Members), 1+tasteNames)] {
			more = append(more, m.Stars[i].Artist.Name)
		}
		title, members := tasteGroupName(m, g), locales.StatsTasteMembers(len(grp.Members))
		listed := strings.Join(more, "  ·  ")
		on := func() bool { return t.group.Get() == g+1 }
		row := s.buttonBase().Key("stats-taste-group-"+strconv.Itoa(g)).Style(style.Direction(style.Horizontal), style.Align(style.Start), style.Gap(10), style.Padding(12, 10), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
			style.Background(func() style.Color {
				if on() {
					return k.surface3
				}
				return style.Transparent
			}),
			style.Hover(style.Background(k.surface2)),
		).Label(title + ": " + listed + ", " + members)
		row.OnHover(func(in bool) {
			switch {
			case in:
				t.hover.Set(g + 1)
			case t.hover.Peek() == g+1:
				t.hover.Set(0)
			}
		})
		row.Role(ui.RoleToggleButton).Checked(on).OnClick(func() {
			was := t.group.Peek() == g+1
			t.clear()
			if !was {
				t.group.Set(g + 1)
			}
		})
		row.Children(func() {
			ui.Box().Style(style.Width(9), style.Height(9), style.NoShrink(true), style.Radius(5), style.Background(k.constellation(g)), style.Margin(6, 0, 0))
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.Text(title).Style(style.FontSize(k.bodySize()), style.FontWeight(500), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					ui.Text(members).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.TextColor(k.muted), style.NoShrink(true))
				})
				ui.Text(listed).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			})
		})
	}
}

// The list includes singletons and provides a non-spatial route to each artist.
func (s *shell) tasteListing(t *tasteState) {
	m, k := t.m, &s.lk
	ui.Column().Style(style.Gap(16), style.Margin(0, 0, 36)).Children(func() {
		for g, grp := range m.Groups {
			ui.Column().Key("stats-taste-list-" + strconv.Itoa(g)).Children(func() {
				ui.Row().Style(style.Gap(10), style.Padding(10, 12), style.Radius(k.radiusSm), style.Background(k.surface)).Children(func() {
					ui.Box().Style(style.Width(9), style.Height(9), style.NoShrink(true), style.Radius(5), style.Background(k.constellation(g)))
					ui.Text(tasteGroupName(m, g)).Style(style.FontSize(k.bodySize()), style.FontWeight(600), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					ui.Text(locales.StatsTasteMembers(len(grp.Members))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.NoShrink(true))
				})
				for _, i := range grp.Members {
					st := m.Stars[i]
					label := locales.StatsArtistPlays(st.Artist.Name, st.Plays)
					s.buttonBase().Label(label).Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Padding(0, 12), style.Gap(10), style.MinHeight(44), style.Width(style.Fill), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer), style.Hover(style.Background(k.surface2))).OnClick(func() { t.clear(); t.focus.Set(i + 1); t.list.Set(false) }).Children(func() {
						ui.Text(st.Artist.Name).Style(style.FontSize(k.bodySize()), style.Grow(1), style.SingleLine(true), style.MinWidth(0))
						ui.Text(locales.RecapPlays(st.Plays)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true))
					})
				}
			})
		}
	})
}
