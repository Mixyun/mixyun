package main

import (
	"math"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/locales"
)

// command is something the user can do from anywhere: by its shortcut, or
// from the command palette. Its id and shortcut are the web interface's,
// so the shortcuts the user set apply to both. Its group is an ID too: the
// group's name in the language shown is commandGroup's.
type command struct {
	id, title, shortcut, group string
	run                        func()
}

// commandGroup names a group of commands in the language shown.
func commandGroup(group string) string {
	switch group {
	case "playback":
		return locales.CmdGroupPlayback()
	case "go to":
		return locales.CmdGroupGoTo()
	case "view":
		return locales.CmdGroupView()
	case "add-ons":
		return locales.CmdGroupAddons()
	case "settings":
		return locales.CmdGroupSettings()
	case "plugins":
		return locales.CmdGroupPlugins()
	case "themes":
		return locales.MarketplaceThemes()
	case "search":
		return locales.CmdGroupSearch()
	}
	return group
}

// commands are MixYun's own commands, and those of plugins.
func (s *shell) commands() []command {
	cmds := s.builtinCommands()
	cmds = append(cmds, s.themeCommands...)
	cmds = append(cmds, s.lyricStyleCommands()...)
	for _, pc := range s.plugins.Commands() {
		cmds = append(cmds, command{pc.ID, pc.Title, pc.Shortcut, locales.CmdGroupPlugins(), pc.Run})
	}
	if onPhone {
		cmds = slices.DeleteFunc(cmds, func(c command) bool { return computerCommands[c.id] })
	}
	if !s.stageAvailable() {
		cmds = slices.DeleteFunc(cmds, func(c command) bool { return c.id == "view.lyricsStage" })
	}
	return cmds
}

