// Adapted from fzn0x/mixmusic at c2fcd83c19a5.
// Copyright (c) 2026 MixMusic contributors. See LICENSE-MIT.

// Package taste draws the taste map of Stats (#665): the artists a span
// played as stars, linked when they are credited on the same track or
// played in one sitting, grouped into constellations and laid out on a
// field. It works on what the stats rank, takes no clock and no random
// number, and so draws the same map from the same plays.
//
// Building a map reads every track of the span, which the history of a
// listener of thousands of artists makes long: the artists are capped
// first, to MaxStars, and a map's links to MaxLinks, so that the layout
// works on a few dozen points whatever the history holds.
package taste

import (
	"cmp"
	"hash/fnv"
	"math"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	// MaxStars is how many artists a map holds, the most played first.
	MaxStars = 60
	// CoverStars is how many of them, the most played, show a cover.
	CoverStars = 24
	// MaxLinks is how many links a map draws, the strongest first.
	MaxLinks = 160
	// MaxRounds is how many rounds the constellations take at most.
	MaxRounds = 12

	// FieldW and FieldH are the points of the field the stars lie on.
	FieldW, FieldH = 640, 400
	// MinGap is the least distance in points between two stars.
	MinGap = 8

	// creditWeight is what a play of a track adds to the bond of two
	// artists credited on it, and sittingWeight what a consecutive play adds:
	// credits weigh most.
	creditWeight  = 4
	sittingWeight = 1
	// steps is how many steps of the force layout run.
	steps = 240
)

// Input is the ranked, bounded summary of a play log. Indices refer to
// Artists; counts stay separate so the UI can explain each connection.
type Input struct {
	Artists []Artist
	Bonds   []Bond
}

type Artist struct {
	Artist         media.Ref
	Plays, Minutes int
	Cover          []media.Image
}

// Bond counts connections between two artists in rank order (A < B).
type Bond struct {
	A, B                  int
	Together, Consecutive int
}

func (b Bond) Weight() int { return creditWeight*b.Together + sittingWeight*b.Consecutive }

// Excluded reports whether an artist stays off the map.
func Excluded(a media.Ref) bool {
	name := strings.TrimSpace(a.Name)
	return name == "" || strings.EqualFold(name, "Unknown artist") || (a.ID == "" && strings.EqualFold(name, "Various artists"))
}

// Clone gives each caller independent slices, including shared covers.
func (m Map) Clone() Map {
	m.Stars = slices.Clone(m.Stars)
	for i := range m.Stars {
		m.Stars[i].Cover = slices.Clone(m.Stars[i].Cover)
		m.Stars[i].Linked = slices.Clone(m.Stars[i].Linked)
	}
	m.Groups = slices.Clone(m.Groups)
	for i := range m.Groups {
		m.Groups[i].Members = slices.Clone(m.Groups[i].Members)
	}
	m.Links = slices.Clone(m.Links)
	return m
}

// Build lays out the map of in. The library has already counted credits
// and adjacent plays, including any changes to a track's metadata.
func Build(in Input) Map {
	var m Map
	for _, a := range in.Artists[:min(len(in.Artists), MaxStars)] {
		st := Star{Artist: a.Artist, Plays: a.Plays, Minutes: a.Minutes}
		if len(m.Stars) < CoverStars {
			st.Cover = a.Cover
		}
		m.Stars = append(m.Stars, st)
	}
	if len(m.Stars) == 0 {
		return m
	}
	top := float64(m.Stars[0].Plays)
	for i := range m.Stars {
		m.Stars[i].Size = float32(math.Sqrt(float64(m.Stars[i].Plays) / top))
	}
	weights := make(map[pair]float64, len(in.Bonds))
	counts := make(map[pair]Bond, len(in.Bonds))
	for _, b := range in.Bonds {
		if b.A < 0 || b.B <= b.A || b.B >= len(m.Stars) || b.Weight() <= 0 {
			continue
		}
		p := pair{b.A, b.B}
		weights[p] = float64(b.Weight())
		counts[p] = b
	}
	m.Links, m.Stars = linksOf(weights, m.Stars)
	for i, l := range m.Links {
		m.Links[i].Bond = counts[pair{l.A, l.B}]
	}
	m.Groups = constellations(weights, &m)
	layout(&m, weights)
	return m
}

type pair struct{ a, b int }

// Star is an artist of a map.
type Star struct {
	Artist         media.Ref
	Plays, Minutes int
	// Size is the star's size from 0 to 1: the square root of its plays
	// against the top artist's.
	Size float32
	// Cover is the artwork of the artist's most played track for the
	// first CoverStars stars; the others have none.
	Cover []media.Image
	// X and Y are its place on the field.
	X, Y float32
	// Group is the number of its constellation, the biggest being 0.
	Group int
	// Linked are the stars most linked with it, the first the most, at
	// most two.
	Linked []int
}

