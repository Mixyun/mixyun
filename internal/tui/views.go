package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

func (a *App) render() {
	a.targets = a.targets[:0]
	a.canvas.Resize()
	w, h := a.canvas.Size()
	if w <= 0 || h <= 0 {
		return
	}
	a.canvas.Clear(a.theme.Base)
	if a.showHelp {
		a.renderHelpOverlay(w, h)
		a.canvas.Flush()
		a.DrawCount++
		return
	}

	// Top header (row 0) + divider (row 1).
	a.renderHeader(w)
	if h > 2 {
		a.canvas.DrawHLine(0, 1, w, '─', a.theme.Border)
	}

	// Footer occupies bottom 4 rows: divider + 3 rows of Now Playing.
	footerH := 4
	contentTop := 2
	contentH := max(0, h-contentTop-footerH)

	if contentH > 0 {
		switch a.view {
		case ViewLyrics:
			a.renderLyrics(w, contentTop, contentH)
		case ViewQueue:
			a.renderQueue(w, contentTop, contentH)
		case ViewLibrary:
			a.renderLibrary(w, contentTop, contentH)
		case ViewSearch:
			a.renderSearch(w, contentTop, contentH)
		case ViewAccounts:
			a.renderAccounts(w, contentTop, contentH)
		}
	}

	if h >= footerH+1 {
		a.renderFooter(w, h-footerH)
	}

	a.canvas.Flush()
	a.DrawCount++
}

func (a *App) renderHeader(w int) {
	tabs := []string{a.msg.T("tab.lyrics"), a.msg.T("tab.queue"), a.msg.T("tab.library"), a.msg.T("tab.search"), a.msg.T("tab.accounts")}
	for i, label := range tabs {
		tabs[i] = fmt.Sprintf("%d %s", i+1, label)
	}
	brand := a.msg.T("app.title")
	if a.snap.RemoteMode {
		brand += " · " + a.msg.T("app.remote")
		if name := a.snap.RemoteName; name != "" && DisplayWidth(brand+name)+DisplayWidth(tabs[a.view])+15 <= w {
			brand += " " + name
		}
	}
	help := "? " + a.msg.T("tab.help")
	if DisplayWidth(brand+tabs[a.view]+help)+6 > w {
		help = "?"
	}
	if DisplayWidth(brand+tabs[a.view]+help)+6 > w {
		brand = ""
	}
	x := 1
	if brand != "" {
		x += a.canvas.DrawText(x, 0, w-2, brand, a.theme.AccentBold) + 2
	}
	right := w - DisplayWidth(help) - 1
	a.canvas.DrawText(right, 0, w, help, a.theme.Dim)
	a.target(right, 0, DisplayWidth(help), clickHelp, 0)
	a.drawTabs(x, 0, right-x-1, tabs, int(a.view))
}

// Keep the active label intact when the full row of tabs won't fit.
func (a *App) drawTabs(x, y, width int, labels []string, active int) {
	kind := clickCategory
	if y == 0 {
		kind = clickView
	}
	if DisplayWidth(strings.Join(labels, "  ")) > width {
		a.canvas.DrawText(x, y, width, labels[active], a.theme.TabActive)
		return
	}
	for i, label := range labels {
		style := a.theme.TabInactive
		if i == active {
			style = a.theme.TabActive
		}
		n := a.canvas.DrawText(x, y, width, label, style)
		a.target(x, y, n, kind, i)
		x += n + 2
	}
}

func (a *App) hint(y, w int, key string) {
	hint := a.msg.T(key)
	if DisplayWidth(hint) > w-2 {
		hint = a.msg.T(key + ".short")
	}
	a.canvas.DrawText(1, y, w-2, hint, a.theme.Dim)
}

