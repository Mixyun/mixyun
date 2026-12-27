// Package addons manages themes and plugins: those MixMusic ships with,
// those the user installs from the community registry, and those they put
// in the add-ons folder themselves.
//
// A theme is a folder with a theme.json manifest, which sets the colors,
// fonts and corners of the interface. A plugin is a folder with a
// plugin.json manifest and an ES module, whose default export MixMusic
// calls with its plugin API.
package addons

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// Kind is a kind of add-on.
type Kind string

const (
	KindTheme  Kind = "theme"
	KindPlugin Kind = "plugin"
)

// ColorKeys are the colors a theme sets. Every theme sets them all, so
// that any theme works with any version of the interface.
var ColorKeys = []string{
	"bg", "surface", "surface-2", "surface-3", "border",
	"text", "text-muted", "accent", "accent-text",
	"danger", "success", "youtube", "spotify",
	"tile-1", "tile-2", "tile-3", "tile-4", "tile-text",
}

// OptionType is the kind of control a theme option shows.
type OptionType string

const (
	OptionToggle OptionType = "toggle"
	OptionSelect OptionType = "select"
	OptionColor  OptionType = "color"
	OptionRange  OptionType = "range"
)

// Choice is a value of a select option.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Option is a setting a theme offers, which the effects of the themes
// MixMusic ships with follow.
type Option struct {
	ID      string     `json:"id"`
	Label   string     `json:"label"`
	Type    OptionType `json:"type"`
	Default string     `json:"default"`
	Choices []Choice   `json:"choices,omitempty"`
	Min     float64    `json:"min,omitempty"`
	Max     float64    `json:"max,omitempty"`
	Step    float64    `json:"step,omitempty"`
	// Unit follows range values where the settings show them, as "px".
	Unit string `json:"unit,omitempty"`
}

// Fonts are the font families of a theme, as CSS font-family lists, of
// which the interface uses the first the computer has.
type Fonts struct {
	Body    string `json:"body,omitempty"`
	Display string `json:"display,omitempty"`
}

// Theme is the manifest of a theme, theme.json.
type Theme struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Author      string `json:"author"`
	Description string `json:"description,omitempty"`
	// Scheme is "dark" or "light": what the controls follow.
	Scheme string            `json:"scheme"`
	Colors map[string]string `json:"colors"`
	Fonts  Fonts             `json:"fonts"`
	// Radius is the corner radius of cards and buttons, as "12px".
	Radius  string   `json:"radius,omitempty"`
	Preview string   `json:"preview,omitempty"`
	Options []Option `json:"options"`
	// Files lists the files of the theme, for the registry to install.
	Files []string `json:"files,omitempty"`

	// Set by the app, not the manifest.
	Builtin bool `json:"builtin"`
}

// Plugin is the manifest of a plugin, plugin.json.
type Plugin struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Author      string `json:"author"`
	Description string `json:"description,omitempty"`
	// Main is the plugin's ES module, a file of its folder.
	Main string `json:"main"`
	// Source is the music source the plugin provides, such as "netease".
	// It is empty for plugins that are not music sources.
	Source string `json:"source,omitempty"`
	// Icon is an optional image relative to the plugin directory.
	Icon string `json:"icon,omitempty"`
	// Permissions tell users what the plugin does that they should know
	// of, such as "network" or "notifications".
	Permissions []string `json:"permissions,omitempty"`
	Files       []string `json:"files,omitempty"`
	// API is the version of the plugin API the plugin was written for:
	// 2, that of MixMusic's own interface, or 1, the web interface's,
	// which MixMusic no longer runs.
	API int `json:"api,omitempty"`
	// APIMin and APIMax bound the plugin API versions the plugin can run
	// on, when they differ from API. Omitted, the plugin runs on API only.
	APIMin int `json:"apiMin,omitempty"`
	APIMax int `json:"apiMax,omitempty"`

	Builtin bool `json:"builtin"`
}

// PluginAPI is the version of the plugin API MixMusic runs.
const PluginAPI = 2

// APIRange returns the plugin API versions the plugin can run on. Without
// apiMin and apiMax, that is the version it was written for.
func (p Plugin) APIRange() (min, max int) {
	min, max = p.APIMin, p.APIMax
	if min == 0 {
		min = p.API
	}
	if max == 0 {
		max = p.API
	}
	return min, max
}