// Link joins two stars, A before B.
type Link struct {
	Bond
	// Strength is how strong the bond is against the strongest, over 0
	// up to 1.
	Strength float32
}

// Group is a constellation: the stars bound together, the most played
// first.
type Group struct {
	Members []int
}

// Map is a taste map.
type Map struct {
	Stars  []Star
	Links  []Link
	Groups []Group
}

// linksOf keeps the MaxLinks strongest bonds as links, the strongest
// first, and tells each star the two it is most linked with.
func linksOf(weights map[pair]float64, stars []Star) ([]Link, []Star) {
	type bond struct {
		p pair
		w float64
	}
	all := make([]bond, 0, len(weights))
	for p, w := range weights {
		all = append(all, bond{p, w})
	}
	// Weight, then the stars' order, which is by plays and name.
	order := func(x, y bond) int {
		return cmp.Or(cmp.Compare(y.w, x.w), cmp.Compare(x.p.a, y.p.a), cmp.Compare(x.p.b, y.p.b))
	}
	slices.SortFunc(all, order)
	for _, b := range all {
		for _, side := range [2][2]int{{b.p.a, b.p.b}, {b.p.b, b.p.a}} {
			if s := &stars[side[0]]; len(s.Linked) < 2 {
				s.Linked = append(s.Linked, side[1])
			}
		}
	}
	if len(all) > MaxLinks {
		all = all[:MaxLinks]
	}
	links := make([]Link, len(all))
	for i, b := range all {
		links[i] = Link{Bond: Bond{A: b.p.a, B: b.p.b}, Strength: float32(b.w / all[0].w)}
	}
	return links, stars
}

// neighbour is a star bound to another, and how hard.
type neighbour struct {
	to int
	w  float64
}

// constellations groups the stars by weighted label propagation of at most
// MaxRounds rounds: each star, in the order of its plays, takes the label
// the bonds of its neighbours weigh most for, ties going to the label of
// the artist whose name comes first. The groups are numbered by size, the
// biggest first, then by their most played artist, and each star gets its
// group's number.
func constellations(weights map[pair]float64, m *Map) []Group {
	n := len(m.Stars)
	near := make([][]neighbour, n)
	for p, w := range weights {
		near[p.a] = append(near[p.a], neighbour{p.b, w})
		near[p.b] = append(near[p.b], neighbour{p.a, w})
	}
	for _, ns := range near {
		slices.SortFunc(ns, func(x, y neighbour) int { return cmp.Compare(x.to, y.to) })
	}
	label := make([]int, n)
	for i := range label {
		label[i] = i
	}
	name := func(i int) string { return m.Stars[i].Artist.Name }
	for round := 0; round < MaxRounds; round++ {
		changed := false
		for i := range label {
			if len(near[i]) == 0 {
				continue
			}
			sum := map[int]float64{}
			for _, nb := range near[i] {
				sum[label[nb.to]] += nb.w
			}
			best, bestW := label[i], -1.0
			for l, w := range sum {
				if w > bestW || w == bestW && name(l) < name(best) {
					best, bestW = l, w
				}
			}
			if best != label[i] {
				label[i], changed = best, true
			}
		}
		if !changed {
			break
		}
	}
	byLabel := map[int][]int{}
	for i, l := range label {
		byLabel[l] = append(byLabel[l], i)
	}
	groups := make([]Group, 0, len(byLabel))
	for _, members := range byLabel {
		// The stars are in the order of their plays, so are the members.
		groups = append(groups, Group{Members: members})
	}
	slices.SortFunc(groups, func(x, y Group) int {
		return cmp.Or(cmp.Compare(len(y.Members), len(x.Members)), cmp.Compare(x.Members[0], y.Members[0]))
	})
	for g, grp := range groups {
		for _, i := range grp.Members {
			m.Stars[i].Group = g
		}
	}
	return groups
}

// hashed returns two numbers from 0 up to 1 for a name, which place its
// star before the layout moves it.
func hashed(name string) (x, y float64) {
	h := fnv.New64a()
	h.Write([]byte(name))
	v := h.Sum64()
	return float64(v&0xffffffff) / (1 << 32), float64(v>>32) / (1 << 32)
}

// Radius is the radius in points of a star on the field: a point for the
// small, up to a cover for the first CoverStars.
func (s Star) Radius() float32 {
	if len(s.Cover) > 0 {
		return 7 + 21*s.Size
	}
	return 4 + 18*s.Size*s.Size
}

