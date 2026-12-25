package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/locales"
)

var settingsGroups = []struct {
	name func() string
	tabs []string
}{
	{locales.SettingsBasics, []string{"general", "accounts", "appearance"}},
	{locales.SettingsListening, []string{"playback", "audio", "lyrics", "content"}},
	{locales.SettingsData, []string{"sync", "storage"}},
	{locales.SettingsApp, []string{"desktop", "shortcuts", "plugins", "about"}},
}

var settingsTabs = func() []string {
	var tabs []string
	for _, group := range settingsGroups {
		tabs = append(tabs, group.tabs...)
	}
	return tabs
}()

var settingsIcons = map[string]string{
	"general": "settings", "accounts": "user", "appearance": "palette",
	"playback": "play", "audio": "equalizer", "lyrics": "lyrics", "content": "video",
	"sync": "refresh", "storage": "folder", "desktop": "devices", "shortcuts": "edit",
	"plugins": "puzzle", "about": "details",
}

// shownSettingsTabs are the sections of settingsTabs the settings show: on a
// phone, all but On the desktop, whose rows belong to computers (#893), and
// the keyboard's shortcuts.
func shownSettingsTabs() []string {
	if !onPhone {
		return settingsTabs
	}
	return slices.DeleteFunc(slices.Clone(settingsTabs), func(t string) bool { return t == "desktop" || t == "shortcuts" })
}

// settingsTabName names a section of settingsTabs, in the language shown.
func settingsTabName(tab string) string {
	switch tab {
	case "general":
		return locales.SettingsTabGeneral()
	case "appearance":
		return locales.SettingsTabAppearance()
	case "playback":
		return locales.SettingsTabPlayback()
	case "audio":
		return locales.SettingsTabAudio()
	case "lyrics":
		return locales.SettingsTabLyrics()
	case "content":
		return locales.SettingsTabContent()
	case "accounts":
		return locales.SettingsTabAccounts()
	case "sync":
		return locales.SettingsTabSync()
	case "storage":
		return locales.SettingsTabStorage()
	case "plugins":
		return locales.SettingsTabPlugins()
	case "desktop":
		return locales.SettingsTabDesktop()
	case "shortcuts":
		return locales.SettingsTabShortcuts()
	case "about":
		return locales.SettingsTabAbout()
	}
	return tab
}

// settingsPage shows the settings, by section, or, searched for q, what
// every section holds of it.
func (s *shell) settingsPage(tab, q string) {
	c := ui.Current()
	f := &s.find
	// The page the router shows takes the search its location holds, as a
	// link, Back or the palette set it. The one it leaves, which shows
	// beside it a moment, shows its own.
	current := s.pagePath == s.router.Path() && q == s.router.Query("q")
	if current && q != f.route {
		f.query, f.route, f.typedAt = q, q, c.Now()
	}
	tabs := shownSettingsTabs()
	selected := max(slices.Index(tabs, tab), 0)
	f.begin(q, current)
	defer f.end()
	// While the user searches, no section is chosen; choosing one leaves
	// the search.
	pick := selected
	if f.on() {
		pick = -1
	}
	before := pick
	names := make([]string, len(tabs))
	for i, t := range tabs {
		names[i] = settingsTabName(t)
	}
	body := func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MaxWidth(880)).Children(func() {
			s.settingsFileProblem()
			if !f.on() {
				s.sectionSettings(tabs[selected])
				if current {
					f.reveal = "" // a group the section doesn't show
				}
				return
			}
			for _, t := range tabs {
				f.section = t
				s.sectionSettings(t)
			}
			f.section = ""
			if f.found == 0 {
				s.emptyLine(locales.SettingsNoMatch(strings.TrimSpace(q)))
			}
		})
	}
	// The sections list at the page's left where it has the room, under
	// the search box, the two held still while the section scrolls beside
	// them; where it hasn't, they show as a selector over the section, the
	// search box under them, and scroll with it.
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case s.phone.on:
		// A phone's settings are two levels: the sections listed under the
		// search box, followed by the pages the tab bar has no room for, and
		// a section's page, which the section's row opens over the list, as
		// a phone's settings do.
		s.pageScroll(func() {
			if tab != "" && !f.on() {
				section := tabs[selected]
				s.settingsHeading(settingsTabName(section))
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					s.settingsFileProblem()
					s.sectionSettings(section)
				})
				if current {
					f.reveal = ""
				}
				return
			}
			s.settingsHeading(locales.SettingsTitle())
			if tabBarNames(s) {
				ui.Box().Style(style.Height(phoneSearchPadding))
			}
			s.findBox(tab, q, current, 24)
			if f.on() {
				body()
				return
			}
			for _, group := range settingsGroups {
				s.settingsGroupLabel(group.name())
				s.listGroup(func() {
					for _, section := range group.tabs {
						if slices.Contains(tabs, section) {
							s.listRow("settings-"+section, s.lk.sentence(settingsTabName(section)), icon(settingsIcons[section]), settingsPath(section, ""))
						}
					}
				})
			}
			s.phoneMoreGroup()
		})
	case s.settingsHasSide():
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			s.settingsSide(tab, q, current, tabs, &pick)
			s.pageScroll(func() {
				title := names[selected]
				if f.on() {
					title = locales.SettingsTitle()
				}
				s.settingsHeading(title)
				body()
			})
		})
	default:
		s.pageScroll(func() {
			s.settingsHeading(locales.SettingsTitle())
			choice := names[selected]
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			if s.selectOf(&choice, names).Label(locales.SettingsTitle()).Style(style.Width(style.Fill)).Margin(0, 0, 12).Changed() {
				pick = slices.Index(names, choice)
			}
			s.findBox(tab, q, current, s.lk.tokens().Space4)
			body()
		})
	}
	if pick != before {
		s.router.Replace(settingsPath(tabs[pick], ""))
	}
	if current {
		s.findTell()
	}
}

