package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/lyrics"
)

// A track's lyrics preference: the candidate the user picked for it, the
// source of its translation, how far its lyrics are moved and whether the
// user confirmed that another version of the recording is wanted. It is
// kept per track in the data folder, a file each in lyrics-picks/, named
// by a hash of the track's ID. The files carry a schema version; a file
// written before there was one (with "source" instead of "sourceKey")
// reads as version 1, and unknown fields of a later version are kept by
// decoding only the ones this version knows.

const (
	// lyricsPicksKept bounds how many tracks' preferences are kept.
	lyricsPicksKept = 10_000
	// lyricsPickVersion is the schema version of a preference file.
	lyricsPickVersion = 1
)

// The translation sources a preference may name. "" and "auto" keep the
// existing order (a source's own translation, then the language model or
// Unison).
const (
	TranslationAuto    = "auto"
	TranslationQQ      = "qq"
	TranslationNetEase = "netease"
	TranslationUnison  = "unison"
	TranslationLLM     = "llm"
)

var translationSources = []string{TranslationAuto, TranslationQQ, TranslationNetEase, TranslationUnison, TranslationLLM}

// LyricsPreference is what the user chose for one track's lyrics.
type LyricsPreference struct {
	// Version is the schema version of the stored preference.
	Version int `json:"version"`
	// Track is the ID of the track the preference belongs to.
	Track string `json:"track"`
	// SourceKey is the key of the picked lyrics source, as settings names
	// sources: a built-in key, a plugin's key, "netease", "qqmusic",
	// "lrc", "local" or "nas". "" keeps the automatic choice.
	SourceKey string `json:"sourceKey,omitempty"`
	// SourceName is the display name of the picked source (or the file
	// name of local lyrics), used when SourceKey is empty or when copies
	// of a local file share one key.
	SourceName string `json:"sourceName,omitempty"`
	// TranslationSource is the source translation comes from: "" or "auto"
	// for the existing order, else "qq", "netease", "unison" or "llm".
	TranslationSource string `json:"translationSource,omitempty"`
	// OffsetMs moves the lyrics earlier above 0, in milliseconds.
	OffsetMs int `json:"offsetMs,omitempty"`
	// VersionConfirmed allows a candidate that names another version of
	// the song (live, remix, instrumental) to be used.
	VersionConfirmed bool `json:"versionConfirmed,omitempty"`
	// RecordingVersion is the recording version the user confirmed, when
	// they named one: "studio", "live", "remix", "instrumental" and so on.
	RecordingVersion string `json:"recordingVersion,omitempty"`
	// RecordingID names the recording on the picked source (as "ne:123" or
	// "qq:MID"), when the source matched one; "" when not known.
	RecordingID string `json:"recordingId,omitempty"`
	// UpdatedAt is when the preference was last written, in Unix seconds.
	UpdatedAt int64 `json:"updatedAt,omitempty"`
}

// Empty reports whether p chooses nothing: automatic lyrics, automatic
// translation, no timing and no version confirmation.
func (p LyricsPreference) Empty() bool {
	return p.SourceKey == "" && p.SourceName == "" && (p.TranslationSource == "" || p.TranslationSource == TranslationAuto) &&
		p.OffsetMs == 0 && !p.VersionConfirmed && p.RecordingVersion == "" && p.RecordingID == ""
}

// cleanPreference normalizes p for trackID.
func cleanPreference(p LyricsPreference, trackID string) LyricsPreference {
	p.Version = lyricsPickVersion
	p.Track = trackID
	p.SourceKey = strings.TrimSpace(p.SourceKey)
	if len(p.SourceKey) > 128 {
		p.SourceKey = ""
	}
	p.SourceName = strings.TrimSpace(p.SourceName)
	if len(p.SourceName) > 512 {
		p.SourceName = ""
	}
	p.TranslationSource = strings.ToLower(strings.TrimSpace(p.TranslationSource))
	if !slices.Contains(translationSources, p.TranslationSource) {
		p.TranslationSource = ""
	}
	p.OffsetMs = settings.CleanLyricsOffset(p.OffsetMs)
	p.RecordingVersion = strings.ToLower(strings.TrimSpace(p.RecordingVersion))
	if len(p.RecordingVersion) > 32 {
		p.RecordingVersion = ""
	}
	p.RecordingID = strings.TrimSpace(p.RecordingID)
	if len(p.RecordingID) > 128 {
		p.RecordingID = ""
	}
	return p
}

