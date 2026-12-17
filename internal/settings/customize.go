package settings

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// The music sources the user may turn off, by their keys in SourcesOff.
const (
	SourceBilibili     = media.BilibiliSetting
	SourceQQMusic      = media.QQMusicSetting
	SourceKugou        = media.KugouSetting
	SourceNetEase      = media.NetEaseSetting
	SourceSpotify      = media.SpotifySetting
	SourceYouTubeMusic = media.YouTubeMusicSetting
	// SourceYouTube is YouTube's own videos, which YouTube Music doesn't
	// list.
	SourceYouTube  = "youtube"
	SourceFiles    = media.FilesSetting
	SourceNAS      = media.NASSetting
	SourceJellyfin = media.JellyfinSetting
	SourcePodcasts = "podcasts"
)

// settingsSchema is the version of the settings file this version writes,
// in Customize.Schema. Schema 1 was the earlier Kugou-only experiment,
// which already records Kugou's choice. Schema 2 is the Kuwo experiment's
// schema, which records Kuwo's choice but knows nothing of Kugou. A file
// without a schema, or a schema-2 file, keeps its source choices and starts
// Kugou off; schema 1 keeps its Kugou choice, and a later schema keeps its
// own schema and choices.
const settingsSchema = 3

// kuwoSetting is the Kuwo experiment's source key. This branch does not
// register Kuwo yet, but keeps its saved choice in a schema-2 file so the
// two experiments can meet without losing it.
const kuwoSetting = "kuwo"

// MusicSources are the sources the user may turn off, in the order
// The marketplace's Sources area and Settings › Plugins list them.
var MusicSources = []string{SourceNetEase, SourceSpotify, SourceYouTubeMusic, SourceYouTube, SourceFiles, SourceNAS, SourcePodcasts, SourceBilibili, SourceQQMusic, SourceJellyfin, SourceKugou}

// SidebarPages are the sidebar's pages the user may hide, by their ids;
// Home, Search, Library and Settings always show.
var SidebarPages = []string{"explore", "roam", "stats", "marketplace"}

// Customize is what the user chose the window shows: the music sources,
// Home's pivot and the sidebar's pages.
type Customize struct {
	// Schema is the version of the settings file, so a source added after
	// the file was written starts off. 0 means a file from before the
	// schema. A file of a later version keeps its schema.
	Schema int `json:"schema"`
	// SourcesOff are the music sources the user turned off, of
	// MusicSources: they leave Home, Search, the library and Accounts,
	// though their accounts stay signed in and matching still uses them.
	// One source at least stays on.
	SourcesOff []string `json:"sourcesOff"`
	// HomePivot is the pivot Home shows, as the user chose it last: ""
	// for Everything, or the source it keeps, as "local" or "netease".
	HomePivot string `json:"homePivot"`
	// SidebarHidden are the pages of SidebarPages the user took off the
	// sidebar.
	SidebarHidden []string `json:"sidebarHidden"`
}

// MediaOn keeps media IDs separate from the keys for YouTube videos and podcasts.
func (c Customize) MediaOn(source media.Source) bool {
	key := source.Info().Setting
	return key == "" || c.SourceOn(key)
}

// SourceOn tells whether the music source of key, of MusicSources, is on.
func (c Customize) SourceOn(key string) bool { return !slices.Contains(c.SourcesOff, key) }

// SourcesOffCount returns how many of this version's MusicSources are
// turned off, ignoring keys kept for another experiment (such as Kuwo's).
func (c Customize) SourcesOffCount() int {
	off := 0
	for _, k := range c.SourcesOff {
		if slices.Contains(MusicSources, k) {
			off++
		}
	}
	return off
}

// defaultCustomize is the window of a new install: every source on, and
// every page in the sidebar, except Kugou, which stays experimental until
// the user turns it on.
func defaultCustomize() Customize {
	return Customize{Schema: settingsSchema, SourcesOff: []string{SourceKugou}, SidebarHidden: []string{}}
}

// clean is c with the sources and the pages it names known, each once,
// and the first source on when it turned every one off.
func (c Customize) clean() Customize {
	if c.Schema < settingsSchema {
		// Schema 1 already records Kugou's choice. Files from before any
		// schema, and Kuwo's schema-2 files, predate Kugou: keep their
		// choices and start Kugou off. A file of a later version keeps
		// its schema and its choices.
		if c.Schema != 1 && !slices.Contains(c.SourcesOff, SourceKugou) {
			c.SourcesOff = append(c.SourcesOff, SourceKugou)
		}
		c.Schema = settingsSchema
	}
	c.SourcesOff = known(c.SourcesOff, append(slices.Clone(MusicSources), kuwoSetting))
	if c.SourcesOffCount() == len(MusicSources) {
		c.SourcesOff = slices.DeleteFunc(c.SourcesOff, func(k string) bool { return k == MusicSources[0] })
	}
	c.SidebarHidden = known(c.SidebarHidden, SidebarPages)
	switch c.HomePivot {
	case "", "local", "spotify", "netease", "youtube":
	default:
		c.HomePivot = ""
	}
	return c
}

// known are the keys of keys that of names, each once, in a list of its
// own.
func known(keys, of []string) []string {
	out := []string{}
	for _, k := range keys {
		if slices.Contains(of, k) && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}
