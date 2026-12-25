package main

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// trackSorts are the orders a list of tracks shows in, the list's own
// first, and their labels after it.
var trackSorts = []string{"order", "title", "artist", "length", "plays"}

// trackTool is how the user sorted a list of tracks, and what they search
// in it.
type trackTool struct {
	sort  string
	query string
	// view is the view made last: of the tracks of, sorted by viewSort and
	// searched for viewQuery. A list of thousands of tracks sorts once, not
	// in every frame.
	view                trackView
	of                  []media.Track
	viewSort, viewQuery string
	// viewPlays is the version of the library whose plays a view sorted
	// by plays counted, 0 for the other sorts.
	viewPlays uint64
}

// viewOf returns the view of tracks the user's sort and search make, made
// again only when one of them changed, or, sorted by plays, the history
// of plays. Lists of tracks are replaced when they change, not changed in
// place: the same slice holds the same tracks.
func (t *trackTool) viewOf(tracks []media.Track, plays playCounter) trackView {
	same := len(t.of) == len(tracks) && (len(tracks) == 0 || &t.of[0] == &tracks[0])
	version := playsVersion(t.sort, plays)
	if !same || t.viewSort != t.sort || t.viewQuery != t.query || t.viewPlays != version {
		t.view = viewTracks(tracks, t.sort, t.query, playCounts(t.sort, plays))
		t.of, t.viewSort, t.viewQuery, t.viewPlays = tracks, t.sort, t.query, version
	}
	return t.view
}

// trackView is a list of tracks as the user sorted and searched it: its
// tracks, and where each is in the list.
type trackView struct {
	tracks  []media.Track
	indices []int
}

// trackTools is the search box and the sort of a list of tracks, which
// noun names, as the user left them in the list of key. It returns the
// view of tracks they make, whole until the list has two tracks.
//
// They stay pinned under the top bar once the page scrolled past them
// (pinRow). There, what the user searches or sorts shows from the list's
// start, under them, and the page keeps the room for them to stay there,
// however few tracks match.
func (s *shell) trackTools(key, noun string, tracks []media.Track) trackView {
	k := &s.lk
	tool := s.tools[key]
	if tool == nil {
		tool = &trackTool{sort: "order"}
		s.tools[key] = tool
	}
	if len(tracks) < 2 {
		return viewTracks(tracks, "order", "", nil)
	}
	view := tool.viewOf(tracks, s.svc.Collection)
	row, pin := s.pinRow(key + "-tools")
	query, sort := tool.query, tool.sort
	if !s.phone.on && s.catalogWidth() < 352+k.size(7) {
		row.Wrap()
	}
	row.Gap(k.tokens().Space3).Children(func() {
		s.filterBox(key+"-search", locales.TrackToolsSearchPlaceholder(noun), locales.TrackToolsSearchLabel(noun), &tool.query, false, func() { tool.query = "" })
		labels := []string{locales.TrackToolsOrder(noun), locales.TrackToolsSortTitle(), locales.TrackToolsSortArtist(), locales.TrackToolsSortLength(), locales.TrackToolsSortPlays()}
		chosen := labels[max(slices.Index(trackSorts, tool.sort), 0)]
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, labels).Style(style.Width(180)).Label(locales.TrackToolsSortBy()).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				tool.sort = trackSorts[i]
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(tool.query) != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.TrackToolsShown(len(view.tracks), len(tracks))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
		}
	})
	if pin != nil && pin.pinned {
		if tool.query != query || tool.sort != sort {
			// The page builds again from there (pageScroll).
			s.pageScrolled().Y = pin.at()
		}
		if strings.TrimSpace(tool.query) != "" {
			s.here.room = max(s.here.room, pin.at()+s.here.view)
		}
	}
	return view
}

