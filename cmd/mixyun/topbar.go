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

// topBar holds the history arrows and the refresh button,
// then the head of the page shown once the page scrolled it away
// (topBarHead). Under a hidden title bar, it keeps clear of the window's
// controls and drags the window.
func (s *shell) topBar(edges playbackEdges) {
	c := ui.Current()
	k := &s.lk
	bar := c.TitleBar().Peek()
	height := max(bar.Height, 48)
	rowAttrs := []style.Attr{style.Height(height), style.NoShrink(true), style.Padding(0, bar.Right+16, 0, k.gutter), style.Gap(16)}
	if edges.active {
		rowAttrs = append(rowAttrs, style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Padding(0, bar.Right+12, 0, max(bar.Left, s.railWidth())+16), style.ZIndex(1))
	}
	row := ui.Row().Style(rowAttrs...)
	edges.slide(row, 0, height, nil)
	if bar.Height > 0 {
		row.DragWindow()
	}
	row.Children(func() {
		ui.Row().Style(style.Gap(4)).Children(func() {
			s.iconButton("back", "back", locales.TopbarBack(), false, 18).Disabled(!ui.Untrack(s.router.CanGoBack)).OnClick(func() {
				s.router.Back()
			})
			s.iconButton("forward", "forward", locales.TopbarForward(), false, 18).Disabled(!ui.Untrack(s.router.CanGoForward)).OnClick(func() {
				s.router.Forward()
			})
			s.refreshButton()
		})
		type barKey struct {
			rev, scroll uint64
			path        string
		}
		fade := s.barHeadFade(k.spring(false))
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.AlignSelf(style.Stretch)).Children(func() {
			ui.DynamicOn(func() barKey {
				var rev, scroll uint64
				if s.pageHeadRev != nil {
					rev = s.pageHeadRev.Get()
				}
				if s.scrollRev != nil {
					scroll = s.scrollRev.Get()
				}
				return barKey{rev: rev, scroll: scroll, path: s.router.Path()}
			}, func(_ barKey) { s.topBarHead(fade) })
		})
		if s.desktopPlaying() {
			s.playbackExtras()
		}
		palette := s.buttonBase().Style(
			style.Height(32), style.Padding(0, 8, 0, 8), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
			style.TextColor(k.muted),
			style.Hover(style.Background(k.hover), style.TextColor(k.text)),
		).Label(locales.TopbarPalette())
		palette.OnClick(func() {
			s.setPaletteOpen(true)
		})
		palette.Children(func() {
			ui.Text(shortcutLabel("Mod+K")).Style(style.FontSize(k.captionSize()))
		})
	})
}

// suggestPause is how long the typing pauses before the search box asks
// for suggestions.
const suggestPause = 180 * time.Millisecond

var searchQuerySignals = map[*shell]*ui.Signal[string]{}

func (s *shell) searchQuerySignal() *ui.Signal[string] {
	sig := searchQuerySignals[s]
	if sig == nil {
		sig = ui.NewSignal(s.query)
		searchQuerySignals[s] = sig
	}
	return sig
}

// setSearchQuery keeps the search box's text and the window's query alike,
// as a search, a deep link or a test changes it.
func (s *shell) setSearchQuery(q string) {
	s.query = q
	s.searchQuerySignal().Set(q)
}

