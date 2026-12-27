package addons

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const validTheme = `{
	"id": "test-theme", "name": "Test", "version": "1.0.0", "author": "Someone", "scheme": "dark",
	"colors": {"bg": "#000", "surface": "#111111", "surface-2": "#222", "surface-3": "#333", "border": "rgba(255, 255, 255, 0.1)",
		"text": "#fff", "text-muted": "#aaa", "accent": "hsl(260 90% 65%)", "accent-text": "#fff",
		"danger": "#f44", "success": "#4f4", "youtube": "#f00", "spotify": "#1db954",
		"tile-1": "#00bde3", "tile-2": "#e6007e", "tile-3": "#a4e600", "tile-4": "#ffb000", "tile-text": "#000"},
	"fonts": {"body": "Inter, system-ui, sans-serif"},
	"radius": "12px",
	"preview": "preview.png",
	"options": [
		{"id": "glass", "label": "Frosted panels", "type": "toggle", "default": "true"},
		{"id": "layout", "label": "Layout", "type": "select", "default": "wide", "choices": [{"value": "wide", "label": "Wide"}, {"value": "narrow", "label": "Narrow"}]},
		{"id": "blur", "label": "Blur", "type": "range", "default": "12", "min": 0, "max": 40, "unit": "px"}
	],
	"files": ["theme.json", "preview.png"]
}`

func TestParseThemeValid(t *testing.T) {
	th, err := ParseTheme([]byte(validTheme))
	if err != nil {
		t.Fatal(err)
	}
	if th.ID != "test-theme" || len(th.Options) != 3 {
		t.Errorf("theme = %+v", th)
	}
}

