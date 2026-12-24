package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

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
	{locales.SettingsApp, []string{"desktop", "shortcuts", "plugins", "assistants", "about"}},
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
	"plugins": "puzzle", "assistants": "assistants", "about": "details",
}

// shownSettingsTabs are the sections of settingsTabs the settings show: on a
// phone, all but On the desktop and AI assistants, whose rows belong to
// computers (#893), and the keyboard's shortcuts.
func shownSettingsTabs() []string {
	if !onPhone {
		return settingsTabs
	}
	return slices.DeleteFunc(slices.Clone(settingsTabs), func(t string) bool { return t == "desktop" || t == "shortcuts" || t == "assistants" })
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
	case "assistants":
		return locales.SettingsTabAssistants()
	case "shortcuts":
		return locales.SettingsTabShortcuts()
	case "about":
		return locales.SettingsTabAbout()
	}
	return tab
}

// settingsPage shows the settings, by section, or, searched for q, what
// every section holds of it.
func (s *shell) settingsPage(c *ui.Context, tab, q string) {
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
		ui.Column(c).Grow(1).MinWidth(0).MaxWidth(880).Children(func() {
			s.settingsFileProblem(c)
			if !f.on() {
				s.sectionSettings(c, tabs[selected])
				if current {
					f.reveal = "" // a group the section doesn't show
				}
				return
			}
			for _, t := range tabs {
				f.section = t
				s.sectionSettings(c, t)
			}
			f.section = ""
			if f.found == 0 {
				s.emptyLine(c, locales.SettingsNoMatch(strings.TrimSpace(q)))
			}
		})
	}
	// The sections list at the page's left where it has the room, under
	// the search box, the two held still while the section scrolls beside
	// them; where it hasn't, they show as a selector over the section, the
	// search box under them, and scroll with it.
	switch {
	case s.phone.on:
		// A phone's settings are two levels: the sections listed under the
		// search box, followed by the pages the tab bar has no room for, and
		// a section's page, which the section's row opens over the list, as
		// a phone's settings do.
		s.pageScroll(c, func() {
			if tab != "" && !f.on() {
				section := tabs[selected]
				s.settingsHeading(c, settingsTabName(section))
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					s.settingsFileProblem(c)
					s.sectionSettings(c, section)
				})
				if current {
					f.reveal = ""
				}
				return
			}
			s.settingsHeading(c, locales.SettingsTitle())
			if tabBarNames(s, c) {
				ui.Box(c).Height(phoneSearchPadding)
			}
			s.findBox(c, tab, q, current, 24)
			if f.on() {
				body()
				return
			}
			for _, group := range settingsGroups {
				s.settingsGroupLabel(c, group.name())
				s.listGroup(c, func() {
					for _, section := range group.tabs {
						if slices.Contains(tabs, section) {
							s.listRow(c, "settings-"+section, s.lk.sentence(settingsTabName(section)), icon(settingsIcons[section]), settingsPath(section, ""))
						}
					}
				})
			}
			s.phoneMoreGroup(c)
		})
	case s.settingsHasSide(c):
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			s.settingsSide(c, tab, q, current, tabs, &pick)
			s.pageScroll(c, func() {
				title := names[selected]
				if f.on() {
					title = locales.SettingsTitle()
				}
				s.settingsHeading(c, title)
				body()
			})
		})
	default:
		s.pageScroll(c, func() {
			s.settingsHeading(c, locales.SettingsTitle())
			choice := names[selected]
			if s.selectOf(c.Key("settings-section"), &choice, names).Label(locales.SettingsTitle()).FillWidth().Margin(0, 0, 12).Changed() {
				pick = slices.Index(names, choice)
			}
			s.findBox(c, tab, q, current, s.lk.tokens().Space4)
			body()
		})
	}
	if pick != before {
		s.router.Replace(settingsPath(tabs[pick], ""))
	}
	if current {
		s.findTell(c)
	}
}

