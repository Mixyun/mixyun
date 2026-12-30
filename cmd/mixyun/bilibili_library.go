package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/locales"
)

var bilibiliSource = media.PluginSource("bilibili", "bilibili")

type bilibiliGroup struct {
	key, title string
	lists      []media.Playlist
}

// Keep the original Home key for created folders. Both keys end in
// :personal-playlists so Home associates them with the same library load.
func bilibiliGroups(lists []media.Playlist) []bilibiliGroup {
	created := bilibiliGroup{key: string(bilibiliSource) + ":personal-playlists", title: locales.LibraryBilibiliCreated()}
	subscribed := bilibiliGroup{key: string(bilibiliSource) + ":subscriptions:personal-playlists", title: locales.LibraryBilibiliSubscriptions()}
	for _, p := range lists {
		if p.Mine {
			created.lists = append(created.lists, p)
		} else {
			subscribed.lists = append(subscribed.lists, p)
		}
	}
	var groups []bilibiliGroup
	for _, group := range []bilibiliGroup{created, subscribed} {
		if len(group.lists) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

func (s *shell) bilibiliSection(group bilibiliGroup) {
	k := &s.lk
	ui.Column().Key(group.key).Style(style.Margin(k.gap, 0, k.gap)).Children(func() {
		caption := func() {
			text := count(len(group.lists))
			if !s.phone.on {
				text = sourceName(bilibiliSource) + " · " + text
			}
			ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.NoShrink(true))
		}
		if s.phone.on {
			ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Margin(0, 0, 8)).Children(func() {
				ui.Text(k.words(group.title)).Style(style.FontSize(k.subtitleSize()), style.FontWeight(600), style.TextColor(k.text), style.Grow(1), style.MinWidth(0), style.MaxLines(2))
				caption()
			})
			s.phoneMixList([][]media.Playlist{group.lists}, false)
			return
		}
		s.sectionHead(group.title, caption)
		s.tileWrap(func() {
			for _, p := range group.lists {
				s.playlistCard("mix-"+p.ID, p, false, nil)
			}
		})
	})
}
