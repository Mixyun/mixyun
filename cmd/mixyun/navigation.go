package main

import (
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
)

// A visit belongs to a history entry. Two visits to the same playlist can
// have different filters and positions. Results and playback stay live.
type pageVisit struct {
	location               string
	y                      float32
	scrolls                map[string]*ui.ScrollState
	tool, query, sort      string
	artist                 string
	album, version         string
	choosing               bool
	field, panel           string
	homeSource             string
	editingHome            bool
	settingsExpanded       map[string]bool
	picks                  *savedPicks
	pivot                  int
	search                 *searchVisit
	statsRange, recapPick  int
	statsTable             bool
	wall                   wallView
	nowQueue, sheet, queue bool
	sheetPage              int
	queueScroll            *ui.ScrollState
}

// Rebuild selected rows from the live list so history does not retain
// a whole playlist or allow actions on tracks that have disappeared.
type savedPicks struct {
	list, anchor   string
	ids            map[string]bool
	sourceRevision uint64
}

type searchVisit struct {
	scope  int
	source media.Source
	sort   searchSorting
	groups searchGroupState
}

// The active entry lives in the shell. Save it before navigation, including
// moves initiated by the system back key or an edge swipe. Each phone tab
// carries its own history along with its router.
type pageHistory struct {
	entries []*pageVisit
}

func (s *shell) resetNavigation(path string) {
	s.router.Reset(path)
	s.visits = pageHistory{}
	s.back = nil
}

func (s *shell) forwardLocation() string {
	if s.router.CanGoForward() {
		i := len(s.router.History())
		if i < len(s.visits.entries) && s.visits.entries[i] != nil {
			return s.visits.entries[i].location
		}
	}
	return ""
}

func (s *shell) beforeNavigate(ev ui.NavigationEvent) bool {
	h := &s.visits
	at := len(s.router.History()) - 1
	// When the router evicts its oldest entry after a push, drop its state too.
	if !s.router.CanGoForward() && len(h.entries) > at+1 {
		h.entries = slices.Delete(h.entries, 0, len(h.entries)-at-1)
	}
	for len(h.entries) <= at {
		h.entries = append(h.entries, nil)
	}
	// Typing in Settings updates the URL in place. Its existing controls
	// and scroll view remain mounted for the rest of the query.
	if ev.Kind == ui.NavigateReplace && section(s.router.Path()) == "settings" {
		path, _, _ := strings.Cut(ev.To, "?")
		if path == s.router.Path() {
			return true
		}
	}
	h.entries[at] = s.leavePage(ev.From)
	// Submitting a new search already put its text in the shared field.
	// Back should show the query belonging to the results we are leaving.
	if ev.Kind == ui.NavigatePush && s.router.Path() == "/search" && strings.HasPrefix(ev.To, "/search?") {
		if q := s.router.Query("q"); q != "" {
			h.entries[at].field = q
		}
	}
	var next *pageVisit
	switch ev.Kind {
	case ui.NavigatePush:
		h.entries = append(slices.Delete(h.entries, at+1, len(h.entries)), nil)
	case ui.NavigateReplace:
		h.entries[at] = nil
	case ui.NavigateBack, ui.NavigateForward:
		step := -1
		if ev.Kind == ui.NavigateForward {
			step = 1
		}
		for i := at + step; i >= 0 && i < len(h.entries); i += step {
			if v := h.entries[i]; v != nil && v.location == ev.To {
				next = v
				break
			}
		}
	}
	s.enterPage(ev.To, next)
	return true
}

func (s *shell) leavePage(loc string) *pageVisit {
	v := &pageVisit{location: loc, scrolls: s.shelfScroll, field: s.query, panel: s.panel}
	if p := &s.picks; len(p.ids) > 0 && p.page == loc {
		v.picks = &savedPicks{list: p.list, anchor: p.anchor, sourceRevision: p.sourceRevision, ids: maps.Clone(p.ids)}
	} else {
		v.picks = s.pendingPicks
	}
	if s.back != nil && s.back.Location == loc {
		v.y = s.back.Y
	} else if sc := s.here.scroll; sc != nil {
		v.y = sc.Y()
		if _, y, ok := sc.Target(); ok {
			v.y = y
		}
	}
	if key := s.here.tool; key != "" {
		if t := s.tools[key]; t != nil {
			v.tool, v.query, v.sort = key, t.query, t.sort
		}
	}
	switch section(s.router.Path()) {
	case "home":
		v.homeSource, v.editingHome = s.homeSource(), s.home.editing.Peek()
	case "album":
		v.album = strings.TrimPrefix(s.router.Path(), "/album/")
		v.version, v.choosing = s.versions.shown[v.album], s.versions.choosing[v.album]
	case "settings":
		v.settingsExpanded = maps.Clone(s.find.phoneExpanded)
	case "search":
		source, _ := pluginScopeSource(s.searchScope, s.pluginSearchSources())
		g := s.searchGroups
		// Only the user's choices need to survive. Recompute derived row keys.
		g.expanded, g.picked = maps.Clone(g.expanded), maps.Clone(g.picked)
		g.primary, g.rowKey = nil, nil
		v.pivot = s.searchPivot
		v.search = &searchVisit{scope: s.searchScope, source: source, sort: s.searchSort, groups: g}
	case "artist":
		v.artist, v.pivot = s.artistOf, s.artistPivot
	case "wall":
		v.wall = s.wall
	case "stats":
		v.statsRange, v.statsTable, v.recapPick = s.statsRange, s.statsTable, s.recapPick
	case "now-playing":
		v.nowQueue = s.nowQueue
	}
	if s.phone.on {
		v.sheet = s.sheetOpenSignal().Peek() && s.phone.sheetAt == loc
		if v.sheet {
			v.sheetPage = s.phone.pages.pageSignal().Peek()
		}
		v.queue = s.queueOpenSignal().Peek() && s.phone.queueAt == loc
		if v.queue {
			v.queueScroll = s.phone.queueScroll
		}
	}
	return v
}