// rawPreference reads both the current schema and the version-0 file that
// used "source" for the display name and had no version.
type rawPreference struct {
	Version           int    `json:"version"`
	Track             string `json:"track"`
	SourceKey         string `json:"sourceKey,omitempty"`
	SourceName        string `json:"sourceName,omitempty"`
	Source            string `json:"source,omitempty"`
	TranslationSource string `json:"translationSource,omitempty"`
	OffsetMs          int    `json:"offsetMs,omitempty"`
	VersionConfirmed  bool   `json:"versionConfirmed,omitempty"`
	RecordingVersion  string `json:"recordingVersion,omitempty"`
	RecordingID       string `json:"recordingId,omitempty"`
	UpdatedAt         int64  `json:"updatedAt,omitempty"`
}

// decodePreference reads a stored preference, migrating a version-0 file
// (whose "source" was the display name of the lyrics source) to version 1.
func decodePreference(data []byte, trackID string) (LyricsPreference, error) {
	var raw rawPreference
	if err := json.Unmarshal(data, &raw); err != nil {
		return LyricsPreference{}, err
	}
	if raw.Track != "" && raw.Track != trackID {
		return LyricsPreference{}, errors.New("preference is another track's")
	}
	p := LyricsPreference{
		Version:           raw.Version,
		Track:             raw.Track,
		SourceKey:         raw.SourceKey,
		SourceName:        raw.SourceName,
		TranslationSource: raw.TranslationSource,
		OffsetMs:          raw.OffsetMs,
		VersionConfirmed:  raw.VersionConfirmed,
		RecordingVersion:  raw.RecordingVersion,
		RecordingID:       raw.RecordingID,
		UpdatedAt:         raw.UpdatedAt,
	}
	if raw.Version <= 0 {
		if raw.Source != "" {
			p.SourceName = raw.Source
			p.SourceKey = sourceKeyByName(raw.Source)
		}
		p.Version = lyricsPickVersion
	}
	return cleanPreference(p, trackID), nil
}

// sourceKeyByName maps a display name of a lyrics source to its settings
// key, for migrating a version-0 preference. Local file names have no
// key and stay "".
func sourceKeyByName(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case strings.ToLower("Better Lyrics"):
		return settings.LyricsBetterLyrics
	case strings.ToLower("Unison"):
		return settings.LyricsUnison
	case strings.ToLower("LRCLIB"):
		return settings.LyricsLRCLIB
	case strings.ToLower("YouTube Music"):
		return settings.LyricsYouTubeMusic
	case strings.ToLower("YouTube captions"):
		return settings.LyricsCaptions
	case strings.ToLower(lyricssources.NetEaseSource):
		return settings.SourceNetEase
	case strings.ToLower(lyricssources.QQMusicSource):
		return settings.SourceQQMusic
	}
	return ""
}

// lyricsPicks keeps tracks' preferences in a folder, a file each, named
// by a hash of the track's ID. Its methods are safe for concurrent use; a
// nil one keeps none.
type lyricsPicks struct {
	dir  string
	keep int
	now  func() time.Time

	mu    sync.Mutex
	known map[string]LyricsPreference
}

func newLyricsPicks(dir string) *lyricsPicks {
	return &lyricsPicks{dir: dir, keep: lyricsPicksKept, now: time.Now, known: map[string]LyricsPreference{}}
}

func (p *lyricsPicks) path(trackID string) string {
	h := sha256.Sum256([]byte(trackID))
	return filepath.Join(p.dir, hex.EncodeToString(h[:16])+".json")
}

