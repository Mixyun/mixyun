package main

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/locales"
)

// Your year, a tab of the Stats page, looks back at one calendar year of
// the user's own history: its minutes, top songs, artists and albums, and
// a few moments of it. Save image makes a card of it, as a square or a
// story, with the share cards' renderer (internal/sharecard).

// recapLabel is the name of the tab.
func recapLabel() string { return locales.RecapLabel() }

// recapClock is the time the recap goes by; tests set it.
var recapClock = time.Now

// recapYears lists the years whose recap the user can open, the latest
// first: the past years the history has plays of, and the current year
// from December.
func (s *shell) recapYears() []int {
	now := recapClock()
	var years []int
	for _, y := range s.svc.Collection.RecapYears() {
		if y < now.Year() || y == now.Year() && now.Month() == time.December {
			years = append(years, y)
		}
	}
	return years
}

// recapView is the recap of the year the user chose among years.
func (s *shell) recapView(years []int) {
	k := &s.lk
	if s.recapPick >= len(years) {
		s.recapPick = 0
	}
	if len(years) > 1 {
		labels := make([]string, len(years))
		for i, y := range years {
			labels[i] = strconv.Itoa(y)
		}
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Box().Margin(0, 0, 24).Children(func() { s.chips(labels, nil, &s.recapPick) })
	}
	r := s.svc.Collection.Recap(years[s.recapPick])
	size := k.subtitleSize()
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.RichText(func() {
		ui.Text(locales.RecapYouPlayed(r.Year)).Style(style.FontSize(size), style.FontWeight(300))
		ui.Text(locales.RecapTracksPlayed(r.Plays)).Style(style.FontSize(size), style.FontWeight(400))
		ui.Text(locales.RecapFor()).Style(style.FontSize(size), style.FontWeight(300))
		ui.Text(locales.RecapMinutes(r.Minutes)).Style(style.FontSize(size), style.FontWeight(400))
		ui.Text(locales.RecapPeriod()).Style(style.FontSize(size), style.FontWeight(300))
	}).Style(style.MaxWidth(760)).Margin(0, 0, 32)

	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(24), style.Wrap(true), style.Align(style.Start)).Margin(0, 0, 40).Children(func() {
		songs := make([]recapRow, len(r.TopTracks))
		for i, t := range r.TopTracks {
			songs[i] = recapRow{t.Track.Title, names(t.Track.Artists), t.Plays}
		}
		artists := make([]recapRow, len(r.TopArtists))
		for i, a := range r.TopArtists {
			artists[i] = recapRow{a.Artist.Name, "", a.Plays}
		}
		albums := make([]recapRow, len(r.TopAlbums))
		for i, a := range r.TopAlbums {
			albums[i] = recapRow{a.Album.Name, a.Artist, a.Plays}
		}
		s.recapList(locales.RecapTopSongs(), songs)
		s.recapList(locales.RecapTopArtists(), artists)
		s.recapList(locales.RecapTopAlbums(), albums)
	})

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if facts := recapFacts(r); len(facts) > 0 {
		s.sectionTitle(locales.RecapMoments())
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Style(style.Gap(8)).Margin(0, 0, 40).Children(func() {
			for _, f := range facts {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(f).Style(style.FontSize(k.bodySize()), style.MaxWidth(760))
			}
		})
	}

	s.sectionTitle(locales.RecapShare())
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(0, 0, 24).Children(func() {
		// A phone shares the recap's image through the system's sheet (#911).
		save, story := locales.RecapSaveImage(), locales.RecapSaveStory()
		if onPhone {
			save, story = locales.LyricsShareSend(), locales.LyricsShareSendStory()
		}
		s.button("recap-save", save, true).OnClick(func() {
			s.keepCard(recapFileName(r, sharecard.Square), nil, sharecard.Square, s.recapCard(r))
		})
		s.button("recap-save-story", story, false).OnClick(func() {
			s.keepCard(recapFileName(r, sharecard.Story), nil, sharecard.Story, s.recapCard(r))
		})
	})
}

// recapRow is a row of a ranking: its name, what goes with it and its
// plays.
type recapRow struct {
	name, detail string
	plays        int
}

// recapList shows a ranking, the first row first.
func (s *shell) recapList(title string, rows []recapRow) {
	k := &s.lk
	ui.Column().Style(style.Grow(1), style.Basis(240), style.MinWidth(0), style.Gap(10)).Children(func() {
		s.sectionTitle(title)
		if len(rows) == 0 {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RecapNothingToRank()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			return
		}
		for i, row := range rows {
			ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strconv.Itoa(i+1)).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(20))
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(row.name).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
					detail := locales.RecapPlays(row.plays)
					if row.detail != "" {
						detail = locales.RecapDetail(row.detail, row.plays)
					}
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(detail).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
				})
			})
		}
	})
}

