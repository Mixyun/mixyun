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
		return locales.AssistantsTitle()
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
	current := s.pagePath == ui.Untrack(s.router.Path) && q == ui.Untrack(func() string { return s.router.Query("q") })
	if current && q != f.route {
		f.query, f.route, f.typedAt = q, q, c.Now()
	}
	tabs := shownSettingsTabs()
	selected := max(slices.Index(tabs, tab), 0)
	pg := newSettingsPageSearch(s, tab, q, s.pagePath, current)
	defer func() {
		// The build is synchronous; the end effect must be installed only
		// once every row has registered.
		pg.end()
	}()
	f.begin(q, current)
	names := make([]string, len(tabs))
	for i, t := range tabs {
		names[i] = settingsTabName(t)
	}
	searching := func() bool {
		return pg.searchingQ(pg.query.Peek())
	}
	_ = searching
	nameAt := func(i int) string {
		if i >= 0 && i < len(names) {
			return names[i]
		}
		return ""
	}
	showSelected := !s.phone.on || tab != ""
	searchingAtBuild := pg.searchingQ(pg.query.Peek())
	buildSections := func(section string) {
		pg.section = section
		prev := s.collecting
		if prev && !searchingAtBuild && (!showSelected || section != tabs[selected]) {
			s.collecting = false
		}
		s.sectionSettings(section)
		s.collecting = prev
		pg.section = ""
	}
	// Every section is made once; the query and the section shown decide
	// which wrappers show. The body keeps its layout across searches and
	// navigation of the same path.
	body := func() {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.MaxWidth(880)).Children(func() {
			s.settingsFileProblem()
			for _, section := range tabs {
				// Phone routes include the query. Entering search mounts every
				// section for matching; browsing needs only the selected one.
				if s.phone.on && !searchingAtBuild && (!showSelected || section != tabs[selected]) {
					continue
				}
				sec := section
				w := ui.Column()
				w.Children(func() { buildSections(sec) })
				w.Hidden(func() bool {
					qv := pg.query.Get()
					if !pg.searchingQ(qv) {
						if !showSelected {
							return true
						}
						return sec != tabs[selected]
					}
					return !pg.sectionVisible(sec, qv)
				})
			}
			ui.Text(func() string {
				return locales.SettingsNoMatch(strings.TrimSpace(pg.query.Get()))
			}).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted)).Hidden(func() bool {
				return !pg.searchingQ(pg.query.Get()) || pg.foundCount.Get() > 0
			})
		})
	}
	// The sections list at the page's left where it has the room, under
	// the search box, the two held still while the section scrolls beside
	// them; where it hasn't, they show as a selector over the section, the
	// search box under them, and scroll with it.
	switch {
	case s.phone.on:

		s.pageScroll(func() {
			hasSection := tab != ""
			showFind := ui.NewSignal(searchingAtBuild || current && f.focus)
			s.phoneSettingsHeading(func() string {
				if hasSection && !pg.searchingQ(pg.query.Get()) {
					return settingsTabName(tabs[selected])
				}
				return locales.SettingsTitle()
			}, showFind)
			findWrap := ui.Column().Hidden(func() bool { return !showFind.Get() && !pg.searchingQ(pg.query.Get()) })
			findWrap.Children(func() { s.findBox(tab, q, current, 14) })
			// The sections list.
			listView := ui.Column()
			if !hasSection {
				listView.Children(func() {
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

				})
				listView.Hidden(func() bool { return pg.searchingQ(pg.query.Get()) })
			}
			body()
		})
	case s.settingsHasSide():
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			s.settingsSide(tab, q, current, tabs, selected)
			s.pageScroll(func() {
				s.settingsHeading(func() string {
					if pg.searching() {
						return locales.SettingsTitle()
					}
					return nameAt(selected)
				})
				body()
			})
		})
	default:
		s.pageScroll(func() {
			s.settingsHeading(func() string { return locales.SettingsTitle() })
			choice := names[selected]
			sig := ui.NewSignal(choice)
			sel := s.pointerKeys(ui.Select(sig, names)).Label(locales.SettingsTitle()).Style(style.Width(style.Fill), style.Margin(0, 0, 12))
			sel.OnChange(func() {
				if i := slices.Index(names, sig.Peek()); i >= 0 && i < len(tabs) {
					s.router.Replace(settingsPath(tabs[i], ""))
				}
			})
			s.findBox(tab, q, current, s.lk.tokens().Space4)
			body()
		})
	}
}

