package main

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// translateLanguages are the languages Settings › Lyrics offers to
// translate lyrics to, by their codes of ISO 639-1.
var translateLanguages = []struct {
	code string
	name func() string
}{
	{"af", locales.LyricsLangAfrikaans}, {"ar", locales.LyricsLangArabic}, {"bg", locales.LyricsLangBulgarian},
	{"bn", locales.LyricsLangBengali}, {"ca", locales.LyricsLangCatalan}, {"zh", locales.LyricsLangChineseSimplified},
	{"zh-Hant", locales.LyricsLangChineseTraditional}, {"hr", locales.LyricsLangCroatian},
	{"cs", locales.LyricsLangCzech}, {"da", locales.LyricsLangDanish}, {"nl", locales.LyricsLangDutch},
	{"en", locales.LyricsLangEnglish}, {"et", locales.LyricsLangEstonian}, {"tl", locales.LyricsLangFilipino},
	{"fi", locales.LyricsLangFinnish}, {"fr", locales.LyricsLangFrench}, {"de", locales.LyricsLangGerman},
	{"el", locales.LyricsLangGreek}, {"he", locales.LyricsLangHebrew}, {"hi", locales.LyricsLangHindi},
	{"hu", locales.LyricsLangHungarian}, {"id", locales.LyricsLangIndonesian}, {"it", locales.LyricsLangItalian},
	{"ja", locales.LyricsLangJapanese}, {"ko", locales.LyricsLangKorean}, {"lv", locales.LyricsLangLatvian},
	{"lt", locales.LyricsLangLithuanian}, {"ms", locales.LyricsLangMalay}, {"no", locales.LyricsLangNorwegian},
	{"fa", locales.LyricsLangPersian}, {"pl", locales.LyricsLangPolish}, {"pt", locales.LyricsLangPortuguese},
	{"ro", locales.LyricsLangRomanian}, {"ru", locales.LyricsLangRussian}, {"sr", locales.LyricsLangSerbian},
	{"sk", locales.LyricsLangSlovak}, {"sl", locales.LyricsLangSlovenian}, {"es", locales.LyricsLangSpanish},
	{"sw", locales.LyricsLangSwahili}, {"sv", locales.LyricsLangSwedish}, {"ta", locales.LyricsLangTamil},
	{"te", locales.LyricsLangTelugu}, {"th", locales.LyricsLangThai}, {"tr", locales.LyricsLangTurkish},
	{"uk", locales.LyricsLangUkrainian}, {"ur", locales.LyricsLangUrdu}, {"vi", locales.LyricsLangVietnamese},
}

// romanizeNames are the names of the switch that shows lyrics in Latin
// letters, and of its ways, for Japanese (romaji) and for the other languages.
func romanizeNames(romaji bool) [3]string {
	if romaji {
		return [3]string{locales.LyricsRomaji(), locales.LyricsRomajiUnder(), locales.LyricsRomajiOnly()}
	}
	return [3]string{locales.LyricsRomanize(), locales.LyricsRomanizeUnder(), locales.LyricsRomanizeOnly()}
}

// translateTarget is the language lyrics translate to: the one chosen in
// Settings › Lyrics, else the system's.
func (s *shell) translateTarget() string {
	if s.set.LyricsTranslateTo != "" {
		return s.set.LyricsTranslateTo
	}
	return s.systemLanguage()
}

// systemLanguage is the system's language, asked for once.
func (s *shell) systemLanguage() string {
	ls := &s.lyricsView
	if ls.system == "" {
		ls.system = s.svc.System.Language()
	}
	return ls.system
}

// romanizedFirst are the languages whose lyrics Unison romanizes: Korean,
// Chinese, Russian and Arabic lines came back romanized on 2026-11-02, as
// Google's translation of lyrics romanizes them, and Japanese, Thai,
// Hebrew, Hindi, Greek and Ukrainian ones didn't. MixMusic romanizes all
// of these itself (lyricsromaji.go, lyricsromanize.go): Unison is asked
// only for Arabic's, which are better (unisonFirst), and, for lyrics in
// a script MixMusic doesn't romanize, its switch shows once a translation
// of them brought some Latin letters.
var romanizedFirst = map[string]bool{"ar": true}