func (a *App) renderLyrics(w, top, h int) {
	if a.snap.Track == nil {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("lyrics.empty"), a.theme.Bold)
		if !a.snap.RemoteMode && h >= 5 {
			a.canvas.DrawCentered(0, top+h/2+2, w, a.msg.T("lyrics.start"), a.theme.Accent)
		}
		return
	}
	entry, ok := a.lyricsCache[a.snap.Track.ID]
	if !ok || entry.loading {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("lyrics.loading"), a.theme.Dim)
		return
	}
	if entry.err != nil {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("lyrics.none"), a.theme.Dim)
		return
	}
	b := entry.bundle
	if b.Lyrics.Instrumental {
		a.canvas.DrawCentered(0, top+h/2, w, "♪ "+a.msg.T("lyrics.instrumental")+" ♪", a.theme.Accent)
		return
	}
	if len(b.Lyrics.Lines) == 0 {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("lyrics.none"), a.theme.Dim)
		return
	}

	// Build visual rows per lyric line so centering stays accurate when
	// translation and/or romanization lines are enabled.
	type visualRow struct {
		lineIdx int
		kind    int // 0=main, 1=roman, 2=translation
		text    string
	}
	var rows []visualRow
	lineFirstRow := make([]int, len(b.Lyrics.Lines))
	for i, ln := range b.Lyrics.Lines {
		lineFirstRow[i] = len(rows)
		mainText := ln.Text
		rom := ""
		if i < len(b.Romanized) {
			rom = b.Romanized[i]
		}
		tr := ""
		if i < len(b.Translations) {
			tr = b.Translations[i]
		}
		if b.RomanizeOnly && rom != "" {
			rows = append(rows, visualRow{lineIdx: i, kind: 0, text: rom})
		} else {
			rows = append(rows, visualRow{lineIdx: i, kind: 0, text: mainText})
			if rom != "" && rom != mainText {
				rows = append(rows, visualRow{lineIdx: i, kind: 1, text: rom})
			}
		}
		if tr != "" && tr != mainText {
			rows = append(rows, visualRow{lineIdx: i, kind: 2, text: tr})
		}
	}

	pos := EffectivePosition(a.snap, a.clock.Now())
	adjPosMs := pos.Milliseconds() + int64(b.OffsetMs)

	// Reserve last row for source attribution if space allows.
	drawH := h
	if b.Lyrics.Source != "" && h >= 4 {
		drawH = h - 1
		src := b.Lyrics.Source
		a.canvas.DrawText(max(1, w-DisplayWidth(src)-1), top+h-1, w-2, src, a.theme.Dim)
	}

	activeLine := -1
	startRow := 0
	if b.Lyrics.Synced {
		activeLine = ActiveLyricIndex(b.Lyrics.Lines, adjPosMs)
		anchorRow := 0
		if activeLine >= 0 && activeLine < len(lineFirstRow) {
			anchorRow = lineFirstRow[activeLine]
		}
		startRow = anchorRow - h/2
	} else {
		a.lyricsMaxScroll = max(0, len(rows)-drawH)
		a.lyricsScroll = clamp(a.lyricsScroll, 0, a.lyricsMaxScroll)
		startRow = a.lyricsScroll
	}

	for r := 0; r < drawH; r++ {
		idx := startRow + r
		if idx < 0 || idx >= len(rows) {
			continue
		}
		vr := rows[idx]
		y := top + r
		if vr.kind != 0 {
			st := a.theme.LyricSub
			if vr.lineIdx == activeLine {
				st = a.theme.Accent
			}
			a.canvas.DrawCentered(1, y, w-2, vr.text, st)
			continue
		}
		if !b.Lyrics.Synced {
			a.canvas.DrawCentered(1, y, w-2, vr.text, a.theme.Base)
			continue
		}
		if vr.lineIdx == activeLine {
			ln := b.Lyrics.Lines[vr.lineIdx]
			if len(ln.Words) > 0 && !b.RomanizeOnly {
				a.drawWordTimedLine(1, y, w-2, ln.Words, adjPosMs)
			} else {
				a.canvas.DrawCentered(1, y, w-2, vr.text, a.theme.LyricNow)
			}
		} else if vr.lineIdx < activeLine {
			a.canvas.DrawCentered(1, y, w-2, vr.text, a.theme.LyricPast)
		} else {
			a.canvas.DrawCentered(1, y, w-2, vr.text, a.theme.Base)
		}
	}
}