func (s *shell) settingsHeading(title string) {
	k := &s.lk
	s.headTitle = locales.SettingsTitle()
	if s.phone.on {
		s.headTitle = k.sentence(title)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !tabBarNames(s) {
		// TODO(mygo 1.0): .FontSize(k.size(1.875)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		heading := ui.Text(k.words(k.sentence(title))).Style(style.FontSize(k.size(1.875)), style.FontWeight(650)).Padding(12, 0, 20)
		if !s.phone.on {
			tok := k.tokens()
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
			heading.Font(k.display).FontWeight(k.displayWeight()).FontSize(tok.TypeTitle).TextColor(k.text).Padding(tok.Space3, 0, tok.Space4)
		}
	}
}

func (s *shell) settingsGroupLabel(title string) {
	// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Text(s.lk.sentence(title)).Style(style.FontSize(s.lk.smallSize()), style.FontWeight(600), style.TextColor(s.lk.muted)).Padding(8, 12, 6)
}

// Widen the search field with the text, keeping room for the section body.
func (s *shell) settingsSideWidth() float32 {
	return min(264, max(184, s.lk.size(11.5)))
}

func (s *shell) settingsHasSide() bool {
	return !s.phone.on && s.paneWidth() >= s.settingsSideWidth()+max(496, s.lk.size(30))
}

func (s *shell) settingsBodyWidth() float32 {
	c := ui.Current()
	k := &s.lk
	w := s.paneWidth() - 2*k.gutter
	if s.settingsHasSide() {
		theme := c.Theme()
		w -= s.settingsSideWidth() + k.gutter + theme.ScrollbarStyle.Resolve(theme).TrackWidth + 4
	}
	w = min(880, w)
	if k.cards {
		w -= 4 * k.cardPad()
	}
	return w
}

// settingsSide is the column at the page's left where the settings list
// their sections, names, the chosen one, *selected, filled, under the box
// that searches them, as wide. It stays where it is while the section
// scrolls, and its list scrolls on its own in a window too short for it.
func (s *shell) settingsSide(tab, q string, current bool, tabs []string, selected *int) {
	c := ui.Current()
	theme := c.Theme()
	scrollbarRoom := theme.ScrollbarStyle.Resolve(theme).TrackWidth + 4
	width := s.settingsSideWidth()
	// TODO(mygo 1.0): .Width(width + scrollbarRoom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin(s.lk.gutter) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.Width(width+scrollbarRoom), style.NoShrink(true), style.MinHeight(0), style.Margin(0, 0, 0, s.lk.gutter)).
		Padding(settingsSideTop, 0, settingsSideInset).Children(func() {
		// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(width)).Children(func() {
			s.findBox(tab, q, current, 16)
		})
		// TODO(mygo 1.0): .PaddingEnd(scrollbarRoom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingEnd(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Key("settings-sections").Style(style.Grow(1), style.MinHeight(0), style.PaddingEnd(scrollbarRoom)).Children(func() {
			s.sectionTabs(tabs, selected)
		})
	})
}