// translated is the translation of lyrics, and whether any line of it came
// in Latin letters, found beside the main thread.
type translated struct {
	lyrics.Translation
	romanized bool
}

// lyricsExtra is what the lines of lyrics show besides their words, as
// the user chose for their language: their translation, and their words
// in Latin letters, under them or in their place.
type lyricsExtra struct {
	translate bool
	romanize  string
	// tr is the translation of the lyrics, once it came, which holds their
	// words in Latin letters too; nil until then, and while neither shows.
	tr *lyrics.Translation
	// ja is set for lyrics in Japanese, whose words in Latin letters are
	// their romaji, made on the computer: nil until made.
	ja     bool
	romaji []string
	// local is the language of lyrics romanized on the computer
	// (lyricsromanize.go), and roman their lines romanized: nil until made.
	local string
	roman *romanizedLines
}

// line returns what line i of the lyrics shows: its words, as written or
// in Latin letters, then those in Latin letters under it, and its
// translation, "" where there are none.
func (x lyricsExtra) line(i int, words string) (text, roman, meaning string) {
	text = words
	latin := ""
	switch {
	case x.ja:
		if x.romaji != nil {
			latin = x.romaji[i]
		}
	case x.local != "":
		// Unison's, where it is better, once it came.
		if x.tr != nil && unisonFirst[x.local] {
			latin = x.tr.Lines[i].Romanized
		}
		if latin == "" && x.roman != nil {
			latin = x.roman.lines[i]
		}
	case x.tr != nil:
		latin = x.tr.Lines[i].Romanized
	}
	switch {
	case latin == "":
	case x.romanize == settings.RomanizeOnly:
		text = latin
	case x.romanize == settings.RomanizeUnder:
		roman = latin
	}
	if x.translate && x.tr != nil {
		meaning = x.tr.Lines[i].Text
	}
	return text, roman, meaning
}

// lyricsChoiceOptions say what lyricsChoicesWith shows.
type lyricsChoiceOptions struct {
	// quiet tells what the lines show without drawing the switches and the
	// notes above them, as the full-screen lyrics (lyricsstage.go) have
	// none: they show what the user chose on Now Playing.
	quiet    bool
	controls *sheetControls
	top      float32
}

// Only the first notice needs to clear the floating playback toolbar.
// Keep that space stable as the pointer moves to the retry link.
func (o *lyricsChoiceOptions) notePadding() style.Attr {
	top := o.top
	o.top = 0
	return style.Padding(top, 24, 8)
}

