package main

import (
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/locales"
)

// settingsFind is the search of the settings: the location's query, the
// settings builders register what they make with it, and each page follows
// the query through signals. The plain fields (query, route, reveal, told)
// remain the observable state tests and other files read; the elements
// themselves are filtered by bindings on the page's query signal.
type settingsFind struct {
	// query is the box's text, and route the location's query it took
	// last: a link, Back or the palette sets the search through the
	// location.
	query, route string
	// words are the folded words of the queries searched, and seen whether
	// what was searched held them all, by query.
	words map[string][]string
	seen  map[findKey]bool
	// reveal is the group a link to it in its section scrolls into view,
	// once the section shows.
	reveal string
	// typedAt is when the query changed, and told the query whose matches
	// screen readers heard of.
	typedAt time.Time
	told    string
	// focus has the box take the keyboard focus once it shows.
	focus bool

	// The page the settings builders are making now (nil outside a page).
	building      *settingsPageSearch
	phoneExpanded map[string]bool

	// pending is the metadata a caller passed to findable, consumed by the
	// following show.
	pending *settingsPending
	// inputs are the search boxes of the settings pages made, by path.
	inputs map[string]ui.Element
	// revealSig and advancedSig are shared by every settings page, so a
	// cached page follows a link that shows a group or opens the fold.
	revealSig   *ui.Signal[string]
	revealDone  string
	advancedSig *ui.Signal[bool]
	// boolSigs are the signals of settings rows whose other rows follow
	// them, shared by the builders of those rows.
	boolSigs map[string]*ui.Signal[bool]
	// The headphone profile's state, which importing it beside the main
	// thread updates so its rows follow.
	peqProblem     *ui.Signal[string]
	peqEnabled     *ui.Signal[bool]
	peqName        *ui.Signal[string]
	peqProfile     *ui.Signal[string]
	peqAttenuation *ui.Signal[float64]
	// syncRev wakes the sync group as its status changes beside the main
	// thread or the app tells of a change.
	syncRev *ui.Signal[int]
	// remoteRev wakes the remote control group as the computers paired or
	// the firewall's state change.
	remoteRev *ui.Signal[int]
	// recordingSig is the shortcut being recorded and shortcutsRev wakes
	// the shortcut rows as shortcuts change.
	recordingSig *ui.Signal[string]
	shortcutsRev *ui.Signal[int]
	// welcomeOpen and welcomeStep are the guide of the first launch.
	welcomeOpen *ui.Signal[bool]
	welcomeStep *ui.Signal[int]
	// welcomeOptions are the guide's optional forms, open or closed.
	welcomeOptions map[string]*ui.Signal[bool]
	// The command palette's state.
	paletteOpenSig  *ui.Signal[bool]
	paletteQuerySig *ui.Signal[string]
	paletteAtSig    *ui.Signal[int]
	paletteMovedSig *ui.Signal[bool]
	// The update installer's state.
	updateUpdating *ui.Signal[bool]
	updateDone     *ui.Signal[int64]
	updateTotal    *ui.Signal[int64]
	updatedSig     *ui.Signal[string]
}

// settingsPending is what findable was asked about, for the show that
// follows it.
type settingsPending struct{ title, text, more string }

// settingsPageSearch is the state of one settings page as its builders
// register what they make. Its query is a signal, so visibility follows
// typing without rebuilding the page.
type settingsPageSearch struct {
	s       *shell
	f       *settingsFind
	tab     string
	path    string
	current bool

	query      *ui.Signal[string]
	foundCount *ui.Memo[int]
	// buildQ and buildWords are the query the page was made with, which
	// the old build-time helpers (on, sifting, findable) see.
	buildQ     string
	buildWords []string
	// section is the settings section being built, and group the group
	// rows register in; inside counts the wrappers whose content shows
	// whole.
	section          string
	group            *settingsGroupSearch
	groups           []*settingsGroupSearch
	sectionGroups    map[string][]*settingsGroupSearch
	inside           int
	buildingAdvanced bool
	items            []*settingsItem
	initialQuery     string
}

// settingsGroupSearch is a group of a settings section as built, with the
// rows it holds for the search.
type settingsGroupSearch struct {
	page      *settingsPageSearch
	section   string
	title     string
	advanced  bool
	connected bool
	items     []*settingsItem
}