func (s *shell) settingsHeading(c *ui.Context, title string) {
	k := &s.lk
	s.headTitle = locales.SettingsTitle()
	if s.phone.on {
		s.headTitle = k.sentence(title)
	}
	if !tabBarNames(s, c) {
		heading := ui.Text(c, k.words(k.sentence(title))).FontSize(k.size(1.875)).FontWeight(650).Padding(12, 0, 20)
		if !s.phone.on {
			tok := k.tokens()
			heading.Font(k.display).FontWeight(k.displayWeight()).FontSize(tok.TypeTitle).TextColor(k.text).Padding(tok.Space3, 0, tok.Space4)
		}
	}
}

func (s *shell) settingsGroupLabel(c *ui.Context, title string) {
	ui.Text(c, s.lk.sentence(title)).FontSize(s.lk.smallSize()).FontWeight(600).TextColor(s.lk.muted).Padding(8, 12, 6)
}

// Widen the search field with the text, keeping room for the section body.
func (s *shell) settingsSideWidth() float32 {
	return min(264, max(184, s.lk.size(11.5)))
}

func (s *shell) settingsHasSide(c *ui.Context) bool {
	return !s.phone.on && s.paneWidth(c) >= s.settingsSideWidth()+max(496, s.lk.size(30))
}

func (s *shell) settingsBodyWidth(c *ui.Context) float32 {
	k := &s.lk
	w := s.paneWidth(c) - 2*k.gutter
	if s.settingsHasSide(c) {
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
func (s *shell) settingsSide(c *ui.Context, tab, q string, current bool, tabs []string, selected *int) {
	theme := c.Theme()
	scrollbarRoom := theme.ScrollbarStyle.Resolve(theme).TrackWidth + 4
	width := s.settingsSideWidth()
	ui.Column(c).Width(width+scrollbarRoom).Shrink(0).MinHeight(0).Margin(0, 0, 0, s.lk.gutter).
		Padding(settingsSideTop, 0, settingsSideInset).Children(func() {
		ui.Column(c).Width(width).Children(func() {
			s.findBox(c, tab, q, current, 16)
		})
		ui.Scroll(c.Key("settings-sections")).Grow(1).MinHeight(0).PaddingEnd(scrollbarRoom).Children(func() {
			s.sectionTabs(c, tabs, selected)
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
func (s *shell) sectionTabs(c *ui.Context, tabs []string, selected *int) {
	k := &s.lk
	ui.Column(c).Gap(2).Role(ui.RoleTabList).Label(locales.SettingsTitle()).Children(func() {
		for i, section := range tabs {
			for _, group := range settingsGroups {
				if slices.Contains(group.tabs, section) && (i == 0 || !slices.Contains(group.tabs, tabs[i-1])) {
					s.settingsGroupLabel(c, group.name())
					break
				}
			}
			name := k.sentence(settingsTabName(section))
			b := s.buttonBase(c.Key("section-" + section)).Role(ui.RoleTab).Label(name).AccessSelected(i == *selected).TabStop(!s.find.on()).
				Height(max(36, k.bodySize()+20)).PaddingX(12).Gap(10).Justify(ui.Start).AlignItems(ui.Center).Radius(k.radiusSm).Cursor(ui.CursorPointer)
			fill, ink := ui.Color{}, k.text.Alpha(0.75)
			switch {
			case i == *selected:
				fill, ink = k.selected, k.selectedText
			case b.Pressed():
				fill, ink = k.surface3, k.text
			case b.Hovered():
				fill, ink = k.surface2, k.text
			}
			b.Background(fill)
			if b.Clicked() {
				*selected = i
			}
			b.Children(func() {
				ui.Icon(c, icon(settingsIcons[section])).FontSize(16).TextColor(ink).Shrink(0)
				ui.Text(c, name).FontSize(k.bodySize()).TextColor(ink).SingleLine().MinWidth(0).Tooltip(name)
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
func (s *shell) sectionSettings(c *ui.Context, sections ...string) {
	var advanced []string
	for _, section := range sections {
		s.settingsOf(c, section)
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
			s.settingsOf(c, place)
		}
		f.advanced = false
		return
	}
	k := &s.lk
	open := s.set.AdvancedSettings
	label := locales.SettingsAdvanced()
	b := s.buttonBase(c.Key("advanced-"+sections[0])).Label(label).Expanded(open).Gap(8).Height(36).Margin(0, 0, 16).
		AlignSelf(ui.Start).Cursor(ui.CursorPointer)
	ink := k.muted
	if b.Hovered() {
		ink = k.text
	}
	if b.Clicked() {
		s.set.AdvancedSettings = !open
		s.save()
	}
	b.Children(func() {
		chevron := "chevronRight"
		if open {
			chevron = "chevronDown"
		}
		ui.Icon(c, icon(chevron)).FontSize(16).TextColor(ink)
		ui.Text(c, k.sentence(label)).FontSize(k.bodySize()).TextColor(ink)
	})
	if open {
		for _, place := range advanced {
			s.settingsOf(c, place)
		}
	}
}

// A settingsPart is a part of a place of the settings page, which builds
// from its feature's file: a group of a section, or a row of a group whose
// rows register.
type settingsPart struct {
	order int
	build func(*shell, *ui.Context)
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
func addSettings(place string, order int, build func(*shell, *ui.Context)) {
	if section, _, _ := strings.Cut(place, " › "); !slices.Contains(settingsTabs, section) {
		panic("settings: " + place + " is in no section")
	}
	settingsParts[place] = withPart(settingsParts[place], place, order, build)
}

// withPart is parts, the parts of place in their order, with build at
// order among them.
func withPart(parts []settingsPart, place string, order int, build func(*shell, *ui.Context)) []settingsPart {
	i, taken := slices.BinarySearchFunc(parts, order, func(p settingsPart, order int) int { return cmp.Compare(p.order, order) })
	if taken {
		panic(fmt.Sprintf("settings: two parts of %s at %d", place, order))
	}
	return slices.Insert(parts, i, settingsPart{order, build})
}

// settingsOf builds the parts of place, in their order: a section of the
// settings, or the rows of a group.
func (s *shell) settingsOf(c *ui.Context, place string) {
	for _, p := range settingsParts[place] {
		p.build(s, c)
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
func (s *shell) group(c *ui.Context, title string, rows func()) { s.groupWith(c, title, nil, rows) }

// groupWith titles a set of rows, with links to what relates to them.
// While the user searches the settings, it shows what the search finds of
// them (findGroup).
func (s *shell) groupWith(c *ui.Context, title string, links, rows func()) {
	k := &s.lk
	f := &s.find
	if f.on() {
		s.findGroup(c, title, links, rows)
		return
	}
	g := ui.Column(c).Margin(0, 0, k.sections())
	if !k.phone {
		g.Margin(0, 0, k.tokens().Space5)
	}
	// The group a search's link showed in its section comes into view.
	if f.reveal != "" && f.reveal == title && f.current {
		f.reveal = ""
		g.ScrollIntoView()
	}
	g.Children(func() {
		if k.phone {
			// A phone's group: its title small over a card.
			ui.Row(c).Margin(0, 0, 8).PaddingX(12).Gap(16).Children(func() {
				ui.Text(c, k.words(title)).FontSize(k.smallSize()).FontWeight(600).TextColor(k.muted).Grow(1).MinWidth(0)
				if links != nil {
					ui.Row(c).Gap(16).Shrink(0).Children(links)
				}
			})
		} else {
			s.sectionHead(c, title, links)
		}
		group := ui.Column(c).Dividers(1, k.border)
		if k.phone {
			group.Background(k.surface).Radius(k.radiusSm+max(8, 0.75*k.gap)).Padding(0, 16)
		} else if k.cards {
			group.Background(k.surface).Radius(k.radiusSm+k.cardPad()).Padding(4, 2*k.cardPad())
		}
		group.Children(rows)
	})
}

// row is a setting: its title and description, and its control. The
// search of the settings finds it by them, and by words.
func (s *shell) row(c *ui.Context, title, description string, control func(), words ...string) {
	if !s.find.on() {
		s.rowOf(c, title, description, control)
		return
	}
	if s.findable(title, description, words...) {
		s.show(c, func() { s.rowOf(c, title, description, control) })
	}
}

// rowOf builds a setting's row. A phone shows only the value its
// description states (phoneNote), not what the setting does.
func (s *shell) rowOf(c *ui.Context, title, description string, control func()) {
	k := &s.lk
	if k.phone {
		description = phoneNote(description)
	}
	s.settingRow(c, func(text ui.Element) {
		text.Children(func() {
			label := ui.Text(c, title).FontSize(k.bodySize())
			if !k.phone {
				k.labelWeight(label)
			}
			if description != "" {
				ui.Text(c, description).FontSize(k.smallSize()).TextColor(k.muted)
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
func (s *shell) settingRow(c *ui.Context, text func(ui.Element), control func()) {
	tok := s.lk.tokens()
	row := ui.Row(c).Gap(tok.Space4).Padding(tok.Space3, 0)
	if s.phone.on {
		row.Gap(24).Padding(14, 0)
	}
	col := func() ui.Element { return ui.Column(c).Grow(1).MinWidth(0).Gap(4) }
	if w, _ := c.Size(); w < phoneWidth || !s.phone.on && s.settingsBodyWidth(c) < s.lk.size(23) {
		row.GapY(10).Wrap()
		col = func() ui.Element { return ui.Column(c).Basis(0).Grow(1).MinWidthPercent(75).Gap(4) }
	}
	row.Children(func() {
		text(col())
		ui.Row(c).Shrink(0).Gap(8).Children(control)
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
func (s *shell) settingInput(c *ui.Context, key, saved string, commit func(string)) (ui.Element, *draft) {
	d := s.drafts[key]
	if d == nil {
		d = &draft{text: saved}
		s.drafts[key] = d
	}
	in := ui.TextInput(c.Key(key), &d.text)
	if kind, ok := settingKeyboards[key]; ok {
		keyboard(in, kind)
	}
	focused := in.Focused()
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
func (s *shell) rowWith(c *ui.Context, title string, describe, control func(), words ...string) {
	if !s.findable(title, "", words...) {
		return
	}
	k := &s.lk
	s.show(c, func() {
		s.settingRow(c, func(text ui.Element) {
			text.Children(func() {
				ui.Text(c, title).FontSize(k.bodySize())
				ui.RichText(c).FontSize(k.smallSize()).TextColor(k.muted).Children(describe)
			})
		}, control)
	})
}

// hint is a muted paragraph among a group's rows, which a phone leaves
// out, to keep its settings short.
func (s *shell) hint(c *ui.Context, text string) {
	if s.lk.phone {
		return
	}
	s.found(c, "", text, func() {
		ui.Text(c, text).FontSize(s.lk.smallSize()).TextColor(s.lk.muted).Padding(12, 0).MaxWidth(720)
	})
}

// problems tells of the add-ons of a kind that didn't load.
func (s *shell) problems(c *ui.Context, kind addons.Kind) {
	what := "theme"
	if kind == addons.KindPlugin {
		what = "plugin"
	}
	for _, p := range s.inv.Problems {
		if p.Kind == kind {
			text := locales.SettingsAddonProblem(what, p.Folder, p.Error)
			s.found(c, "", text, func() {
				ui.Text(c, text).FontSize(s.lk.smallSize()).TextColor(s.lk.danger).Padding(8, 0)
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
