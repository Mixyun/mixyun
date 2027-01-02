package main

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/locales"
	"github.com/mixyun/mixyun/lyrics"
)

// A line-only timestamp marks the start, so allow six seconds for singing.
// Leave a second to see the next cue and at least five to read a comment.
func interludeSlot(lines []lyrics.Line, i int, at time.Duration) int {
	if i < 0 || i+1 >= len(lines) {
		return -1
	}
	line := lines[i]
	start := ms(line.TimeMs)
	switch {
	case len(line.Words) > 0:
		for _, word := range line.Words {
			start = max(start, ms(word.EndMs))
		}
	case strings.Trim(line.Text, " ♪♫♬\t") != "":
		start += 6 * time.Second
	case i == 0:
		return -1
	}
	end := ms(lines[i+1].TimeMs) - time.Second
	if end-start < 5*time.Second || at < start || at >= end {
		return -1
	}
	// Keep the previous comment if a new one would only flash briefly.
	return int((min(at, end-5*time.Second) - start) / (8 * time.Second))
}

func (s *shell) interludeComments(t media.Track, lines []lyrics.Line, list ui.Element, k *look, o lyricsOptions, active func() int, at func() time.Duration, reading func() bool, markRead func()) {
	reg := s.a.PluginSources()
	entry, ok := reg.Get(t.Source)
	if !ok || !entry.Comments {
		return
	}
	slot := ui.NewMemo(func() int {
		if reading() || s.lyricPick.picking(t.ID) {
			return -1
		}
		if o.sheet != nil && (!s.sheetOpenSignal().Get() || s.phone.pages.pageSignal().Get() != sheetLyrics) {
			return -1
		}
		if o.stage == nil && s.stageOpenSignal().Get() {
			return -1
		}
		return interludeSlot(lines, active(), at())
	})
	result := ui.NewSignal[*pluginsources.Comments](nil)
	window := ui.Current()
	var cancel context.CancelFunc
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Watch(slot.Get, func(index, _ int) {
		if index < 0 || cancel != nil || !entry.Current(reg) || !s.sourceOn(t.Source) {
			return
		}
		ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		cancel = stop
		go func() {
			page, err := reg.TrackComments(ctx, t)
			if err != nil || len(page.Items) == 0 {
				stop()
				return
			}
			window.Post(func() {
				defer stop()
				if ctx.Err() == nil && page.Current(reg) {
					result.Set(&page)
				}
			})
		}()
	})
	comment := ui.NewMemo(func() *pluginsources.Comment {
		s.pluginsRev.Get()
		index, page := slot.Get(), result.Get()
		if index < 0 || page == nil || !page.Current(reg) {
			return nil
		}
		if !s.sourceOn(t.Source) {
			return nil
		}
		return &page.Items[index%len(page.Items)]
	})
	list.Style(ui.LiveOpacity(func() float32 {
		if comment.Get() != nil {
			return 0
		}
		return 1
	}))
	visible := func() bool { return comment.Get() != nil }
	list.AccessHidden(visible).IgnoreInput(visible)
	ink, muted := k.text, k.muted
	if o.stage != nil {
		ink, muted = stageInk, stageDim
	}
	ui.Dynamic(func() {
		c := comment.Get()
		if c == nil {
			return
		}
		author := c.Author
		if author == "" {
			author = locales.PluginCommentsAnonymous()
		}
		panel := ui.Column().Key("interlude-comment").Style(
			style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0),
			style.Justify(style.Center), style.Padding(0, 24), style.Gap(k.tokens().Space3), style.Overflow(style.Clip),
		)
		panel.OnClick(markRead)
		panel.Children(func() {
			ui.Text(c.Text).Style(style.FontSize(k.size(1.35)), style.TextColor(ink), style.MaxLines(4))
			ui.Text(author+" · "+entry.Name).Style(style.FontSize(k.smallSize()), style.TextColor(muted), style.MaxLines(1))
		})
	})
}