func TestParseThemeRejects(t *testing.T) {
	for name, edit := range map[string][2]string{
		"bad id":           {`"id": "test-theme"`, `"id": "../evil"`},
		"missing color":    {`"spotify": "#1db954"`, `"spotifyy": "#1db954"`},
		"css injection":    {`"bg": "#000"`, `"bg": "#000; } body { display: none"`},
		"bad font":         {`"Inter, system-ui, sans-serif"`, `"Inter; } * { color: red"`},
		"preview escape":   {`"preview": "preview.png"`, `"preview": "../../preview.png"`},
		"unlisted preview": {`"files": ["theme.json", "preview.png"]`, `"files": ["theme.json"]`},
		"bad option type":  {`"type": "toggle"`, `"type": "slider"`},
		"default not in":   {`"default": "wide"`, `"default": "huge"`},
		"bad version":      {`"version": "1.0.0"`, `"version": "v1"`},
		"bad scheme":       {`"scheme": "dark"`, `"scheme": "dim"`},
		"unknown unit":     {`"unit": "px"`, `"unit": "vw; x"`},
		"radius injection": {`"radius": "12px"`, `"radius": "12px; color: red"`},
	} {
		bad := strings.Replace(validTheme, edit[0], edit[1], 1)
		if bad == validTheme {
			t.Fatalf("%s: the edit does not apply", name)
		}
		if _, err := ParseTheme([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParsePlugin(t *testing.T) {
	good := `{"id": "sleep-timer", "name": "Sleep Timer", "version": "1.2.0", "author": "Someone", "main": "index.js",
		"permissions": ["playback"], "files": ["plugin.json", "index.js"]}`
	if _, err := ParsePlugin([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(good, `"main": "index.js"`, `"main": "../index.js"`, 1),
		strings.Replace(good, `"main": "index.js"`, `"main": "index.ts"`, 1),
		strings.Replace(good, `["playback"]`, `["root"]`, 1),
		strings.Replace(good, `"files": ["plugin.json", "index.js"]`, `"files": ["plugin.json"]`, 1),
	} {
		if _, err := ParsePlugin([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestParsePluginSource(t *testing.T) {
	raw := `{"id": "netease", "name": "NetEase", "version": "1.0.0", "author": "A", "main": "index.js", "api": 2, "source": "netease"}`
	p, err := ParsePlugin([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != "netease" {
		t.Errorf("source = %q, want netease", p.Source)
	}
	legacy, err := ParsePlugin([]byte(`{"id": "x", "name": "X", "version": "1.0.0", "author": "A", "main": "index.js", "api": 2}`))
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Source != "" {
		t.Errorf("legacy source = %q, want empty", legacy.Source)
	}
}

func TestPluginAPIRange(t *testing.T) {
	parse := func(api int, extra string) Plugin {
		t.Helper()
		raw := fmt.Sprintf(`{"id": "x", "name": "X", "version": "1.0.0", "author": "A", "main": "index.js", "api": %d%s}`, api, extra)
		p, err := ParsePlugin([]byte(raw))
		if err != nil {
			t.Fatalf("ParsePlugin(%d, %s): %v", api, extra, err)
		}
		return p
	}
	plain := parse(2, "")
	if min, max := plain.APIRange(); min != 2 || max != 2 {
		t.Errorf("plain range = %d..%d", min, max)
	}
	if err := plain.APICompatible(2); err != nil {
		t.Errorf("plain compatible with 2: %v", err)
	}
	if err := plain.APICompatible(3); err == nil || !strings.Contains(err.Error(), "up to 2") {
		t.Errorf("plain compatible with 3: %v", err)
	}
	if !parse(2, `, "permissions": ["network"]`).HasPermission("network") || plain.HasPermission("network") {
		t.Error("HasPermission is wrong")
	}
	ranged := parse(2, `, "apiMin": 1, "apiMax": 3`)
	if err := ranged.APICompatible(1); err != nil {
		t.Errorf("ranged compatible with 1: %v", err)
	}
	if err := ranged.APICompatible(4); err == nil {
		t.Error("ranged accepted api 4")
	}
	future := parse(3, `, "apiMin": 3, "apiMax": 4`)
	if err := future.APICompatible(2); err == nil || !strings.Contains(err.Error(), "needs plugin API 3") {
		t.Errorf("future compatible with 2: %v", err)
	}
	for name, extra := range map[string]string{
		"min above max": `, "apiMin": 3, "apiMax": 2`,
		"api outside":   `, "apiMin": 1, "apiMax": 1`,
		"negative min":  `, "apiMin": -1`,
		"range no api":  `, "apiMin": 2, "apiMax": 3`,
	} {
		if name == "range no api" {
			raw := `{"id": "x", "name": "X", "version": "1.0.0", "author": "A", "main": "index.js"` + extra + `}`
			if _, err := ParsePlugin([]byte(raw)); err == nil {
				t.Errorf("%s: accepted", name)
			}
			continue
		}
		raw := `{"id": "x", "name": "X", "version": "1.0.0", "author": "A", "main": "index.js", "api": 2` + extra + `}`
		if _, err := ParsePlugin([]byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRegistryEntrySource(t *testing.T) {
	var e Entry
	if err := json.Unmarshal([]byte(`{"id":"netease","name":"NetEase","version":"1.0.0","author":"A","source":"netease","path":"plugins/netease","files":["plugin.json","index.js"]}`), &e); err != nil {
		t.Fatal(err)
	}
	if e.Source != "netease" {
		t.Errorf("source = %q, want netease", e.Source)
	}
	var legacy Entry
	if err := json.Unmarshal([]byte(`{"id":"old","name":"Old","version":"1.0.0","author":"A","path":"plugins/old","files":["plugin.json","index.js"]}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.Source != "" {
		t.Errorf("legacy source = %q, want empty", legacy.Source)
	}
}

func TestCheckManifestAPICompatibility(t *testing.T) {
	manifest := func(api string) []byte {
		return []byte(`{"id": "x", "name": "X", "version": "1.0.0", "author": "A", "main": "index.js"` + api + `}`)
	}
	if err := checkManifest(KindPlugin, Entry{ID: "x"}, manifest(`, "api": 2`)); err != nil {
		t.Fatalf("current api refused: %v", err)
	}
	if err := checkManifest(KindPlugin, Entry{ID: "x"}, manifest(`, "api": 3, "apiMin": 3, "apiMax": 4`)); err == nil || !strings.Contains(err.Error(), "needs plugin API 3") {
		t.Errorf("future api = %v", err)
	}
	if err := checkManifest(KindPlugin, Entry{ID: "x"}, manifest(`, "api": 1`)); err == nil || !strings.Contains(err.Error(), "web interface") {
		t.Errorf("old api = %v", err)
	}
}

func TestValidFile(t *testing.T) {
	for name, want := range map[string]bool{
		"theme.css": true, "img/preview.png": true, "a-b_c.js": true,
		"": false, "../x": false, "/abs": false, "a//b": false, "./a": false, ".hidden": false, `a\b`: false, "a/../b": false,
	} {
		if got := ValidFile(name); got != want {
			t.Errorf("ValidFile(%q) = %v", name, got)
		}
	}
}

func TestValidColor(t *testing.T) {
	for s, want := range map[string]bool{
		"#000": true, "#00bde3": true, "#00BDE3cc": true, "rgba(255, 255, 255, 0.16)": true, "hsl(0 100% 50%)": true,
		"oklch(62.8% 0.2577 29.23)": true, "transparent": true,
		"": false, "00bde3": false, "red": false, "url(x)": false, "rgb(1, 2, 3); color: red": false, "#00bde3 ": false,
	} {
		if got := ValidColor(s); got != want {
			t.Errorf("ValidColor(%q) = %v", s, got)
		}
	}
}

func TestPluginIconPaths(t *testing.T) {
	files := []string{"icon.jpg", "images/icon.PNG", "icon.webp", "index.js"}
	for _, name := range []string{"", "icon.jpg", "images/icon.PNG", "icon.webp"} {
		if err := validatePluginIcon(name, files); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"missing.png", "index.js", "../icon.png", "https://example.com/icon.png"} {
		if validatePluginIcon(name, files) == nil {
			t.Errorf("accepted %q", name)
		}
	}
}