// APICompatible reports whether a host of plugin API version host can run
// the plugin, or why it can't.
func (p Plugin) APICompatible(host int) error {
	min, max := p.APIRange()
	if apiRangeCompatible(host, min, max) {
		return nil
	}
	if host < min {
		return fmt.Errorf("it needs plugin API %d, but Mixyun has %d", min, host)
	}
	return fmt.Errorf("it supports plugin API up to %d, but Mixyun has %d", max, host)
}

// apiRangeCompatible reports whether a host of plugin API version host can
// run a plugin that supports plugin API versions min to max. Manifests and
// registry entries share it, so the market offers what the app would run.
func apiRangeCompatible(host, min, max int) bool {
	return host >= min && host <= max
}

// HasPermission reports whether the plugin declares permission.
func (p Plugin) HasPermission(permission string) bool {
	return slices.Contains(p.Permissions, permission)
}

var (
	versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$`)
	colorRe   = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|(?:rgb|rgba|hsl|hsla|oklch|oklab)\([0-9a-zA-Z.,%/ +-]{1,60}\)|transparent)$`)
	lengthRe  = regexp.MustCompile(`^\d{1,3}(?:\.\d+)?(?:px|rem|em)$`)
	fontRe    = regexp.MustCompile(`^[A-Za-z0-9 ,"'_-]{1,200}$`)
	fileRe    = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*(?:/[A-Za-z0-9_-][A-Za-z0-9._-]*)*$`)
)

// permissions are the permissions plugins may declare.
var permissions = []string{"network", "notifications", "storage", "playback", "library.likes.write", "sources.provider"}

// ValidColor reports whether s is a colour a theme may set: #rgb, #rgba,
// #rrggbb, #rrggbbaa, rgb(), rgba(), hsl(), hsla(), oklch(), oklab() or
// transparent.
func ValidColor(s string) bool { return colorRe.MatchString(s) }

// ValidFile reports whether name may name a file of an add-on: a relative
// path inside its folder, without dot directories.
func ValidFile(name string) bool {
	return fileRe.MatchString(name) && path.Clean(name) == name && !strings.Contains(name, "..")
}

// ParseTheme reads and checks a theme manifest.
func ParseTheme(data []byte) (Theme, error) {
	var t Theme
	if err := json.Unmarshal(data, &t); err != nil {
		return t, fmt.Errorf("theme.json: %w", err)
	}
	return t, t.Validate()
}

// Validate checks a theme manifest.
func (t Theme) Validate() error {
	var errs []error
	errs = append(errs, validateCommon(t.ID, t.Name, t.Version, t.Author))
	if t.Scheme != "dark" && t.Scheme != "light" {
		errs = append(errs, errors.New(`scheme must be "dark" or "light"`))
	}
	for _, key := range ColorKeys {
		if !ValidColor(t.Colors[key]) {
			errs = append(errs, fmt.Errorf("colors.%s must be a color", key))
		}
	}
	for key := range t.Colors {
		if !slices.Contains(ColorKeys, key) {
			errs = append(errs, fmt.Errorf("colors.%s is not a color themes set", key))
		}
	}
	for name, f := range map[string]string{"body": t.Fonts.Body, "display": t.Fonts.Display} {
		if f != "" && !fontRe.MatchString(f) {
			errs = append(errs, fmt.Errorf("fonts.%s must be a font-family list", name))
		}
	}
	if t.Radius != "" && !lengthRe.MatchString(t.Radius) {
		errs = append(errs, errors.New(`radius must be a length, as "12px"`))
	}
	if t.Preview != "" && !ValidFile(t.Preview) {
		errs = append(errs, errors.New("preview must be a file of the theme"))
	}
	seen := map[string]bool{}
	for _, o := range t.Options {
		if err := o.validate(); err != nil {
			errs = append(errs, fmt.Errorf("option %q: %w", o.ID, err))
		}
		if seen[o.ID] {
			errs = append(errs, fmt.Errorf("option %q is defined twice", o.ID))
		}
		seen[o.ID] = true
	}
	errs = append(errs, validateFiles(t.Files, "theme.json", t.Preview))
	return errors.Join(errs...)
}

func (o Option) validate() error {
	if !settings.ValidID(o.ID) {
		return errors.New("id must be lowercase letters, digits and dashes")
	}
	if strings.TrimSpace(o.Label) == "" {
		return errors.New("label is required")
	}
	switch o.Type {
	case OptionToggle:
		if o.Default != "true" && o.Default != "false" {
			return errors.New(`a toggle's default is "true" or "false"`)
		}
	case OptionSelect:
		if len(o.Choices) == 0 || !slices.ContainsFunc(o.Choices, func(c Choice) bool { return c.Value == o.Default }) {
			return errors.New("a select needs choices, the default among them")
		}
		for _, c := range o.Choices {
			if !settings.ValidID(c.Value) {
				return fmt.Errorf("choice %q must be lowercase letters, digits and dashes", c.Value)
			}
		}
	case OptionColor:
		if !ValidColor(o.Default) {
			return errors.New("a color's default must be a color")
		}
	case OptionRange:
		if o.Max <= o.Min {
			return errors.New("a range needs max above min")
		}
		if o.Unit != "" && !slices.Contains([]string{"px", "rem", "em", "%", "deg", "s", "ms"}, o.Unit) {
			return fmt.Errorf("unit %q is not supported", o.Unit)
		}
	default:
		return fmt.Errorf("type %q is not toggle, select, color or range", o.Type)
	}
	return nil
}