// get returns the preference of trackID: the zero one for none.
func (p *lyricsPicks) get(trackID string) LyricsPreference {
	if p == nil {
		return LyricsPreference{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if pref, ok := p.known[trackID]; ok {
		return pref
	}
	pref := p.read(trackID)
	if len(p.known) >= 4096 {
		clear(p.known)
	}
	p.known[trackID] = pref
	return pref
}

// read reads the preference of trackID from its file. Its caller holds
// p.mu.
func (p *lyricsPicks) read(trackID string) LyricsPreference {
	path := p.path(trackID)
	data, err := os.ReadFile(path)
	if err != nil {
		return LyricsPreference{}
	}
	pref, err := decodePreference(data, trackID)
	if err != nil {
		return LyricsPreference{}
	}
	now := p.now()
	os.Chtimes(path, now, now)
	return pref
}

// set writes pref for trackID, or removes the file when pref chooses
// nothing.
func (p *lyricsPicks) set(trackID string, pref LyricsPreference) error {
	if p == nil {
		return nil
	}
	pref = cleanPreference(pref, trackID)
	pref.UpdatedAt = p.now().Unix()
	p.mu.Lock()
	defer p.mu.Unlock()
	if pref.Empty() {
		return p.clearLocked(trackID)
	}
	data, err := json.Marshal(pref)
	if err != nil {
		return err
	}
	if err := store.WriteFile(p.path(trackID), data); err != nil {
		return err
	}
	if len(p.known) >= 4096 {
		clear(p.known)
	}
	p.known[trackID] = pref
	p.pruneLocked()
	return nil
}

// clear removes the preference of trackID.
func (p *lyricsPicks) clear(trackID string) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.clearLocked(trackID)
}

func (p *lyricsPicks) clearLocked(trackID string) error {
	err := os.Remove(p.path(trackID))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	delete(p.known, trackID)
	return nil
}

// pruneLocked lets the least recently used preferences go past those
// kept. Its caller holds p.mu.
func (p *lyricsPicks) pruneLocked() {
	entries, err := os.ReadDir(p.dir)
	if err != nil || len(entries) <= p.keep {
		return
	}
	type file struct {
		name string
		used time.Time
	}
	var files []file
	for _, e := range entries {
		if info, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".json") {
			files = append(files, file{e.Name(), info.ModTime()})
		}
	}
	slices.SortFunc(files, func(a, b file) int { return a.used.Compare(b.used) })
	for _, f := range files[:max(len(files)-p.keep, 0)] {
		os.Remove(filepath.Join(p.dir, f.name))
	}
	clear(p.known)
}

// LyricsPreference returns the saved preference of track's lyrics: the
// source picked, translation source, timing and version confirmation. Its
// zero value means automatic.
func (c *Catalog) LyricsPreference(track media.Track) LyricsPreference {
	return c.a.lyricsPicks.get(track.ID)
}

// SetLyricsPreference saves pref for track's lyrics. Empty fields keep the
// automatic choice. It clears the lyrics memo so the next lookup uses the
// new choice at once.
func (c *Catalog) SetLyricsPreference(track media.Track, pref LyricsPreference) error {
	err := c.a.lyricsPicks.set(track.ID, pref)
	if err == nil && c.a.lyricsMemo != nil {
		c.a.lyricsMemo.clear()
	}
	return err
}

// ClearLyricsPreference removes track's saved preference, returning it to
// the automatic choice.
func (c *Catalog) ClearLyricsPreference(track media.Track) error {
	err := c.a.lyricsPicks.clear(track.ID)
	if err == nil && c.a.lyricsMemo != nil {
		c.a.lyricsMemo.clear()
	}
	return err
}

// matchesLyrics reports whether the lyrics ly are those the preference p
// picked, so that its timing and confirmation apply to them.
func (p LyricsPreference) matchesLyrics(ly lyrics.Lyrics) bool {
	if p.SourceName != "" && p.SourceName == ly.Source {
		return true
	}
	if p.SourceKey == "" {
		return false
	}
	if key := lyricsSourceKey(ly); key != "" {
		return p.SourceKey == key
	}
	return false
}

// lyricsSourceKey returns the settings source key of lyrics ly, or "" for
// local files and plugins whose display name doesn't name a built-in.
func lyricsSourceKey(ly lyrics.Lyrics) string {
	switch ly.Source {
	case "Better Lyrics":
		return settings.LyricsBetterLyrics
	case "Unison":
		return settings.LyricsUnison
	case "LRCLIB":
		return settings.LyricsLRCLIB
	case "YouTube Music":
		return settings.LyricsYouTubeMusic
	case "YouTube captions":
		return settings.LyricsCaptions
	case lyricssources.NetEaseSource:
		return settings.SourceNetEase
	case lyricssources.QQMusicSource:
		return settings.SourceQQMusic
	}
	return ""
}