func (a *App) drawWordTimedLine(x, y, width int, words []lyrics.Word, adjPosMs int64) {
	if width <= 0 {
		return
	}
	var full strings.Builder
	for _, wd := range words {
		full.WriteString(wd.Text)
	}
	totalW := DisplayWidth(full.String())
	if totalW > width {
		// Fall back to truncated active line if wider than viewport.
		a.canvas.DrawCentered(x, y, width, full.String(), a.theme.LyricNow)
		return
	}
	curX := x + (width-totalW)/2
	for _, wd := range words {
		st := a.theme.LyricWordTo
		if int64(wd.StartMs) <= adjPosMs {
			st = a.theme.LyricWordOn
		}
		curX += a.canvas.DrawText(curX, y, x+width-curX, wd.Text, st)
	}
}

func (a *App) renderQueue(w, top, h int) {
	if len(a.snap.Queue) == 0 {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("queue.empty"), a.theme.Dim)
		return
	}
	a.queueCursor = clamp(a.queueCursor, 0, len(a.snap.Queue)-1)
	listH := max(1, h-1)
	start := listStart(a.queueCursor, len(a.snap.Queue), listH)
	for row := 0; row < listH && start+row < len(a.snap.Queue); row++ {
		i := start + row
		a.rowTarget(top+row, w, i)
		item := a.snap.Queue[i]
		y := top + row
		prefix := "  "
		if i == a.snap.Index {
			prefix = "▸ "
		}
		a.renderTrackRow(item.Track, fmt.Sprintf("%s%d. ", prefix, i+1), i == a.queueCursor, i == a.snap.Index, y, w)
	}
	a.hint(top+h-1, w, "queue.hint")
}

func (a *App) renderLibrary(w, top, h int) {
	if a.snap.RemoteMode {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("library.remote"), a.theme.Dim)
		return
	}
	if a.libDrill != nil {
		a.canvas.DrawText(1, top, w-2, "‹ Esc  "+a.libDrill.title, a.theme.Bold)
		a.target(1, top, 5, clickBack, 0)
	} else {
		labels := []string{a.msg.T("library.liked"), a.msg.T("library.mixes"), a.msg.T("library.services"), a.msg.T("library.history")}
		a.drawTabs(1, top, w-2, labels, int(a.libSection))
	}
	a.libCursor = clamp(a.libCursor, 0, max(0, a.libraryItemCount()-1))
	bodyTop := top + 2
	bodyH := max(1, h-3)
	if a.drillCancel != nil || (a.libSection == LibServices && a.servicesLoading) {
		a.canvas.DrawCentered(0, bodyTop+bodyH/2, w, a.msg.T("library.loading"), a.theme.Dim)
		a.hint(top+h-1, w, "library.hint")
		return
	}

	if a.libDrill != nil {
		a.renderTrackList(a.libDrill.tracks, a.libCursor, w, bodyTop, bodyH)
	} else {
		switch a.libSection {
		case LibLiked:
			a.renderTrackList(a.backend.LikedTracks(), a.libCursor, w, bodyTop, bodyH)
		case LibHistory:
			a.renderTrackList(a.backend.History(), a.libCursor, w, bodyTop, bodyH)
		case LibMixes:
			a.renderPlaylistList(a.backend.MixyunPlaylists(), a.libCursor, w, bodyTop, bodyH)
		case LibServices:
			pls := a.flatServicePlaylists()
			if len(pls) == 0 && a.servicesErr != "" {
				a.canvas.DrawCentered(0, bodyTop+bodyH/2, w, a.servicesErr, a.theme.Error)
			} else {
				a.renderPlaylistList(pls, a.libCursor, w, bodyTop, bodyH)
			}
		}
	}
	a.hint(top+h-1, w, "library.hint")
}