// Built-in actions read the current state when invoked so keyboard bindings
// can keep their callbacks across track changes.
func (s *shell) builtinCommands() []command {
	return []command{
		{"player.toggle", locales.CmdPlayerToggle(), "Space", locales.CmdGroupPlayback(), s.p.Toggle},
		{"player.next", locales.CmdPlayerNext(), "Mod+ArrowRight", locales.CmdGroupPlayback(), s.p.Next},
		{"player.previous", locales.CmdPlayerPrevious(), "Mod+ArrowLeft", locales.CmdGroupPlayback(), s.p.Previous},
		{"player.forward", locales.CmdPlayerForward(), "ArrowRight", locales.CmdGroupPlayback(), func() { s.p.Seek(s.p.State().Position + 10e9) }},
		{"player.back", locales.CmdPlayerBack(), "ArrowLeft", locales.CmdGroupPlayback(), func() { s.p.Seek(s.p.State().Position - 10e9) }},
		{"player.previousLyric", locales.CmdPlayerPreviousLyric(), "Alt+ArrowUp", locales.CmdGroupPlayback(), func() { s.stepLyric(-1) }},
		{"player.nextLyric", locales.CmdPlayerNextLyric(), "Alt+ArrowDown", locales.CmdGroupPlayback(), func() { s.stepLyric(1) }},
		{"player.highlight", locales.PlayerJumpToHighlight(), "", locales.CmdGroupPlayback(), s.jumpToHighlight},
		{"player.volumeUp", locales.CmdPlayerVolumeUp(), "ArrowUp", locales.CmdGroupPlayback(), func() { s.p.SetVolume(s.p.State().Volume + 0.05) }},
		{"player.volumeDown", locales.CmdPlayerVolumeDown(), "ArrowDown", locales.CmdGroupPlayback(), func() { s.p.SetVolume(s.p.State().Volume - 0.05) }},
		{"player.mute", locales.CmdPlayerMute(), "M", locales.CmdGroupPlayback(), s.p.ToggleMute},
		{"player.faster", locales.CmdPlayerFaster(), "", locales.CmdGroupPlayback(), func() { s.stepSpeed(1) }},
		{"player.slower", locales.CmdPlayerSlower(), "", locales.CmdGroupPlayback(), func() { s.stepSpeed(-1) }},
		{"player.normalSpeed", locales.CmdPlayerNormalSpeed(), "", locales.CmdGroupPlayback(), func() { s.changeSpeed(1) }},
		{"player.shuffle", locales.PlayerShuffle(), "Mod+S", locales.CmdGroupPlayback(), s.p.ToggleShuffle},
		{"player.repeat", locales.CmdPlayerRepeat(), "Mod+R", locales.CmdGroupPlayback(), s.p.CycleRepeat},
		{"player.like", locales.CmdPlayerLike(), "Mod+L", locales.CmdGroupPlayback(), func() {
			if cur, ok := s.p.State().Current(); ok {
				s.setLiked(cur.Track, !s.a.IsLiked(cur.Track.ID))
			}
		}},
		{"player.dislike", locales.CmdPlayerDislike(), "Mod+D", locales.CmdGroupPlayback(), func() {
			if cur, ok := s.p.State().Current(); ok {
				s.setDisliked(cur.Track, !s.a.IsDisliked(cur.Track.ID))
			}
		}},
		{"player.radio", locales.CmdPlayerRadio(), "", locales.CmdGroupPlayback(), func() {
			if cur, ok := s.p.State().Current(); ok {
				s.startRadio(cur.Track)
			} else {
				s.pushNote(notice(locales.CmdPlayFirst()))
			}
		}},
		{"player.openFiles", locales.CmdPlayerOpenFiles(), "Mod+O", locales.CmdGroupPlayback(), s.openMusicFiles},
		{"go.home", locales.CmdGoHome(), "Alt+1", locales.CmdGroupGoTo(), func() { s.navigate("/") }},
		{"go.search", locales.RailSearch(), "Mod+F", locales.CmdGroupGoTo(), s.focusSearch},
		{"go.library", locales.RailLibrary(), "Alt+2", locales.CmdGroupGoTo(), func() { s.navigate("/library") }},
		{"go.liked", locales.RailLikedSongs(), "Alt+3", locales.CmdGroupGoTo(), func() { s.navigate("/library/liked") }},
		{"go.downloads", locales.RailDownloads(), "", locales.CmdGroupGoTo(), func() { s.navigate("/library/downloads") }},
		{"go.computer", locales.CmdGoComputer(), "", locales.CmdGroupGoTo(), func() { s.navigate("/library/computer") }},
		{"go.nowPlaying", locales.CmdGoNowPlaying(), "Alt+4", locales.CmdGroupGoTo(), func() { s.navigate("/now-playing") }},
		{"go.wall", locales.RailRecordWall(), "", locales.CmdGroupGoTo(), func() { s.navigate("/wall") }},
		{"go.stats", locales.RailStats(), "", locales.CmdGroupGoTo(), func() { s.navigate("/stats") }},
		{"go.marketplace", locales.RailMarketplace(), "", locales.CmdGroupGoTo(), func() { s.navigate("/marketplace") }},
		{"go.settings", locales.RailSettings(), "Mod+,", locales.CmdGroupGoTo(), func() { s.navigate("/settings") }},
		{"go.settingsSearch", locales.SettingsSearchLabel(), "", locales.CmdGroupGoTo(), s.searchSettings},
		{"view.queue", locales.CmdViewQueue(), "Mod+J", locales.CmdGroupView(), func() { s.togglePanel("queue") }},
		{"view.lyricsChoice", locales.CmdViewLyricsChoice(), "", locales.CmdGroupView(), s.openCurrentLyricsChoice},
		{"view.lyricsStage", locales.CmdViewLyricsStage(), "Mod+Shift+F", locales.CmdGroupView(), s.toggleStage},
		{"view.palette", locales.CmdViewPalette(), "Mod+K", locales.CmdGroupView(), func() { s.setPaletteOpen(!s.paletteOpen) }},
		{"view.mini", locales.CmdViewMini(), "Mod+M", locales.CmdGroupView(), s.showMini},
		{"view.keepOnTop", locales.CmdViewKeepOnTop(), "", locales.CmdGroupView(), s.toggleOnTop},
		{"view.video", locales.CmdViewVideo(), "", locales.CmdGroupView(), s.toggleVideos},
		{"view.movingCovers", locales.CmdViewMovingCovers(), "", locales.CmdGroupView(), s.toggleMovingCovers},
		{"view.sidebar", locales.CmdViewSidebar(), "Mod+B", locales.CmdGroupView(), s.toggleRail},
		{"view.refresh", locales.CmdViewRefresh(), refreshKeys, locales.CmdGroupView(), s.refreshPage},
		{"view.zoomIn", locales.CmdViewZoomIn(), "Mod+=", locales.CmdGroupView(), func() { s.zoomBy(1) }},
		{"view.zoomOut", locales.CmdViewZoomOut(), "Mod+-", locales.CmdGroupView(), func() { s.zoomBy(-1) }},
		{"view.zoomReset", locales.CmdViewZoomReset(), "Mod+0", locales.CmdGroupView(), func() { s.setZoom(1) }},
		{"addons.reload", locales.CmdAddonsReload(), "", locales.CmdGroupAddons(), func() {
			s.plugins.Retry()
			s.svc.Addons.Reload()
			s.pushNote(notice(locales.CmdAddonsReloaded()))
		}},
		{"settings.welcome", locales.CmdSettingsWelcome(), "", locales.CmdGroupSettings(), s.openWelcome},
		{"settings.openFile", locales.CmdSettingsOpenFile(), "", locales.CmdGroupSettings(), s.openSettingsFile},
		{"backup.export", locales.BackupExportTitle(), "", locales.CmdGroupSettings(), s.exportBackup},
		{"backup.import", locales.BackupImportTitle(), "", locales.CmdGroupSettings(), s.chooseBackup},
	}
}