// filterBox is the 36px box, outlined or, with tonal controls, filled,
// that searches what a page shows, as "search this playlist" does, in its
// own key: the user's text is query, which Escape clears with clear, and
// goes on once it's clear. focus gives the box the keyboard focus. It
// returns the box's input.
func (s *shell) filterBox(key, placeholder, label string, query *string, focus bool, clear func()) ui.Element {
	k := &s.lk
	// TODO(mygo 1.0): .Radius(k.round(36)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Row().Style(style.Height(36), style.Width(320), style.Shrink(1), style.MinWidth(160), style.Gap(8), style.Padding(0, 12, 0, 12), style.Radius(k.round(36)), style.Cursor(style.CursorText))
	var in ui.Element
	box.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon("search")).Style(style.FontSize(16), style.TextColor(k.muted))
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		in = keyboard(ui.TextInputBase(query).Key(key), fieldFind).Placeholder(k.sentence(placeholder)).Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize())).Label(label)
		if *query != "" {
			in.OnShortcut(0, ui.KeyEscape, clear)
		}
		if focus {
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			in.Focus()
		}
	})
	switch {
	case in.Focused():
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(2, k.accent)
	case k.tonal:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(k.surface2)
	default:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(2, k.outline)
	}
	if in.Focused() && k.tonal {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(k.surface2)
	}
	return in
}

// searching is what the user searches in the list of key, if anything.
func (s *shell) searching(key string) string {
	if tool := s.tools[key]; tool != nil {
		return strings.TrimSpace(tool.query)
	}
	return ""
}

// viewTracks keeps the tracks whose title, artists or album hold every
// word of query, in the order sort says, as the web interface's track
// tools do: tracks that sort the same keep the list's order. plays counts
// the plays of each track, by its ID, for the sort by plays.
func viewTracks(tracks []media.Track, sort, query string, plays map[string]int) trackView {
	words := strings.Fields(fold(query))
	type row struct {
		track media.Track
		index int
	}
	var rows []row
	for i, t := range tracks {
		if len(words) > 0 {
			album := ""
			if t.Album != nil {
				album = t.Album.Name
			}
			text := fold(t.Title + " " + names(t.Artists) + " " + album)
			if !allIn(words, text) {
				continue
			}
		}
		rows = append(rows, row{t, i})
	}
	var by func(a, b media.Track) int
	switch sort {
	case "title":
		by = func(a, b media.Track) int { return compareText(a.Title, b.Title) }
	case "artist":
		by = func(a, b media.Track) int {
			return cmp.Or(compareText(names(a.Artists), names(b.Artists)), compareText(a.Title, b.Title))
		}
	case "length":
		by = func(a, b media.Track) int { return cmp.Compare(a.DurationMs, b.DurationMs) }
	case "plays":
		by = byPlays(plays)
	}
	if by != nil {
		slices.SortStableFunc(rows, func(a, b row) int { return by(a.track, b.track) })
	}
	v := trackView{tracks: make([]media.Track, len(rows)), indices: make([]int, len(rows))}
	for i, r := range rows {
		v.tracks[i], v.indices[i] = r.track, r.index
	}
	return v
}

func allIn(words []string, text string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// fold makes text compare as a reader reads it: lowercase, and without
// its accents.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// compareText compares texts as the web interface's collator does, more
// or less: regardless of case and accents, and their numbers by value, so
// that "Track 2" comes before "Track 10".
func compareText(a, b string) int {
	a, b = fold(a), fold(b)
	for a != "" && b != "" {
		ra, na := utf8.DecodeRuneInString(a)
		rb, nb := utf8.DecodeRuneInString(b)
		if isDigit(ra) && isDigit(rb) {
			da, db := leadingDigits(a), leadingDigits(b)
			ta, tb := strings.TrimLeft(da, "0"), strings.TrimLeft(db, "0")
			if c := cmp.Or(cmp.Compare(len(ta), len(tb)), strings.Compare(ta, tb)); c != 0 {
				return c
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		if ra != rb {
			return cmp.Compare(ra, rb)
		}
		a, b = a[na:], b[nb:]
	}
	return cmp.Compare(len(a), len(b))
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func leadingDigits(s string) string {
	i := 0
	for i < len(s) && isDigit(rune(s[i])) {
		i++
	}
	return s[:i]
}