func (s *shell) enterPage(location string, v *pageVisit) {
	// The search field is shared with the sidebar. Sync once on entry,
	// so a redraw while typing leaves the unsubmitted text alone.
	path, query, _ := strings.Cut(location, "?")
	if v != nil {
		s.setSearchQuery(v.field)
	} else if path == "/search" {
		values, _ := url.ParseQuery(query)
		s.setSearchQuery(values.Get("q"))
	}
	s.picks = trackPicks{seq: s.picks.seq + 1}
	s.pendingPicks = nil
	s.home.source = nil
	s.here = shownPage{}
	s.back = nil
	if v == nil {
		// Give the wall the full width by default. The player can still
		// open the queue here, and Back restores each visit's panel.
		if path == "/wall" || s.router.Path() == "/wall" {
			s.panel = shownPanel(s.set.Panel)
			if path == "/wall" {
				s.panel = ""
			}
			s.panelOpenSignal().Set(s.panel != "")
		}
		if path == "/" {
			s.home.editing.Set(false)
		}
		s.shelfScroll = make(map[string]*ui.ScrollState)
		return
	}
	if path == "/wall" {
		s.wall = v.wall
	}
	s.shelfScroll = v.scrolls
	s.pendingPicks = v.picks
	// Restore the layout without changing the user's startup preference.
	s.panel = v.panel
	s.panelOpenSignal().Set(v.panel != "")
	// The first frame may only contain a loading indicator. Use the same
	// deferred restoration as a resumed app, cancelled by a manual scroll.
	s.pageScrolls[v.location] = ui.NewScrollState()
	if v.y > 0 {
		s.back = &backTo{place: place{Location: v.location, Y: v.y}}
	}
	s.here.tool = v.tool
	if t := s.tools[v.tool]; t != nil {
		t.query, t.sort = v.query, v.sort
	}
	switch section(path) {
	case "home":
		source := v.homeSource
		s.home.source = &source
		s.home.editing.Set(v.editingHome)
	case "album":
		if s.versions.shown != nil {
			s.versions.shown[v.album] = v.version
		}
		if s.versions.choosing != nil {
			s.versions.choosing[v.album] = v.choosing
		}
	case "settings":
		s.find.phoneExpanded = v.settingsExpanded
	case "search":
		if q := v.search; q != nil {
			s.searchPivot, s.searchScope, s.searchSort, s.searchGroups = v.pivot, q.scope, q.sort, q.groups
			if q.scope >= pluginScopeBase {
				s.searchScope = allScope
				if i := slices.Index(s.pluginSearchSources(), q.source); i >= 0 {
					s.searchScope = pluginScopeBase + i
				}
			}
		}
	case "artist":
		s.artistOf, s.artistPivot = v.artist, v.pivot
	case "stats":
		s.statsRange, s.statsTable, s.recapPick = v.statsRange, v.statsTable, v.recapPick
	case "now-playing":
		s.nowQueue = v.nowQueue
	}
	if s.phone.on && v.sheet {
		s.phone.sheetAt = v.location
		s.phone.pages.pageSignal().Set(v.sheetPage)
		s.sheetOpenSignal().Set(true)
	}
	if s.phone.on && v.queue {
		s.phone.queueAt, s.phone.queueScroll = v.location, v.queueScroll
		s.queueOpenSignal().Set(true)
	}
}

func (s *shell) visitScroll(key string) *ui.ScrollState {
	if s.shelfScroll[key] == nil {
		s.shelfScroll[key] = ui.NewScrollState()
	}
	return s.shelfScroll[key]
}
