package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The groups of Settings › Appearance.

// layoutChoices are the layout designs, in the order of settings.Layouts,
// as Settings › Appearance offers them.
func layoutChoices() []choice {
	return []choice{
		{locales.AppearanceLayoutBlend(), locales.AppearanceLayoutBlendDescription(), false},
		{locales.AppearanceLayoutExpressive(), locales.AppearanceLayoutExpressiveDescription(), false},
		{locales.AppearanceLayoutCrate(), locales.AppearanceLayoutCrateDescription(), false},
		{locales.AppearanceLayoutTiles(), locales.AppearanceLayoutTilesDescription(), false},
	}
}

func init() { addSettings("appearance", 10, (*shell).layoutSettings) }

// layoutSettings choose the layout design.
func (s *shell) layoutSettings() {
	if onPhone {
		return
	}
	k := &s.lk
	s.group(locales.AppearanceLayoutTitle(), func() {
		layout := slices.Index(settings.Layouts, s.set.Layout)
		options := layoutChoices()
		if k.headings == headingsLight {
			// Tiles' own words are lowercase, as its other choices.
			options = s.lowLayoutChoices[:0]
			for _, o := range layoutChoices() {
				o.title = k.words(o.title)
				options = append(options, o)
			}
		}
		s.settingsChoices("layout", locales.AppearanceLayoutTitle(), layout, options, func(i int) {
			if i >= 0 && i < len(settings.Layouts) {
				s.set.Layout = settings.Layouts[i]
				s.save()
			}
		})
	})
}

func init() { addSettings("appearance", 20, (*shell).themeSettings) }

// themeSettings choose the theme, or one for each mode of the computer.
func (s *shell) themeSettings() {
	if onPhone {
		s.phoneAppearance()
		return
	}
	s.groupWith(locales.AppearanceThemeTitle(), func() { s.themeLinks() }, func() {
		follow := locales.AppearanceFollowComputerDescription()
		if s.oneMode {
			follow = locales.AppearanceFollowComputerOneModeDescription()
		}
		followSig := ui.NewSignal(s.set.FollowSystem)
		s.helpRow(locales.AppearanceFollowComputer(), follow, func() {
			el := s.pointerKeys(ui.Switch(followSig, "").Label(locales.AppearanceFollowComputer()))
			el.OnChange(func() {
				s.set.FollowSystem = followSig.Peek()
				s.set.ScheduleDarkMode = false
				s.save()
			})
		})
		s.automaticThemeRows(followSig)
		s.themeCards()
	})
}

func (s *shell) themeLinks() {
	s.settingsLink("more-themes", locales.AppearanceGetMoreThemes(), func() {
		s.navigate("/marketplace/themes")
	})
	if opensFolders() {
		s.settingsLink("themes-folder", locales.AppearanceOpenThemesFolder(), func() {
			s.openFolder(addons.KindTheme)
		})
	}
}

func (s *shell) automaticThemeSettings() {
	s.automaticThemeRows(ui.NewSignal(s.set.FollowSystem))
}

func (s *shell) automaticThemeRows(followSig *ui.Signal[bool]) {
	ui.Show(func() bool { return followSig.Get() || s.set.ScheduleDarkMode }, func() {
		s.row(locales.AppearanceInLightMode(), "", func() { s.themeSelect("light-theme", locales.AppearanceThemeInLightMode(), &s.set.LightTheme) })
		s.row(locales.AppearanceInDarkMode(), "", func() { s.themeSelect("dark-theme", locales.AppearanceThemeInDarkMode(), &s.set.DarkTheme) })
	})
	if !s.wornColors().Empty() {
		s.hint(locales.AppearanceColourFileSetsColours())
	}
}

func (s *shell) themeCards() {
	// The search finds a theme's card by the theme's name, who made it,
	// and whether it is light or dark.
	active := s.set.ActiveTheme(s.lk.systemDark)
	cards := s.inv.Themes
	pg := s.find.building
	if len(cards) > 0 {
		if s.lk.phone {
			ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(10), style.GapY(10), style.Margin(0, 0, s.lk.sections())).Children(func() {
				for _, t := range cards {
					card := s.themeCard(t, active == t.ID)
					if pg != nil && pg.inside == 0 {
						pg.registerItem(card, t.Name, themeBy(t)+" "+t.Scheme, "")
					}
				}
			})
			s.problems(addons.KindTheme)
			return
		}
		ui.Row().Style(style.Wrap(true), style.Gap(10), style.Padding(14, 0)).Children(func() {
			for _, t := range cards {
				card := s.themeCard(t, active == t.ID)
				if pg != nil && pg.inside == 0 {
					pg.registerItem(card, t.Name, themeBy(t)+" "+t.Scheme, "")
				}
			}
		})
	}
	s.problems(addons.KindTheme)
}