// settingsItem is a row or a found block the search sees.
type settingsItem struct {
	page  *settingsPageSearch
	group *settingsGroupSearch
	title string
	text  string
	more  string
	// gate hides the item while it returns true, whatever the query.
	gate func() bool
	// extra adds words from state that changes after the build, as a file
	// path, when the search looks it up.
	extra func() string
}

// findKey is what a search looks through, for a query: a thing's section,
// group, title, text and more words.
type findKey struct{ query, section, group, title, text, more string }

// newSettingsPageSearch begins building a settings page for tab at path,
// with the location's query q.
func newSettingsPageSearch(s *shell, tab, q, path string, current bool) *settingsPageSearch {
	pg := &settingsPageSearch{
		s: s, f: &s.find, tab: tab, path: path, current: current,
		query:         ui.NewSignal(q),
		buildQ:        q,
		initialQuery:  q,
		sectionGroups: map[string][]*settingsGroupSearch{},
	}
	pg.buildWords = pg.queryWords(q)
	pg.foundCount = ui.NewMemo(func() int {
		qv := pg.query.Get()
		if !pg.searchingQ(qv) {
			return 0
		}
		n := 0
		for _, item := range pg.items {
			if pg.itemVisible(item, qv, nil) {
				n++
			}
		}
		return n
	})
	c := ui.Current()
	// Follow the location's query while this page is the one shown. A
	// page kept in the history keeps its own query until it returns.
	ui.Watch(func() struct {
		active bool
		q      string
	} {
		if s.router.Path() != path {
			return struct {
				active bool
				q      string
			}{}
		}
		return struct {
			active bool
			q      string
		}{true, s.router.Query("q")}
	}, func(v, _ struct {
		active bool
		q      string
	}) {
		if v.active && pg.query.Peek() != v.q {
			pg.query.Set(v.q)
		}
	})
	// Keep the plain fields tests and other files read in step with the
	// location while this page is shown.
	ui.Effect(func() {
		if !current || s.router.Path() != path {
			return
		}
		qv := s.router.Query("q")
		if qv != s.find.route {
			s.find.query, s.find.route, s.find.typedAt = qv, qv, c.Now()
		} else {
			s.find.query = qv
		}
	})
	s.find.building = pg
	s.find.pending = nil
	return pg
}

// end ends the build of pg: what builds after it doesn't search, and an
// effect announces what the search found once typing pauses.
func (pg *settingsPageSearch) end() {
	s := pg.s
	s.find.building = nil
	s.find.pending = nil
	c := ui.Current()
	var cancel func()
	ui.Effect(func() {
		q := strings.TrimSpace(pg.query.Get())
		n := pg.foundCount.Get()
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if q == "" {
			s.find.told = ""
			return
		}
		if s.find.told == q {
			return
		}
		asked := q
		count := n
		cancel = c.After(tellAfter, func() {
			cancel = nil
			if s.router.Path() != pg.path {
				return
			}
			s.find.told = asked
			if count == 0 {
				c.Announce(locales.SettingsNoMatchSpoken(asked))
			} else {
				c.Announce(locales.SettingsMatches(count))
			}
		})
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	})
}

// revealSignal is the shared signal of the group a link asked to show.
func (f *settingsFind) revealSignal() *ui.Signal[string] {
	if f.revealSig == nil {
		f.revealSig = ui.NewSignal(f.reveal)
	}
	return f.revealSig
}

// advancedSignal is the shared signal of the Advanced fold.
func (f *settingsFind) advancedSignal(open bool) *ui.Signal[bool] {
	if f.advancedSig == nil {
		f.advancedSig = ui.NewSignal(open)
	}
	return f.advancedSig
}

// queryWords is the folded words of q, cached.
func (pg *settingsPageSearch) queryWords(q string) []string {
	f := pg.f
	if f.words == nil || len(f.words) > 16 {
		f.words = map[string][]string{}
	}
	w, ok := f.words[q]
	if !ok {
		w = strings.Fields(fold(q))
		f.words[q] = w
	}
	return w
}

// searchingQ reports whether q searches the settings.
func (pg *settingsPageSearch) searchingQ(q string) bool { return len(pg.queryWords(q)) > 0 }

// searching reports whether this page searches now.
func (pg *settingsPageSearch) searching() bool { return pg.searchingQ(pg.query.Peek()) }