func (a *App) renderSearch(w, top, h int) {
	if !a.canSearch() {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("search.remote"), a.theme.Dim)
		return
	}
	filterLabel := "[" + a.msg.T("search.allSources") + "]"
	filterStyle := a.theme.Dim
	if a.searchSource != "" {
		filterLabel = "[" + a.sourceLabel(a.searchSource) + "]"
		filterStyle = a.theme.AccentBold
	}
	fw := DisplayWidth(filterLabel)
	prompt := a.msg.T("search.prompt")
	queryRight := w - 1
	if w >= 28 && fw+DisplayWidth(prompt)+6 < w {
		fx := w - fw - 1
		a.canvas.DrawText(fx, top, fw, filterLabel, filterStyle)
		if !a.searchTyping {
			a.target(fx, top, fw, clickSourceFilter, 0)
		}
		queryRight = fx - 1
	}
	a.target(1, top, max(1, queryRight-1), clickSearch, 0)
	x := 1 + a.canvas.DrawText(1, top, max(1, queryRight-1), prompt, a.theme.AccentBold)
	if a.searchTyping {
		a.renderQuery(x, top, max(0, queryRight-x))
		a.hint(top+h-1, w, "search.edit")
	} else {
		a.canvas.DrawText(x, top, max(0, queryRight-x), a.searchQuery, a.theme.Bold)
		a.hint(top+h-1, w, "search.hint")
	}
	if a.searchDrill != nil {
		a.canvas.DrawText(1, top+1, w-2, "‹ Esc  "+a.searchDrill.title, a.theme.Bold)
		a.target(1, top+1, 5, clickBack, 0)
	} else {
		labels := []string{a.msg.T("search.songs"), a.msg.T("search.albums"), a.msg.T("search.artists"), a.msg.T("search.playlists")}
		counts := []int{len(a.searchRes.Tracks), len(a.searchRes.Albums), len(a.searchRes.Artists), len(a.searchRes.Playlists)}
		for i, count := range counts {
			if count > 0 {
				labels[i] += fmt.Sprintf(" %d", count)
			}
		}
		width := w - 2
		if total := counts[a.searchTab]; total > max(1, h-4) {
			position := fmt.Sprintf("%d/%d", a.searchCursor+1, total)
			width -= DisplayWidth(position) + 1
			a.canvas.DrawText(width+2, top+1, w, position, a.theme.Dim)
		}
		a.drawTabs(1, top+1, width, labels, int(a.searchTab))
		if h >= 5 {
			a.renderSources(w, top+2)
		}
	}

	bodyTop := top + 3
	bodyH := max(1, h-4)
	middle := bodyTop + bodyH/2
	switch {
	case a.drillCancel != nil || (a.searchPending > 0 && a.searchTotalCount() == 0):
		a.canvas.DrawCentered(0, middle, w, a.msg.T("search.searching"), a.theme.Dim)
	case a.searchDrill != nil:
		a.renderTrackList(a.searchDrill.tracks, a.searchCursor, w, bodyTop, bodyH)
	case a.searchQuery == "":
		if !a.searchTyping {
			a.canvas.DrawCentered(0, middle, w, a.msg.T("search.empty"), a.theme.Dim)
		}
	case a.searchTotalCount() == 0:
		if a.failedSource() != "" && resultCount(a.searchRes) == 0 && !a.searchTyping {
			a.canvas.DrawCentered(0, middle, w, a.msg.T("search.failed"), a.theme.Error)
		} else {
			a.canvas.DrawCentered(0, middle, w, a.msg.T("search.none"), a.theme.Dim)
		}
	default:
		switch a.searchTab {
		case SearchSongs:
			a.renderTrackList(a.searchRes.Tracks, a.searchCursor, w, bodyTop, bodyH)
		case SearchAlbums:
			a.renderAlbumList(a.searchRes.Albums, a.searchCursor, w, bodyTop, bodyH)
		case SearchArtists:
			a.renderArtistList(a.searchRes.Artists, a.searchCursor, w, bodyTop, bodyH)
		case SearchPlaylists:
			a.renderPlaylistList(a.searchRes.Playlists, a.searchCursor, w, bodyTop, bodyH)
		}
	}
}

