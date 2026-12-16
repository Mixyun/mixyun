package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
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

// TestLibraryCallsNeedPlaybackPermission checks that liking and disliking
// from a plugin without the playback permission throws before anything
// changes: the queue, the current track and the library stay as they were.
func TestLibraryCallsNeedPlaybackPermission(t *testing.T) {
	h := newTestHost(t)
	strobe := media.Track{ID: "yt:1", Source: media.SourceYouTube, Title: "Strobe",
		Artists: []media.Ref{{Name: "deadmau5"}}, DurationMs: 1000}
	teardrop := media.Track{ID: "yt:2", Source: media.SourceYouTube, Title: "Teardrop",
		Artists: []media.Ref{{Name: "Massive Attack"}}, DurationMs: 1000}
	h.p.PlayTracks([]media.Track{strobe, teardrop}, 0)
	h.wait("Strobe playing", func() bool {
		cur, ok := h.p.State().Current()
		return ok && cur.Track.ID == "yt:1" && h.p.State().Playing
	})
	h.install("noplay", manifest("noplay"), map[string]string{"index.js": `
const strobe = { id: "yt:1", source: "youtube", title: "Strobe", artists: [{ name: "deadmau5" }], durationMs: 1000, artwork: [] };
export default function activate(api) {
  api.commands.register({ id: "dislike", title: "Dislike", run: async () => {
    try { await api.library.setDisliked(strobe, true); api.ui.toast("dislike allowed"); }
    catch (e) { api.ui.toast("dislike refused: " + e.message); }
  } });
  api.commands.register({ id: "like", title: "Like", run: async () => {
    try { await api.library.setLiked(strobe, true); api.ui.toast("like allowed"); }
    catch (e) { api.ui.toast("like refused: " + e.message); }
  } });
}`})
	h.enable("noplay")
	h.wait("the commands", func() bool { return len(h.Commands()) == 2 })
	run := func(id string) {
		t.Helper()
		for _, c := range h.Commands() {
			if c.ID == "noplay."+id {
				c.Run()
				return
			}
		}
		t.Fatalf("no command %s", id)
	}
	run("dislike")
	h.wait("the dislike refusal", func() bool { return h.ui.said("dislike refused:") })
	run("like")
	h.wait("the like refusal", func() bool { return h.ui.said("like refused:") })
	h.ui.mu.Lock()
	report := strings.Join(h.ui.toasts, "|")
	h.ui.mu.Unlock()
	for _, want := range []string{
		`dislike refused: this plugin did not declare the "playback" permission`,
		`like refused: this plugin did not declare the "playback" permission`,
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report %q lacks %q", report, want)
		}
	}
	if strings.Contains(report, "allowed") {
		t.Errorf("a library call ran without playback: %q", report)
	}
	state := h.p.State()
	cur, ok := state.Current()
	if !ok || state.Index != 0 || cur.Track.ID != "yt:1" || !state.Playing {
		t.Errorf("the player moved on: index %d current %q playing %v", state.Index, cur.Track.ID, state.Playing)
	}
	if len(state.Queue) != 2 || state.Queue[0].Skip != "" {
		t.Errorf("the queue changed: %+v", state.Queue)
	}
	if h.a.IsDisliked("yt:1") || h.a.IsLiked("yt:1") {
		t.Errorf("the library changed: liked %v disliked %v", h.a.IsLiked("yt:1"), h.a.IsDisliked("yt:1"))
	}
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