// layout places the stars: each starts from a point its name hashes to, a
// fixed number of steps of a force layout move them, repelling each other
// and pulling the linked together by their bonds, and a last pass keeps
// them apart and on the field. No step depends on anything but the stars
// and their bonds, so the same plays lay the same map.
func layout(m *Map, weights map[pair]float64) {
	n := len(m.Stars)
	px, py := make([]float64, n), make([]float64, n)
	for i, s := range m.Stars {
		hx, hy := hashed(s.Artist.Name)
		px[i], py[i] = 40+hx*(FieldW-80), 40+hy*(FieldH-80)
	}
	// Give each constellation a centre of gravity so its stars stay close
	// even when a few tracks connect it to several other groups. Keep
	// singletons free, and let the springs set the order within each group.
	groups := 0
	for _, g := range m.Groups {
		if len(g.Members) > 1 {
			groups++
		}
	}
	centres := make([][2]float64, groups)
	if groups > 1 {
		cols := int(math.Ceil(math.Sqrt(float64(groups))))
		if groups == 3 {
			cols = 3
		}
		rows := (groups + cols - 1) / cols
		for g := range centres {
			col, row := g%cols, g/cols
			rowSize := min(cols, groups-row*cols)
			cx := 40 + (FieldW-80)*(float64(col)+.5)/float64(rowSize)
			cy := 28 + (FieldH-56)*(float64(row)+.5)/float64(rows)
			centres[g] = [2]float64{cx, cy}
			for _, i := range m.Groups[g].Members {
				px[i] = cx + (px[i]-FieldW/2)*.38
				py[i] = cy + (py[i]-FieldH/2)*.38
			}
		}
	}
	most := 0.0
	for _, w := range weights {
		most = max(most, w)
	}
	// Each bond pulls toward a distance that shortens as it grows.
	type spring struct {
		a, b int
		pull float64
	}
	springs := make([]spring, 0, len(weights))
	for p, w := range weights {
		springs = append(springs, spring{p.a, p.b, w / most})
	}
	slices.SortFunc(springs, func(x, y spring) int {
		return cmp.Or(cmp.Compare(x.a, y.a), cmp.Compare(x.b, y.b))
	})
	fx, fy := make([]float64, n), make([]float64, n)
	for step := 0; step < steps; step++ {
		heat := 12 * (1 - float64(step)/steps)
		clear(fx)
		clear(fy)
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				dx, dy := px[i]-px[j], py[i]-py[j]
				d2 := dx*dx + dy*dy
				if d2 < 1 {
					// Stars on one point part along their order.
					dx, dy, d2 = float64(i-j), 1, 1+float64((i-j)*(i-j))
				}
				f := 2400 / d2
				d := math.Sqrt(d2)
				fx[i] += dx / d * f
				fy[i] += dy / d * f
				fx[j] -= dx / d * f
				fy[j] -= dy / d * f
			}
		}
		for _, sp := range springs {
			dx, dy := px[sp.b]-px[sp.a], py[sp.b]-py[sp.a]
			d := math.Max(math.Hypot(dx, dy), 1)
			rest := 120 - 54*sp.pull
			f := (d - rest) * 0.04 * (0.3 + sp.pull)
			fx[sp.a] += dx / d * f
			fy[sp.a] += dy / d * f
			fx[sp.b] -= dx / d * f
			fy[sp.b] -= dy / d * f
		}
		for i := range px {
			tx, ty, gravity := float64(FieldW/2), float64(FieldH/2), .012
			if g := m.Stars[i].Group; groups > 1 && g < groups {
				tx, ty, gravity = centres[g][0], centres[g][1], .035
			}
			fx[i] += (tx - px[i]) * gravity
			fy[i] += (ty - py[i]) * gravity
			d := math.Hypot(fx[i], fy[i])
			if d > heat {
				fx[i], fy[i] = fx[i]/d*heat, fy[i]/d*heat
			}
			px[i] += fx[i]
			py[i] += fy[i]
		}
	}
	// A handful of artists otherwise pile up in the middle of a large
	// empty field. Scale their offsets together to preserve the directions.
	if n >= 3 {
		cx, cy := (slices.Min(px)+slices.Max(px))/2, (slices.Min(py)+slices.Max(py))/2
		zoom := min(4.0, (FieldW-112)/max(1, slices.Max(px)-slices.Min(px)), (FieldH-86)/max(1, slices.Max(py)-slices.Min(py)))
		if n <= 8 {
			zoom = min(zoom, (FieldW-220)/max(1, slices.Max(px)-slices.Min(px)))
		}
		if zoom > 1 {
			for i := range px {
				px[i] = FieldW/2 + (px[i]-cx)*zoom
				py[i] = FieldH/2 + (py[i]-cy)*zoom
			}
		}
	}
	apart(m, px, py)
	for i := range m.Stars {
		m.Stars[i].X, m.Stars[i].Y = float32(px[i]), float32(py[i])
	}
}

