package main

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// topBar holds the history arrows, the refresh button and the search box,
// then the head of the page shown once the page scrolled it away
// (topBarHead). Under a hidden title bar, it keeps clear of the window's
// controls and drags the window.
func (s *shell) topBar(edges playbackEdges) {
	c := ui.Current()
	k := &s.lk
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	height := max(bar.Height, 48)
	// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(bar.Right + 16) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(style.Height(height), style.NoShrink(true), style.Padding(0, bar.Right+16, 0, k.gutter), style.Gap(16))
	if edges.active {
		// TODO(mygo 1.0): .ZIndex is an attribute now: put s.ZIndex(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Absolute is an attribute now: put s.Position(s.Absolute) in the element's Style, given a signal or a function of the state
		row.Absolute().Top(0).Left(0).Right(0).Padding(0, bar.Right+12, 0, max(bar.Left, s.railWidth())+16).ZIndex(1)
	}
	edges.slide(row, 0, height)
	if bar.Height > 0 {
		row.DragWindow()
	}
	row.Children(func() {
		ui.Row().Style(style.Gap(4)).Children(func() {
			s.iconButton("back", "back", locales.TopbarBack(), false, 18).Disabled(!s.router.CanGoBack()).OnClick(func() {
				s.router.Back()
			})
			s.iconButton("forward", "forward", locales.TopbarForward(), false, 18).Disabled(!s.router.CanGoForward()).OnClick(func() {
				s.router.Forward()
			})
			s.refreshButton()
		})
		s.searchField()
		s.topBarHead()
		if s.desktopPlaying() {
			s.playbackExtras()
		}
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		palette := s.buttonBase().Style(style.Height(32), style.Padding(0, 8, 0, 8), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(locales.TopbarPalette())
		ink := k.muted
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if palette.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			palette.Background(k.hover)
			ink = k.text
		}
		// TODO(mygo 1.0): this handler changes s.paletteOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		palette.OnClick(func() {
			s.paletteOpen = true
		})
		palette.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(shortcutLabel("Mod+K")).Style(style.FontSize(k.captionSize()), style.TextColor(ink))
		})
	})
}

// suggestPause is how long the typing pauses before the search box asks
// for suggestions.
const suggestPause = 180 * time.Millisecond

// searchField is the 36px outlined box that searches both services, or,
// with tonal controls, a filled one, outlined in the accent while focused.
// A phone's is a pill over the page, frosted as the bars at the foot are.
// It suggests searches below it: what was typed, which Enter searches, then
// YouTube Music's suggestions for it, or the recent searches while it is
// empty. Below the searches come the songs, albums, artists and playlists
// YouTube Music suggests: a song plays at once, with its radio after it,
// and the others open their page.
func (s *shell) searchField() {
	c := ui.Current()
	k := &s.lk
	phone := s.phone.on
	// TODO(mygo 1.0): .Radius(k.round(36)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Row().Style(style.Height(36), style.MaxWidth(520), style.Grow(1), style.Shrink(1), style.MinWidth(160), style.Gap(8), style.Padding(0, 12, 0, 12), style.Radius(k.round(36)), style.Background(k.bg), style.Cursor(style.CursorText))
	if s.nowControls.active {
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		box.MinWidth(64)
	}
	if phone {
		s.floatingPill(box, phoneSearchFieldHeight)
	}
	if k.pill {
		// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		box.PaddingX(16)
	}
	box.OnClick(func() {
		s.searchBox.Focus()
	})
	focused := s.searchBox.Focused()
	ink := k.muted
	switch {
	case focused:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(2, k.accent)
		ink = k.text
	case s.nowControls.active:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(style.Transparent)
	case phone:
		// The pill's ground, which the blur shows the page through.
	case k.tonal:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(k.surface2)
	default:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(2, k.outline)
	}
	if focused && k.tonal && !phone {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(k.surface2)
	}
	if s.onBackdrop() && !phone && (!s.nowControls.active || focused) {
		// Over the cover's backdrop, the field is a shade of it, as the player bar.
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(withAlpha(k.bg, 0.3))
	}
	search := func(q string) {
		if q = strings.TrimSpace(q); q != "" {
			s.query = q
			s.forget("suggest:")
			s.phone.searchSubmitted = s.phone.on && onPhone
			s.navigate(searchPath(q))
			if s.phone.searchSubmitted {
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				c.Invalidate()
			}
		}
	}
	box.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon("search")).Style(style.FontSize(18), style.TextColor(ink))
		// TODO(mygo 1.0): ui.ComboboxBase takes a signal in 1.0, not a pointer: keep s.query in a *ui.Signal and pass it
		cb := ui.ComboboxBase(&s.query).Key("search")
		if show := s.showSuggestions; show != nil && (focused || !*show) {
			cb.SetOpen(*show)
			s.showSuggestions = nil
		}
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		in := keyboard(cb.Input, fieldFind).Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize())).Bind(&s.searchBox).
			Label(locales.TopbarSearch())
		if !s.phone.on { // a phone's box is the magnifier alone
			in.Placeholder(k.words(locales.TopbarSearchPlaceholder()))
		}
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		changed := in.Changed()
		if changed {
			s.queryAt = c.Now()
		}
		var (
			options []string
			items   []media.Item
		)
		if cb.Open() {
			options, items = s.suggestions()
		}
		cb.Popup(func(panel ui.Element) {
			// A menu, below the box and as wide, rather than below the text:
			// a long title ends in an ellipsis rather than widen it, but in a
			// box too narrow to read one.
			b := box.Bounds()
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MarginY is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
			panel.AttachTo(box, style.AnchorBottomStart, style.AnchorTopStart).MarginY(6).MinWidth(b.W).MaxWidth(max(b.W, 360)).Padding(4).
				Radius(k.radiusSm).Background(k.raised).Border(1, k.border).Shadow(0, 12, 32, -8, style.RGBA(0, 0, 0, 0.55))
			// In a window too short for them all, the rows scroll, and the
			// one the arrows reach comes into view.
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			_, h := c.Size()
			// TODO(mygo 1.0): .MaxHeight(max(h-b.Y-b.H-6-8-12, 120)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.ScrollView().Key("search-suggestions").Style(style.MaxHeight(max(h-b.Y-b.H-6-8-12, 120))).Children(func() {
				for _, q := range options {
					// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
					item := cb.Item(q).Height(36).PaddingX(12).Gap(12).AlignItems(style.Center).Radius(k.radiusSm).Cursor(style.CursorPointer)
					ink, mark := k.text, k.muted
					if item.Highlighted() {
						item.Background(k.accent)
						ink, mark = k.accentText, k.accentText
					}
					item.Children(func() {
						// TODO(mygo 1.0): .TextColor(mark) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("search")).Style(style.FontSize(14), style.TextColor(mark))
						// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(q).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
					})
				}
				if len(options) > 0 && len(items) > 0 {
					// TODO(mygo 1.0): .Background(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Divider().Style(style.Margin(4, 0, 4, 0), style.Background(k.border))
				}
				for _, it := range items {
					s.suggestedItem(cb, it)
				}
			})
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if v, ok := cb.Chosen(); ok {
			v = typedChoice(v, s.query, changed)
			// The choice comes as the popup closes, which then built no rows.
			if it, ok := suggestedOf(s.suggested.Items, v); ok {
				s.openSuggested(it)
			} else {
				search(v)
			}
		} else if in.Submitted() {
			search(s.query)
		}
	})
}

