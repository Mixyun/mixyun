package main

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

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
	quiet bool
}

// lyricsChoicesWith prepares translations and romanization for each line.
func (s *shell) lyricsChoicesWith(t media.Track, ly lyrics.Lyrics, where string, o lyricsChoiceOptions) lyricsExtra {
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
		if tr.done && tr.err == nil && len(tr.value.Lines) == len(ly.Lines) {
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
		s.sheetLyricsTools(t, ly, canTranslate, canRomanize, &x)
	case where == "page":
		s.lyricsRail(t, ly, lang, canTranslate, canRomanize, &x)
	}
	if x.ja && x.romanize != "" {
		x.romaji = s.lyricsRomaji(t, ly, where, o.quiet)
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
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !tr.done && (x.translate || x.roman == nil):
		s.lyricsNote(waiting)
	case tr.err != nil && (x.translate || x.local == ""):
		// One quiet line; the lyrics show all the same.
		k := &s.lk
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Row().Padding(0, 24, 8).Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(failed).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			if s.link("lyrics-translate-again-"+where, locales.WidgetsTryAgain()) {
				s.svc.Catalog.TranslateAgain()
				s.forget(s.translationKey(t, translationInto(ly, to, x.translate)))
			}
		})
	}
	return x
}

func (s *shell) sheetLyricsTools(track media.Track, lines lyrics.Lyrics, translate, romanize bool, extra *lyricsExtra) {
	if s.phone.timingTrack != track.ID || s.set.LyricsPlain || !lines.Synced {
		s.phone.timingTrack = ""
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.NoShrink(true), style.Justify(style.End)).Padding(0, 12, 4).Children(func() {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if translate && s.iconButton("lyrics-translate-sheet", "translate", locales.LyricsTranslateLyrics(), extra.translate, 18).Style(style.Width(44), style.Height(44)).Clicked() {
			s.setTranslate(extra, lines.Language, !extra.translate)
		}
		s.sheetStageButton()
		more := s.iconButton("lyrics-more-sheet", "more", locales.CompactHeadMore(s.lyricsTitle()), false, 18).Style(style.Width(44), style.Height(44))
		more.PopoverMenuButton(func(menu *ui.Menu) {
			if lines.Synced {
				// TODO(mygo 1.0): this handler changes s.set.LyricsPlain, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				menu.Item(locales.LyricsPlainText()).Checked(s.set.LyricsPlain).OnClick(func() {
					s.set.LyricsPlain = !s.set.LyricsPlain
					s.save()
				})
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if !s.set.LyricsPlain && menu.Item(locales.LyricsTimingTitle()).Checked(s.phone.timingTrack != "").Chosen() {
					s.phone.timingTrack = pick(s.phone.timingTrack == "", track.ID, "")
				}
			}
			if romanize {
				language, _ := romanizeAs(extra, lines.Language)
				names := romanizeNames(language == "ja")
				for index, mode := range []string{settings.RomanizeUnder, settings.RomanizeOnly} {
					menu.Item(names[index+1]).Checked(extra.romanize == mode).OnClick(func() {
						s.romanizeLyrics(extra, language, extra.romanize != mode, mode)
					})
				}
			}
			// TODO(mygo 1.0): this handler changes s.lyricPick, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			menu.Item(locales.LyricsShareLines()).Checked(s.lyricPick.picking(track.ID)).OnClick(func() {
				s.lyricPick = lyricsPick{on: !s.lyricPick.picking(track.ID), track: track.ID}
			})
		}, s.phoneMenuOptions(more))
	})
	if s.phone.timingTrack != "" {
		s.songTiming(lines, "sheet")
	}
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
	rail := ui.Column().Key("lyrics-rail").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Width(lyricsRailWidth), style.Gap(8), style.Justify(style.Center), style.Align(style.Center))
	if s.nowControls.active {
		visible := s.nowControls.visible || rail.FocusWithin() || s.lyricPick.picking(t.ID)
		opacity := b2f(visible)
		if !c.Preferences().ReduceMotion {
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			opacity = rail.Animate("tools", opacity, 160*time.Millisecond)
		}
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		rail.Style(ui.LiveOpacity(opacity))
	}
	rail.Children(func() {
		if ly.Synced {
			plain := s.set.LyricsPlain
			shown := locales.LyricsSynced()
			if plain {
				shown = locales.LyricsPlainText()
			}
			// TODO(mygo 1.0): this handler changes s.set.LyricsPlain, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.untippedIconButton("lyrics-mode-page", "clock", locales.LyricsShowAs(), !plain, 18).Tooltip(shown).OnClick(func() {
				s.set.LyricsPlain = !plain
				s.save()
			})
		}
		if canTranslate {
			s.untippedIconButton("lyrics-translate-page", "translate", locales.LyricsTranslateLyrics(), x.translate, 18).Tooltip(locales.LyricsTranslateTip()).OnClick(func() {
				s.setTranslate(x, lang, !x.translate)
			})
		}
		if canRomanize {
			as, tip := romanizeAs(x, lang)
			names := romanizeNames(as == "ja")
			b := s.untippedIconButton("lyrics-romanize-page", "romanize", names[0], x.romanize != "", 18).Tooltip(tip)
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
		picking := s.lyricPick.picking(t.ID)
		// TODO(mygo 1.0): this handler changes s.lyricPick, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.iconButton("lyrics-share-start-page", "share", locales.LyricsShareLines(), picking, 18).OnClick(func() {
			s.lyricPick = lyricsPick{}
			if !picking {
				s.lyricPick = lyricsPick{on: true, track: t.ID}
			}
		})
		s.lyricsChoiceButton(t, "page", 18)
	})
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
}