// holdsAt tells whether text assembled from the parts holds every word of
// q, cached.
func (f *settingsFind) holdsAt(q, section, group, title, text, more string) bool {
	if f.seen == nil || len(f.seen) > 4096 {
		f.seen = map[findKey]bool{}
	}
	k := findKey{q, section, group, title, text, more}
	m, ok := f.seen[k]
	if !ok {
		words := strings.Fields(fold(q))
		m = allIn(words, searchFold(section+" "+settingsTabName(section)+" "+group+" "+title+" "+text+" "+more))
		f.seen[k] = m
	}
	return m
}

// itemHolds tells whether item holds every word of q, with its group's
// title and its section's name.
func (pg *settingsPageSearch) itemHolds(item *settingsItem, q string) bool {
	group := ""
	if item.group != nil {
		group = item.group.title
	}
	more := item.more
	if item.extra != nil {
		if e := item.extra(); e != "" {
			more += " " + e
		}
	}
	return pg.f.holdsAt(q, pg.sectionOf(item), group, item.title, item.text, more)
}

// sectionOf is the section item belongs to.
func (pg *settingsPageSearch) sectionOf(item *settingsItem) string {
	if item.group != nil {
		return item.group.section
	}
	return pg.section
}

// groupWhole tells whether a group's title or its section's name holds
// every word of q, which shows all of the group.
func (pg *settingsPageSearch) groupWhole(g *settingsGroupSearch, q string) bool {
	return pg.f.holdsAt(q, g.section, g.title, "", "", "")
}

// itemVisible tells whether item shows while searching q.
func (pg *settingsPageSearch) itemVisible(item *settingsItem, q string, _ []string) bool {
	if item.gate != nil && item.gate() {
		return false
	}
	if !pg.searchingQ(q) {
		return true
	}
	if item.group != nil && pg.groupWhole(item.group, q) {
		return true
	}
	return pg.itemHolds(item, q)
}

// groupVisible tells whether g shows while searching q.
func (pg *settingsPageSearch) groupVisible(g *settingsGroupSearch, q string) bool {
	if len(g.items) == 0 {
		return false
	}
	if pg.groupWhole(g, q) {
		for _, item := range g.items {
			if item.gate == nil || !item.gate() {
				return true
			}
		}
		return false
	}
	for _, item := range g.items {
		if pg.itemVisible(item, q, nil) {
			return true
		}
	}
	return false
}

// sectionVisible tells whether section has a group showing while
// searching q.
func (pg *settingsPageSearch) sectionVisible(section, q string) bool {
	for _, g := range pg.sectionGroups[section] {
		if pg.groupVisible(g, q) {
			return true
		}
	}
	return false
}

// itemHidden is the Hidden binding of a registered item.
func (pg *settingsPageSearch) itemHidden(item *settingsItem) bool {
	if item.gate != nil && item.gate() {
		return true
	}
	q := pg.query.Get()
	if !pg.searchingQ(q) {
		return false
	}
	return !pg.itemVisible(item, q, nil)
}

// registerItem puts el in the search with what it shows, hiding it as the
// query leaves it out.
func (pg *settingsPageSearch) registerItem(el ui.Element, title, text, more string) {
	pg.registerItemFull(el, title, text, more, nil, nil)
}

// registerItemFull puts el in the search with a gate that hides it in
// some states, and extra words read when the search looks.
func (pg *settingsPageSearch) registerItemFull(el ui.Element, title, text, more string, gate func() bool, extra func() string) {
	if pg.inside > 0 || !el.Valid() {
		return
	}
	item := &settingsItem{page: pg, group: pg.group, title: title, text: text, more: more, gate: gate, extra: extra}
	if pg.group != nil {
		pg.group.items = append(pg.group.items, item)
	}
	pg.items = append(pg.items, item)
	el.Hidden(func() bool { return pg.itemHidden(item) })
}

// begin begins the build of a page of the settings that searches q, the
// page the router shows if current.
func (f *settingsFind) begin(q string, current bool) {
	if f.words == nil || len(f.words) > 8 || len(f.seen) > 4096 {
		f.words, f.seen = map[string][]string{}, map[findKey]bool{}
	}
}

// endBuild is kept... (removed)
// on tells whether the page that builds searches the settings as it was
// made: builders that only add words while searching use it; visibility
// itself follows the query signal.
func (f *settingsFind) on() bool {
	pg := f.building
	if pg == nil {
		return false
	}
	return len(pg.buildWords) > 0
}