func (a *App) renderSources(w, y int) {
	x := 1
	// Failed sources come first so the retry action fits narrow screens.
	for _, failures := range []bool{true, false} {
		for i, status := range a.searchSources {
			if (status.err != nil) != failures {
				continue
			}
			style := a.theme.Dim
			if !failures && status.source == a.searchSource {
				style = a.theme.AccentBold
			}
			label := a.sourceLabel(status.source)
			switch {
			case status.loading:
				label += " …"
			case status.err != nil:
				style = a.theme.Error
				label += " !"
				if !a.searchTyping && status.source == a.failedSource() {
					label += " " + a.msg.T("search.retry")
				}
			default:
				label += fmt.Sprintf(" %d", status.count)
			}
			if x+DisplayWidth(label) > w-1 && x > 1 {
				if x <= w {
					a.canvas.DrawText(w-2, y, 1, "…", a.theme.Dim)
				}
				return
			}
			n := a.canvas.DrawText(x, y, w-x-1, label, style)
			if !a.searchTyping {
				if failures {
					a.target(x, y, n, clickRetry, i)
				} else {
					a.target(x, y, n, clickSource, i)
				}
			}
			x += n + 2
		}
	}
}

// Scroll the text by whole runes, reserving a cell for the insertion point.
func (a *App) renderQuery(x, y, width int) {
	if width < 1 {
		return
	}
	start, offset := a.searchCaret, 0
	for start > 0 {
		size := runewidth.RuneWidth(a.searchInput[start-1])
		if offset+size >= width {
			break
		}
		offset += size
		start--
	}
	a.canvas.DrawText(x, y, offset, string(a.searchInput[start:a.searchCaret]), a.theme.Bold)
	a.canvas.DrawText(x+offset, y, width-offset, string(a.searchInput[a.searchCaret:]), a.theme.Bold)
	a.canvas.SetCursor(x+offset, y)
}

func (a *App) renderAccounts(w, top, h int) {
	if a.snap.RemoteMode {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("accounts.remote"), a.theme.Dim)
		return
	}
	if a.qrActive {
		if a.qrLoading {
			a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("np.loading"), a.theme.Dim)
			return
		}
		lines := RenderQRHalfBlocks(a.qrLogin.Matrix, true)
		startY := top + max(0, (h-len(lines)-2)/2)
		for i, ln := range lines {
			if startY+i >= top+h-1 {
				break
			}
			a.canvas.DrawCentered(0, startY+i, w, ln, a.theme.Base)
		}
		a.canvas.DrawCentered(0, min(top+h-1, startY+len(lines)+1), w, a.qrStatus, a.theme.AccentBold)
		return
	}
	if a.accountsLoading {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("np.loading"), a.theme.Dim)
		return
	}
	a.canvas.DrawText(1, top, w-2, a.msg.T("accounts.title"), a.theme.Bold)
	rows := max(1, (h-2)/2)
	start := listStart(a.accountCursor, len(a.accounts), rows)
	for i := start; i < len(a.accounts); i++ {
		acc := a.accounts[i]
		y := top + 2 + (i-start)*2
		if y >= top+h-1 {
			break
		}
		status := a.msg.T("accounts.signedOut")
		stStatus := a.theme.Dim
		if acc.SignedIn {
			status = a.msg.T("accounts.signedIn")
			if acc.Detail != "" {
				status += " (" + acc.Detail + ")"
			}
			stStatus = a.theme.Success
		}
		st := a.theme.Base
		if i == a.accountCursor {
			st = a.theme.Selected
			stStatus = a.theme.Selected
			a.canvas.FillLine(0, y, w, st)
		}
		n := a.canvas.DrawText(2, y, w/2, acc.Name, st)
		a.rowTarget(y, w, i)
		a.canvas.DrawText(4+n, y, max(0, w-n-5), status, stStatus)
		if y+1 < top+h-1 {
			note := a.msg.T("accounts.desktop")
			if acc.SupportsQR {
				note = a.msg.T("accounts.neteaseTip")
			}
			a.canvas.DrawText(4, y+1, w-5, note, a.theme.Dim)
		}
	}
}