// settingsSideTop is how far the search box over the settings' sections
// list is from the page's top, and settingsSideInset how far the list
// stays from its bottom.
const (
	settingsSideTop   = 16
	settingsSideInset = 16
)

// sectionTabs are the tabs of settingsSections.
func (s *shell) sectionTabs(tabs []string, selected *int) {
	k := &s.lk
	ui.Column().Style(style.Gap(2)).Role(ui.RoleTabList).Label(locales.SettingsTitle()).Children(func() {
		for i, section := range tabs {
			for _, group := range settingsGroups {
				if slices.Contains(group.tabs, section) && (i == 0 || !slices.Contains(group.tabs, tabs[i-1])) {
					s.settingsGroupLabel(group.name())
					break
				}
			}
			name := k.sentence(settingsTabName(section))
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Height(max(36, k.bodySize()+20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := s.buttonBase().Role(ui.RoleTab).Label(name).AccessSelected(i == *selected).TabStop(!s.find.on()).
				Style(style.Height(max(36, k.bodySize()+20)), style.Padding(0, 12, 0, 12), style.Gap(10), style.Justify(style.Start), style.Align(style.Center), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer))
			fill, ink := style.Color{}, k.text.Alpha(0.75)
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case i == *selected:
				fill, ink = k.selected, k.selectedText
			case b.Pressed():
				fill, ink = k.surface3, k.text
			case b.Hovered():
				fill, ink = k.surface2, k.text
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(fill)
			// TODO(mygo 1.0): this handler changes *selected, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				*selected = i
			})
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon(settingsIcons[section])).Style(style.FontSize(16), style.TextColor(ink), style.NoShrink(true))
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(name).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0)).Tooltip(name)
			})
		}
	})
}

// advancedOf is the place of the groups of section that few change, which
// fold under Advanced at its foot.
func advancedOf(section string) string { return section + " › advanced" }

// sectionSettings builds sections of the settings, one after another:
// their groups, then those of each under one Advanced, folded unless the
// user opened the fold. The search looks through the folded groups too.
func (s *shell) sectionSettings(sections ...string) {
	var advanced []string
	for _, section := range sections {
		s.settingsOf(section)
		if place := advancedOf(section); len(settingsParts[place]) > 0 {
			advanced = append(advanced, place)
		}
	}
	if len(advanced) == 0 {
		return
	}
	f := &s.find
	if f.on() {
		f.advanced = true
		for _, place := range advanced {
			s.settingsOf(place)
		}
		f.advanced = false
		return
	}
	k := &s.lk
	open := s.set.AdvancedSettings
	label := locales.SettingsAdvanced()
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	b := s.buttonBase().Label(label).Expanded(open).Style(style.Gap(8), style.Height(36), style.AlignSelf(style.Start), style.Cursor(style.CursorPointer)).Margin(0, 0, 16)

	ink := k.muted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		ink = k.text
	}
	// TODO(mygo 1.0): this handler changes s.set.AdvancedSettings, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		s.set.AdvancedSettings = !open
		s.save()
	})
	b.Children(func() {
		chevron := "chevronRight"
		if open {
			chevron = "chevronDown"
		}
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon(chevron)).Style(style.FontSize(16), style.TextColor(ink))
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.sentence(label)).Style(style.FontSize(k.bodySize()), style.TextColor(ink))
	})
	if open {
		for _, place := range advanced {
			s.settingsOf(place)
		}
	}
}

// A settingsPart is a part of a place of the settings page, which builds
// from its feature's file: a group of a section, or a row of a group whose
// rows register.
type settingsPart struct {
	order int
	build func(*shell)
}

// settingsParts are the parts of each place of the settings page, in their
// order, as addSettings registered them.
var settingsParts = map[string][]settingsPart{}

