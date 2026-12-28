package main

// Settings › AI assistants (#477): whether external MCP assistants may
// query or control MixMusic, their permissions, how to connect one, and
// those connected. It is off at first; internal/app's assistant*.go serves
// them, through internal/mcp.

import (
	_ "embed"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("assistants", 10, (*shell).assistantSettings) }

// The words of the settings' search, and where the docs tell how to add
// MixMusic to an assistant.
const (
	assistantWords = "ai assistant assistants mcp model context protocol agent llm chat chatbot claude control command server"
	// assistantHelp is where docs/ai-assistants.md tells how to add
	// MixMusic to an assistant.
	assistantHelp = "https://fzn0x.github.io/mixmusic/docs/ai-assistants/"
)

//go:embed skills/mixyun/SKILL.md
var mixyunSkill string

func (s *shell) agentSetup() {
	s.group(locales.AgentSetupTitle(), func() {
		s.helpRow(locales.AgentSetupSkill(), locales.AgentSetupAbout(), func() {
			s.button("agent-copy", locales.AgentSetupCopy(), true).OnClick(func() {
				copyText(locales.AgentSetupPrompt() + "\n\n" + mixyunSkill)
				s.pushNote(notice(locales.AgentSetupCopied()))
			})
		}, "agent", "skill", "cli")
	})
}

// assistantSettings turn AI assistants on and off, and, while they're on,
// show the command an assistant starts and its configuration, to copy,
// and the assistants connected.
func (s *shell) assistantSettings() {
	s.agentSetup()
	k := &s.lk
	s.group(locales.AssistantsAccess(), func() {
		enabled := ui.NewSignal(s.set.AssistantControl)
		s.row(locales.AssistantsSwitch(), locales.AssistantsAbout(), func() {
			el := s.pointerKeys(ui.Switch(enabled, "").Label(locales.AssistantsSwitch()))
			el.OnChange(func() {
				s.set.AssistantControl = enabled.Peek()
				s.save()
			})
		}, assistantWords)
		// The switch's new value follows the settings value; rebuild what
		// shows below it with Show.
		ui.Show(enabled, func() {
			grant := func(key, title, note string, setting *bool) {
				sig := ui.NewSignal(*setting)
				s.row(title, note, func() {
					el := s.pointerKeys(ui.Switch(sig, "").Label(title))
					el.OnChange(func() {
						*setting = sig.Peek()
						s.save()
					})
				}, assistantWords)
			}
			grant("assistant-playback", locales.AssistantsPlayback(), locales.AssistantsPlaybackNote(), &s.set.AssistantPlayback)
			grant("assistant-queue", locales.AssistantsQueue(), locales.AssistantsQueueNote(), &s.set.AssistantQueue)
			grant("assistant-playlists", locales.AssistantsPlaylists(), locales.AssistantsPlaylistsNote(), &s.set.AssistantPlaylists)
			st := s.svc.System.AssistantStatus()
			if st.Problem != "" {
				s.rowWith(locales.AssistantsProblemTitle(), func() {
					ui.Text(locales.AssistantsProblem(st.Problem)).Style(style.TextColor(k.danger))
				}, func() {}, assistantWords)
				return
			}
			s.rowWith(locales.AssistantsCommand(), func() {
				ui.Text(st.Command).Style(style.TextColor(k.text))
				ui.Text(locales.AssistantsCommandNote())
			}, func() {
				s.button("assistant-command", locales.AssistantsCopy(), false).Label(locales.AssistantsCopyCommand()).OnClick(func() {
					copyText(st.Command)
				})
			}, assistantWords)
			s.helpRowWith(locales.AssistantsConfiguration(), func() {
				ui.Text(locales.AssistantsConfigNote())
				s.linkOf(locales.AssistantsHowTo(), assistantHelp)
			}, func() {
				s.button("assistant-config", locales.AssistantsCopy(), false).Label(locales.AssistantsCopyConfig()).OnClick(func() {
					copyText(st.Config)
				})
			}, assistantWords)
			s.helpBlock(st.Config, func() {
				ui.Text(st.Config).Style(style.FontSize(k.captionSize()), style.Font(monospace()), style.TextColor(k.muted), style.Padding(0, 0, 12, 0)).Selectable()
			})
			names := ui.NewSignal(strings.Join(st.Connected, locales.AssistantsNameSeparator()))
			ui.OnCleanup(s.a.Watch(func() {
				s.postUI(func() {
					names.Set(strings.Join(s.svc.System.AssistantStatus().Connected, locales.AssistantsNameSeparator()))
				})
			}))
			connected := func() string {
				if list := names.Get(); list != "" {
					return locales.AssistantsConnected(list)
				}
				return locales.AssistantsNone()
			}
			s.rowLive(locales.AssistantsConnectedTitle(), connected(), connected, func() {}, assistantWords)
		})
	})
}
