package tui

import (
	"os"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// Theme holds the tcell styles used across the TUI, adapting automatically
// between 16-color terminals and true-color terminals.
type Theme struct {
	TrueColor bool

	Base        tcell.Style
	Dim         tcell.Style
	Bold        tcell.Style
	Accent      tcell.Style
	AccentBold  tcell.Style
	Header      tcell.Style
	TabActive   tcell.Style
	TabInactive tcell.Style
	Selected    tcell.Style
	Border      tcell.Style
	LyricPast   tcell.Style
	LyricNow    tcell.Style
	LyricWordOn tcell.Style
	LyricWordTo tcell.Style
	LyricSub    tcell.Style
	ProgressOn  tcell.Style
	ProgressOff tcell.Style
	Error       tcell.Style
	Success     tcell.Style
	Badge       tcell.Style
}

// NewTheme builds a Theme for the given appearance settings and terminal color
// count (from screen.Colors()).
func NewTheme(ap settings.Appearance, colors int) Theme {
	noColor := os.Getenv("NO_COLOR") != ""
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	trueColor := !noColor && (colors >= 1<<24 || ct == "truecolor" || ct == "24bit")

	base := tcell.StyleDefault
	if noColor {
		return Theme{
			TrueColor:   false,
			Base:        base,
			Dim:         base.Dim(true),
			Bold:        base.Bold(true),
			Accent:      base.Bold(true),
			AccentBold:  base.Bold(true),
			Header:      base.Reverse(true),
			TabActive:   base.Bold(true).Underline(true),
			TabInactive: base.Dim(true),
			Selected:    base.Reverse(true),
			Border:      base.Dim(true),
			LyricPast:   base.Dim(true),
			LyricNow:    base.Bold(true),
			LyricWordOn: base.Bold(true).Underline(true),
			LyricWordTo: base,
			LyricSub:    base.Dim(true),
			ProgressOn:  base.Bold(true),
			ProgressOff: base.Dim(true),
			Error:       base.Bold(true),
			Success:     base.Bold(true),
			Badge:       base.Reverse(true),
		}
	}

	accent := tcell.ColorAqua
	dim := tcell.ColorGray
	errCol := tcell.ColorRed
	okCol := tcell.ColorGreen
	wordUnlit := tcell.ColorSilver

	if trueColor {
		hex := ap.Accent
		if hex == "" {
			hex = defaultThemeAccent(ap.Theme)
		}
		if c, ok := parseHexColor(hex); ok {
			accent = c
		} else {
			accent = tcell.NewRGBColor(0xFF, 0x5A, 0x36)
		}
		dim = tcell.NewRGBColor(0x88, 0x8E, 0x99)
		wordUnlit = tcell.NewRGBColor(0xB8, 0xBE, 0xC8)
		errCol = tcell.NewRGBColor(0xF8, 0x71, 0x71)
		okCol = tcell.NewRGBColor(0x4A, 0xDE, 0x80)
	}

	return Theme{
		TrueColor:   trueColor,
		Base:        base,
		Dim:         base.Foreground(dim),
		Bold:        base.Bold(true),
		Accent:      base.Foreground(accent),
		AccentBold:  base.Foreground(accent).Bold(true),
		Header:      base.Bold(true),
		TabActive:   base.Foreground(accent).Bold(true).Underline(true),
		TabInactive: base.Foreground(dim),
		Selected:    base.Reverse(true),
		Border:      base.Foreground(dim),
		LyricPast:   base.Foreground(dim),
		LyricNow:    base.Foreground(accent).Bold(true),
		LyricWordOn: base.Foreground(accent).Bold(true),
		LyricWordTo: base.Foreground(wordUnlit).Bold(true),
		LyricSub:    base.Foreground(dim),
		ProgressOn:  base.Foreground(accent),
		ProgressOff: base.Foreground(dim),
		Error:       base.Foreground(errCol).Bold(true),
		Success:     base.Foreground(okCol).Bold(true),
		Badge:       base.Foreground(accent),
	}
}

func defaultThemeAccent(themeID string) string {
	switch themeID {
	case "daylight":
		return "#0066cc"
	case "spotify":
		return "#1db954"
	case "youtube":
		return "#ff0033"
	case "nord":
		return "#88c0d0"
	case "catppuccin":
		return "#cba6f7"
	default:
		return "#ff5a36"
	}
}

func parseHexColor(hex string) (tcell.Color, bool) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return tcell.ColorDefault, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return tcell.ColorDefault, false
	}
	return tcell.NewRGBColor(int32((v>>16)&0xff), int32((v>>8)&0xff), int32(v&0xff)), true
}