// Only bindings use these cached actions. The palette still rebuilds its
// localized titles, and plugins and theme choices can change at any time.
func (s *shell) shortcutCommands(yield func(command) bool) {
	if s.keyCommands == nil {
		s.keyCommands = s.builtinCommands()
		s.styleKeys = s.lyricStyleCommands()
	}
	for _, list := range [][]command{s.keyCommands, s.themeCommands, s.styleKeys} {
		for _, cmd := range list {
			if onPhone && computerCommands[cmd.id] {
				continue
			}
			if !s.stageAvailable() && cmd.id == "view.lyricsStage" {
				continue
			}
			if !yield(cmd) {
				return
			}
		}
	}
	for _, pc := range s.plugins.Commands() {
		if onPhone && computerCommands[pc.ID] {
			continue
		}
		if !yield(command{id: pc.ID, shortcut: pc.Shortcut, run: pc.Run}) {
			return
		}
	}
}

// computerCommands are the commands a phone leaves out (#63): the mini
// player, a window kept on top and the sidebar, as a phone shows one
// window without a rail; settings.json in an editor; and the backups,
// whose files a phone's apps keep to themselves.
var computerCommands = map[string]bool{
	"view.mini": true, "view.keepOnTop": true, "view.sidebar": true, "settings.openFile": true, "settings.welcome": true,
	"go.wall": true, "backup.export": true, "backup.import": true,
}

// stepSpeed moves the speed of the kind of track that plays, songs or
// podcasts, a quarter up, or down for a negative dir, to the next quarter:
// 1.1× goes up to 1.25×, then 1.5×, and down to 1×.
func (s *shell) stepSpeed(dir int) {
	speed, _ := s.playingSpeed()
	v := *speed
	if dir > 0 {
		v = (math.Floor(4*v) + 1) / 4
	} else {
		v = (math.Ceil(4*v) - 1) / 4
	}
	s.changeSpeed(v)
}