// typedChoice is what a choice among the suggestions searches: the option
// chosen, v, or what was typed, query, when the text changed in the frame
// the choice came (#1035). A phone's keyboard composes the word typed,
// which the box's text holds only once composed, and its search key
// commits the word and presses Enter together. The box then highlights
// its first option for the text typed, but among the options of the frame
// before: those of the text before, as the recent searches shown while
// the box looked empty. Enter chose one of them, and searched it again.
func typedChoice(v, query string, changed bool) string {
	if changed {
		return query
	}
	return v
}

// suggestions are what the box suggests: the searches, what was typed,
// then up to seven of YouTube Music's suggestions for it, and up to five
// of its songs, albums, artists and playlists, asked once the typing
// pauses; or the recent searches while nothing is typed.
func (s *shell) suggestions() (searches []string, items []media.Item) {
	c := ui.Current()
	q := strings.TrimSpace(s.query)
	if s.suggestContext == nil {
		s.suggestContext, s.cancelSuggestions = context.WithCancel(context.Background())
	}
	sources := s.suggestContext
	if wait := suggestPause - c.Now().Sub(s.queryAt); wait > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(wait)
	} else if l := fetch(s, "suggest:"+q, func(ctx context.Context) (media.Suggestions, error) {
		if sources.Err() != nil {
			return media.Suggestions{}, sources.Err()
		}
		request, cancel := context.WithCancel(ctx)
		defer cancel()
		detach := context.AfterFunc(sources, cancel)
		defer detach()
		return s.svc.Catalog.Suggestions(request, q)
	}); l.done {
		s.suggestedFor, s.suggested = q, l.value
	}
	if q != "" {
		searches = append(searches, q)
	}
	// Those of what was typed before show until those of the text come.
	if s.suggestedFor == q || s.suggestedFor != "" && strings.HasPrefix(q, s.suggestedFor) {
		for _, v := range s.suggested.Searches {
			if len(searches) == 8 {
				break
			}
			if v = strings.TrimSpace(v); v != "" && !strings.EqualFold(v, q) {
				searches = append(searches, v)
			}
		}
		if q != "" {
			items = s.shownItems(s.suggested.Items)
			items = items[:min(len(items), 5)]
		}
	}
	return searches, items
}

func (s *shell) resetSuggestionSources(old, next settings.Settings) {
	if old.SourceOn(settings.SourceYouTubeMusic) == next.SourceOn(settings.SourceYouTubeMusic) {
		return
	}
	if s.cancelSuggestions != nil {
		s.cancelSuggestions()
	}
	s.suggestContext, s.cancelSuggestions = nil, nil
	s.suggestedFor, s.suggested = "", media.Suggestions{}
	for key := range s.loads {
		if strings.HasPrefix(key, "suggest:") {
			s.forget(key)
		}
	}
}