// searchField sits above the rail's pages. In a folded rail the same
// input shows just its magnifier until focused, then opens over the page.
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
	folded := !phone && s.railFolded()
	box := ui.Row().Style(style.Position(style.Relative), style.Cursor(style.CursorText), style.TextColor(k.muted),
		style.FocusWithin(style.BorderWidth(2), style.BorderColor(k.accent), style.TextColor(k.text)))
	if phone {
		box.Style(style.MaxWidth(520), style.Grow(1), style.MinWidth(160))
		if k.pill {
			box.Style(style.Padding(0, 16))
		}
		s.floatingPill(box, phoneSearchFieldHeight)
	} else {
		box.Style(style.Height(railSearchHeight), style.NoShrink(true), style.Radius(k.radiusSm),
			style.Background(k.surface2), style.BorderWidth(1), style.BorderColor(k.border))
		if folded {
			box.Style(style.FocusWithin(style.Width(k.rail-2*railPadding), style.Background(k.raised)))
		}
	}
	query := s.searchQuerySignal()
	var input ui.Element
	box.OnClick(func() {
		if input.Valid() {
			input.Focus()
		}
	})
	search := func(q string) {
		if q = strings.TrimSpace(q); q != "" {
			query.Set(q)
			s.query = q
			s.forget("suggest:")
			if folded {
				s.searchFocused.Set(false)
			}
			s.phone.searchSubmitted = s.phone.on && onPhone
			s.navigate(searchPath(q))
		}
	}
	box.Children(func() {
		iconSize, inputLeft := 16, 34
		if phone {
			iconSize, inputLeft = 18, 38
		}
		ui.Box().Style(style.Position(style.Absolute), style.Left(12), style.Top(9),
			style.Width(iconSize), style.Height(iconSize)).PassThrough(true).IgnoreInput(true).Children(func() {
			ui.Icon(icon("search")).Style(style.FontSize(iconSize))
		})
		cb := ui.ComboboxBase(query)
		ui.Watch(func() uint64 {
			if s.suggestRev != nil {
				return s.suggestRev.Get()
			}
			return 0
		}, func(_, _ uint64) {
			if show := s.showSuggestions; show != nil {
				cb.SetOpen(*show)
				s.showSuggestions = nil
			}
		})
		in := keyboard(cb.Input, fieldFind).OnChange(func() {
			s.query = query.Peek()
			s.queryAt = c.Now()
		}).OnSubmit(func() {
			search(query.Peek())
		})
		input = in.Style(style.Grow(1), style.MinWidth(0), style.FontSize(k.bodySize())).Label(locales.TopbarSearch()).Key("search")
		if folded {
			input.Style(style.Opacity(0), style.Focused(style.PaddingLeft(inputLeft), style.PaddingRight(12), style.Opacity(1)))
			input.OnShortcut(0, ui.KeyEscape, c.Blur)
		} else {
			input.Style(style.PaddingLeft(inputLeft), style.PaddingRight(12))
		}
		if !phone {
			input.Style(style.AlignSelf(style.Stretch))
			input = input.Placeholder(k.words(locales.RailSearch()))
		} else {
			input = input.Placeholder(k.words(locales.HomeSearchMusic()))
			ui.Show(func() bool { return query.Get() != "" }, func() {
				s.iconButton("clear-query", "close", locales.SearchClear(), false, 18).Style(style.Width(40), style.Height(40), style.NoShrink(true)).OnClick(func() {
					s.setSearchQuery("")
					cb.SetOpen(false)
					s.router.Replace("/search")
					input.Focus()
				})
			})
		}
		s.searchBox = input.FocusBind(s.searchFocused, true)
		cb.Popup(func(panel ui.Element) {
			if phone {
				panel.Hidden(func() bool { return query.Get() == "" })
			}
			panel.Style(
				style.MarginLeft(func() float32 { return box.Bounds().X - input.Bounds().X }),
				style.MinWidth(func() float32 { return box.Size().Get().Width }),
				style.MaxWidth(func() float32 { return max(box.Size().Get().Width, 360) }),
				style.Padding(4), style.Radius(k.radiusSm), style.Background(k.raised),
				style.BorderWidth(1), style.BorderColor(k.border),
				style.Shadow(style.BoxShadow{Y: 12, Blur: 32, Spread: -8, Color: style.RGBA(0, 0, 0, 0.55)}),
			)
			h := c.Size().Peek().Height
			ui.ScrollView().Key("search-suggestions").Style(style.MaxHeight(max(h-160, 120))).Children(func() {
				type suggestKey struct {
					q   string
					rev uint64
				}
				ui.DynamicOn(func() suggestKey {
					rev := uint64(0)
					if s.suggestRev != nil {
						rev = s.suggestRev.Get()
					}
					return suggestKey{q: query.Get(), rev: rev}
				}, func(key suggestKey) {
					options, items := s.suggestions(key.q)
					ui.For(options, func(q string) string { return q }, func(q string) {
						item := cb.Item(q).Style(
							style.Height(36), style.Padding(0, 12, 0, 12), style.Gap(12), style.Align(style.Center),
							style.Radius(k.radiusSm), style.Cursor(style.CursorPointer), style.TextColor(k.text),
							style.Checked(style.Background(k.accent), style.TextColor(k.accentText)),
						).OnClick(func() {
							search(q)
						})
						item.Children(func() {
							ui.Icon(icon("search")).Style(style.FontSize(14))
							ui.Text(q).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
						})
					})
					if len(options) > 0 && len(items) > 0 {
						ui.Divider().Style(style.Margin(4, 0, 4, 0), style.Background(k.border))
					}
					for _, it := range items {
						s.suggestedItem(cb, it)
					}
				})
			})
		})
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
func (s *shell) suggestions(qv string) (searches []string, items []media.Item) {
	c := ui.Current()
	q := strings.TrimSpace(qv)
	if s.suggestContext == nil {
		s.suggestContext, s.cancelSuggestions = context.WithCancel(context.Background())
	}
	sources := s.suggestContext
	if wait := suggestPause - c.Now().Sub(s.queryAt); wait > 0 {
		c.After(wait, func() {
			if s.suggestRev != nil {
				s.suggestRev.Set(s.suggestRev.Peek() + 1)
			}
		})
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
func (s *shell) suggestedItem(cb *ui.ComboboxParts, it media.Item) {
	k := &s.lk
	key := suggestedKey(it)
	title, _, line, art := s.suggestedLine(it)
	item := cb.Item(key).Style(
		style.Height(48), style.Padding(0, 8, 0, 8), style.Gap(12), style.Align(style.Center),
		style.Radius(k.radiusSm), style.Cursor(style.CursorPointer), style.TextColor(k.text),
		style.Checked(style.Background(k.accent), style.TextColor(k.accentText)),
	).Label(locales.TopbarSuggestedLabel(title, line)).OnClick(func() {
		s.openSuggested(it)
	})
	item.Children(func() {
		s.cover("suggested-art"+key, art, 32, it.Artist != nil)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(title).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
			ui.Text(line).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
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
	s.query, s.queryAt, s.showSuggestions = text, time.Time{}, &show
	s.searchQuerySignal().Set(text)
	s.focusSearch()
	s.bumpSuggestions()
}

func (s *shell) bumpSuggestions() {
	if s.suggestRev != nil {
		s.suggestRev.Set(s.suggestRev.Peek() + 1)
	}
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
			s.bumpSuggestions()
			s.openSuggested(it)
			return
		}
	}
	log.Printf("mixmusic: capture: no %s among the suggestions", kind)
}

// openSuggested plays a song the box suggested at once, with its radio
// after it, or opens the page of an album, artist or playlist.
func (s *shell) openSuggested(it media.Item) {
	if !s.phone.on && s.railFolded() {
		s.searchFocused.Set(false)
	}
	if it.Track != nil {
		s.playWithRadio(*it.Track)
		return
	}
	if path := itemPath(it); path != "" {
		s.navigate(path)
	}
}
