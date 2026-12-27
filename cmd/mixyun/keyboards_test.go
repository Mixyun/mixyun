package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEveryFieldHasItsKeyboard reads the package's sources for its text
// fields (#903): each goes through keyboard with its kind, but those of
// free text, which keep the default keyboard, and each of settingInput's
// keys has a kind in settingKeyboards. A field added without one fails
// here, as no test can read what a phone's keyboard shows.
func TestEveryFieldHasItsKeyboard(t *testing.T) {
	// The fields of free text, by file and key, and settingInput's own.
	plain := map[string]bool{
		"discordstatus.go key": true, // a presence template, free text
		"lyricsoffset.go key":  true, // a timing, signed, which iOS's number pads can't type
		"pluginui.go key":      true, // a plugin's field
		"settings.go key":      true, // settingInput: settingKeyboards
		"topbar.go \"search\"": true, // its box: keyboard(cb.Input, fieldFind)
	}
	field := regexp.MustCompile("ui\\.(?:TextInput|TextInputBase|TextArea|ComboboxBase)\\(")
	keyOf := regexp.MustCompile("\\.Key\\(([^)]+)\\)")
	assign := regexp.MustCompile("^\\s*([A-Za-z_]\\w*)\\s*:?=\\s*")
	setting := regexp.MustCompile("settingInput\\(\\s*\"([^\"]+)\"")
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		locs := field.FindAllStringIndex(src, -1)
		for n, loc := range locs {
			// Skip declarations of the element types, not constructions.
			if strings.HasPrefix(strings.TrimLeft(src[loc[1]:], " "), "Element") {
				continue
			}
			seen++
			lineStart := strings.LastIndex(src[:loc[0]], "\n") + 1
			lineEnd := strings.Index(src[loc[0]:], "\n")
			if lineEnd < 0 {
				lineEnd = len(src)
			} else {
				lineEnd += loc[0]
			}
			line := src[lineStart:lineEnd]
			// Direct keyboard(ui.TextInput(...)), or the element held in a
			// variable and passed to keyboard a moment later.
			prefix := src[max(0, loc[0]-32):loc[0]]
			wrapped := strings.HasSuffix(strings.TrimSpace(prefix), "keyboard(")
			varName := ""
			if m := assign.FindStringSubmatch(line); m != nil {
				varName = m[1]
			}
			windowEnd := len(src)
			if n+1 < len(locs) {
				windowEnd = locs[n+1][0]
			}
			window := src[loc[0]:min(windowEnd, loc[0]+4000)]
			if varName != "" {
				if regexp.MustCompile("keyboard\\(\\s*" + regexp.QuoteMeta(varName) + "\\b").MatchString(window) {
					wrapped = true
				}
				if varName == "cb" && strings.Contains(window, "keyboard(cb.Input") {
					wrapped = true
				}
			}
			// Find the field's key in its chain or just after it.
			key := ""
			if m := keyOf.FindStringSubmatch(window); m != nil {
				key = m[1]
			}
			if !wrapped && !plain[f+" "+key] {
				t.Errorf("%s: the field %s has no keyboard: wrap it in keyboard(…, kind)", f, key)
			}
		}
		for _, m := range setting.FindAllStringSubmatch(src, -1) {
			seen++
			if _, ok := settingKeyboards[m[1]]; !ok {
				t.Errorf("%s: the setting %q has no keyboard in settingKeyboards", f, m[1])
			}
		}
	}
	if seen < 35 {
		t.Errorf("found %d fields: the test no longer reads them", seen)
	}
}