// sifting reports whether builders should add their search-only words.
// The page is built once, so all of them are added and the query binding
// decides what shows.
func (f *settingsFind) sifting() bool {
	pg := f.building
	if pg == nil {
		return false
	}
	return pg.inside == 0
}

// holds tells whether a thing of the group that builds holds every word of
// the query.
func (f *settingsFind) holds(title, text, more string) bool {
	pg := f.building
	if pg == nil {
		return true
	}
	group := ""
	section := pg.section
	if pg.group != nil {
		group, section = pg.group.title, pg.group.section
	}
	return f.holdsAt(pg.buildQ, section, group, title, text, more)
}

// spellings turn the words the settings spell one way, and users may spell
// another, into their other spelling, both ways: colour and color,
// equaliser and equalizer, levelling and leveling, licence and license,
// normalise and normalize.
var spellings = strings.NewReplacer(
	"colour", "color", "color", "colour",
	"equalis", "equaliz", "equaliz", "equalis",
	"levell", "level", "level", "levell",
	"licenc", "licens", "licens", "licenc",
	"normalis", "normaliz", "normaliz", "normalis",
)

// searchFold folds a text the search of the settings looks through as fold
// does, and adds it spelled the other way: either spelling then finds it,
// at every letter typed. The query is only folded.
func searchFold(text string) string {
	text = fold(text)
	if other := spellings.Replace(text); other != text {
		return text + " " + other
	}
	return text
}

// matchesBuild reports whether title, text and words hold every word of
// the query the page was made with, with the section and group building.
func (pg *settingsPageSearch) matchesBuild(title, text string, words ...string) bool {
	if !pg.searchingQ(pg.buildQ) {
		return true
	}
	group := ""
	if pg.group != nil {
		group = pg.group.title
	}
	return pg.f.holdsAt(pg.buildQ, pg.section, group, title, text, strings.Join(words, " "))
}

// findable records what the thing title and text name shows, and reports
// true: the page is built once, and the binding of what it builds hides
// it as the query changes. The words name it too while searching.
func (s *shell) findable(title, text string, words ...string) bool {
	f := &s.find
	pg := f.building
	if pg == nil {
		return true
	}
	more := strings.Join(words, " ")
	// A builder that only asks whether its expensive work (as a fetch) is
	// needed for the query the page is made with gets the answer; everything
	// else is built and filtered by its query binding.
	if title == "" && text == "" && len(words) > 0 {
		if !pg.matchesBuild("", "", words...) {
			f.pending = nil
			return false
		}
	}
	f.pending = &settingsPending{title: title, text: text, more: more}
	return true
}

// found builds what title and text name; the query binding hides it when
// the search leaves it out.
func (s *shell) found(title, text string, build func()) {
	s.showFoundAt(title, text, "", build)
}

// showFoundAt builds a searchable block under its metadata, whole when it
// shows.
func (s *shell) showFoundAt(title, text, more string, build func()) {
	s.showFoundFull(title, text, more, nil, nil, build)
}

// showFoundFull is showFoundAt with a gate hiding it in some states and
// extra search words from state that changes later.
func (s *shell) showFoundFull(title, text, more string, gate func() bool, extra func() string, build func()) {
	f := &s.find
	pg := f.building
	if pg == nil || pg.inside > 0 {
		if pg != nil {
			pg.inside++
			build()
			pg.inside--
		} else {
			build()
		}
		return
	}
	f.pending = nil
	item := ui.Column().Dividers(style.Rule{Width: 1, Color: s.lk.border})
	item.Children(func() {
		pg.inside++
		build()
		pg.inside--
	})
	pg.registerItemFull(item, title, text, more, gate, extra)
}

// show builds a thing the search found, using the metadata its findable
// call gave.
func (s *shell) show(build func()) {
	f := &s.find
	pg := f.building
	if pg == nil {
		build()
		return
	}
	if pg.inside > 0 {
		pg.inside++
		build()
		pg.inside--
		return
	}
	p := f.pending
	f.pending = nil
	if p == nil {
		build()
		return
	}
	s.showFoundAt(p.title, p.text, p.more, build)
}

// findHead is kept for compatibility: the group's title is built beside
// the group now, with the query binding showing it.
func (s *shell) findHead() {}