// addSettings registers build as a part of place on the settings page, at
// order among place's parts. A place is a section, by its tab's name in
// settingsTabs, as "playback", or a group whose rows register, which names
// its section first, as soundRows: "playback › Sound". Each part registers
// from its feature's own file, in an init function, so that a new setting
// edits only that file: orders go by tens, for a new part to slot in
// between, and two parts of a place can't share one.
func addSettings(place string, order int, build func(*shell)) {
	if section, _, _ := strings.Cut(place, " › "); !slices.Contains(settingsTabs, section) {
		panic("settings: " + place + " is in no section")
	}
	settingsParts[place] = withPart(settingsParts[place], place, order, build)
}

// withPart is parts, the parts of place in their order, with build at
// order among them.
func withPart(parts []settingsPart, place string, order int, build func(*shell)) []settingsPart {
	i, taken := slices.BinarySearchFunc(parts, order, func(p settingsPart, order int) int { return cmp.Compare(p.order, order) })
	if taken {
		panic(fmt.Sprintf("settings: two parts of %s at %d", place, order))
	}
	return slices.Insert(parts, i, settingsPart{order, build})
}

// settingsOf builds the parts of place, in their order: a section of the
// settings, or the rows of a group.
func (s *shell) settingsOf(place string) {
	for _, p := range settingsParts[place] {
		p.build(s)
	}
}

// save keeps what the controls changed of the settings: only that, so
// that an edit of settings.json that applied since refresh read them, which
// the window doesn't show until its refresh runs, stays.
func (s *shell) save() {
	next := s.set.Clean()
	if _, err := s.svc.Preferences.Change(s.base, next); err != nil {
		s.notes = append(s.notes, noticeOf(err))
		return
	}
	s.resetSuggestionSources(s.base, next)
	s.base = next
}

// group titles a set of rows.
func (s *shell) group(title string, rows func()) { s.groupWith(title, nil, rows) }

// groupWith titles a set of rows, with links to what relates to them.
// While the user searches the settings, it shows what the search finds of
// them (findGroup).
func (s *shell) groupWith(title string, links, rows func()) {
	k := &s.lk
	f := &s.find
	if f.on() {
		s.findGroup(title, links, rows)
		return
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	g := ui.Column().Margin(0, 0, k.sections())
	if !k.phone {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		g.Margin(0, 0, k.tokens().Space5)
	}
	// The group a search's link showed in its section comes into view.
	if f.reveal != "" && f.reveal == title && f.current {
		f.reveal = ""
		// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
		g.ScrollIntoView()
	}
	g.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if k.phone {
			// A phone's group: its title small over a card.
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Row().Margin(0, 0, 8).Style(style.Padding(0, 12, 0, 12), style.Gap(16)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.words(title)).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0))
				if links != nil {
					ui.Row().Style(style.Gap(16), style.NoShrink(true)).Children(links)
				}
			})
		} else {
			s.sectionHead(title, links)
		}
		group := ui.Column().Dividers(style.Rule{Width: 1, Color: k.border})
		if k.phone {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			group.Background(k.surface).Radius(k.radiusSm+max(8, 0.75*k.gap)).Padding(0, 16)
		} else if k.cards {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			group.Background(k.surface).Radius(k.radiusSm+k.cardPad()).Padding(4, 2*k.cardPad())
		}
		group.Children(rows)
	})
}

// row is a setting: its title and description, and its control. The
// search of the settings finds it by them, and by words.
func (s *shell) row(title, description string, control func(), words ...string) {
	if !s.find.on() {
		s.rowOf(title, description, control)
		return
	}
	if s.findable(title, description, words...) {
		s.show(func() { s.rowOf(title, description, control) })
	}
}

// rowOf builds a setting's row. A phone shows only the value its
// description states (phoneNote), not what the setting does.
func (s *shell) rowOf(title, description string, control func()) {
	k := &s.lk
	if k.phone {
		description = phoneNote(description)
	}
	s.settingRow(func(text ui.Element) {
		text.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			label := ui.Text(title).Style(style.FontSize(k.bodySize()))
			if !k.phone {
				k.labelWeight(label)
			}
			if description != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(description).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
		})
	}, control)
}