// changeSpeed sets the speed of the kind of track that plays, songs or
// podcasts, and tells it: a Spotify device plays its track at its own, as a
// live stream plays.
func (s *shell) changeSpeed(v float64) {
	s.setSpeed(v)
	speed, podcasts := s.playingSpeed()
	kind := "songs"
	if podcasts {
		kind = "podcasts"
	}
	why := s.speedLocked()
	var msg string
	switch {
	case *speed == 1 && why == "":
		msg = locales.CmdSpeedOwn(kind)
	case *speed == 1:
		msg = locales.CmdSpeedOwnWhy(kind, why)
	case why == "":
		msg = locales.CmdSpeedAt(kind, speedLabel(*speed))
	default:
		msg = locales.CmdSpeedAtWhy(kind, speedLabel(*speed), why)
	}
	s.pushNote(notice(msg))
}

// shortcutOf is a command's shortcut: the user's, or its own, unless
// the user gave those keys to another command, which keeps them.
func (s *shell) shortcutOf(cmd command) string {
	if v, ok := s.set.Shortcuts[cmd.id]; ok {
		return v
	}
	if s.givenAway(cmd.id, cmd.shortcut) {
		return ""
	}
	return cmd.shortcut
}

// givenAway tells whether the user gave the keys of a shortcut to a
// command other than id, as its shortcut or its global shortcut.
func (s *shell) givenAway(id, keys string) bool {
	if keys == "" {
		return false
	}
	for other, v := range s.set.Shortcuts {
		if other != id && sameShortcut(v, keys) {
			return true
		}
	}
	for other, v := range s.set.GlobalShortcuts {
		if other != id && sameShortcut(v, keys) {
			return true
		}
	}
	return false
}

// alsoKeys are more shortcuts of commands, which work while a command
// keeps its own: Mod+Shift+= zooms in too, the keys of + on many
// layouts.
var alsoKeys = map[string][]string{"view.zoomIn": {"Mod+Shift+="}}

// shortcutsOf are all the shortcuts of a command, reusing buf.
func (s *shell) shortcutsOf(cmd command, buf *[2]string) []string {
	keys := s.shortcutOf(cmd)
	all := append(buf[:0], keys)
	if _, custom := s.set.Shortcuts[cmd.id]; !custom && keys == cmd.shortcut {
		for _, more := range alsoKeys[cmd.id] {
			if !s.givenAway(cmd.id, more) {
				all = append(all, more)
			}
		}
	}
	return all
}

// keyNames are the keys of shortcuts, as the web interface names them.
var keyNames = map[string]ui.Key{
	"Space": ui.KeySpace, "Enter": ui.KeyEnter, "Escape": ui.KeyEscape, "Tab": ui.KeyTab,
	"Backspace": ui.KeyBackspace, "Delete": ui.KeyDelete, "Home": ui.KeyHome, "End": ui.KeyEnd,
	"PageUp": ui.KeyPageUp, "PageDown": ui.KeyPageDown,
	"ArrowLeft": ui.KeyLeft, "ArrowRight": ui.KeyRight, "ArrowUp": ui.KeyUp, "ArrowDown": ui.KeyDown,
	",": ui.KeyComma, ".": ui.KeyPeriod, "/": ui.KeySlash, ";": ui.KeySemicolon, "-": ui.KeyMinus, "=": ui.KeyEqual,
	"[": ui.KeyBracketLeft, "]": ui.KeyBracketRight, "\\": ui.KeyBackslash, "`": ui.KeyBackquote, "'": ui.KeyQuote,
	"F1": ui.KeyF1, "F2": ui.KeyF2, "F3": ui.KeyF3, "F4": ui.KeyF4, "F5": ui.KeyF5, "F6": ui.KeyF6,
	"F7": ui.KeyF7, "F8": ui.KeyF8, "F9": ui.KeyF9, "F10": ui.KeyF10, "F11": ui.KeyF11, "F12": ui.KeyF12,
}