// recapFacts tells the moments of the year in sentences.
func recapFacts(r library.Recap) []string {
	var out []string
	if r.BusiestMonth > 0 {
		month := time.Date(r.Year, r.BusiestMonth, 1, 12, 0, 0, 0, time.Local)
		out = append(out, locales.RecapBusiest(i18n.FormatDate(i18n.Locale(), month, i18n.DateOptions{Skeleton: "MMMM"}), r.BusiestMinutes))
	}
	if r.First != nil {
		out = append(out, locales.RecapBegan(quoted(r.First.Track.Title, names(r.First.Track.Artists)),
			dayMonth(r.First.PlayedAt.In(recapClock().Location()), true)))
	}
	if r.Repeated != nil {
		out = append(out, locales.RecapRepeated(quoted(r.Repeated.Track.Title, names(r.Repeated.Track.Artists)),
			r.Repeated.Plays, recapDay(r.Repeated.Date)))
	}
	if r.NewKnown {
		out = append(out, locales.RecapFound(r.NewArtists))
	}
	return out
}

// quoted writes a song as "Title" by Artist.
func quoted(title, artist string) string {
	if artist == "" {
		return "\u201c" + title + "\u201d"
	}
	return locales.RecapSongBy(title, artist)
}

// recapDay writes a day of the recap as "5 March".
func recapDay(date string) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return dayMonth(t, true)
}

// recapFileName is what the card of r in size is called at first: the
// story's name says so, so that both saved in one folder keep apart.
func recapFileName(r library.Recap, size sharecard.Size) string {
	if size == sharecard.Story {
		return locales.RecapFileNameStory(r.Year)
	}
	return locales.RecapFileName(r.Year)
}

// recapCard builds the card of r in the colours of the current theme: the
// year's minutes and top five songs on a square, and its top artists and
// albums too on a story, which has the room.
func (s *shell) recapCard(r library.Recap) cardBuilder { return recapCardOf(r, s.lk.cardColors()) }

// recapCardOf is recapCard in colors.
func recapCardOf(r library.Recap, colors sharecard.Colors) cardBuilder {
	return func(_ image.Image, size sharecard.Size) sharecard.Card {
		story := size.H > size.W
		metric, titleSize, detailSize, gap := 144.0, 43.0, 29.0, 14.0
		if story {
			metric, titleSize, detailSize, gap = 164, 40, 29, 18
		}
		c := sharecard.Card{
			Size: size, Colors: colors,
			Lines: []sharecard.Line{
				{Text: locales.RecapCardHeading(r.Year), Size: 34, Weight: 600, Ink: colors.Accent},
				{Text: thousands(r.Minutes), Size: metric, Weight: 700, Gap: 10},
				{Text: locales.RecapCardMinutes(r.Plays), Size: 36, Weight: 400, Ink: colors.Muted, MaxLines: 2},
			},
			Mark: &sharecard.Mark{Logo: cardLogo(), Name: sharecard.Line{Text: "Mixyun", Size: 34, Weight: 700}},
		}
		section := func(title string, rows []recapRow) {
			if len(rows) == 0 {
				return
			}
			c.Lines = append(c.Lines, sharecard.Line{Text: strings.ToUpper(title), Size: 32, Weight: 700, Ink: colors.Accent, Gap: 42})
			for i, row := range rows {
				text := fmt.Sprintf("%02d   %s", i+1, row.name)
				plays := locales.RecapPlays(row.plays)
				if row.detail == "" {
					text = fmt.Sprintf("%02d   %s   ·   %s", i+1, plays, row.name)
				}
				c.Lines = append(c.Lines, sharecard.Line{Text: text, Size: titleSize, Weight: 600, Gap: gap})
				if row.detail != "" {
					c.Lines = append(c.Lines, sharecard.Line{Text: plays + "   ·   " + row.detail, Size: detailSize, Weight: 400, Ink: colors.Muted})
				}
			}
		}
		var songs, artists, albums []recapRow
		for _, t := range r.TopTracks {
			songs = append(songs, recapRow{t.Track.Title, names(t.Track.Artists), t.Plays})
		}
		section(locales.RecapTopSongs(), songs)
		if story {
			for _, a := range r.TopArtists {
				artists = append(artists, recapRow{name: a.Artist.Name, plays: a.Plays})
			}
			for _, a := range r.TopAlbums {
				albums = append(albums, recapRow{a.Album.Name, a.Artist, a.Plays})
			}
			section(locales.RecapTopArtists(), artists)
			section(locales.RecapTopAlbums(), albums)
		}
		return c
	}
}