// lyricsChoicesWith prepares translations and romanization for each line.
func (s *shell) lyricsChoicesWith(t media.Track, ly lyrics.Lyrics, where string, o *lyricsChoiceOptions) lyricsExtra {
	lang, to := ly.Language, s.translateTarget()
	// Lyrics of a language MixMusic can't tell may be in another.
	canTranslate := lang != to
	x := lyricsExtra{translate: canTranslate && slices.Contains(s.set.LyricsTranslate, lang), ja: s.japanese(ly), local: s.romanizeLanguage(ly)}
	// Lyrics in another script show in Latin letters made on the computer,
	// which asks Unison for nothing: Japanese in romaji, and the others
	// as their scripts are romanized, but Arabic, as Unison has it once it
	// came. Lyrics in a script MixMusic doesn't romanize show as Unison
	// has them, with their translation, if it brought them so.
	romanize := ""
	switch {
	case x.ja:
		romanize = s.set.LyricsRomanize["ja"]
	case x.local != "":
		romanize = s.set.LyricsRomanize[x.local]
	case lyrics.Romanizable(lang):
		romanize = s.set.LyricsRomanize[lang]
	}
	var tr *loaded[translated]
	if x.translate || !x.ja && romanize != "" && (x.local == "" && romanizedFirst[lang] || unisonFirst[x.local] && romanizedFirst[x.local]) {
		tr = s.translation(t, ly, to, x.translate)
		if tr.ready() && tr.err == nil && len(tr.value.Lines) == len(ly.Lines) {
			x.tr = &tr.value.Translation
		}
	}
	canRomanize := x.ja || x.local != "" || lyrics.Romanizable(lang) && (romanizedFirst[lang] || x.translate && x.tr != nil && tr.value.romanized)
	if canRomanize {
		x.romanize = romanize
	}
	// The share link shows with the switches, whatever they offer.
	switch {
	case o.quiet:
	case where == "sheet":
		s.sheetLyricsTools(t, ly, canTranslate, canRomanize, &x, o.controls)
	case where == "page":
		s.lyricsRail(t, ly, lang, canTranslate, canRomanize, &x)
	}
	if x.ja && x.romanize != "" {
		x.romaji = s.lyricsRomaji(t, ly, where, o)
	}
	if x.local != "" && x.romanize != "" {
		x.roman = s.lyricsRomanized(t, ly, x.local)
	}
	if tr == nil || o.quiet {
		return x
	}
	waiting, failed := locales.LyricsRomanizationWaiting(), locales.LyricsRomanizationFailed()
	if x.translate {
		waiting, failed = locales.LyricsTranslationWaiting(), locales.LyricsTranslationFailed()
	}
	switch {
	case !tr.done && (x.translate || x.roman == nil):
		s.lyricsNote(waiting, o)
	case tr.err != nil && (x.translate || x.local == ""):
		// One quiet line; the lyrics show all the same.
		k := &s.lk
		ui.Row().Hidden(o.controls.hiddenOnSheet).Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true), o.notePadding()).Children(func() {
			ui.Text(failed).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			s.linkButton("lyrics-translate-again-"+where, locales.WidgetsTryAgain(), func() {
				s.svc.Catalog.TranslateAgain()
				s.forget(s.translationKey(t, translationInto(ly, to, x.translate)))
				if where == "sheet" {
					s.refreshChrome()
				}
			})
		})
	}
	return x
}

func (s *shell) sheetLyricsTools(track media.Track, lines lyrics.Lyrics, translate, romanize bool, extra *lyricsExtra, controls *sheetControls) {
	if s.phone.timingTrack != track.ID || s.set.LyricsPlain || !lines.Synced {
		s.phone.timingTrack = ""
	}
	timing := ui.NewSignal(s.phone.timingTrack != "")
	ui.Row().Hidden(controls.hidden).Style(style.NoShrink(true), style.Order(1), style.AlignSelf(style.End), style.Margin(0, 18, 0, 0), style.Radius(22), style.Background(style.RGBA(255, 255, 255, 0.12))).Children(func() {
		if translate {
			btn := s.iconButton("lyrics-translate-sheet", "translate", locales.LyricsTranslateLyrics(), extra.translate, 18).Style(style.Width(44), style.Height(44))
			btn.OnClick(func() {
				s.setTranslate(extra, lines.Language, !extra.translate)
			})
		}

		more := s.iconButton("lyrics-more-sheet", "more", locales.CompactHeadMore(s.lyricsTitle()), false, 18).Style(style.Width(44), style.Height(44))
		more.PopoverMenuButton(func(menu *ui.Menu) {
			if lines.Synced {
				menu.Item(locales.LyricsPlainText()).Checked(s.set.LyricsPlain).OnClick(func() {
					s.set.LyricsPlain = !s.set.LyricsPlain
					if s.set.LyricsPlain {
						s.phone.timingTrack = ""
						timing.Set(false)
					}
					s.save()
					s.refreshChrome()
				})
				menu.Item(locales.LyricsTimingTitle()).Checked(s.phone.timingTrack != "").OnClick(func() {
					on := s.phone.timingTrack == ""
					s.phone.timingTrack = pick(on, track.ID, "")
					timing.Set(on)
					controls.activity()
				})
			}
			if romanize {
				language, _ := romanizeAs(extra, lines.Language)
				names := romanizeNames(language == "ja")
				for index, mode := range []string{settings.RomanizeUnder, settings.RomanizeOnly} {
					mode := mode
					menu.Item(names[index+1]).Checked(extra.romanize == mode).OnClick(func() {
						s.romanizeLyrics(extra, language, extra.romanize != mode, mode)
					})
				}
			}
			menu.Item(locales.LyricsShareLines()).Checked(s.lyricPick.picking(track.ID)).OnClick(func() {
				if s.lyricPick.picking(track.ID) {
					s.lyricPick.reset()
				} else {
					s.lyricPick.start(track.ID)
				}
			})
		}, s.phoneMenuOptions(more))
	})
	ui.Show(func() bool { return timing.Get() }, func() {
		s.songTiming(lines, "sheet")
	})
}