// apart moves the stars, which are the more played the less, until none
// lies within MinGap points of another, or its radii, and all lie on the
// field.
func apart(m *Map, px, py []float64) {
	n := len(m.Stars)
	keep := func(i int) {
		r := float64(m.Stars[i].Radius()) + 4
		px[i] = math.Min(math.Max(px[i], r), FieldW-r)
		py[i] = math.Min(math.Max(py[i], r), FieldH-r)
	}
	for i := range px {
		keep(i)
	}
	for pass := 0; pass < 200; pass++ {
		moved := false
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				least := math.Max(MinGap, float64(m.Stars[i].Radius()+m.Stars[j].Radius())+2)
				dx, dy := px[j]-px[i], py[j]-py[i]
				d := math.Hypot(dx, dy)
				if d >= least {
					continue
				}
				if d < 1e-6 {
					dx, dy, d = 1, 0, 1
				}
				// The first of the two, the more played, moves the less.
				push := (least - d) / 2 * 1.01
				px[i] -= dx / d * push * 0.4
				py[i] -= dy / d * push * 0.4
				px[j] += dx / d * push * 1.6
				py[j] += dy / d * push * 1.6
				keep(i)
				keep(j)
				moved = true
			}
		}
		if !moved {
			return
		}
	}
}

// Near returns the index of the star nearest to star i in the direction
// of (dx, dy), which is one of the four ways, or -1 where none lies that
// way: the stars within the quarter of the circle around the direction,
// the nearest by distance, a little off-axis counting more.
func (m Map) Near(i int, dx, dy float32) int {
	best, bestScore := -1, math.MaxFloat64
	from := m.Stars[i]
	for j, s := range m.Stars {
		if j == i {
			continue
		}
		vx, vy := float64(s.X-from.X), float64(s.Y-from.Y)
		along := vx*float64(dx) + vy*float64(dy)
		across := math.Abs(vx*float64(dy) - vy*float64(dx))
		if along <= 0 || across > along {
			continue
		}
		if score := along + 2*across; score < bestScore {
			best, bestScore = j, score
		}
	}
	return best
}

// Label places the name of Star in display coordinates.
type Label struct {
	Star int
	X, Y float32
}

// Labelled tries below and above, then both sides. Prioritize the top
// three names, keeping them inside the plot even on a small display.
func (m Map) Labelled(limit int, sx, sy float32, width func(string) float32, height float32) []Label {
	type box struct{ x0, y0, x1, y1 float32 }
	var placed []box
	var out []Label
	for i, s := range m.Stars {
		if len(out) >= limit {
			break
		}
		x, y := s.X*sx, s.Y*sy
		pad := s.Pixels(sx, sy) + 6
		w := width(s.Artist.Name)
		var best box
		score := math.MaxInt
		for _, pos := range [][2]float32{{x - w/2, y + pad}, {x - w/2, y - pad - height}, {x + pad, y - height/2}, {x - pad - w, y - height/2}} {
			left, top := max(3, min(pos[0], FieldW*sx-w-3)), max(2, min(pos[1], FieldH*sy-height-2))
			b := box{left, top, left + w, top + height}
			cost := 0
			for _, o := range placed {
				if b.x0 < o.x1+3 && o.x0 < b.x1+3 && b.y0 < o.y1+2 && o.y0 < b.y1+2 {
					cost += 10
				}
			}
			for j, other := range m.Stars {
				ox, oy := other.X*sx, other.Y*sy
				r := other.Pixels(sx, sy) + 2
				if b.x0 < ox+r && ox-r < b.x1 && b.y0 < oy+r && oy-r < b.y1 {
					cost++
					if i == j {
						cost += 20
					}
				}
			}
			if cost < score {
				score, best = cost, b
			}
			if score == 0 {
				break
			}
		}
		if i < 3 || score == 0 {
			placed = append(placed, best)
			out = append(out, Label{i, best.x0, best.y0})
		}
	}
	return out
}

// Pixels keeps the geometry used for drawing, labels and hit testing in sync.
func (s Star) Pixels(sx, sy float32) float32 {
	r := s.Radius() * min(sx, sy)
	if len(s.Cover) > 0 {
		return max(r, 8)
	}
	if s.Size >= .8 {
		return max(r, 11)
	}
	return max(r, 3.5)
}