// findGroup is kept for compatibility with builders that call it directly:
// the group built by groupWith handles the search bindings itself.
func (s *shell) findGroup(title string, links, rows func()) {
	s.groupWith(title, links, rows)
}

// searchSettings opens the settings with their search box focused: on a
// page of the settings, the search it shows stays; from another page, the
// settings open unsearched.
func (s *shell) searchSettings() {
	tab, q := "", ""
	onSettings := false
	if p := s.router.Path(); p == "/settings" || strings.HasPrefix(p, "/settings/") {
		tab, q = strings.TrimPrefix(strings.TrimPrefix(p, "/settings"), "/"), s.router.Query("q")
		onSettings = true
	}
	target := settingsPath(tab, q)
	s.find.focus = true
	s.navigate(target)
	if onSettings {
		base := settingsPath(tab, "")
		if in := s.find.inputs[base]; in.Valid() {
			in.Focus()
			s.find.focus = false
		}
	}
}

// settingsPath is the location of the settings' section tab, or of the
// first, searched for query, if any.
func settingsPath(tab, query string) string {
	p := "/settings"
	if tab != "" {
		p += "/" + tab
	}
	if query != "" {
		p += "?q=" + url.QueryEscape(query)
	}
	return p
}

// findBox is the box that searches the settings, over the sections' list
// or under their pivots, on the page of the settings' section tab, below
// apart from what follows it.
func (s *shell) findBox(tab, q string, current bool, below float32) {
	c := ui.Current()
	f := &s.find
	pg := f.building
	if pg == nil {
		return
	}
	k := &s.lk
	boxStyle := []style.Attr{
		style.Margin(0, 0, below),
		style.Height(36), style.Width(style.Fill), style.MaxWidth(320), style.MinWidth(160), style.Gap(8),
		style.Padding(0, 12, 0, 12), style.Radius(k.round(36)), style.Cursor(style.CursorText),
	}
	if s.phone.on {
		boxStyle = append(boxStyle, style.Height(44), style.MaxWidth(580), style.Radius(k.radii.item))
	}
	if k.tonal {
		boxStyle = append(boxStyle, style.Background(k.surface2))
	} else {
		boxStyle = append(boxStyle, style.BorderWidth(2), style.BorderColor(k.outline))
	}
	boxStyle = append(boxStyle, style.FocusWithin(style.BorderWidth(2), style.BorderColor(k.accent)))
	box := ui.Row().Style(boxStyle...)
	focus := current && f.focus
	if focus {
		f.focus = false
	}
	var in ui.Element
	box.Children(func() {
		ui.Icon(icon("search")).Style(style.FontSize(16), style.TextColor(k.muted))
		input := keyboard(ui.TextInputBase(pg.query), fieldFind)
		input.Placeholder(k.sentence(locales.SettingsSearchPlaceholder()))
		in = input.Key("settings-find").Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize())).Label(locales.SettingsSearchLabel())
		in.OnChange(func() {
			v := pg.query.Peek()
			f.query, f.route, f.typedAt = v, v, c.Now()
			// A shortcut being recorded stops: its row may go.
			s.recording = ""
			s.router.Replace(settingsPath(tab, v))
		})
		in.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Mods != 0 || ev.Key != ui.KeyEscape || pg.query.Peek() == "" {
				return false
			}
			pg.query.Set("")
			f.query, f.route, f.typedAt = "", "", c.Now()
			s.recording = ""
			s.router.Replace(settingsPath(tab, ""))
			return true
		})
		if focus {
			in.AutoFocus()
		}
	})
	if f.inputs == nil {
		f.inputs = map[string]ui.Element{}
	}
	f.inputs[pg.path] = in
}

// shortcutWords are the words the search of the settings finds a command's
// shortcut by: as Settings shows it, and with Mod spelled as the key's
// name, "ctrl+k", or "cmd+k" on macOS.
func shortcutWords(keys string) string {
	if keys == "" {
		return ""
	}
	mod := "Ctrl+"
	if runtime.GOOS == "darwin" {
		mod = "Cmd+"
	}
	return shortcutLabel(keys) + " " + strings.ReplaceAll(keys, "Mod+", mod)
}

// tellAfter is how long the typing pauses before screen readers hear what
// the search of the settings found.
const tellAfter = 600 * time.Millisecond

// findTell is kept for callers outside settingsPage: the page's own effect
// announces the matches once typing pauses.
func (s *shell) findTell() {}