// phoneNote is what a phone shows of a row's description: its first
// sentence where a figure in it states a value, as the songs the cache
// keeps and their size, or the version, and nothing of an explanation.
// shortcut: a sentence with a figure counts as a value, whatever it says;
// give rows a value of their own if an explanation with a figure shows.
func phoneNote(description string) string {
	first, _, _ := strings.Cut(description, "。")
	first, _, _ = strings.Cut(first, ". ")
	if !strings.ContainsAny(first, "0123456789") {
		return ""
	}
	return strings.TrimSuffix(first, ".")
}

// settingRow lays a row of the settings out: its text, which text builds
// in the column it gets, and its control. Beside each other in a wide
// window; in one as narrow as a phone's (#978), the control goes under the
// text, at its start, unless it fits beside the text's three quarters of
// the row, as one switch does, which phones' settings keep beside their
// titles. The text then takes the row's width, rather than wrapping in a
// column a few words wide.
func (s *shell) settingRow(text func(ui.Element), control func()) {
	c := ui.Current()
	tok := s.lk.tokens()
	// TODO(mygo 1.0): .Gap(tok.Space4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(tok.Space3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(style.Gap(tok.Space4), style.Padding(tok.Space3, 0))
	if s.phone.on {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		row.Gap(24).Padding(14, 0)
	}
	col := func() ui.Element { return ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)) }
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if w, _ := c.Size(); w < phoneWidth || !s.phone.on && s.settingsBodyWidth() < s.lk.size(23) {
		// TODO(mygo 1.0): .Wrap is an attribute now: put s.Wrap(true) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .GapY is an attribute now: put s.GapY(…) in the element's Style, given a signal or a function of the state
		row.GapY(10).Wrap()
		col = func() ui.Element {
			return ui.Column().Style(style.Basis(0), style.Grow(1), style.MinWidth(style.Percent(75)), style.Gap(4))
		}
	}
	row.Children(func() {
		text(col())
		ui.Row().Style(style.NoShrink(true), style.Gap(8)).Children(control)
	})
}

// draft is the text of a setting's input, until the user is done with it.
type draft struct {
	text    string
	focused bool
}

// settingInput is a text input of a setting that holds saved: the user's
// text is a draft until they press Enter or leave the input, when commit
// takes it, trimmed. Until they edit it, it shows the setting.
func (s *shell) settingInput(key, saved string, commit func(string)) (ui.Element, *draft) {
	d := s.drafts[key]
	if d == nil {
		d = &draft{text: saved}
		s.drafts[key] = d
	}
	// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.text in a *ui.Signal and pass it
	in := ui.TextInput(&d.text).Key(key)
	if kind, ok := settingKeyboards[key]; ok {
		keyboard(in, kind)
	}
	focused := in.Focused()
	// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
	switch {
	case in.Submitted() || (d.focused && !focused):
		if v := strings.TrimSpace(d.text); v != saved {
			commit(v)
		}
	case !focused:
		d.text = saved
	}
	d.focused = focused
	return in, d
}

// rowWith is a row whose description describe builds, with links say.
// The search of the settings finds it by its title, and by words, which
// say what describe does.
func (s *shell) rowWith(title string, describe, control func(), words ...string) {
	if !s.findable(title, "", words...) {
		return
	}
	k := &s.lk
	s.show(func() {
		s.settingRow(func(text ui.Element) {
			text.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(k.bodySize()))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.RichText(func() { describe() }).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
		}, control)
	})
}

// hint is a muted paragraph among a group's rows, which a phone leaves
// out, to keep its settings short.
func (s *shell) hint(text string) {
	if s.lk.phone {
		return
	}
	s.found("", text, func() {
		// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.Padding(12, 0), style.MaxWidth(720))
	})
}

// problems tells of the add-ons of a kind that didn't load.
func (s *shell) problems(kind addons.Kind) {
	what := "theme"
	if kind == addons.KindPlugin {
		what = "plugin"
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, p := range s.inv.Problems {
		if p.Kind == kind {
			text := locales.SettingsAddonProblem(what, p.Folder, p.Error)
			s.found("", text, func() {
				// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(s.lk.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0))
			})
		}
	}
}

// openFolder opens the folder of the add-ons of a kind.
func (s *shell) openFolder(kind addons.Kind) {
	if err := s.svc.Addons.OpenFolder(kind); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}