func (s *shell) lyricsNote(text string) {
	// TODO(mygo 1.0): .FontSize(s.lk.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Text(text).Style(style.FontSize(s.lk.smallSize()), style.TextColor(s.lk.muted), style.NoShrink(true)).Padding(0, 24, 8)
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
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.selectOf(&chosen, options).Style(style.Width(220)).Label(locales.LyricsSettingsTranslateWith()).Changed() {
				// Custom starts from an empty server, which Unison translates for until it's typed.
				s.llmCustom = chosen == custom
				s.set.LyricsLLMURL = ""
				if i := slices.Index(options, chosen); i > 0 && i <= len(llmPresets) {
					s.set.LyricsLLMURL = llmPresets[i-1].url
				}
				delete(s.drafts, "lyrics-llm-url")
				s.save()
			}
		}, "AI", "LLM", "language model", "OpenAI", "Ollama")
		if s.set.LyricsLLMURL == "" && !s.llmCustom {
			s.settingsOf(lyricsRows)
			return
		}
		s.row(locales.LyricsSettingsLLMURL(), "", func() {
			in, _ := s.settingInput("lyrics-llm-url", s.set.LyricsLLMURL, func(v string) {
				if v != "" && !settings.LLMURL(v) {
					// Kept, it would be dropped unseen, and Unison would translate.
					s.notes = append(s.notes, noticeOf(errors.New(locales.LyricsSettingsLLMURLInvalid())))
					return
				}
				s.set.LyricsLLMURL = v
				s.save()
			})
			in.Placeholder("https://api.openai.com/v1").Width(260).Label(locales.LyricsSettingsLLMURL())
		})
		s.row(locales.LyricsSettingsLLMModel(), "", func() {
			in, _ := s.settingInput("lyrics-llm-model", s.set.LyricsLLMModel, func(v string) {
				s.set.LyricsLLMModel = v
				s.save()
			})
			in.Placeholder("gpt-4o-mini").Width(260).Label(locales.LyricsSettingsLLMModel())
		})
		s.row(locales.AccountSettingsAPIKey(), "", func() {
			// The key never shows: the input stays empty, and says whether one is kept.
			placeholder := locales.LyricsSettingsLLMKeyNone()
			if s.svc.System.HasLyricsLLMKey() {
				placeholder = locales.LyricsSettingsLLMKeyKept()
			}
			in, d := s.settingInput("lyrics-llm-key", "", func(v string) {
				if err := s.svc.System.SetLyricsLLMKey(v); err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
			})
			in.Password().Placeholder(placeholder).Width(260).Label(locales.AccountSettingsAPIKey())
			if s.svc.System.HasLyricsLLMKey() && s.link("lyrics-llm-key-forget", locales.LyricsSettingsLLMKeyForget()) {
				d.text = ""
				if err := s.svc.System.SetLyricsLLMKey(""); err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
			}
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
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, options).Style(style.Width(220)).Label(locales.LyricsSettingsTranslate()).Changed() {
			s.set.LyricsTranslateTo = ""
			if i := slices.Index(options, chosen); i > 0 {
				s.set.LyricsTranslateTo = translateLanguages[i-1].code
			}
			s.save()
		}
	})
}