func (s *shell) phoneSettingsHeading(title func() string, showFind *ui.Signal[bool]) {
	k := &s.lk
	s.headTitle = k.sentence(title())
	ui.Row().Style(style.Align(style.Center), style.Gap(10), style.Padding(6, 0, 16)).Children(func() {
		if ui.Untrack(s.router.CanGoBack) {
			s.phoneHeaderButton("settings-back", "back", locales.TopbarBack()).OnClick(s.router.Back)
		}
		if !tabBarNames(s) {
			ui.Text(func() string { return k.words(k.sentence(title())) }).Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.size(1.5)), style.FontWeight(650), style.MaxLines(2))
		} else {
			ui.Box().Style(style.Grow(1))
		}
		s.phoneHeaderButton("settings-search", "search", locales.SettingsSearchLabel()).Hidden(showFind.Get).OnClick(func() {
			showFind.Set(true)
			in := s.find.inputs[s.pagePath]
			ui.AfterFrame(func() {
				if in.Valid() {
					in.Focus()
				}
			})
		})
	})
}

func (s *shell) settingsHeading(title func() string) {
	k := &s.lk
	s.headTitle = k.sentence(title())
	if !tabBarNames(s) {
		attrs := []style.Attr{style.FontSize(k.size(1.5)), style.FontWeight(650), style.Padding(6, 0, 14)}
		if !s.phone.on {
			tok := k.tokens()
			attrs = append(attrs,
				style.Font(k.display), style.FontWeight(style.Weight(k.displayWeight())),
				style.FontSize(tok.TypeTitle), style.TextColor(k.text),
				style.Padding(tok.Space3, 0, tok.Space4),
			)
		}
		heading := func() { ui.Text(func() string { return k.words(k.sentence(title())) }).Style(attrs...) }
		if s.phone.on {
			heading()
			return
		}
		ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Wrap(true)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(heading)
			s.pointerKeys(ui.Checkbox(s.settingsHelp(), locales.SettingsShowHelp())).Key("settings-help")
		})
	}
}

func (s *shell) settingsGroupLabel(title string) {
	ui.Text(s.lk.sentence(title)).Style(
		style.FontSize(s.lk.smallSize()), style.FontWeight(600),
		style.TextColor(s.lk.muted), style.Padding(4, 6, 8),
	)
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
		theme := ui.Untrack(c.Theme)
		w -= s.settingsSideWidth() + k.gutter + theme.ScrollbarStyle.Resolve(theme).TrackWidth + 4
	}
	w = min(880, w)
	if k.cards {
		w -= 4 * k.cardPad()
	}
	return w
}