func init() {
	for i, k := range []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		keyNames[string(rune('0'+i))] = k
	}
	letters := []ui.Key{ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI, ui.KeyJ, ui.KeyK, ui.KeyL, ui.KeyM,
		ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR, ui.KeyS, ui.KeyT, ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ}
	for i, k := range letters {
		keyNames[string(rune('A'+i))] = k
	}
	for name, k := range keyNames {
		keyNameOf[k] = name
	}
}

// keyNameOf names the keys of shortcuts.
var keyNameOf = map[ui.Key]string{}

// shortcutName writes keys pressed as a shortcut, as "Mod+Shift+L", or ""
// for a key that has no name in shortcuts, as a modifier alone.
func shortcutName(mods ui.Modifiers, key ui.Key) string {
	name, ok := keyNameOf[key]
	if !ok {
		return ""
	}
	var parts []string
	if mods&ui.Cmd != 0 {
		parts = append(parts, "Mod")
	}
	// Control on macOS, where Mod is Cmd, and the Windows key elsewhere.
	if mods&ui.Ctrl != 0 && ui.Cmd != ui.Ctrl {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&ui.Super != 0 && ui.Cmd != ui.Super {
		parts = append(parts, "Meta")
	}
	return strings.Join(append(parts, name), "+")
}

// sameShortcut tells whether two shortcuts are the same keys, however
// written, as Mod+K and Ctrl+K off macOS.
func sameShortcut(a, b string) bool {
	am, ak, aok := parseShortcut(a)
	bm, bk, bok := parseShortcut(b)
	return aok == bok && am == bm && ak == bk
}

// parseShortcut reads a shortcut as "Mod+Shift+L": Mod is Ctrl, or Cmd on
// macOS.
func parseShortcut(s string) (ui.Modifiers, ui.Key, bool) {
	if s == "" {
		return 0, 0, false
	}
	// This runs for every binding on each page build. Walk the modifiers
	// without allocating a slice of parts for each comparison.
	var mods ui.Modifiers
	for {
		p, rest, more := strings.Cut(s, "+")
		if !more {
			key, ok := keyNames[p]
			if !ok {
				return 0, 0, false
			}
			return mods, key, true
		}
		s = rest
		switch p {
		case "Mod":
			mods |= ui.Cmd
		case "Ctrl":
			mods |= ui.Ctrl
		case "Shift":
			mods |= ui.Shift
		case "Alt":
			mods |= ui.Alt
		case "Meta", "Cmd":
			mods |= ui.Super
		default:
			return 0, 0, false
		}
	}
}

// shortcutLabel writes a shortcut as the system does: ⌘K on macOS, Ctrl+K
// elsewhere.
func shortcutLabel(s string) string {
	if s == "" {
		return ""
	}
	if runtime.GOOS == "darwin" {
		return macKeyLabels.Replace(s)
	}
	return arrowLabels.Replace(strings.ReplaceAll(s, "Mod+", "Ctrl+"))
}

// arrowLabels write the arrows of shortcuts as arrows, and macKeyLabels
// the modifiers too, as macOS does. Shortcuts' labels show in every frame
// of Settings › Shortcuts and the palette: the replacers are made once.
var (
	arrowLabels  = strings.NewReplacer("ArrowLeft", "←", "ArrowRight", "→", "ArrowUp", "↑", "ArrowDown", "↓")
	macKeyLabels = strings.NewReplacer("Mod+", "⌘", "Shift+", "⇧", "Alt+", "⌥", "Ctrl+", "⌃",
		"ArrowLeft", "←", "ArrowRight", "→", "ArrowUp", "↑", "ArrowDown", "↓")
)

// shortcutBinding is the key that registers commands' shortcuts: what is
// recorded, and the version of the shortcuts.
type shortcutBinding struct {
	recording string
	version   int
}

// runShortcuts run the commands whose shortcuts were pressed, but while the
// user records one, whose keys are the shortcut's instead.
func (s *shell) runShortcuts() {
	rev := s.shortcutsRevision()
	rec := s.settingsRecording()
	ui.DynamicOn(func() shortcutBinding {
		return shortcutBinding{rec.Get(), rev.Get()}
	}, func(b shortcutBinding) {
		s.plainKeys = s.plainKeys[:0]
		if b.recording != "" {
			return
		}
		var buf [2]string
		for cmd := range s.shortcutCommands {
			cmd := cmd
			for _, keys := range s.shortcutsOf(cmd, &buf) {
				mods, key, ok := parseShortcut(keys)
				if !ok {
					continue
				}
				ui.Shortcut(mods, key, func() {
					cmd.run()
				})
				// The keys a focused control takes, which pointerKeys leaves
				// to the command while the control's focus shows no ring, as
				// after a click.
				if mods == 0 && (key == ui.KeySpace || key == ui.KeyEnter) {
					s.plainKeys = append(s.plainKeys, plainKey{key, cmd.run})
				}
			}
		}
	})
}

// runZoomShortcuts runs the zoom's commands whose shortcuts were pressed,
// the only shortcuts of the mini player.
func (s *shell) runZoomShortcuts() {
	rev := s.shortcutsRevision()
	rec := s.settingsRecording()
	ui.DynamicOn(func() shortcutBinding {
		return shortcutBinding{rec.Get(), rev.Get()}
	}, func(b shortcutBinding) {
		if b.recording != "" {
			return
		}
		var buf [2]string
		for cmd := range s.shortcutCommands {
			if !isZoom(cmd.id) {
				continue
			}
			cmd := cmd
			for _, keys := range s.shortcutsOf(cmd, &buf) {
				if mods, key, ok := parseShortcut(keys); ok {
					ui.Shortcut(mods, key, func() { cmd.run() })
				}
			}
		}
	})
}

// plainKey is a key without modifiers that runs a command, as Space plays
// or pauses.
type plainKey struct {
	key ui.Key
	run func()
}

// paletteSignals are the palette's open, query and selection signals.
func (s *shell) paletteSignals() (*ui.Signal[bool], *ui.Signal[string], *ui.Signal[int], *ui.Signal[bool]) {
	f := &s.find
	if f.paletteOpenSig == nil {
		f.paletteOpenSig = ui.NewSignal(s.paletteOpen)
		f.paletteQuerySig = ui.NewSignal(s.paletteQuery)
		f.paletteAtSig = ui.NewSignal(s.paletteAt)
		f.paletteMovedSig = ui.NewSignal(s.paletteMoved)
	}
	return f.paletteOpenSig, f.paletteQuerySig, f.paletteAtSig, f.paletteMovedSig
}

func (s *shell) setPaletteOpen(on bool) {
	open, _, _, _ := s.paletteSignals()
	s.paletteOpen = on
	if open.Peek() != on {
		open.Set(on)
	}
}

func (s *shell) paletteFound(q string) []command {
	var found []command
	raw := strings.TrimSpace(q)
	q = strings.ToLower(raw)
	for _, cmd := range s.commands() {
		if cmd.id == "view.palette" {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(cmd.title), q) || strings.Contains(strings.ToLower(commandGroup(cmd.group)), q) {
			found = append(found, cmd)
		}
	}
	if query := raw; query != "" {
		// Enter searches what was typed; the arrows reach the commands.
		search := command{"search", locales.CmdSearchFor(query), "", locales.CmdGroupSearch(), func() { s.navigate(searchPath(query)) }}
		// Last, the search of the settings: with no command found, Down
		// reaches it.
		settings := command{"settings.find", locales.CmdSearchSettingsFor(query), "", locales.CmdGroupSettings(), func() {
			s.navigate(settingsPath("", query))
			s.find.focus = true
		}}
		found = append(append([]command{search}, found...), settings)
	}
	return found
}

// palette finds and runs commands, and goes to pages.
func (s *shell) palette() {
	k := &s.lk
	open, query, at, _ := s.paletteSignals()
	ui.Watch(open.Get, func(on, prev bool) {
		s.paletteOpen = on
		if on || !prev {
			return
		}
		query.Set("")
		at.Set(0)
		s.paletteQuery, s.paletteAt, s.paletteMoved = "", 0, false
	})
	ui.Watch(query.Get, func(v, _ string) { s.paletteQuery = v })
	ui.Watch(at.Get, func(v, _ int) { s.paletteAt = v })
	s.dialogFrame(open, dialogOptions{key: "palette", title: locales.CmdViewPalette(), width: 640}, func(panel ui.Element) {
		panel.Style(style.Padding(24), style.Gap(12))
		input := keyboard(ui.TextInputBase(query), fieldFind)
		input.Placeholder(k.sentence(locales.CmdPalettePlaceholder()))
		input.OnChange(func() {
			s.paletteQuery = query.Peek()
			at.Set(0)
		})
		run := func(cmd command) {
			s.setPaletteOpen(false)
			cmd.run()
		}
		input.OnSubmit(func() {
			found := s.paletteFound(query.Peek())
			if len(found) == 0 {
				return
			}
			run(found[min(max(at.Peek(), 0), len(found)-1)])
		})
		in := input.Key("palette-input").AutoFocus().
			Label(locales.CmdViewPalette()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.accent), style.Padding(8, 0), style.NoShrink(true))
		var rows []ui.Element
		move := func(delta int) {
			found := s.paletteFound(query.Peek())
			next := min(max(at.Peek()+delta, 0), max(len(found)-1, 0))
			at.Set(next)
			if next >= 0 && next < len(rows) && rows[next].Valid() {
				rows[next].ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
		}
		in.OnShortcut(0, ui.KeyDown, func() { move(1) })
		in.OnShortcut(0, ui.KeyUp, func() { move(-1) })
		// The list gives up room in a window too short for it, and
		// scrolls: a column keeps its content's height, but for this.
		ui.Column().Style(style.MaxHeight(420), style.MinHeight(0)).Children(func() {
			ui.ScrollView().Style(style.MaxHeight(420)).Children(func() {
				ui.DynamicOn(query.Get, func(q string) {
					found := s.paletteFound(q)
					rows = make([]ui.Element, len(found))
					if len(found) == 0 {
						return
					}
					for i, cmd := range found {
						i, cmd := i, cmd
						row := ui.ButtonBase().Key("palette-"+cmd.id).Style(
							style.Height(36), style.Padding(0, 12, 0, 12), style.Gap(12),
							style.Justify(style.SpaceBetween), style.Cursor(style.CursorPointer),
							style.Hover(style.Background(k.hover)),
						).Label(cmd.title)
						row.Style(style.Dynamic(func() style.Attr {
							if at.Get() == i {
								return style.Background(k.accent)
							}
							return style.Attr{}
						}))
						row.OnClick(func() {
							run(cmd)
						})
						ink := func() style.Color {
							if at.Get() == i {
								return k.accentText
							}
							return k.text
						}
						row.Children(func() {
							ui.Text(commandGroup(cmd.group)).Style(style.FontSize(k.captionSize()), style.TextColor(func() style.Color { return ink().Alpha(0.6) }), style.Width(72), style.NoShrink(true), style.SingleLine(true))
							ui.Text(cmd.title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
							ui.Text(shortcutLabel(s.shortcutOf(cmd))).Style(style.FontSize(k.captionSize()), style.TextColor(func() style.Color { return ink().Alpha(0.7) }))
						})
						rows[i] = row
					}
				})
			})
		})
	})
}