// translation fetches the translation of a track's lyrics into the
// language to, as translationInto has it.
func (s *shell) translation(t media.Track, ly lyrics.Lyrics, to string, translate bool) *loaded[translated] {
	to = translationInto(ly, to, translate)
	return fetch(s, s.translationKey(t, to), func(ctx context.Context) (translated, error) {
		tr, err := s.svc.Catalog.TranslateLyrics(ctx, t, ly, to)
		return translated{tr, slices.ContainsFunc(tr.Lines, func(l lyrics.TranslatedLine) bool { return l.Romanized != "" })}, err
	})
}

// translationInto is the language to ask a translation of lyrics into,
// for their translation into to: to, but, for their romanization alone,
// translate false, English when to is their own language, as Unison
// translates nothing into the language lyrics are in.
func translationInto(ly lyrics.Lyrics, to string, translate bool) string {
	if !translate && ly.Language == to {
		return "en"
	}
	return to
}

// translationKey is the key translation fetches the translation of a
// track's lyrics into the language into under.
func (s *shell) translationKey(t media.Track, into string) string {
	key := "lyrics-translation:" + t.ID + ":" + into
	// Another language model translates anew.
	if s.set.LLM() {
		key += ":" + s.set.LyricsLLMURL + " " + s.set.LyricsLLMModel
	}
	return key
}

// lyricsRailWidth is the width of the now playing page's column of lyrics
// choices, which the lyrics keep clear of.
const lyricsRailWidth = 40

// lyricsRail is the now playing page's column of icon
// buttons at the right of the lyrics of t, lit while on, which leaves the
// lyrics the room above them. Showing in Latin letters under each line or
// in its place is its button's menu.
// shortcut: every button the track allows shows; a choice of synced, translate, romanize and share once users ask to trim it (#6).
func (s *shell) lyricsRail(t media.Track, ly lyrics.Lyrics, lang string, canTranslate, canRomanize bool, x *lyricsExtra) {
	c := ui.Current()
	rail := ui.Column().Key("lyrics-rail").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Width(lyricsRailWidth), style.Gap(8), style.Justify(style.Center), style.Align(style.Center), style.ZIndex(2))
	var buttons []ui.Element
	button := func(key, icon, label string, on bool) ui.Element {
		b := s.untippedIconButton(key, icon, label, on, 18)
		buttons = append(buttons, b)
		return b
	}
	rail.Children(func() {
		if ly.Synced {
			plain := ui.NewSignal(s.set.LyricsPlain)
			button("lyrics-mode-page", "clock", locales.LyricsShowAs(), !plain.Peek()).
				Tooltip(func() string {
					if plain.Get() {
						return locales.LyricsPlainText()
					}
					return locales.LyricsSynced()
				}).OnClick(func() {
				s.set.LyricsPlain = !s.set.LyricsPlain
				plain.Set(s.set.LyricsPlain)
				s.save()
				s.refreshPageView()
				s.refreshChrome()
			})
		}
		if canTranslate {
			button("lyrics-translate-page", "translate", locales.LyricsTranslateLyrics(), x.translate).Tooltip(locales.LyricsTranslateTip()).OnClick(func() {
				s.setTranslate(x, lang, !x.translate)
			})
		}
		if canRomanize {
			as, tip := romanizeAs(x, lang)
			names := romanizeNames(as == "ja")
			b := button("lyrics-romanize-page", "romanize", names[0], x.romanize != "").Tooltip(tip)
			b.ContextMenu(func(m *ui.Menu) {
				m.Item(names[1]).Checked(x.romanize == settings.RomanizeUnder).OnClick(func() {
					s.romanizeLyrics(x, as, true, settings.RomanizeUnder)
				})
				m.Item(names[2]).Checked(x.romanize == settings.RomanizeOnly).OnClick(func() {
					s.romanizeLyrics(x, as, true, settings.RomanizeOnly)
				})
			})
			b.OnClick(func() {
				s.romanizeLyrics(x, as, x.romanize == "", settings.RomanizeUnder)
			})
		}
		share := locales.LyricsShareLines()
		button("lyrics-share-start-page", "share", share, s.lyricPick.picking(t.ID)).Tooltip(share).OnClick(func() {
			if s.lyricPick.picking(t.ID) {
				s.lyricPick.reset()
			} else {
				s.lyricPick.start(t.ID)
			}
		})
		choice := locales.LyricsChoiceOpen()
		button("lyrics-choice-page", "disc", choice, s.hasLyricsChoice(t)).Tooltip(choice).OnClick(func() {
			s.openLyricsChoice(t)
		})
	})
	if edges := s.nowControls; edges.active {
		hover := ui.NewSignal(false)
		rail.OnHover(hover.Set)
		opacity := ui.AnimateTo(func() float32 {
			// A mouse click can leave focus behind after the pointer leaves.
			// Only keyboard focus should keep the tools visible then.
			return b2f(edges.vis.Get() || hover.Get() || s.lyricPick.picking(t.ID) ||
				c.PopoverMenuOpen() || slices.ContainsFunc(buttons, ui.Element.FocusVisible))
		}, controlsFade)
		rail.Style(ui.LiveOpacity(opacity))
	}
}