// ParsePlugin reads and checks a plugin manifest.
func ParsePlugin(data []byte) (Plugin, error) {
	var p Plugin
	if err := json.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("plugin.json: %w", err)
	}
	return p, p.Validate()
}

// Validate checks a plugin manifest.
func (p Plugin) Validate() error {
	var errs []error
	errs = append(errs, validateCommon(p.ID, p.Name, p.Version, p.Author))
	if !ValidFile(p.Main) || !strings.HasSuffix(p.Main, ".js") {
		errs = append(errs, errors.New("main must be a .js file of the plugin"))
	}
	for _, perm := range p.Permissions {
		if !slices.Contains(permissions, perm) {
			errs = append(errs, fmt.Errorf("permission %q is unknown; known ones: %s", perm, strings.Join(permissions, ", ")))
		}
	}
	if slices.Contains(p.Permissions, "sources.provider") {
		if p.Source != p.ID {
			errs = append(errs, errors.New("provider source must match plugin ID"))
		}
		if slices.Contains(p.Permissions, "network") {
			errs = append(errs, errors.New("providers cannot request network access"))
		}
	}
	errs = append(errs, validateFiles(p.Files, "plugin.json", p.Main), validatePluginIcon(p.Icon, p.Files))
	if p.API < 0 {
		errs = append(errs, errors.New("api must be 0 or greater"))
	}
	if p.APIMin < 0 || p.APIMax < 0 {
		errs = append(errs, errors.New("apiMin and apiMax must be 0 or greater"))
	}
	min, max := p.APIRange()
	if p.APIMin != 0 || p.APIMax != 0 {
		if p.API == 0 {
			errs = append(errs, errors.New("api is required with apiMin or apiMax"))
		} else if min > max {
			errs = append(errs, errors.New("apiMin must not be above apiMax"))
		} else if p.API < min || p.API > max {
			errs = append(errs, errors.New("api must be between apiMin and apiMax"))
		}
	}
	return errors.Join(errs...)
}

func validateCommon(id, name, version, author string) error {
	var errs []error
	if !settings.ValidID(id) {
		errs = append(errs, errors.New("id must be lowercase letters, digits and dashes"))
	}
	if strings.TrimSpace(name) == "" || len(name) > 60 {
		errs = append(errs, errors.New("name is required, at most 60 characters"))
	}
	if !versionRe.MatchString(version) {
		errs = append(errs, errors.New(`version must be a semantic version, as "1.0.0"`))
	}
	if strings.TrimSpace(author) == "" {
		errs = append(errs, errors.New("author is required"))
	}
	return errors.Join(errs...)
}

// validateFiles checks the file list of a manifest, when it has one: valid
// names, among them the files the manifest refers to.
func validateFiles(files []string, required ...string) error {
	if len(files) == 0 {
		return nil
	}
	var errs []error
	for _, f := range files {
		if !ValidFile(f) {
			errs = append(errs, fmt.Errorf("files: %q is not a file of the add-on", f))
		}
	}
	for _, r := range required {
		if r != "" && !slices.Contains(files, r) {
			errs = append(errs, fmt.Errorf("files must list %s", r))
		}
	}
	return errors.Join(errs...)
}

func validatePluginIcon(name string, files []string) error {
	if name == "" {
		return nil
	}
	if !ValidFile(name) || !slices.Contains(files, name) {
		return errors.New("icon must be a relative path listed in files")
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp":
		return nil
	default:
		return errors.New("icon must be a PNG, JPEG or WebP image")
	}
}