func (a *App) renderTrackList(tracks []media.Track, cursor, w, top, h int) {
	if len(tracks) == 0 {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("library.empty"), a.theme.Dim)
		return
	}
	cursor = clamp(cursor, 0, len(tracks)-1)
	start := a.firstRow(cursor, len(tracks), h)
	for row := 0; row < h && start+row < len(tracks); row++ {
		i := start + row
		a.rowTarget(top+row, w, i)
		a.renderTrackRow(tracks[i], "", i == cursor, false, top+row, w)
	}
}

func (a *App) renderTrackRow(track media.Track, prefix string, selected, playing bool, y, w int) {
	title, detail := a.theme.Base, a.theme.Dim
	if playing {
		title = a.theme.AccentBold
	}
	if selected {
		title, detail = a.theme.Selected.Bold(true), a.theme.Selected
		a.canvas.FillLine(0, y, w, detail)
	}
	right := w - 1
	if track.DurationMs > 0 && w >= 26 {
		duration := formatDuration(time.Duration(track.DurationMs) * time.Millisecond)
		right -= DisplayWidth(duration)
		a.canvas.DrawText(right, y, w, duration, detail)
		right -= 2
	}
	if src := a.sourceLabel(track.Source); src != "" && right >= 30 {
		a.canvas.DrawText(right-DisplayWidth(src), y, 10, src, detail)
		right -= 11
	}
	if !a.snap.RemoteMode && a.backend.IsLiked(track.ID) {
		a.canvas.DrawText(right-1, y, 1, "♥", title)
	}
	artist := formatArtists(track.Artists)
	label := prefix + track.Title
	if right >= 46 {
		split := right * 3 / 5
		a.canvas.DrawText(1, y, split-2, label, title)
		a.canvas.DrawText(split, y, right-split-3, artist, detail)
	} else {
		if artist != "" {
			label += " — " + artist
		}
		a.canvas.DrawText(1, y, right-4, label, title)
	}
}

func (a *App) renderPlaylistList(pls []media.Playlist, cursor, w, top, h int) {
	if len(pls) == 0 {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("library.empty"), a.theme.Dim)
		return
	}
	cursor = clamp(cursor, 0, len(pls)-1)
	start := a.firstRow(cursor, len(pls), h)
	for row := 0; row < h && start+row < len(pls); row++ {
		i := start + row
		a.rowTarget(top+row, w, i)
		pl := pls[i]
		y := top + row
		right := sourceBadge(pl.Source)
		if pl.TrackCount > 0 {
			right = fmt.Sprintf("%d  %s", pl.TrackCount, right)
		}
		rw := DisplayWidth(right)
		leftW := max(10, w-rw-3)
		label := pl.Title
		if pl.Owner != "" {
			label += " — " + pl.Owner
		}
		st := a.theme.Base
		if i == cursor {
			st = a.theme.Selected
			a.canvas.FillLine(0, y, w, st)
		}
		a.canvas.DrawText(1, y, leftW, label, st)
		if rw > 0 && w-rw-1 > leftW {
			a.canvas.DrawText(w-rw-1, y, rw, right, st)
		}
	}
}

func (a *App) renderAlbumList(albums []media.Album, cursor, w, top, h int) {
	if len(albums) == 0 {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("search.none"), a.theme.Dim)
		return
	}
	cursor = clamp(cursor, 0, len(albums)-1)
	start := a.firstRow(cursor, len(albums), h)
	for row := 0; row < h && start+row < len(albums); row++ {
		i := start + row
		a.rowTarget(top+row, w, i)
		al := albums[i]
		y := top + row
		right := sourceBadge(al.Source)
		rw := DisplayWidth(right)
		label := al.Title
		if ar := formatArtists(al.Artists); ar != "" {
			label += " — " + ar
		}
		st := a.theme.Base
		if i == cursor {
			st = a.theme.Selected
			a.canvas.FillLine(0, y, w, st)
		}
		a.canvas.DrawText(1, y, max(10, w-rw-3), label, st)
		if rw > 0 {
			a.canvas.DrawText(w-rw-1, y, rw, right, st)
		}
	}
}

