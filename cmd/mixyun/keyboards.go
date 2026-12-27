package main

// The keyboard each text field brings on a phone or a tablet (#903): the
// kind of text it takes says the keyboard, its Return key, its capitals
// and whether the system corrects what the user types. Computers' text
// fields take no keyboard of the system, and keep them as they were.

import "github.com/egoist/mygo/ui"

// fieldKind is the kind of text a field takes.
type fieldKind int

const (
	// fieldFind is a search: the Search key, nothing corrected.
	fieldFind fieldKind = iota
	// fieldCode is a key, a token, an ID or a path: as typed, nothing
	// corrected, no capitals added.
	fieldCode
	// fieldDigits is a code or an ID of digits, as a pairing code's.
	fieldDigits
	// fieldURL is an address: the keyboard of addresses, nothing corrected,
	// no capitals added.
	fieldURL
	// fieldName is a name the user gives, as a playlist's: a capital to
	// start.
	fieldName
)

// keyboard gives the text field in the keyboard of kind, and returns it.
// It keeps the concrete input or area type so callers can still set its
// own options (Password, MaxLength) before .Key turns it into an Element.
func keyboard[T *ui.TextInputElement | *ui.TextAreaElement](in T, kind fieldKind) T {
	switch field := any(in).(type) {
	case *ui.TextInputElement:
		switch kind {
		case fieldFind:
			field.ReturnKey(ui.ReturnSearch).Autocorrect(false)
		case fieldCode:
			field.Capitalize(ui.CapitalizeNone).Autocorrect(false)
		case fieldDigits:
			field.Keyboard(ui.KeyboardNumber)
		case fieldURL:
			field.Keyboard(ui.KeyboardURL).Capitalize(ui.CapitalizeNone).Autocorrect(false)
		case fieldName:
			field.Capitalize(ui.CapitalizeSentences)
		}
	case *ui.TextAreaElement:
		switch kind {
		case fieldFind:
			field.ReturnKey(ui.ReturnSearch).Autocorrect(false)
		case fieldCode:
			field.Capitalize(ui.CapitalizeNone).Autocorrect(false)
		case fieldDigits:
			field.Keyboard(ui.KeyboardNumber)
		case fieldURL:
			field.Keyboard(ui.KeyboardURL).Capitalize(ui.CapitalizeNone).Autocorrect(false)
		case fieldName:
			field.Capitalize(ui.CapitalizeSentences)
		}
	}
	return in
}

// settingKeyboards are the keyboards of the settings' text fields
// (settingInput), by their keys. The size of the cache, which takes its
// unit, keeps the default one.
var settingKeyboards = map[string]fieldKind{
	"client-id":        fieldCode,
	"discord-app":      fieldDigits,
	"color-file":       fieldCode,
	"overlay-port":     fieldDigits,
	"part-server":      fieldURL,
	"ytdlp-path":       fieldCode,
	"lyrics-llm-url":   fieldURL,
	"lyrics-llm-model": fieldCode,
	"lyrics-llm-key":   fieldCode,
}