// suggestedKey is the value of an item's row among the suggestions, which
// no search typed can be.
func suggestedKey(it media.Item) string {
	id := ""
	switch {
	case it.Track != nil:
		id = it.Track.ID
	case it.Album != nil:
		id = it.Album.ID
	case it.Artist != nil:
		id = it.Artist.ID
	case it.Playlist != nil:
		id = it.Playlist.ID
	case it.Podcast != nil:
		id = it.Podcast.ID
	}
	return "\x00" + string(it.Kind) + ":" + id
}

// suggestedOf returns the item of the row chosen, value, or false when it
// is a search's.
func suggestedOf(items []media.Item, value string) (media.Item, bool) {
	for _, it := range items {
		if suggestedKey(it) == value {
			return it, true
		}
	}
	return media.Item{}, false
}

// suggestedItem is the 48px row of a song, album, artist or playlist the
// box suggests: its artwork, round for an artist, then its title over
// what it is and by whom.
func (s *shell) suggestedItem(cb ui.ComboboxParts, it media.Item) {
	k := &s.lk
	key := suggestedKey(it)
	title, _, line, art := s.suggestedLine(it)
	item := cb.Item(key).Height(48).PaddingX(8).Gap(12).AlignItems(style.Center).Radius(k.radiusSm).Cursor(style.CursorPointer).
		Label(locales.TopbarSuggestedLabel(title, line))
	ink, mark := k.text, k.muted
	if item.Highlighted() {
		item.Background(k.accent)
		ink, mark = k.accentText, k.accentText
	}
	item.Children(func() {
		s.cover("suggested-art"+key, art, 32, it.Artist != nil)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(mark) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(k.captionSize()), style.TextColor(mark), style.SingleLine(true), style.MinWidth(0))
		})
	})
}

// suggestedLine is the title of an item the box suggests, its kind, as
// suggestedKind names it in English, what it is in the language shown and
// by whom, as "Song · Daft Punk", and its artwork.
func (s *shell) suggestedLine(it media.Item) (title, kind, line string, art []media.Image) {
	k := &s.lk
	by := ""
	switch {
	case it.Track != nil:
		t := it.Track
		title, art, by = t.Title, t.Artwork, names(t.Artists)
		switch {
		case t.IsEpisode():
			kind = "episode"
		case t.Video:
			kind = "video"
		default:
			kind = "song"
		}
	case it.Album != nil:
		a := it.Album
		title, art, by = a.Title, a.Artwork, names(a.Artists)
		switch a.Kind {
		case media.AlbumKindSingle:
			kind = "single"
		case media.AlbumKindEP:
			kind = "ep"
		default:
			kind = "album"
		}
	case it.Artist != nil:
		title, art, kind = it.Artist.Name, it.Artist.Artwork, "artist"
	case it.Playlist != nil:
		p := it.Playlist
		title, art, kind, by = p.Title, p.Artwork, "playlist", p.Owner
	case it.Podcast != nil:
		p := it.Podcast
		title, art, kind, by = p.Title, p.Artwork, "podcast", names(p.Authors)
	}
	line = k.words(suggestedKindName(kind))
	if by != "" {
		line += " · " + by
	}
	return title, kind, line, art
}

// suggestedKindName names a kind of item the box suggests, as suggestedLine
// writes it, in the language shown.
func suggestedKindName(kind string) string {
	switch kind {
	case "song":
		return locales.TopbarKindSong()
	case "video":
		return locales.TopbarKindVideo()
	case "episode":
		return locales.TopbarKindEpisode()
	case "single":
		return locales.TopbarKindSingle()
	case "ep":
		return locales.TopbarKindEP()
	case "album":
		return locales.TopbarKindAlbum()
	case "artist":
		return locales.TopbarKindArtist()
	case "playlist":
		return locales.TopbarKindPlaylist()
	case "podcast":
		return locales.TopbarKindPodcast()
	}
	return ""
}

// typeSearch has the search box hold text as typed, with the focus and
// its suggestions showing, for capture mode.
func (s *shell) typeSearch(text string) {
	show := true
	s.query, s.queryAt, s.showSuggestions = text, time.Now(), &show
	s.phone.search.reveal(s.pageY())
	s.searchBox.Focus()
}

// chooseSuggested chooses the first song, video, album, artist or
// playlist the box suggests, of kind, as a click would, closing them, for
// capture mode.
func (s *shell) chooseSuggested(kind string) {
	for _, it := range s.suggested.Items {
		_, k, _, _ := s.suggestedLine(it)
		if k == kind {
			show := false
			s.showSuggestions = &show
			s.openSuggested(it)
			return
		}
	}
	log.Printf("mixmusic: capture: no %s among the suggestions", kind)
}

// openSuggested plays a song the box suggested at once, with its radio
// after it, or opens the page of an album, artist or playlist.
func (s *shell) openSuggested(it media.Item) {
	if it.Track != nil {
		s.playWithRadio(*it.Track)
		return
	}
	if path := itemPath(it); path != "" {
		s.navigate(path)
	}
}