// setTranslate translates the lyrics in the language lang, or stops, as
// on says, from now on.
func (s *shell) setTranslate(x *lyricsExtra, lang string, on bool) {
	x.translate = on
	s.set.LyricsTranslate = slices.DeleteFunc(slices.Clone(s.set.LyricsTranslate), func(l string) bool { return l == lang })
	if on {
		s.set.LyricsTranslate = append(s.set.LyricsTranslate, lang)
	}
	s.save()
	s.refreshPageView()
	s.refreshChrome()
}

// romanizeAs returns the language whose lyrics x shows in Latin letters,
// of lyrics MixMusic tells are in lang, and the tip of its switch.
// Japanese is romaji, kept as "ja" though MixMusic couldn't tell the
// lyrics' language.
func romanizeAs(x *lyricsExtra, lang string) (string, string) {
	switch {
	case x.ja:
		return "ja", locales.LyricsRomajiTip()
	case unisonFirst[x.local]:
		return x.local, locales.LyricsUnisonFirstTip()
	case x.local != "":
		return x.local, locales.LyricsLocalTip()
	}
	return lang, locales.LyricsRomanizeTip()
}

// romanizeLyrics shows the lyrics of the language as in Latin letters as how
// says, while on, or as they are written, from now on.
func (s *shell) romanizeLyrics(x *lyricsExtra, as string, on bool, how string) {
	x.romanize = ""
	if on {
		x.romanize = how
	}
	s.setRomanize(as, x.romanize)
}

// setRomanize shows the lyrics of the language lang in Latin letters as
// how says, or as they are written when how is "".
func (s *shell) setRomanize(lang, how string) {
	m := maps.Clone(s.set.LyricsRomanize)
	if m == nil {
		m = map[string]string{}
	}
	if how == "" {
		delete(m, lang)
	} else {
		m[lang] = how
	}
	s.set.LyricsRomanize = m
	s.save()
	s.refreshPageView()
	s.refreshChrome()
}

func (s *shell) lyricsNote(text string, o *lyricsChoiceOptions) {
	ui.Text(text).Hidden(o.controls.hiddenOnSheet).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.NoShrink(true), o.notePadding())
}