func init() {
	addSettings("appearance", 30, func(s *shell) {
		if !onPhone {
			s.themeOptionSettings()
		}
	})
}

// themeOptionSettings show the options of the built-in themes, whose
// effects the native interface draws itself.
func (s *shell) themeOptionSettings() {
	if th, ok := s.activeTheme(); ok && th.Builtin && len(th.Options) > 0 {
		s.group(locales.AppearanceThemeOptions(th.Name), func() {
			for _, o := range th.Options {
				s.themeOption(th, o)
			}
		})
	}
}

// colorTypeRows are the rows of Settings › Appearance › Colour and type,
// which register from their features' files.
const colorTypeRows = "appearance › Colour and type"

func init() { addSettings("appearance", 40, (*shell).colorTypeSettings) }

// colorTypeSettings show the rows of colour and type.
func (s *shell) colorTypeSettings() {
	s.group(locales.AppearanceColourAndType(), func() { s.settingsOf(colorTypeRows) })
}

func init() { addSettings(colorTypeRows, 20, (*shell).accentRows) }

func init() { addSettings(colorTypeRows, 75, (*shell).frostedGlassRow) }

func init() { addSettings(colorTypeRows, 76, (*shell).hapticsRow) }

// frostedGlassRow toggles frosted glass on the phone's bars and now playing
// sheet cover controls (#63).
func (s *shell) frostedGlassRow() {
	if !onPhone {
		return
	}
	s.row(locales.AppearanceFrostedGlassTitle(), locales.AppearanceFrostedGlassAbout(), func() {
		s.settingsSwitch(&s.set.FrostedGlass, locales.AppearanceFrostedGlassTitle(), s.save)
	}, "glass blur translucent")
}

// hapticsRow toggles vibration feedback on phones.
func (s *shell) hapticsRow() {
	if !onPhone {
		return
	}
	s.plainRow(locales.AppearanceHapticsTitle(), locales.AppearanceHapticsAbout(), func() {
		s.settingsSwitch(&s.set.Haptics, locales.AppearanceHapticsTitle(), func() {
			s.save()
			s.tick(feelLight)
		})
	}, "haptic vibration feedback tactile")
}

// accentRows choose where the accent colour comes from.
func (s *shell) accentRows() {
	artwork, accent := "", locales.AppearanceAccentFallback()
	if s.set.ColorSource != settings.ColorsTheme {
		artwork = locales.AppearanceArtworkAccentOverFile()
		accent = locales.AppearanceAccentFallbackOverFile()
	}
	s.helpRow(locales.AppearanceFollowArtwork(), artwork, func() {
		s.settingsSwitch(&s.set.DynamicAccent, locales.AppearanceFollowArtwork(), s.save)
	}, locales.AppearanceArtworkAccent())
	s.helpRow(locales.AppearanceAccentColour(), accent, func() { s.accentControl() })
}

func init() { addSettings(colorTypeRows, 40, (*shell).textSizeRow) }

// textSizeRow scales the text.
func (s *shell) textSizeRow() {
	sig := ui.NewSignal(s.set.FontScale)
	s.valueRow(locales.AppearanceTextSize(),
		fmt.Sprintf("%d%%", int(s.set.FontScale*100+0.5)),
		func() string { return fmt.Sprintf("%d%%", int(sig.Get()*100+0.5)) },
		func() {
			el := ui.StepSlider(sig, 0.85, 1.3, 0.05).Key("font-scale").Style(style.Width(200)).Label(locales.AppearanceTextSize())
			el.OnChange(func() {
				s.set.FontScale = sig.Peek()
				s.save()
			})
		}, "font")
}

func init() { addSettings(colorTypeRows, 50, (*shell).densityRow) }

