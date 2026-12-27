package settings

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Native provider keys shared by plugin manifests and media IDs.
const (
	SourceSpotify      = media.SpotifySetting
	SourceYouTubeMusic = media.YouTubeMusicSetting
	// SourceYouTube is YouTube's own videos, which YouTube Music doesn't
	// list.
	SourceYouTube   = "youtube"
	SourceFiles     = media.FilesSetting
	SourceNAS       = media.NASSetting
	SourceJellyfin  = media.JellyfinSetting
	SourceNavidrome = media.NavidromeSetting
	SourcePodcasts  = "podcasts"
)

// settingsSchema is the version of the settings file this version writes,
// in Customize.Schema. An older file is brought up to it by clean while
// keeping its source choices, and a later schema keeps its own schema and
// choices.
const settingsSchema = 3

// kuwoSetting is a legacy source key kept in SourcesOff from an earlier
// experiment. It is not in MusicSources, so it counts for none of the
// visible source switches, but its saved choice is kept.
const kuwoSetting = "kuwo"

// MusicSources lists the native provider keys.
var MusicSources = []string{SourceSpotify, SourceYouTubeMusic, SourceYouTube, SourceFiles, SourceNAS, SourcePodcasts, SourceJellyfin, SourceNavidrome}

// SidebarPages are the sidebar's pages the user may hide, by their ids;
// Home, Search, Library and Settings always show.
var SidebarPages = []string{"explore", "stats", "marketplace"}

// Customize is what the user chose the window shows: the music sources,
// Home's pivot and the sidebar's pages.
type Customize struct {
	// Schema is the version of the settings file, so a source added after
	// the file was written starts off. 0 means a file from before the
	// schema. A file of a later version keeps its schema.
	Schema int `json:"schema"`
	// SourcesOff is retained for older settings files. At runtime the plugin
	// inventory supplies this snapshot, independently of saved preferences.
	SourcesOff []string `json:"sourcesOff"`
	// HomePivot is the pivot Home shows, as the user chose it last: ""
	// for Everything, or the source it keeps, as "local" or "spotify".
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

// TrackOn also handles video and music plugins sharing yt: recording IDs.
func (c Customize) TrackOn(t media.Track) bool {
	if t.IsEpisode() && !c.SourceOn(SourcePodcasts) {
		return false
	}
	src := t.RecordingSource()
	if t.IsEpisode() {
		return c.MediaOn(src)
	}
	return c.MediaOn(src) || src == media.SourceYouTube && t.Video && c.SourceOn(SourceYouTube)
}

func defaultCustomize() Customize {
	return Customize{Schema: settingsSchema, SourcesOff: []string{}, SidebarHidden: []string{}}
}

func (c Customize) clean() Customize {
	if c.Schema < settingsSchema {
		c.Schema = settingsSchema
	}
	c.SourcesOff = known(c.SourcesOff, append(slices.Clone(MusicSources), kuwoSetting))
	c.SidebarHidden = known(c.SidebarHidden, SidebarPages)
	switch c.HomePivot {
	case "", "local", "spotify", "youtube":
	default:
		if _, _, ok := media.ParsePluginSource(media.Source(c.HomePivot)); !ok {
			c.HomePivot = ""
		}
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
