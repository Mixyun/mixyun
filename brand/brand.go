// Package brand holds MixYun's app icon, tray icon and cloud-and-headphones mark.
// The app builds them in, so they stay out of resources/, whose every file
// `mygo build` ships beside the app (#303).
//
// discord/ holds the badges of the Discord status, which tools/discordbadges
// draws: Discord reads them from GitHub, and the app doesn't build them in.
package brand

import _ "embed"

// Mark is MixYun's cloud-and-headphones mark without its background tile.
//
//go:embed mark.svg
var Mark []byte

// Tray is the app's system tray icon.
//
//go:embed tray.png
var Tray []byte