// densityRow chooses how much room the interface gives each element. A
// phone's room is a finger's.
func (s *shell) densityRow() {
	if onPhone {
		return
	}
	s.plainRow(locales.AppearanceDensity(), locales.AppearanceDensityDescription(), func() {
		compact := 0
		if s.set.Density == settings.DensityCompact {
			compact = 1
		}
		s.settingsSegmented(compact, locales.AppearanceDensity(), []string{locales.AppearanceDensityComfortable(), locales.AppearanceDensityCompact()}, func(i int) {
			s.set.Density = settings.DensityComfortable
			if i == 1 {
				s.set.Density = settings.DensityCompact
			}
			s.save()
		})
	}, "comfortable spacing")
}

func init() { addSettings(colorTypeRows, 60, (*shell).sidebarRow) }

// sidebarRow shows the sidebar as icons only. A phone has no sidebar.
func (s *shell) sidebarRow() {
	if onPhone {
		return
	}
	s.plainRow(locales.AppearanceIconsOnlySidebar(), locales.AppearanceIconsOnlySidebarDescription(), func() {
		s.settingsSwitch(&s.set.SidebarCollapsed, locales.AppearanceIconsOnlySidebar(), s.save)
	}, "collapse")
}

// chooseTheme wears id for the current mode when the theme is automatic.
func (s *shell) chooseTheme(id string) {
	switch {
	case !s.set.FollowSystem && !s.set.ScheduleDarkMode:
		s.set.Theme = id
	case s.lk.systemDark:
		s.set.DarkTheme = id
	default:
		s.set.LightTheme = id
	}
	s.save()
	s.refreshPageView()
}