// translateOptions are the choices of "Translate lyrics to", the system's
// language first. They are built on each frame: the language may change.
func (s *shell) translateOptions() []string {
	system := s.systemLanguage()
	for _, l := range translateLanguages {
		if l.code == system {
			system = l.name()
		}
	}
	options := []string{locales.LyricsSettingsSystemLanguage(system)}
	for _, l := range translateLanguages {
		options = append(options, l.name())
	}
	return options
}

// llmPresets are the servers Translate with offers, each that speaks
// OpenAI's chat completions at its base URL. Ollama and LM Studio run on
// this computer and take no key.
var llmPresets = []struct{ name, url string }{
	{"OpenAI", "https://api.openai.com/v1"},
	{"OpenRouter", "https://openrouter.ai/api/v1"},
	{"Google Gemini", "https://generativelanguage.googleapis.com/v1beta/openai"},
	{"DeepSeek", "https://api.deepseek.com/v1"},
	{"Groq", "https://api.groq.com/openai/v1"},
	{"Mistral", "https://api.mistral.ai/v1"},
	{"xAI", "https://api.x.ai/v1"},
	{"Together AI", "https://api.together.xyz/v1"},
	{"NVIDIA NIM", "https://integrate.api.nvidia.com/v1"},
	{"Ollama", "http://localhost:11434/v1"},
	{"LM Studio", "http://localhost:1234/v1"},
}

// lyricsRows are the rows of Settings › Lyrics › Lyrics after
// Translate lyrics to, which register from their features' files.
const lyricsRows = "playback › Lyrics"

func init() { addSettings("lyrics", 10, (*shell).lyricsSettings) }

