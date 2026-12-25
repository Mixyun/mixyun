package main

import (
	"strconv"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The preview in Settings › Appearance › Lyrics style shows the style, the
// size of its text, the ball and its motion between lines as the full-screen
// lyrics will, in small: made-up lines, sung one after another in a loop,
// over the ground of the cover that plays, so that the user sees what each
// setting does as it is changed. It draws its lines as the stage does
// (stageLineView), and follows a made-up song's clock rather than the
// player's: a clock that goes on from line to line, as the ball's flight from
// one line to the next needs.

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
	// stage's, and previewHeight how tall the preview is.
	previewScale  = 0.36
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
// the style and size set, with the ball if it's on, on the ground of the
// cover playing. It follows a clock signal while it is in view.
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
		mygostyle.Radius(14), mygostyle.Overflow(mygostyle.Clip), mygostyle.Background(mygostyle.RGB(0, 0, 0)),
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
		ui.DynamicOn(func() string {
			cur, ok := s.currentTrack()
			if !ok || len(cur.Artwork) == 0 {
				return ""
			}
			return artworkURL(cur.Artwork, 64)
		}, func(art string) {
			var b *ui.Bitmap
			if art != "" {
				b = s.art.get(art, 64)
			}
			accent := k.accent
			lyricStyle := lyricStyleOf(s.set.LyricsStyle)
			box.Draw(func(p *ui.Painter, r ui.Rect) { paintStageGround(p, r, b, accent, lyricStyle.scrim) })
			ball := s.lyricsBallOn()
			ui.DynamicOn(func() int { return int(pos.Get() / previewLineFor) }, func(active int) {
				lines := previewLinesOf()
				n := len(lines)
				style := lyricStyleOf(s.set.LyricsStyle)
				ui.Column().Style(mygostyle.Height(previewHeight), mygostyle.Justify(mygostyle.Center), mygostyle.Padding(0, 14)).Children(func() {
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
						v := stageLineView{
							style: style, scale: previewScale, text: lines[line%n], key: "preview-" + strconv.Itoa((line%n+n)%n),
							opacity: style.opacity(dist), blur: style.blurAt(dist), ball: ball,
						}
						if d == 0 {
							v.words, v.active = previewWordsOf(line), true
							v.stateFn = func() player.State {
								return player.State{Playing: true, Position: pos.Get(), Speed: 1}
							}
							if ball {
								v.rig, v.line, v.motion = &ls.previewBall, line, s.set.LyricsBallMotion
								next := previewWordsOf(line + 1)
								v.next = ballNext{ok: true, text: lines[(line+1)%n], word: next[0]}
							}
						}
						s.stageLineView(v)
					}
				})
				if ball {
					// The ball flies over the lines, inside the preview.
					ballOverlay(&ls.previewBall)
				}
			})
		})
	})
}