// themeSelect chooses the theme of a mode of the computer, among the
// themes, the light ones first.
func (s *shell) themeSelect(key, label string, id *string) {
	themes := slices.Clone(s.inv.Themes)
	rank := func(t addons.Theme) int {
		if t.Scheme == "light" {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(themes, func(a, b addons.Theme) int {
		if r := rank(a) - rank(b); r != 0 {
			return r
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	labels := make([]string, len(themes))
	chosen := ""
	for i, t := range themes {
		labels[i] = locales.AppearanceThemeChoice(t.Name, t.Scheme)
		if t.ID == *id {
			chosen = labels[i]
		}
	}
	s.settingsSelect(chosen, labels, label, func(v string) {
		if i := slices.Index(labels, v); i >= 0 {
			*id = themes[i].ID
			s.save()
		}
	}).Style(style.Width(220))
}

// themeCard shows a theme in its own ground and ink, with its four tiles;
// the current one wears an accent outline.
func (s *shell) themeCard(t addons.Theme, current bool) ui.Element {
	k := &s.lk
	id, name := t.ID, t.Name
	tk := s.cardLook(id)
	attrs := []style.Attr{
		style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.SpaceBetween),
		style.Padding(14), style.Background(tk.bg), style.BorderWidth(1), style.BorderColor(tk.border),
		style.Cursor(style.CursorPointer),
	}
	if k.phone {
		attrs = append(attrs, style.Radius(k.radiusSm+4), style.Height(108))
	} else {
		attrs = append(attrs, style.Width(200), style.Height(124))
		if k.cards {
			attrs = append(attrs, style.Radius(k.radiusSm))
		}
	}
	if current {
		attrs = append(attrs, style.BorderWidth(3), style.BorderColor(k.accent))
	}
	card := s.buttonBase().Style(attrs...).Label(name)
	card.OnClick(func() {
		s.chooseTheme(id)
	})
	titleSize, swatch := k.size(1.5), float32(22)
	if k.phone {
		titleSize, swatch = k.size(1.15), 20
	}
	card.Children(func() {
		ui.Text(name).Style(style.FontSize(titleSize), style.FontWeight(style.Weight(tk.titleWeight())), style.Font(tk.display), style.TextColor(tk.text), style.MinWidth(0), style.SingleLine(true))
		ui.Row().Style(style.Gap(4)).Children(func() {
			for i := range 4 {
				attrs := []style.Attr{style.Width(swatch), style.Height(swatch), style.Background(tk.tile(i))}
				if k.phone {
					attrs = append(attrs, style.Radius(4))
				}
				ui.Box().Style(attrs...)
			}
		})
		ui.Text(themeBy(t)).Style(style.FontSize(k.captionSize()), style.TextColor(tk.muted), style.MinWidth(0), style.SingleLine(true)).Hidden(func() bool { return t.Builtin && s.helpHidden() })
	})
	return card
}

// themeBy tells who made a theme: "built in", or "by" its author.
func themeBy(t addons.Theme) string {
	if t.Builtin {
		return locales.AppearanceThemeBuiltIn()
	}
	return locales.AppearanceThemeBy(t.Author)
}

// cardLook is the look of theme id's card, made once for the themes
// installed.
func (s *shell) cardLook(id string) *look {
	themes := s.inv.Themes
	if s.cardLooks == nil || len(themes) != len(s.cardThemes) || len(themes) > 0 && &themes[0] != &s.cardThemes[0] ||
		s.cardLayout != s.set.Layout {
		s.cardLooks, s.cardThemes, s.cardLayout = map[string]*look{}, themes, s.set.Layout
	}
	tk, ok := s.cardLooks[id]
	if !ok {
		l := newLook(settings.Settings{Appearance: settings.Appearance{Theme: id, FontScale: 1, Layout: s.set.Layout}}, themes, false, "", colorfile.Colors{})
		tk = &l
		s.cardLooks[id] = tk
	}
	return tk
}

// accentControl chooses the accent colour.
func (s *shell) accentControl() {
	s.colorControl("accent", locales.AppearanceAccentColour(), s.chosenAccent(), func(hex string) { s.set.Accent = hex })
	whose := locales.AppearanceUseTheme()
	if !s.wornColors().Empty() {
		whose = locales.AppearanceUseFile()
	}
	if s.set.Accent != "" {
		s.settingsLink("accent-theme", whose, func() {
			s.set.Accent = ""
			s.wells["accent"].edits = 0
			s.save()
		})
	}
}

// colorSaveAfter is how long a colour waits, once the user stops changing
// it, to be saved.
var colorSaveAfter = 500 * time.Millisecond

// colorWell is a colour well's colour, and how many of the user's changes
// to it wait to be saved.
type colorWell struct {
	color style.Color
	edits int
}

// colorControl is a colour well of a setting, which shows current until
// the user changes it, and set puts in the settings. The look follows the
// colour as it changes; the settings keep it once the user stops a moment,
// rather than at every step of a drag.
func (s *shell) colorControl(key, label string, current style.Color, set func(hex string)) {
	w := s.wells[key]
	if w == nil {
		w = &colorWell{}
		s.wells[key] = w
	}
	if w.edits == 0 {
		w.color = current
	}
	sig := ui.NewSignal(w.color)
	el := s.colorWellOf(sig).Label(label)
	el.OnChange(func() {
		w.color = sig.Peek()
		set(hexColor(w.color))
		s.restyle()
		w.edits++
		n := w.edits
		time.AfterFunc(colorSaveAfter, func() {
			s.update(func() {
				if w.edits == n {
					w.edits = 0
					s.save()
				}
			})
		})
	})
}

// keepColors saves at once the colours whose wells wait for the user to
// stop a moment, as the window closes or MixMusic quits first.
func (s *shell) keepColors() {
	waiting := false
	for _, w := range s.wells {
		if w.edits > 0 {
			w.edits, waiting = 0, true
		}
	}
	if waiting {
		s.save()
	}
}

// activeTheme is the theme the look shows.
func (s *shell) activeTheme() (addons.Theme, bool) {
	id := s.set.ActiveTheme(s.lk.systemDark)
	for _, t := range s.inv.Themes {
		if t.ID == id {
			return t, true
		}
	}
	return addons.Theme{}, false
}

// themeOption is the control of an option of a theme.
func (s *shell) themeOption(th addons.Theme, o addons.Option) {
	value := optionValue(th, s.set.ThemeOptions[th.ID], o.ID)
	set := func(v string) {
		s.setThemeOption(th.ID, o.ID, v)
		s.save()
	}
	key := "option-" + th.ID + "-" + o.ID
	label := optionLabel(th, o.ID, o.Label)
	desc := ""
	if o.Type == addons.OptionRange {
		desc = value + o.Unit
	}
	s.helpRow(label, desc, func() {
		switch o.Type {
		case addons.OptionToggle:
			sig := ui.NewSignal(value == "true")
			el := s.pointerKeys(ui.Switch(sig, "").Label(label))
			el.OnChange(func() { set(strconv.FormatBool(sig.Peek())) })
		case addons.OptionSelect:
			labels := make([]string, len(o.Choices))
			chosen := value
			for i, ch := range o.Choices {
				labels[i] = optionLabel(th, o.ID+"/"+ch.Value, ch.Label)
				if ch.Value == value {
					chosen = labels[i]
				}
			}
			s.settingsSelect(chosen, labels, label, func(v string) {
				if i := slices.Index(labels, v); i >= 0 {
					set(o.Choices[i].Value)
				}
			}).Style(style.Width(200))
		case addons.OptionRange:
			v, _ := strconv.ParseFloat(value, 64)
			top, step := o.Max, o.Step
			if top <= o.Min {
				top = 100
			}
			if step <= 0 {
				step = 1
			}
			sig := ui.NewSignal(v)
			el := ui.StepSlider(sig, o.Min, top, step).Key(key).Style(style.Width(200)).Label(label)
			el.OnChange(func() { set(strconv.FormatFloat(sig.Peek(), 'f', -1, 64)) })
		case addons.OptionColor:
			current, ok := parseColor(value)
			if !ok {
				current, _ = parseColor(o.Default)
			}
			s.colorControl(key, label, col(current), func(hex string) { s.setThemeOption(th.ID, o.ID, hex) })
		}
	})
}

// setThemeOption sets an option of a theme in the settings, whose maps
// are copied, not changed.
func (s *shell) setThemeOption(theme, id, value string) {
	options := maps.Clone(s.set.ThemeOptions)
	if options == nil {
		options = map[string]map[string]string{}
	}
	values := maps.Clone(options[theme])
	if values == nil {
		values = map[string]string{}
	}
	values[id] = value
	options[theme] = values
	s.set.ThemeOptions = options
}

// chosenAccent is the accent the user chose, or the active theme's, or
// the colour file's.
func (s *shell) chosenAccent() style.Color {
	if a, ok := parseColor(s.set.Accent); ok && s.set.Accent != "" {
		return col(a)
	}
	return s.lk.themeAccent
}

// wornColors are the colour file's colours the look wears, none while the
// theme's show.
func (s *shell) wornColors() colorfile.Colors {
	if s.set.ColorSource == settings.ColorsTheme {
		return colorfile.Colors{}
	}
	return s.colorFile.Colors
}

// builtinOptionLabels say the labels of the built-in themes' options, by
// "theme/option" and "theme/option/choice", in the language shown; a
// community theme's labels are its own.
var builtinOptionLabels = map[string]func() string{
	"anime/screentone":    locales.ThemeOptionAnimeScreentone,
	"anime/speedlines":    locales.ThemeOptionAnimeSpeedlines,
	"aurora/blur":         locales.ThemeOptionAuroraBlur,
	"aurora/motion":       locales.ThemeOptionAuroraMotion,
	"aurora/tint":         locales.ThemeOptionAuroraTint,
	"glasshouse/blur":     locales.ThemeOptionGlasshouseBlur,
	"glasshouse/cover":    locales.ThemeOptionGlasshouseCover,
	"greenroom/wash":      locales.ThemeOptionGreenroomWash,
	"mix/texture":         locales.ThemeOptionMixTexture,
	"mix/texture/dots":    locales.ThemeOptionMixTextureDots,
	"mix/texture/none":    locales.ThemeOptionMixTextureNone,
	"mix/texture/slashes": locales.ThemeOptionMixTextureSlashes,
	"mix/texture/stripes": locales.ThemeOptionMixTextureStripes,
	"mix/white-tiles":     locales.ThemeOptionMixWhiteTiles,
	"mochi/sparkles":      locales.ThemeOptionMochiSparkles,
	"sakura/petals":       locales.ThemeOptionSakuraPetals,
	"terminal/glow":       locales.ThemeOptionTerminalGlow,
	"terminal/scanlines":  locales.ThemeOptionTerminalScanlines,
}

// optionLabel is the label of an option of th, or of one of its choices,
// in the language shown where th is built in.
func optionLabel(th addons.Theme, path, label string) string {
	if f, ok := builtinOptionLabels[th.ID+"/"+path]; ok && th.Builtin {
		return f()
	}
	return label
}