// lyricsSettings chooses the language lyrics translate to, and shows the
// other rows of the lyrics.
func (s *shell) lyricsSettings() {
	s.group(locales.LyricsSettingsGroup(), func() {
		s.translateToRow()
		customShown := ui.NewSignal(s.set.LyricsLLMURL != "" || s.llmCustom)
		urlText := ui.NewSignal(s.set.LyricsLLMURL)
		var modelText, keyText *ui.Signal[string]
		s.row(locales.LyricsSettingsTranslateWith(), locales.LyricsSettingsLLMDesc(), func() {
			custom := locales.LyricsSettingsLLMCustom()
			options := []string{"Unison"}
			chosen := options[0]
			// A server of no preset, or none yet while it's being typed, is Custom.
			if s.set.LyricsLLMURL != "" || s.llmCustom {
				chosen = custom
			}
			for _, p := range llmPresets {
				options = append(options, p.name)
				if p.url == s.set.LyricsLLMURL {
					chosen = p.name
				}
			}
			options = append(options, custom)
			chosenSig := ui.NewSignal(chosen)
			s.pointerKeys(ui.Select(chosenSig, options)).Style(style.Width(220)).Label(locales.LyricsSettingsTranslateWith()).OnChange(func() {
				chosen := chosenSig.Peek()
				// Custom starts from an empty server, which Unison translates for until it's typed.
				s.llmCustom = chosen == custom
				s.set.LyricsLLMURL = ""
				if i := slices.Index(options, chosen); i > 0 && i <= len(llmPresets) {
					s.set.LyricsLLMURL = llmPresets[i-1].url
				}
				urlText.Set(s.set.LyricsLLMURL)
				customShown.Set(s.set.LyricsLLMURL != "" || s.llmCustom)
				s.save()
			})
		}, "AI", "LLM", "language model", "OpenAI", "Ollama")
		ui.Show(customShown, func() {
			s.row(locales.LyricsSettingsLLMURL(), "", func() {
				commit := func(resetIfSame bool) {
					v := strings.TrimSpace(urlText.Peek())
					if v != s.set.LyricsLLMURL {
						if v != "" && !settings.LLMURL(v) {
							// Kept, it would be dropped unseen, and Unison would translate.
							s.pushNote(noticeOf(errors.New(locales.LyricsSettingsLLMURLInvalid())))
							return
						}
						s.set.LyricsLLMURL = v
						s.save()
					} else if resetIfSame {
						urlText.Set(s.set.LyricsLLMURL)
					}
				}
				in := keyboard(ui.TextInput(urlText), fieldURL)
				in.Key("lyrics-llm-url").Placeholder("https://api.openai.com/v1").Label(locales.LyricsSettingsLLMURL()).Style(style.Width(260))
				in.OnSubmit(func() { commit(false) })
				in.OnFocus(func(on bool) {
					if !on {
						commit(false)
						urlText.Set(s.set.LyricsLLMURL)
					}
				})
			})
			ui.Show(func() bool { return settings.LLMRemoteHTTP(strings.TrimSpace(urlText.Get())) }, func() {
				ui.Text(locales.LyricsSettingsLLMHTTPWarning()).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.danger))
			})
			s.row(locales.LyricsSettingsLLMModel(), "", func() {
				modelText = ui.NewSignal(s.set.LyricsLLMModel)
				commit := func() {
					v := strings.TrimSpace(modelText.Peek())
					if v != s.set.LyricsLLMModel {
						s.set.LyricsLLMModel = v
						s.save()
					}
				}
				in := keyboard(ui.TextInput(modelText), fieldCode)
				in.Key("lyrics-llm-model").Placeholder("gpt-4o-mini").Label(locales.LyricsSettingsLLMModel()).Style(style.Width(260))
				in.OnSubmit(func() { commit() })
				in.OnFocus(func(on bool) {
					if !on {
						commit()
						modelText.Set(s.set.LyricsLLMModel)
					}
				})
			})
			s.row(locales.AccountSettingsAPIKey(), "", func() {
				// The key never shows: the input stays empty, and says whether one is kept.
				hasKey := ui.NewSignal(s.svc.System.HasLyricsLLMKey())
				placeholder := func() string {
					if hasKey.Get() {
						return locales.LyricsSettingsLLMKeyKept()
					}
					return locales.LyricsSettingsLLMKeyNone()
				}
				keyText = ui.NewSignal("")
				commit := func() {
					v := strings.TrimSpace(keyText.Peek())
					if v == "" {
						return
					}
					if err := s.svc.System.SetLyricsLLMKey(v); err != nil {
						s.pushNote(noticeOf(err))
						return
					}
					keyText.Set("")
					hasKey.Set(s.svc.System.HasLyricsLLMKey())
				}
				in := keyboard(ui.TextInput(keyText), fieldCode)
				in.Password(true).Placeholder(placeholder)
				in.Key("lyrics-llm-key").Label(locales.AccountSettingsAPIKey()).Style(style.Width(260))
				in.OnSubmit(func() { commit() })
				in.OnFocus(func(on bool) {
					if !on {
						commit()
						keyText.Set("")
					}
				})
				ui.Show(func() bool { return hasKey.Get() }, func() {
					s.linkButton("lyrics-llm-key-forget", locales.LyricsSettingsLLMKeyForget(), func() {
						keyText.Set("")
						if err := s.svc.System.SetLyricsLLMKey(""); err != nil {
							s.pushNote(noticeOf(err))
						}
						hasKey.Set(s.svc.System.HasLyricsLLMKey())
					})
				})
			})
		})
		s.settingsOf(lyricsRows)
	})
}

// translateToRow chooses the language lyrics translate to, or none: in
// Settings › Lyrics, and in the guide of the first launch.
func (s *shell) translateToRow() {
	s.row(locales.LyricsSettingsTranslate(), locales.LyricsSettingsDesc(), func() {
		options := s.translateOptions()
		chosen := options[0]
		for i, l := range translateLanguages {
			if l.code == s.set.LyricsTranslateTo {
				chosen = options[i+1]
			}
		}
		chosenSig := ui.NewSignal(chosen)
		s.pointerKeys(ui.Select(chosenSig, options)).Style(style.Width(220)).Label(locales.LyricsSettingsTranslate()).OnChange(func() {
			s.set.LyricsTranslateTo = ""
			if i := slices.Index(options, chosenSig.Peek()); i > 0 {
				s.set.LyricsTranslateTo = translateLanguages[i-1].code
			}
			s.save()
		})
	})
}
