package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestPermissionsEnforced checks that APIs gated by a manifest permission
// throw when the plugin did not declare it.
func TestPermissionsEnforced(t *testing.T) {
	h := newTestHost(t)
	h.install("none", manifest("none"), map[string]string{"index.js": `
export default function activate(api) {
  api.commands.register({
    id: "probe",
    title: "Probe",
    run: async () => {
      const results = [];
      const probe = async (name, fn) => {
        try { await fn(); results.push(name + ":allowed"); }
        catch (e) { results.push(name + ":" + e.message); }
      };
      await probe("network", () => fetch("https://example.com/"));
      await probe("catalog", () => api.catalog.search("q"));
      await probe("lyrics", () => api.lyrics.registerProvider({ id: "x", name: "X", query: () => null }));
      await probe("playback", () => api.player.state());
      await probe("storage", () => api.storage.get("k"));
      await probe("notify", () => api.notify("t", "b"));
      api.ui.toast(results.join("|"));
    },
  });
}`})
	h.enable("none")
	h.wait("the command", func() bool { return len(h.Commands()) == 1 })
	h.Commands()[0].Run()
	h.wait("the probe", func() bool { return h.ui.said("network:") })
	h.ui.mu.Lock()
	defer h.ui.mu.Unlock()
	var report string
	for _, toast := range h.ui.toasts {
		if strings.Contains(toast, "network:") {
			report = toast
		}
	}
	for _, perm := range []string{"network", "playback", "storage", "notifications"} {
		want := `did not declare the "` + perm + `" permission`
		if !strings.Contains(report, want) {
			t.Errorf("report %q lacks %q", report, want)
		}
	}
	if strings.Contains(report, ":allowed") {
		t.Errorf("an API ran without its permission: %q", report)
	}
}

// TestDeclaredPermissionsAllowAPIs checks that declared permissions let
// the same APIs run.
func TestDeclaredPermissionsAllowAPIs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()
	h := newTestHost(t)
	js := fmt.Sprintf(`
export default function activate(api) {
  api.commands.register({
    id: "probe",
    title: "Probe",
    run: async () => {
      const state = api.player.state();
      await api.storage.set("k", "v");
      const value = await api.storage.get("k");
      const res = await fetch(%q);
      api.ui.toast("ok " + (state.track === null) + " " + value + " " + res.status);
    },
  });
}`, srv.URL)
	h.install("allowed", manifest("allowed", "network", "playback", "storage"), map[string]string{"index.js": js})
	h.enable("allowed")
	h.wait("the command", func() bool { return len(h.Commands()) == 1 })
	h.Commands()[0].Run()
	h.wait("the probe", func() bool { return h.ui.said("ok true v 200") })
}

// TestAPICompatibilityAtLoad checks that a plugin whose declared API range
// excludes Mixyun's plugin API fails to start with a clear reason.
func TestAPICompatibilityAtLoad(t *testing.T) {
	h := newTestHost(t)
	future := `{"id": "future", "name": "Future", "version": "1.0.0", "author": "A", "main": "index.js",
		"api": 3, "apiMin": 3, "apiMax": 4}`
	h.install("future", future, map[string]string{"index.js": `export default () => {}`})
	h.install("ranged", `{"id": "ranged", "name": "Ranged", "version": "1.0.0", "author": "A", "main": "index.js",
		"api": 2, "apiMin": 2, "apiMax": 3}`, map[string]string{"index.js": `export default (api) => api.ui.toast("ranged started")`})
	h.enable("future", "ranged")
	h.wait("the failure", func() bool { return h.Failure("future") != "" })
	if got := h.Failure("future"); !strings.Contains(got, "needs plugin API 3") || !strings.Contains(got, "Mixyun has 2") {
		t.Errorf("failure = %q", got)
	}
	h.wait("the ranged plugin", func() bool { return h.ui.said("ranged started") })
}