func (a *App) renderArtistList(artists []media.Artist, cursor, w, top, h int) {
	if len(artists) == 0 {
		a.canvas.DrawCentered(0, top+h/2, w, a.msg.T("search.none"), a.theme.Dim)
		return
	}
	cursor = clamp(cursor, 0, len(artists)-1)
	start := a.firstRow(cursor, len(artists), h)
	for row := 0; row < h && start+row < len(artists); row++ {
		i := start + row
		a.rowTarget(top+row, w, i)
		ar := artists[i]
		y := top + row
		right := sourceBadge(ar.Source)
		rw := DisplayWidth(right)
		st := a.theme.Base
		if i == cursor {
			st = a.theme.Selected
			a.canvas.FillLine(0, y, w, st)
		}
		a.canvas.DrawText(1, y, max(10, w-rw-3), ar.Name, st)
		if rw > 0 {
			a.canvas.DrawText(w-rw-1, y, rw, right, st)
		}
	}
}

func (a *App) renderFooter(w, top int) {
	a.canvas.DrawHLine(0, top, w, '─', a.theme.Border)

	// Row 1: Play state + Track title — artist · album + Source + Modes.
	y1 := top + 1
	icon := "❚❚"
	if a.snap.Loading {
		icon = "…"
	} else if a.snap.Playing {
		icon = "▶ "
	}
	var badges []string
	if a.snap.Track != nil {
		if sb := a.sourceLabel(a.snap.Track.Source); sb != "" {
			badges = append(badges, "["+sb+"]")
		}
		if !a.snap.RemoteMode && a.backend.IsLiked(a.snap.Track.ID) {
			badges = append(badges, "♥")
		}
	}
	if a.snap.Shuffle {
		badges = append(badges, a.msg.T("np.shuffle"))
	}
	if rpt := repeatLabel(a.snap.Repeat, a.msg); rpt != "" {
		badges = append(badges, rpt)
	}
	rightStr := strings.Join(badges, " ")
	rw := DisplayWidth(rightStr)
	if w-rw < 18 {
		rw = 0
	}

	leftStr := a.msg.T("np.nothing")
	if a.snap.Track != nil {
		leftStr = a.snap.Track.Title
		if ar := formatArtists(a.snap.Track.Artists); ar != "" {
			leftStr += " — " + ar
		}
		if a.snap.Track.Album != nil && a.snap.Track.Album.Name != "" {
			leftStr += " · " + a.snap.Track.Album.Name
		}
	}
	a.canvas.DrawText(1, y1, 3, icon, a.theme.AccentBold)
	a.target(1, y1, 3, clickToggle, 0)
	a.canvas.DrawText(4, y1, max(0, w-rw-6), leftStr, a.theme.Bold)
	if rw > 0 && w-rw-1 > 4 {
		a.canvas.DrawText(w-rw-1, y1, rw, rightStr, a.theme.Badge)
	}

	// Row 2: Progress bar + elapsed/duration + volume.
	y2 := top + 2
	pos := EffectivePosition(a.snap, a.clock.Now())
	dur := a.snap.Duration
	timeStr := formatDuration(pos) + "/" + formatDuration(dur)
	if a.snap.Live {
		timeStr = a.msg.T("np.live")
	}
	volPct := int(a.snap.Volume*100 + 0.5)
	volStr := fmt.Sprintf("%s %3d%%", a.msg.T("np.vol"), volPct)
	if a.snap.Muted {
		volStr = a.msg.T("np.muted")
	}

	rightMeta := " " + timeStr + "  " + volStr
	rmw := DisplayWidth(rightMeta)
	if rmw+6 > w {
		rightMeta = " " + timeStr
		rmw = DisplayWidth(rightMeta)
	} else {
		a.target(w-1-DisplayWidth(volStr), y2, DisplayWidth(volStr), clickVolume, 0)
	}
	barW := max(0, w-rmw-2)
	a.barWidth = barW
	a.target(1, y2, barW, clickSeek, 0)
	filled := 0
	if a.snap.Live {
		filled = barW
	} else if dur > 0 && pos > 0 {
		filled = int(float64(pos) / float64(dur) * float64(barW))
		filled = clamp(filled, 0, barW)
	}
	for i := 0; i < barW; i++ {
		ch := '─'
		st := a.theme.ProgressOff
		if i < filled {
			ch = '━'
			st = a.theme.ProgressOn
		} else if i == filled && a.snap.Track != nil && !a.snap.Live {
			ch = '●'
			st = a.theme.AccentBold
		}
		a.canvas.SetCell(1+i, y2, ch, st)
	}
	a.canvas.DrawText(1+barW, y2, rmw, rightMeta, a.theme.Dim)

	// Row 3: Toast / error or subtle key hints.
	y3 := top + 3
	switch {
	case a.searchTyping:
		a.hint(y3, w, "search.editKeys")
	case a.toast != "":
		a.canvas.DrawText(1, y3, w-2, a.toast, a.theme.Accent)
	case a.snap.Error != "":
		a.canvas.DrawText(1, y3, w-2, a.snap.Error, a.theme.Error)
	default:
		a.hint(y3, w, "footer.hint")
	}
}

