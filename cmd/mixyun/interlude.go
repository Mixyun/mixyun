package main

import (
	"context"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/locales"
	"github.com/mixyun/mixyun/lyrics"
)

const (
	quietLeast         = 8 * time.Second
	quietLead          = 1200 * time.Millisecond
	quietTail          = time.Second
	quietSlot          = 10 * time.Second
	quietCommentRunes  = 140
	quietCommentCount  = 10
	quietFadeDuration  = 260 * time.Millisecond
	quietLyricsOpacity = 0.06
)

func quietSlotIndex(quiets []lyrics.Quiet, at time.Duration) int {
	shown := 0
	for _, quiet := range quiets {
		from, to := quiet.From+quietLead, quiet.To-quietTail
		if at < from {
			return -1
		}
		slots := max(1, int((to-from+quietSlot/2)/quietSlot))
		each := (to - from) / time.Duration(slots)
		if at < to {
			slot := min(int((at-from)/each), slots-1)
			return shown + slot
		}
		shown += slots
	}
	return -1
}

func quietTopComments(items []pluginsources.Comment) []pluginsources.Comment {
	hot := make([]pluginsources.Comment, 0, min(len(items), quietCommentCount))
	for _, comment := range items {
		length := utf8.RuneCountInString(comment.Text)
		if comment.Likes > 0 && length > 0 && length <= quietCommentRunes {
			hot = append(hot, comment)
		}
	}
	slices.SortStableFunc(hot, func(a, b pluginsources.Comment) int {
		switch {
		case a.Likes > b.Likes:
			return -1
		case a.Likes < b.Likes:
			return 1
		default:
			return 0
		}
	})
	return hot[:min(len(hot), quietCommentCount)]
}

func (s *shell) quietComments(t media.Track, lines []lyrics.Line, list ui.Element, k *look, o lyricsOptions, at func() time.Duration, reading func() bool, markRead func()) {
	reg := s.a.PluginSources()
	entry, ok := reg.Get(t.Source)
	if !ok || !entry.Comments {
		return
	}
	quiets := lyrics.Quiets(lines, ms(t.DurationMs), quietLeast)
	if len(quiets) == 0 {
		return
	}
	eligible := ui.NewMemo(func() bool {
		if reading() || s.lyricPick.picking(t.ID) {
			return false
		}
		if o.sheet != nil && (!s.sheetOpenSignal().Get() || s.phone.pages.pageSignal().Get() != sheetLyrics) {
			return false
		}
		if o.stage == nil && s.stageOpenSignal().Get() {
			return false
		}
		return true
	})
	slot := ui.NewMemo(func() int {
		if !eligible.Get() {
			return -1
		}
		return quietSlotIndex(quiets, at())
	})
	commentLoad := ui.NewSignal[*loaded[pluginsources.Comments]](nil)
	ui.Watch(eligible.Get, func(on, _ bool) {
		if !on || commentLoad.Peek() != nil || !entry.Current(reg) || !s.sourceOn(t.Source) {
			return
		}
		key := "plugin-quiet-comments:" + t.ID
		commentLoad.Set(fetch(s, key, func(ctx context.Context) (pluginsources.Comments, error) {
			return reg.TrackComments(ctx, t)
		}))
	})
	comment := ui.NewMemo(func() *pluginsources.Comment {
		s.pluginsRev.Get()
		index, read := slot.Get(), commentLoad.Get()
		if index < 0 || read == nil || !read.ready() || read.err != nil || !read.value.Current(reg) || !s.sourceOn(t.Source) {
			return nil
		}
		hot := quietTopComments(read.value.Items)
		if len(hot) == 0 {
			return nil
		}
		selected := hot[index%len(hot)]
		return &selected
	})
	presence := ui.AnimateTo(func() float32 {
		if comment.Get() != nil {
			return 1
		}
		return 0
	}, ui.Animation{Duration: quietFadeDuration})
	list.Style(ui.LiveOpacity(func() float32 {
		return 1 - (1-quietLyricsOpacity)*presence.Get()
	}))
	visible := func() bool { return comment.Get() != nil }
	list.AccessHidden(visible).IgnoreInput(visible)
	ink, muted := k.text, k.muted
	if o.stage != nil {
		ink, muted = stageInk, stageDim
	}
	ui.Dynamic(func() {
		selected := comment.Get()
		if selected == nil {
			return
		}
		author := selected.Author
		if author == "" {
			author = locales.PluginCommentsAnonymous()
		}
		meta := author
		if selected.Likes > 0 {
			meta += " · " + locales.PluginCommentsLikes(strconv.FormatInt(selected.Likes, 10))
		}
		meta += " · " + entry.Name
		card := ui.Column().Key("quiet-comment").Style(
			style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0),
			style.Justify(style.Center), style.Padding(0, 24), style.Gap(k.tokens().Space3), style.Overflow(style.Clip),
			ui.LiveOpacity(presence), ui.LivePose(func() style.Transform {
				return style.Transform{Y: 12 * (1 - presence.Get())}
			}),
		)
		card.OnClick(func() {
			if !s.openTrackComments(t) {
				markRead()
			}
		})
		card.Children(func() {
			ui.Text(selected.Text).Style(style.FontSize(k.size(1.35)), style.TextColor(ink), style.MaxLines(6))
			ui.Text(meta).Style(style.FontSize(k.smallSize()), style.TextColor(muted), style.MaxLines(1))
		})
	})
}
