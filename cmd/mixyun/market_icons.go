package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// marketSourceIcons are the marks of the music sources whose plugins the
// marketplace can offer. Mixyun carries and draws them itself, so a plugin
// never supplies an icon or loads one from the network. A source not listed
// here keeps the default puzzle piece.
var marketSourceIcons = map[string]*ui.SVG{
	"netease": ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">` +
		`<rect x="6" y="6" width="52" height="52" rx="13" fill="#D33A31"/>` +
		`<path fill="#fff" d="M39 15v26.5a7.5 7.5 0 1 1-4-6.6V21.5l-8 1.8v19.2a7.5 7.5 0 1 1-4-6.6V19.3z"/>` +
		`</svg>`)),
	"qqmusic": ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">` +
		`<rect x="6" y="6" width="52" height="52" rx="13" fill="#31C27C"/>` +
		`<path fill="#FFD200" d="M39 15v26.5a7.5 7.5 0 1 1-4-6.6V21.5l-8 1.8v19.2a7.5 7.5 0 1 1-4-6.6V19.3z"/>` +
		`</svg>`)),
	"kugou": ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">` +
		`<rect x="6" y="6" width="52" height="52" rx="13" fill="#0CB6F4"/>` +
		`<path fill="#fff" d="M19 16h8v12.5L38 16h10L35 31l14 17H39L27 35.5V48h-8z"/>` +
		`</svg>`)),
	"bilibili": ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">` +
		`<rect x="6" y="6" width="52" height="52" rx="13" fill="#FB7299"/>` +
		`<path fill="none" stroke="#fff" stroke-width="4.5" stroke-linecap="round" stroke-linejoin="round" d="M22 18l6 6M42 18l-6 6"/>` +
		`<rect x="14" y="26" width="36" height="24" rx="7" fill="none" stroke="#fff" stroke-width="4.5"/>` +
		`<rect x="23" y="34" width="4" height="8" rx="2" fill="#fff"/>` +
		`<rect x="37" y="34" width="4" height="8" rx="2" fill="#fff"/>` +
		`</svg>`)),
}

// marketSourceIcon returns the built-in brand mark of a plugin's music
// source, or nil when it is empty or unknown.
func marketSourceIcon(source string) *ui.SVG {
	return marketSourceIcons[strings.ToLower(strings.TrimSpace(source))]
}