func (a *App) helpLayout() (columns, rows, limit int) {
	w, h := a.canvas.Size()
	columns = 1
	if w >= 78 {
		columns = 2
	}
	total := (len(DefaultBindings) + columns - 1) / columns
	rows = clamp(h-4, 1, total)
	return columns, rows, total - rows
}

func (a *App) renderHelpOverlay(w, h int) {
	cols, rows, limit := a.helpLayout()
	a.helpOffset = clamp(a.helpOffset, 0, limit)
	width := min(w, cols*44)
	x0, y0 := (w-width)/2, max(0, (h-rows-4)/2)
	a.canvas.DrawText(x0+1, y0, width-2, a.msg.T("help.title"), a.theme.AccentBold)
	a.canvas.DrawHLine(x0, y0+1, width, '─', a.theme.Border)
	colWidth := width / cols
	keyWidth := min(13, colWidth/2)
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			i := (a.helpOffset+row)*cols + col
			if i >= len(DefaultBindings) {
				break
			}
			b := DefaultBindings[i]
			x, y := x0+col*colWidth+1, y0+2+row
			a.canvas.DrawText(x, y, keyWidth-1, b.Display, a.theme.AccentBold)
			a.canvas.DrawText(x+keyWidth, y, colWidth-keyWidth-2, a.msg.T(b.LabelKey), a.theme.Base)
		}
	}
	y := y0 + rows + 2
	a.canvas.DrawHLine(x0, y, width, '─', a.theme.Border)
	hint := a.msg.T("help.close")
	if limit > 0 {
		hint = fmt.Sprintf("%s  ↑↓  %d/%d", hint, a.helpOffset+rows, limit+rows)
	}
	a.canvas.DrawText(x0+1, y+1, width-2, hint, a.theme.Dim)
	a.target(x0+1, y+1, DisplayWidth(a.msg.T("help.close")), clickHelp, 0)
}

// Appending another search source must not recenter the viewport.
func (a *App) firstRow(cursor, total, height int) int {
	if a.view != ViewSearch || a.searchDrill != nil {
		return listStart(cursor, total, height)
	}
	a.searchTop = clamp(a.searchTop, max(0, cursor-height+1), min(cursor, max(0, total-height)))
	return a.searchTop
}

func listStart(cursor, total, height int) int {
	if total <= height || height <= 0 {
		return 0
	}
	start := cursor - height/2
	if start < 0 {
		start = 0
	}
	if start+height > total {
		start = total - height
	}
	return start
}
