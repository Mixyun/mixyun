package main

import (
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/locales"
	"github.com/mixyun/mixyun/lyrics"
)

// The preview in Settings › Lyrics style shows the style and the size of its
// text as the lyrics page will, in small: made-up lines, sung one after
// another in a loop, in the theme's ink, so that the user sees what each
// setting does as it is changed. It follows a made-up song's clock rather
// than the player's.

// previewLines are the made-up lines in English, which the tests count the
// lines the preview shows by; the app sings previewLinesOf.
var previewLines = []string{"Slow wind over the pier", "Lanterns drifting home", "Quiet as the harbour light", "Carry me back to shore"}

// previewLinesOf are the made-up lines, in the app's language.
func previewLinesOf() []string {
	return []string{locales.LyricsPreviewLineOne(), locales.LyricsPreviewLineTwo(), locales.LyricsPreviewLineThree(), locales.LyricsPreviewLineFour()}
}

const (
	// previewLineFor is how long a line of the preview is sung, and
	// previewSung how much of that its words take, one after another: the rest
	// is the ball's, to go on to the next line in.
	previewLineFor = 4000 * time.Millisecond
	previewSung    = 2200 * time.Millisecond
	// previewScale is how much smaller the preview's text is than the
	// page's, and previewHeight how tall the preview is.
	previewScale  = 0.42
	previewHeight = 176
	// previewTick is how often the preview was built anew in immediate mode:
	// as often as the player tells the time. The retained view follows its
	// clock signal instead.
	previewTick = 250 * time.Millisecond
)

// previewWordsOf returns the words of the made-up line of that place in the
// song, which starts as the place's turn comes: line 0 starts at 0, line 1
// previewLineFor after.
// Its words are sung one after another over previewSung, from the line's start.
func previewWordsOf(line int) []lyrics.Word {
	lines := previewLinesOf()
	base := int(time.Duration(line) * previewLineFor / time.Millisecond)
	fields := strings.Fields(lines[line%len(lines)])
	step := previewSung / time.Duration(len(fields))
	out := make([]lyrics.Word, len(fields))
	for j, f := range fields {
		start := time.Duration(j) * step
		out[j] = lyrics.Word{Text: f, StartMs: int(start/time.Millisecond) + base, EndMs: int((start+step*9/10)/time.Millisecond) + base}
	}
	return out
}

// lyricPreview shows the preview: the line sung and the ones around it, in
// the style and size set, in the theme's ink on the theme's surface. It
// follows a clock signal while it is in view.
func (s *shell) lyricPreview() {
	c := ui.Current()
	k := &s.lk
	ls := &s.lyricsView
	if ls.previewAt.IsZero() {
		ls.previewAt = c.Now()
	}
	pos := ui.NewSignal(max(c.Now().Sub(ls.previewAt), 0))
	box := ui.Box().Key("lyric-preview").Style(
		mygostyle.Height(previewHeight), mygostyle.MaxWidth(560), mygostyle.Margin(14, 0),
		mygostyle.Radius(14), mygostyle.Overflow(mygostyle.Clip),
		mygostyle.Background(k.surface2), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.border),
	).Label(locales.LyricsPreviewLabel())
	box.Children(func() {
		var cancelTick func()
		var tick func(now time.Time)
		tick = func(now time.Time) {
			pos.Set(max(now.Sub(ls.previewAt), 0))
			cancelTick = c.After(previewTick, func() {
				if cancelTick != nil {
					tick(c.Now())
				}
			})
		}
		ui.OnCleanup(func() {
			if cancelTick != nil {
				cancelTick()
				cancelTick = nil
			}
		})
		tick(c.Now())
		ui.Dynamic(func() {
			style := s.lyricStyleFor(s.set.LyricsStyle)
			size := k.size(style.size*float32(s.set.LyricsSize)) * previewScale
			ui.DynamicOn(func() int { return int(pos.Get() / previewLineFor) }, func(active int) {
				lines := previewLinesOf()
				n := len(lines)
				ui.Column().Style(mygostyle.Height(previewHeight), mygostyle.Justify(mygostyle.Center), mygostyle.Padding(0, 20)).Children(func() {
					for d := -1; d <= 1; d++ {
						line := active + d
						if line < 0 {
							// Before the first, the last: the preview goes round.
							line += n * (1 + (-line)/n)
						}
						dist := d
						if dist < 0 {
							dist = -dist
						}
						text := lines[line%n]
						ui.Column().Style(
							mygostyle.AlignSelf(mygostyle.Start), mygostyle.Opacity(style.opacity(dist)),
							mygostyle.Scale(lyricFocusScale(dist)),
						).Blur(func() float64 { return float64(style.blurAt(dist) * previewScale) }).Children(func() {
							draw := func() ui.Element {
								e := ui.Text(text).Style(
									mygostyle.Font(style.family), mygostyle.FontSize(size),
									mygostyle.FontWeight(mygostyle.Weight(style.weight)), mygostyle.LineHeight(style.leading),
									mygostyle.TextColor(k.text),
								)
								if d != 0 {
									return e
								}
								return s.sungTextWith(e, text, ui.Font{Family: style.family, Size: size, Weight: style.weight}, k.accent, k.text, previewWordsOf(line), 0, 0,
									sungOptions{stateFn: func() player.State {
										return player.State{Playing: true, Position: pos.Get(), Speed: 1}
									}})
							}
							if d == 0 && style.glow > 0 {
								ui.Box().Children(func() {
									ui.Text(text).Style(
										mygostyle.Font(style.family), mygostyle.FontSize(size),
										mygostyle.FontWeight(mygostyle.Weight(style.weight)), mygostyle.LineHeight(style.leading),
										mygostyle.TextColor(k.accent.Alpha(0.45)),
										mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0),
									).Blur(style.glow * previewScale / 2).PassThrough(true)
									draw()
								})
							} else {
								draw()
							}
						})
					}
				})
			})
		})
	})
}
