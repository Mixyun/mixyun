// Package mixyun embeds shared non-MyGo data assets (such as locale JSON
// catalogs) so binaries like mixyun-tui can read them without importing MyGo.
package mixyun

import "embed"

// LocalesFS contains the raw locale catalogs from locales/*.json.
//
//go:embed locales/en.json locales/zh-Hans.json
var LocalesFS embed.FS
