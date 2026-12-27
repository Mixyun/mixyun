package main

import (
	"image"
	"slices"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// Share lines, above the lyrics, lets the user choose lines of them, by
// clicking each, and save them as an image card: the lines large, and the
// song's cover, title and artist at its foot, with where the lyrics come
// from, which their licences ask for, and MixMusic's mark and name at the
// bottom right. While lines are being chosen, a
// click on a line chooses it rather than plays the song from there.

// lyricsPickMax is how many lines a card holds: the card shrinks its text
// to fit, and past this the words would be too small to read.
const lyricsPickMax = 12

// lyricsPickState is the snapshot a lyricsPick holds in its signal.
type lyricsPickState struct {
	on    bool
	track string
	lines map[int]string
}

// lyricsPick is the lines being chosen: of which track, by their index,
// and the words each shows.
type lyricsPick struct {
	state ui.Signal[lyricsPickState]
}

func (p *lyricsPick) snapshot() lyricsPickState { return p.state.Get() }

// picking reports whether lines of the lyrics of track are being chosen.
func (p *lyricsPick) picking(track string) bool {
	st := p.state.Get()
	return st.on && st.track == track
}

func (p *lyricsPick) on() bool { return p.state.Get().on }

func (p *lyricsPick) count() int { return len(p.state.Get().lines) }

func (p *lyricsPick) has(i int) bool {
	_, ok := p.state.Get().lines[i]
	return ok
}

// toggle chooses line i, which shows text, or lets it go, and says
// whether the line is chosen now. A card holds only so many lines.
func (p *lyricsPick) toggle(i int, text string) bool {
	st := p.state.Peek()
	lines := make(map[int]string, len(st.lines)+1)
	for k, v := range st.lines {
		lines[k] = v
	}
	if _, ok := lines[i]; ok {
		delete(lines, i)
		p.state.Set(lyricsPickState{on: st.on, track: st.track, lines: lines})
		return false
	}
	if len(lines) >= lyricsPickMax {
		return false
	}
	lines[i] = text
	p.state.Set(lyricsPickState{on: st.on, track: st.track, lines: lines})
	return true
}

func (p *lyricsPick) reset() { p.state.Set(lyricsPickState{}) }

func (p *lyricsPick) start(track string) {
	p.state.Set(lyricsPickState{on: true, track: track, lines: nil})
}

// chosen are the words of the lines chosen, in the order of the lyrics.
func (p *lyricsPick) chosen() []string {
	lines := p.state.Peek().lines
	keys := make([]int, 0, len(lines))
	for i := range lines {
		keys = append(keys, i)
	}
	slices.Sort(keys)
	out := make([]string, len(keys))
	for n, i := range keys {
		out[n] = lines[i]
	}
	return out
}

// lyricsShareBar is the row above the lyrics of t, while lines of them are
// being chosen, that saves them or stops.
func (s *shell) lyricsShareBar(t media.Track, ly lyrics.Lyrics, where string) {
	k := &s.lk
	pick := &s.lyricPick
	// While the playback controls show over the page, the bar sits below them,
	// offset without taking room from the lyrics under it.
	lift := float32(0)
	if s.nowControls.active && s.nowControls.visible {
		lift = 56
	}
	ui.Show(func() bool { return pick.picking(t.ID) }, func() {
		ui.Row().Key("lyrics-share-"+where).Style(style.Gap(8), style.Align(style.Center), style.Wrap(true), style.Padding(0, 24, 8), style.Position(style.Relative), style.Top(lift), style.ZIndex(2)).Children(func() {
			hint := func() string {
				n := pick.count()
				if n > 0 {
					return locales.LyricsShareChosen(n)
				}
				if onPhone {
					return locales.LyricsShareHintTap()
				}
				return locales.LyricsShareHint()
			}
			ui.Text(hint).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			ui.Show(func() bool { return pick.count() > 0 }, func() {
				save, story := locales.LyricsShareSave(), locales.LyricsShareStory()
				if onPhone {
					save, story = locales.LyricsShareSend(), locales.LyricsShareSendStory()
				}
				s.button("lyrics-share-save-"+where, save, true).OnClick(func() {
					s.saveLyricsCard(t, ly, sharecard.Square)
				})
				s.button("lyrics-share-story-"+where, story, false).OnClick(func() {
					s.saveLyricsCard(t, ly, sharecard.Story)
				})
			})
			s.button("lyrics-share-cancel-"+where, locales.LyricsShareDone(), false).OnClick(func() {
				pick.reset()
			})
		})
	})
}

// pickLine makes the element of line i, which shows text, choose the line
// when clicked, and shows it chosen.
func (s *shell) pickLine(p ui.Element, i int, text string) {
	k := &s.lk
	pick := &s.lyricPick
	p.OnClick(func() {
		pick.toggle(i, text)
	})
	p.Style(
		style.Cursor(style.CursorPointer),
		style.Dynamic(func() style.Attr {
			if pick.has(i) {
				return style.Of(style.Background(k.accent.Alpha(0.2)), style.Radius(k.radiusSm))
			}
			return style.Attr{}
		}),
	)
}

// saveLyricsCard saves the lines chosen of the lyrics ly of t as a card.
func (s *shell) saveLyricsCard(t media.Track, ly lyrics.Lyrics, size sharecard.Size) {
	lines := s.lyricPick.chosen()
	colors := s.lk.cardColors()
	artist := names(t.Artists)
	credit := ""
	switch {
	case ly.Source == "":
	case ly.By == "":
		credit = locales.LyricsShareCredit(ly.Source)
	default:
		credit = locales.LyricsShareCreditBy(ly.Source, ly.By)
	}
	s.keepCard(t.Title, t.Artwork, size, func(cover image.Image, size sharecard.Size) sharecard.Card {
		c := sharecard.Card{Size: size, Colors: colors, Cover: cover, CoverAt: sharecard.CoverFoot}
		for n, text := range lines {
			gap := 30.0
			if n == 0 {
				gap = 0
			}
			c.Lines = append(c.Lines, sharecard.Line{Text: text, Size: 76, Weight: 700, MaxLines: 4, Gap: gap})
		}
		c.Foot = []sharecard.Line{{Text: t.Title, Size: 44, Weight: 700, MaxLines: 2}}
		if artist != "" {
			c.Foot = append(c.Foot, sharecard.Line{Text: artist, Size: 34, Weight: 400, Ink: colors.Muted})
		}
		if credit != "" {
			c.Foot = append(c.Foot, sharecard.Line{Text: credit, Size: 26, Weight: 400, Ink: colors.Muted, MaxLines: 2})
		}
		c.Mark = &sharecard.Mark{Logo: cardLogo(), Name: sharecard.Line{Text: "mixyun", Size: 30, Weight: 700}}
		return c
	})
}

// cardLogo is MixMusic's mark in its pink, as the sidebar shows it beside
// the name, drawn once for the cards that carry it.
var cardLogo = sync.OnceValue(func() image.Image { return brandMark.Image(256, 256, nil) })
