package addons

import (
	"encoding/json"
	"testing"
)

func TestEntryAPIRangeAndCompatibility(t *testing.T) {
	cases := []struct {
		name       string
		entry      Entry
		min, max   int
		compatible map[int]bool
	}{
		{"old entry without api", Entry{}, 1, 1, map[int]bool{1: true, 2: false}},
		{"plain entry", Entry{API: 2}, 2, 2, map[int]bool{1: false, 2: true, 3: false}},
		{"ranged entry", Entry{API: 3, APIMin: 2, APIMax: 3}, 2, 3, map[int]bool{1: false, 2: true, 3: true, 4: false}},
		{"ranged entry written for 2", Entry{API: 2, APIMin: 1, APIMax: 3}, 1, 3, map[int]bool{1: true, 2: true, 3: true, 4: false}},
	}
	for _, c := range cases {
		min, max := c.entry.APIRange()
		if min != c.min || max != c.max {
			t.Errorf("%s: APIRange = %d..%d, want %d..%d", c.name, min, max, c.min, c.max)
		}
		for host, want := range c.compatible {
			if got := c.entry.APICompatible(host); got != want {
				t.Errorf("%s: APICompatible(%d) = %v, want %v", c.name, host, got, want)
			}
		}
	}

	// The index keeps the range across JSON.
	var e Entry
	if err := json.Unmarshal([]byte(`{"id":"ranged","api":3,"apiMin":2,"apiMax":3}`), &e); err != nil {
		t.Fatal(err)
	}
	if e.API != 3 || e.APIMin != 2 || e.APIMax != 3 {
		t.Errorf("decoded entry = %+v", e)
	}
	if !e.APICompatible(PluginAPI) {
		t.Error("a plugin for API 2 to 3 is not compatible with Mixyun's API")
	}
	// An entry's decision matches the manifest's.
	manifest := Plugin{API: 3, APIMin: 2, APIMax: 3}
	if got, want := e.APICompatible(2), manifest.APICompatible(2) == nil; got != want {
		t.Errorf("entry and manifest disagree at API 2: %v and %v", got, want)
	}
	if got, want := e.APICompatible(4), manifest.APICompatible(4) == nil; got != want {
		t.Errorf("entry and manifest disagree at API 4: %v and %v", got, want)
	}
}

func TestEntryValidateAPI(t *testing.T) {
	base := Entry{ID: "x", Name: "X", Version: "1.0.0", Author: "A", Path: "plugins/x",
		Files: []string{"plugin.json"}, API: 2}
	if err := base.validate(KindPlugin); err != nil {
		t.Fatalf("base entry invalid: %v", err)
	}
	ranged := base
	ranged.API, ranged.APIMin, ranged.APIMax = 3, 2, 3
	if err := ranged.validate(KindPlugin); err != nil {
		t.Errorf("ranged entry invalid: %v", err)
	}
	for name, mutate := range map[string]func(*Entry){
		"min above max":     func(e *Entry) { e.APIMin, e.APIMax = 3, 2 },
		"api outside":       func(e *Entry) { e.APIMin, e.APIMax = 3, 4 },
		"range without api": func(e *Entry) { e.API, e.APIMin, e.APIMax = 0, 2, 3 },
		"negative min":      func(e *Entry) { e.APIMin = -1 },
	} {
		e := base
		mutate(&e)
		if err := e.validate(KindPlugin); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