// settingsSide is the column at the page's left where the settings list
// their sections, names, the chosen one selected, filled, under the box
// that searches them, as wide. It stays where it is while the section
// scrolls, and its list scrolls on its own in a window too short for it.
func (s *shell) settingsSide(tab, q string, current bool, tabs []string, selected int) {
	c := ui.Current()
	theme := ui.Untrack(c.Theme)
	scrollbarRoom := theme.ScrollbarStyle.Resolve(theme).TrackWidth + 4
	width := s.settingsSideWidth()
	ui.Column().Style(
		style.Width(width+scrollbarRoom), style.NoShrink(true), style.MinHeight(0),
		style.Margin(0, 0, 0, s.lk.gutter), style.Padding(settingsSideTop, 0, settingsSideInset+s.playerRoom()),
	).Children(func() {
		ui.Column().Style(style.Width(width)).Children(func() {
			s.findBox(tab, q, current, 16)
		})
		ui.ScrollView().Key("settings-sections").TrackScroll(s.visitScroll("settings-sections")).Style(style.Grow(1), style.MinHeight(0), style.Padding(0, scrollbarRoom, 0, 0)).Children(func() {
			pg := s.find.building
			ui.Show(func() bool {
				if pg == nil {
					return false
				}
				return pg.searchingQ(pg.query.Get())
			}, func() {
				s.sectionTabs(tabs, selected, true)
			}, func() {
				s.sectionTabs(tabs, selected, false)
			})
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

// sectionTabs are the tabs of settingsSections; while searching they
// are skipped by Tab, so Tab goes from the box into what it found.
func (s *shell) sectionTabs(tabs []string, selected int, searching bool) {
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
			attrs := []style.Attr{
				style.Height(max(36, k.bodySize()+20)), style.Padding(0, 12, 0, 12), style.Gap(10),
				style.Justify(style.Start), style.Align(style.Center), style.Radius(k.radiusSm),
				style.Cursor(style.CursorPointer),
			}
			fill, ink := style.Transparent, k.text.Alpha(0.75)
			if i == selected {
				fill, ink = k.selected, k.selectedText
				attrs = append(attrs, style.Background(fill))
			} else {
				attrs = append(attrs,
					style.Background(fill),
					style.Hover(style.Background(k.surface2), style.TextColor(k.text)),
					style.Pressed(style.Background(k.surface3), style.TextColor(k.text)),
				)
			}
			tab := section
			b := s.buttonBase().Key("settings-tab-" + tab).Role(ui.RoleTab).Label(name).AccessSelected(i == selected).TabStop(!searching).Style(attrs...)
			b.OnClick(func() {
				s.router.Replace(settingsPath(tab, ""))
			})
			b.Children(func() {
				ui.Icon(icon(settingsIcons[section])).Style(style.FontSize(16), style.TextColor(ink), style.NoShrink(true))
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
	pg := f.building
	if pg == nil {
		if s.set.AdvancedSettings {
			for _, place := range advanced {
				s.settingsOf(place)
			}
		}
		return
	}
	k := &s.lk
	open := f.advancedSignal(s.set.AdvancedSettings)
	wrap := ui.Column()
	var btn ui.Element
	groups := ui.Column()
	wrap.Children(func() {
		btn = s.buttonBase().Key("settings-advanced-"+sections[0]).Label(locales.SettingsAdvanced()).Expanded(func() bool { return open.Get() }).
			Style(style.Gap(8), style.Height(36), style.AlignSelf(style.Start), style.Cursor(style.CursorPointer),
				style.Margin(0, 0, 16), style.Hover(style.TextColor(k.text)))
		btn.OnClick(func() {
			next := !open.Peek()
			open.Set(next)
			s.set.AdvancedSettings = next
			s.save()
		})
		btn.Children(func() {
			ui.Icon(func() *ui.SVG {
				if open.Get() {
					return icon("chevronDown")
				}
				return icon("chevronRight")
			}).Style(style.FontSize(16), style.TextColor(k.muted))
			ui.Text(k.sentence(locales.SettingsAdvanced())).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
		})
		groups.Children(func() {
			prev := pg.buildingAdvanced
			pg.buildingAdvanced = true
			for _, place := range advanced {
				s.settingsOf(place)
			}
			pg.buildingAdvanced = prev
		})
	})
	btn.Hidden(func() bool { return pg.searchingQ(pg.query.Get()) })
	groups.Hidden(func() bool { return !pg.searchingQ(pg.query.Get()) && !open.Get() })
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
// order among place's parts.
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
	if !s.persistSettings() {
		return
	}
	if f := &s.find; f.boolSigs != nil {
		if sig := f.boolSigs["discord-presence"]; sig != nil && sig.Peek() != s.set.DiscordPresence {
			sig.Set(s.set.DiscordPresence)
		}
	}
}

// persistSettings keeps what the controls changed of the settings, without
// redrawing the window: a view that keeps its own state from them redraws
// what changed itself.
func (s *shell) persistSettings() bool {
	prevTiming := s.set.LyricsOffset
	if s.base.LyricsOffset != prevTiming {
		s.bumpLyricsTiming()
	}
	next := s.set.Clean()
	if _, err := s.svc.Preferences.Change(s.base, next); err != nil {
		s.pushNote(noticeOf(err))
		return false
	}
	s.resetSuggestionSources(s.base, next)
	s.base = next
	return true
}

// group titles a set of rows.
func (s *shell) group(title string, rows func()) { s.groupWith(title, nil, rows) }

// Account sign-in forms and equalizer controls stay mounted when folded so
// edits survive opening another section. A search always shows its matches.
func (s *shell) phoneGroupButton(group *settingsGroupSearch, open *ui.Signal[bool]) {
	k := &s.lk
	glyph := "disc"
	if group.section == "audio" {
		glyph = "equalizer"
	}
	b := s.buttonBase().Key("phone-group-"+group.title).Label(group.title).Expanded(open.Get).Style(style.Height(56), style.Radius(18), style.Padding(0, 16), style.Gap(12), style.Background(k.surface), style.Pressed(style.Background(k.press)))
	b.OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Icon(icon(glyph)).Style(style.FontSize(20), style.TextColor(k.text))
		ui.Text(group.title).Style(style.FontSize(k.bodySize()), style.FontWeight(550), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
		if group.connected {
			ui.Text(locales.AccountSettingsSignedIn()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}
		ui.DynamicOn(open.Get, func(active bool) {
			arrow := "chevronRight"
			if active {
				arrow = "chevronDown"
			}
			ui.Icon(icon(arrow)).Style(style.FontSize(16), style.TextColor(k.muted))
		})
	})
}

// groupWith titles a set of rows, with links to what relates to them.
// While the user searches the settings it shows what the search finds of
// them, following the query signal.
func (s *shell) groupWith(title string, links, rows func()) {
	s.settingsGroup(title, links, rows, false)
}

func (s *shell) accountGroup(title string, connected bool, rows func()) {
	s.settingsGroup(title, nil, rows, connected)
}

func (s *shell) settingsGroup(title string, links, rows func(), connected bool) {
	k := &s.lk
	f := &s.find
	pg := f.building
	if pg != nil {
		f.pending = nil
	}
	if pg == nil {
		g := ui.Column().Style(style.Margin(0, 0, k.sections()))
		if !k.phone {
			g.Style(style.Margin(0, 0, k.tokens().Space5))
		}
		g.Children(func() {
			if k.phone {
				ui.Row().Style(style.Margin(0, 0, 8), style.Padding(0, 12, 0, 12), style.Gap(16)).Children(func() {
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
				group.Style(style.Background(k.surface), style.Radius(phoneCardRadius), style.Padding(5, 18))
			} else if k.cards {
				group.Style(style.Background(k.surface), style.Radius(k.radiusSm+k.cardPad()), style.Padding(4, 2*k.cardPad()))
			}
			group.Children(rows)
		})
		return
	}
	outer := ui.Column().Style(style.Margin(0, 0, k.sections()))
	if !k.phone {
		outer.Style(style.Margin(0, 0, k.tokens().Space5))
	}
	outer.Style(style.Dynamic(func() style.Attr {
		if pg.searchingQ(pg.query.Get()) {
			return style.Margin(0, 0, 48)
		}
		return style.Attr{}
	}))
	gstate := &settingsGroupSearch{page: pg, section: pg.section, title: title, advanced: pg.buildingAdvanced, connected: connected}
	fold := onPhone && k.phone && (pg.section == "accounts" || pg.section == "audio" && (title == locales.EqualizerTitle() || title == locales.HeadphoneEQ()))
	var open *ui.Signal[bool]
	if fold {
		outer.Style(style.Margin(0, 0, 10))
		if f.phoneExpanded == nil {
			f.phoneExpanded = make(map[string]bool)
		}
		key := pg.section + ":" + title
		open = ui.NewSignal(f.phoneExpanded[key] || f.reveal == title)
		ui.Watch(open.Get, func(next, _ bool) { f.phoneExpanded[key] = next })
	}
	pg.groups = append(pg.groups, gstate)
	if gstate.section != "" {
		pg.sectionGroups[gstate.section] = append(pg.sectionGroups[gstate.section], gstate)
	}
	var normalHead, searchHead, bodyGroup ui.Element
	outer.Children(func() {
		normalHead = ui.Column()
		normalHead.Children(func() {
			if fold {
				s.phoneGroupButton(gstate, open)
				return
			}
			if k.phone {
				ui.Row().Style(style.Margin(0, 0, 8), style.Padding(0, 12, 0, 12), style.Gap(16)).Children(func() {
					ui.Text(k.words(title)).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0))
					if links != nil {
						ui.Row().Style(style.Gap(16), style.NoShrink(true)).Children(links)
					}
				})
			} else {
				s.sectionHead(title, links)
			}
		})
		searchHead = ui.Column()
		searchHead.Children(func() {
			s.sectionHead(title, func() {
				section, group := gstate.section, gstate.title
				name := settingsTabName(section)
				in := s.linkOf(locales.SettingsShowIn(name), "").Style(style.FontSize(s.lk.smallSize())).
					Label(locales.SettingsShowGroupIn(s.lk.words(group), name))
				in.OnClick(func() {
					if gstate.advanced {
						adv := f.advancedSignal(s.set.AdvancedSettings)
						if !adv.Peek() {
							adv.Set(true)
							s.set.AdvancedSettings = true
							s.save()
						}
					}
					f.reveal = group
					f.revealSignal().Set(group)
					s.navigate(settingsPath(section, ""))
				})
			})
		})
		bodyGroup = ui.Column().Dividers(style.Rule{Width: 1, Color: k.border})
		if k.phone {
			bodyGroup.Style(style.Background(k.surface), style.Radius(phoneCardRadius), style.Padding(5, 18))
		} else if k.cards {
			bodyGroup.Style(style.Background(k.surface), style.Radius(k.radiusSm+k.cardPad()), style.Padding(4, 2*k.cardPad()))
		}
		prevGroup := pg.group
		pg.group = gstate
		bodyGroup.Children(rows)
		pg.group = prevGroup
	})
	searchingNow := func() bool { return pg.searchingQ(pg.query.Get()) }
	outer.Hidden(func() bool {
		q := pg.query.Get()
		return pg.searchingQ(q) && !pg.groupVisible(gstate, q)
	})
	normalHead.Hidden(searchingNow)
	searchHead.Hidden(func() bool {
		q := pg.query.Get()
		return !pg.searchingQ(q) || !pg.groupVisible(gstate, q)
	})
	bodyGroup.Hidden(func() bool {
		q := pg.query.Get()
		if fold && !pg.searchingQ(q) {
			return !open.Get()
		}
		return pg.searchingQ(q) && !pg.groupVisible(gstate, q)
	})
	// The group a search's link asked for comes into view.
	reveal := f.revealSignal()
	ui.Watch(func() bool {
		return f.reveal == title || (reveal.Get() == title && f.revealDone != title)
	}, func(on, _ bool) {
		if !on {
			return
		}
		if fold {
			open.Set(true)
		}
		f.revealDone = title
		if f.reveal == title {
			f.reveal = ""
		}
		outer.ScrollIntoView(ui.ScrollIntoViewOptions{})
		ui.AfterFrame(func() {
			if reveal.Peek() == title {
				reveal.Set("")
			}
		})
	})
}

// row is a setting: its title and description, and its control. The
// search of the settings finds it by them, and by words.
func (s *shell) row(title, description string, control func(), words ...string) {
	s.rowOf(title, description, control, nil, words...)
}

// plainRow keeps the explanation searchable without showing a second
// line when the title and control already describe the setting.
func (s *shell) plainRow(title, keywords string, control func(), words ...string) {
	s.row(title, "", control, append(words, keywords)...)
}

// Optional instructions stay available across tabs for the current session.
// Values, errors and warnings use row directly and never depend on this flag.
func (s *shell) settingsHelp() *ui.Signal[bool] {
	return s.settingsFlag("settings-help", false)
}

func (s *shell) helpHidden() bool {
	return !s.phone.on && !s.welcome.open && !s.settingsHelp().Get()
}

func (s *shell) helpRow(title, description string, control func(), words ...string) {
	s.rowOf(title, description, control, s.helpHidden, words...)
}

// Help-only blocks have no setting of their own. A search must still be
// able to reveal them (for example, the steps for Spotify's redirect URI).
func (s *shell) helpBlock(text string, build func()) {
	pg := s.find.building
	hidden := func() bool { return s.helpHidden() && (pg == nil || !pg.searchingQ(pg.query.Get())) }
	if pg == nil || pg.inside > 0 {
		ui.Column().Hidden(hidden).Children(build)
		return
	}
	s.showFoundFull("", text, "", hidden, nil, build)
}

func (s *shell) helpHint(text string) {
	if !s.lk.phone {
		s.helpBlock(text, func() { s.hintText(text) })
	}
}

// rowOf builds a setting's row. A phone shows only the value its
// description states (phoneNote), not what the setting does.
func (s *shell) rowOf(title, description string, control func(), hide func() bool, words ...string) {
	searchText := description
	k := &s.lk
	if k.phone {
		description = phoneNote(description)
	}
	el := s.settingRow(func(text ui.Element) {
		text.Children(func() {
			label := ui.Text(title).Style(style.FontSize(k.bodySize()))
			if !k.phone {
				k.labelWeight(label)
			}
			if description != "" {
				note := ui.Text(description).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				if hide != nil {
					note.Hidden(hide)
				}
			}
		})
	}, control)
	if pg := s.find.building; pg != nil && pg.inside == 0 {
		s.find.pending = nil
		pg.registerItem(el, title, searchText, strings.Join(words, " "))
	}
}

// phoneNote is what a phone shows of a row's description: its first
// sentence where a figure in it states a value, as the songs the cache
// keeps and their size, or the version, and nothing of an explanation.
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
func (s *shell) settingRow(text func(ui.Element), control func()) ui.Element {
	c := ui.Current()
	tok := s.lk.tokens()
	rowStyle := []style.Attr{style.Gap(tok.Space4), style.Padding(tok.Space3, 0)}
	if s.phone.on {
		rowStyle = append(rowStyle, style.Gap(24), style.Padding(14, 0))
	}
	col := func() ui.Element { return ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)) }
	if c.Size().Get().Width < phoneWidth || !s.phone.on && s.settingsBodyWidth() < s.lk.size(23) {
		rowStyle = append(rowStyle, style.Wrap(true), style.GapY(10))
		col = func() ui.Element {
			return ui.Column().Style(style.Basis(0), style.Grow(1), style.MinWidth(style.Percent(75)), style.Gap(4))
		}
	}
	row := ui.Row().Style(rowStyle...)
	row.Children(func() {
		text(col())
		ui.Row().Style(style.NoShrink(true), style.Gap(8)).Children(control)
	})
	return row
}

// draft is the text of a setting's input, until the user is done with it.
type draft struct {
	text    string
	focused bool
	sig     *ui.Signal[string]
}

// signal is the draft's text signal, created from the draft's text once.
func (d *draft) signal() *ui.Signal[string] {
	if d.sig == nil {
		d.sig = ui.NewSignal(d.text)
	}
	return d.sig
}

// settingInput is a text input of a setting that holds saved: the user's
// text is a draft until they press Enter or leave the input, when commit
// takes it, trimmed. Until they edit it, it shows the setting.
func (s *shell) settingInput(key, saved string, commit func(string)) (*ui.TextInputElement, *draft) {
	d := s.drafts[key]
	if d == nil {
		d = &draft{text: saved}
		d.sig = ui.NewSignal(saved)
		s.drafts[key] = d
	} else if d.sig == nil {
		d.sig = ui.NewSignal(d.text)
	}
	sig := d.signal()
	commitNow := func() {
		if v := strings.TrimSpace(sig.Peek()); v != saved {
			commit(v)
		}
	}
	in := ui.TextInput(sig)
	if kind, ok := settingKeyboards[key]; ok {
		keyboard(in, kind)
	}
	in.Element = in.Element.Key(key)
	in.OnChange(func() { d.text = sig.Peek() })
	in.OnSubmit(func() { commitNow() })
	in.OnFocus(func(focused bool) {
		d.focused = focused
		if !focused {
			commitNow()
			if sig.Peek() != saved {
				sig.Set(saved)
				d.text = saved
			}
		}
	})
	d.focused = in.Focused()
	d.text = sig.Peek()
	return in, d
}

// rowWith is a row whose description describe builds, with links say.
// The search of the settings finds it by its title, and by words, which
// say what describe does.
func (s *shell) rowWith(title string, describe, control func(), words ...string) {
	s.richRow(title, describe, control, nil, words...)
}

func (s *shell) helpRowWith(title string, describe, control func(), words ...string) {
	s.richRow(title, describe, control, s.helpHidden, words...)
}

func (s *shell) richRow(title string, describe, control func(), hide func() bool, words ...string) {
	k := &s.lk
	row := s.settingRow(func(text ui.Element) {
		text.Children(func() {
			ui.Text(title).Style(style.FontSize(k.bodySize()))
			note := ui.RichText(func() { describe() }).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			if hide != nil {
				note.Hidden(hide)
			}
		})
	}, control)
	if pg := s.find.building; pg != nil && pg.inside == 0 {
		s.find.pending = nil
		pg.registerItem(row, title, "", strings.Join(words, " "))
	}
}

// hint is a muted paragraph among a group's rows, which a phone leaves
// out, to keep its settings short.
func (s *shell) hint(text string) {
	if s.lk.phone {
		return
	}
	s.found("", text, func() { s.hintText(text) })
}

func (s *shell) hintText(text string) {
	ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.Padding(12, 0), style.MaxWidth(720))
}

// problems tells of the add-ons of a kind that didn't load.
func (s *shell) problems(kind addons.Kind) {
	what := "theme"
	if kind == addons.KindPlugin {
		what = "plugin"
	}
	for _, p := range s.inv.Problems {
		if p.Kind == kind {
			text := locales.SettingsAddonProblem(what, p.Folder, p.Error)
			s.found("", text, func() {
				ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger), style.Padding(8, 0))
			})
		}
	}
}

// openFolder opens the folder of the add-ons of a kind.
func (s *shell) openFolder(kind addons.Kind) {
	if err := s.svc.Addons.OpenFolder(kind); err != nil {
		s.pushNote(noticeOf(err))
	}
}
