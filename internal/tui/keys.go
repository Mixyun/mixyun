package tui

import "github.com/gdamore/tcell/v2"

// Action identifies a logical TUI command. All keys are mapped through the
// central Bindings table so '?' always stays accurate and keys can become
// user-configurable later.
type Action string

const (
	ActionPlayPause    Action = "play_pause"
	ActionNext         Action = "next"
	ActionPrev         Action = "prev"
	ActionSeekBack     Action = "seek_back"
	ActionSeekFwd      Action = "seek_fwd"
	ActionVolUp        Action = "vol_up"
	ActionVolDown      Action = "vol_down"
	ActionMute         Action = "mute"
	ActionShuffle      Action = "shuffle"
	ActionRepeat       Action = "repeat"
	ActionLike         Action = "like"
	ActionEnqueue      Action = "enqueue"
	ActionPlayPart     Action = "play_part"
	ActionSearch       Action = "search"
	ActionFilterSource Action = "filter_source"
	ActionViewLyrics   Action = "view_lyrics"
	ActionViewQueue    Action = "view_queue"
	ActionViewLibrary  Action = "view_library"
	ActionViewSearch   Action = "view_search"
	ActionViewAccounts Action = "view_accounts"
	ActionMoveUp       Action = "move_up"
	ActionMoveDown     Action = "move_down"
	ActionReorderUp    Action = "reorder_up"
	ActionReorderDown  Action = "reorder_down"
	ActionRemove       Action = "remove"
	ActionClearQueue   Action = "clear_queue"
	ActionHelp         Action = "help"
	ActionQuit         Action = "quit"
)

// KeyBinding describes a single keybinding entry shown in the '?' help view.
type KeyBinding struct {
	Display  string
	LabelKey string
	Action   Action
}

// DefaultBindings lists every keybinding in one place.
var DefaultBindings = []KeyBinding{
	{Display: "Space", LabelKey: "key.playPause", Action: ActionPlayPause},
	{Display: "n", LabelKey: "key.next", Action: ActionNext},
	{Display: "p", LabelKey: "key.prev", Action: ActionPrev},
	{Display: "← / →", LabelKey: "key.seek", Action: ActionSeekBack},
	{Display: "+ / -", LabelKey: "key.volume", Action: ActionVolUp},
	{Display: "m", LabelKey: "key.mute", Action: ActionMute},
	{Display: "s", LabelKey: "key.shuffle", Action: ActionShuffle},
	{Display: "r", LabelKey: "key.repeat", Action: ActionRepeat},
	{Display: "l", LabelKey: "key.like", Action: ActionLike},
	{Display: "a", LabelKey: "key.enqueue", Action: ActionEnqueue},
	{Display: "P", LabelKey: "key.playPart", Action: ActionPlayPart},
	{Display: "/", LabelKey: "key.search", Action: ActionSearch},
	{Display: "f", LabelKey: "key.filterSource", Action: ActionFilterSource},
	{Display: "R", LabelKey: "key.retry"},
	{Display: "1", LabelKey: "key.viewLyrics", Action: ActionViewLyrics},
	{Display: "2", LabelKey: "key.viewQueue", Action: ActionViewQueue},
	{Display: "3", LabelKey: "key.viewLibrary", Action: ActionViewLibrary},
	{Display: "4", LabelKey: "key.viewSearch", Action: ActionViewSearch},
	{Display: "5", LabelKey: "key.viewAccounts", Action: ActionViewAccounts},
	{Display: "j/k  ↑/↓", LabelKey: "key.move", Action: ActionMoveDown},
	{Display: "PgUp/PgDn", LabelKey: "key.page"},
	{Display: "Home/End", LabelKey: "key.ends"},
	{Display: "Tab/⇧Tab", LabelKey: "key.tabs"},
	{Display: "Enter", LabelKey: "key.open"},
	{Display: "Esc", LabelKey: "key.back"},
	{Display: "K / J", LabelKey: "key.reorder", Action: ActionReorderUp},
	{Display: "d / x", LabelKey: "key.remove", Action: ActionRemove},
	{Display: "c", LabelKey: "key.clearQueue", Action: ActionClearQueue},
	{Display: "?", LabelKey: "key.help", Action: ActionHelp},
	{Display: "q / Ctrl+C", LabelKey: "key.quit", Action: ActionQuit},
}

// MatchKey maps a tcell key event (outside text-input mode) to an Action.
func MatchKey(ev *tcell.EventKey) (Action, bool) {
	if ev == nil {
		return "", false
	}
	switch ev.Key() {
	case tcell.KeyCtrlC:
		return ActionQuit, true
	case tcell.KeyLeft:
		return ActionSeekBack, true
	case tcell.KeyRight:
		return ActionSeekFwd, true
	case tcell.KeyUp:
		if ev.Modifiers()&tcell.ModShift != 0 {
			return ActionReorderUp, true
		}
		return ActionMoveUp, true
	case tcell.KeyDown:
		if ev.Modifiers()&tcell.ModShift != 0 {
			return ActionReorderDown, true
		}
		return ActionMoveDown, true
	case tcell.KeyRune:
		switch ev.Rune() {
		case ' ':
			return ActionPlayPause, true
		case 'n':
			return ActionNext, true
		case 'p':
			return ActionPrev, true
		case '+', '=':
			return ActionVolUp, true
		case '-', '_':
			return ActionVolDown, true
		case 'm':
			return ActionMute, true
		case 's':
			return ActionShuffle, true
		case 'r':
			return ActionRepeat, true
		case 'l':
			return ActionLike, true
		case 'a':
			return ActionEnqueue, true
		case 'P':
			return ActionPlayPart, true
		case '/':
			return ActionSearch, true
		case 'f':
			return ActionFilterSource, true
		case '1':
			return ActionViewLyrics, true
		case '2':
			return ActionViewQueue, true
		case '3':
			return ActionViewLibrary, true
		case '4':
			return ActionViewSearch, true
		case '5':
			return ActionViewAccounts, true
		case 'k':
			return ActionMoveUp, true
		case 'j':
			return ActionMoveDown, true
		case 'K':
			return ActionReorderUp, true
		case 'J':
			return ActionReorderDown, true
		case 'd', 'x':
			return ActionRemove, true
		case 'c':
			return ActionClearQueue, true
		case '?':
			return ActionHelp, true
		case 'q':
			return ActionQuit, true
		}
	}
	return "", false
}
