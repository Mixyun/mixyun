package main

import (
	"errors"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

func findStyle(styles []app.RoamStyle, id int64) (app.RoamStyle, bool) {
	for _, style := range styles {
		if style.ID == id {
			return style, true
		}
		if child, ok := findStyle(style.Children, id); ok {
			return child, true
		}
	}
	return app.RoamStyle{}, false
}

func (s *shell) roamStylesPage(c *ui.Context, native string) {
	const key = "roam-styles"
	s.keepFresh(key, 24*time.Hour)
	res := fetch(s, key, s.svc.Catalog.RoamStyles)
	styles := res.value
	title := locales.RoamStyles()
	id, _ := strconv.ParseInt(native, 10, 64)
	selected, found := findStyle(styles, id)
	if found {
		title, styles = selected.Name, selected.Children
	}
	s.pageScroll(c, func() {
		s.pageHeader(c, title, nil, nil)
		if !res.done {
			s.loading(c)
			return
		}
		if res.err != nil {
			err := res.err
			if errors.Is(err, app.ErrRoamStylesEmpty) {
				err = errors.New(locales.RoamStylesEmpty())
			}
			s.problem(c, err, func() { s.forget(key) })
			return
		}
		if found && s.button(c, "play-style", locales.TilesPlay(title), true).Margin(0, 0, 16).Clicked() {
			s.roam(selected.Tag(), title)
		}
		ui.Grid(c.Key(key + ":" + native)).Columns(s.moodColumns(c)).GapX(10).GapY(10).Children(func() {
			for i, style := range styles {
				tileKey := "roam-style-" + strconv.FormatInt(style.ID, 10)
				if len(style.Children) > 0 {
					if s.moodTile(c, tileKey, i%4, style.Name+" ›", style.Name) {
						s.navigate("/roam/styles/" + strconv.FormatInt(style.ID, 10))
					}
				} else if s.moodTile(c, tileKey, i%4, style.Name, locales.TilesPlay(style.Name)) {
					s.roam(style.Tag(), style.Name)
				}
			}
		})
	})
}
