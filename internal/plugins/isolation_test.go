package plugins

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestStoppedInstanceCannotFailReplacement(t *testing.T) {
	h := newTestHost(t)
	h.install("replace", manifest("replace"), map[string]string{"index.js": `export default () => {};`})
	start := func() { h.SyncAndWait([]string{"replace"}, h.a.Services().Addons.List().Plugins) }
	start()
	h.mu.Lock()
	old := h.running["replace"]
	h.mu.Unlock()
	h.enable()
	start()
	h.fail(old, errors.New("late rejection"))
	if !h.Running("replace") || h.Failure("replace") != "" || h.ui.said("late rejection") {
		t.Fatal("old failure was applied to the replacement")
	}
}

func TestDisableDiscardsBacklogAndLateRegistration(t *testing.T) {
	h := newTestHost(t)
	h.install("late", manifest("late", "playback", "network"), map[string]string{"index.js": `
export default api => {
 api.commands.register({id:"old",title:"Old",run:()=>api.ui.toast("ran stale command")});
 return () => {
   api.commands.register({id:"late",title:"Late",run:()=>{}});
   try {
     api.sources.register({id:"late",name:"Late",hosts:["example.org"],search:()=>[],resolve:()=>({})});
     api.ui.toast("accepted stale source");
   } catch {}
   api.ui.toast("cleaned");
 };
};`})
	h.SyncAndWait([]string{"late"}, h.a.Services().Addons.List().Plugins)
	cmds := h.Commands()
	if len(cmds) != 1 {
		t.Fatal(h.Failure("late"))
	}
	pl := cmds[0].pl
	entered, release := make(chan struct{}), make(chan struct{})
	pl.loop.post(func() { close(entered); <-release })
	<-entered
	cmds[0].Run()
	h.enable()
	close(release)
	select {
	case <-pl.loop.done:
	case <-time.After(2 * time.Second):
		t.Fatal("stop stalled")
	}
	if !h.ui.said("cleaned") || h.ui.said("ran stale command") || h.ui.said("accepted stale source") || len(h.Commands()) != 0 {
		t.Fatal("stopped instance ran a queued command, registered a source or left a command behind")
	}
}

func TestSourceSpinIsIsolatedAndRetryable(t *testing.T) {
	h := newTestHost(t)
	h.turnLimit = 250 * time.Millisecond
	h.install("other", sourceManifest("other", "network", "playback"), map[string]string{"index.js": sourcePluginJS})
	h.install("spin", sourceManifest("spin", "network", "playback"), map[string]string{"index.js": strings.Replace(sourcePluginJS, "async search(query) {", `async search(query) {
 if (query === "hang") { api.ui.toast("entered"); for (;;) {} }`, 1)})
	start := func() { h.SyncAndWait([]string{"spin", "other"}, h.a.Services().Addons.List().Plugins) }
	start()
	h.mu.Lock()
	spin := h.running["spin"]
	h.mu.Unlock()
	if spin == nil {
		t.Fatal(h.Failure("spin"))
	}
	r := h.a.PluginSources()
	src := media.PluginSource("spin", "demo")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := r.SearchCatalog(ctx, src, "hang"); done <- err }()
	h.wait("search to start", func() bool { return h.ui.said("entered") })
	check := func(id string) {
		t.Helper()
		got, err := r.SearchCatalog(ctx, media.PluginSource(id, "demo"), "ok")
		if err != nil || len(got.Tracks) != 1 {
			t.Fatalf("%s search: %+v %v", id, got, err)
		}
	}
	check("other")
	if err := <-done; !errors.Is(err, errTurnTimeout) || ctx.Err() != nil {
		t.Fatalf("stuck search: %v; caller: %v", err, ctx.Err())
	}
	if msg := h.Failure("spin"); msg != errTurnTimeout.Error() {
		t.Fatalf("failure: %s", msg)
	}
	if h.Running("spin") || r.Has(src) || len(h.Commands()) != 1 {
		t.Fatal("stuck instance still registered")
	}
	select {
	case <-spin.loop.done:
	case <-ctx.Done():
		t.Fatal("the search kept running after the caller was released")
	}
	start()
	if h.Running("spin") {
		t.Fatal("automatic restart loop")
	}
	check("other")
	h.Retry()
	start()
	check("spin")
}

func TestStuckActivationAndTimer(t *testing.T) {
	for name, js := range map[string]string{
		"activate":     `export default () => { for (;;) {} };`,
		"timer":        `export default () => { setTimeout(() => {for (;;) {}}, 0) };`,
		"continuation": `export default async () => { await new Promise(r => setTimeout(r, 1)); for (;;) {} };`,
	} {
		t.Run(name, func(t *testing.T) {
			h := newTestHost(t)
			h.turnLimit = 250 * time.Millisecond
			h.install("stuck", manifest("stuck"), map[string]string{"index.js": js})
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			h.SyncAndWaitContext(ctx, []string{"stuck"}, h.a.Services().Addons.List().Plugins)
			if ctx.Err() != nil {
				t.Fatal("activation did not release its waiter")
			}
			h.wait("execution timeout", func() bool { return h.Failure("stuck") == errTurnTimeout.Error() })
		})
	}
}

func TestPendingPromiseDoesNotConsumeTurnBudget(t *testing.T) {
	h := newTestHost(t)
	h.turnLimit = 250 * time.Millisecond
	h.install("wait", manifest("wait"), map[string]string{"index.js": `
export default async api => {
 await new Promise(resolve => setTimeout(resolve, 500));
 api.ui.toast("resumed");
}`})
	h.enable("wait")
	h.wait("promise", func() bool { return h.ui.said("resumed") || h.Failure("wait") != "" })
	if !h.Running("wait") || !h.ui.said("resumed") {
		t.Fatal(h.Failure("wait"))
	}
}

func TestRuntimeFaultsReleaseResources(t *testing.T) {
	for _, name := range []string{"backlog", "callback", "async"} {
		t.Run(name, func(t *testing.T) {
			h := newTestHost(t)
			h.install("fault", manifest("fault"), map[string]string{"index.js": `
export default api => {
 setInterval(() => {}, 60000);
 api.commands.register({id:"test",title:"Test",run:()=>{}});
};`})
			h.SyncAndWait([]string{"fault"}, h.a.Services().Addons.List().Plugins)
			if len(h.Commands()) != 1 {
				t.Fatal(h.Failure("fault"))
			}
			pl := h.Commands()[0].pl
			want := errCallback
			switch name {
			case "backlog":
				want = errBacklog
				pl.loop.post(func() {
					for i := 0; i < maxPendingJobs; i++ {
						if !pl.loop.post(func() { t.Error("ran a discarded callback") }) {
							t.Error("queue filled too early")
							return
						}
					}
					if pl.loop.post(func() {}) {
						t.Error("queue exceeded its bound")
					}
				})
			case "callback":
				pl.loop.post(func() { panic("private data") })
			case "async":
				pl.loop.post(func() { pl.async(func(context.Context) (any, error) { panic("private data") }) })
			}
			select {
			case <-pl.ended():
			case <-time.After(3 * time.Second):
				t.Fatal("plugin still active")
			}
			if h.Failure("fault") != want.Error() || h.ui.said("private data") || len(pl.timers) > 0 || len(h.Commands()) > 0 || pl.loop.post(func() {}) {
				t.Fatalf("unexpected failure or incomplete shutdown: %s", h.Failure("fault"))
			}
		})
	}
}

func TestSourceErrorsAndCancellationLeaveInstanceUsable(t *testing.T) {
	h := newTestHost(t)
	h.install("recover", sourceManifest("recover", "network", "playback"), map[string]string{"index.js": `
export default api => {
  api.sources.register({
    id: "demo", name: "Demo", hosts: ["example.org"],
    async search(query) {
      if (query === "reject") throw new Error("temporarily unavailable");
      if (query === "wait") {
        api.ui.toast("started");
        return new Promise(() => {});
      }
      return [{id:"1",title:"OK"}];
    },
    resolve: () => ({})
  });
};`})
	h.SyncAndWait([]string{"recover"}, h.a.Services().Addons.List().Plugins)
	r := h.a.PluginSources()
	src := media.PluginSource("recover", "demo")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := r.SearchCatalog(ctx, src, "wait"); done <- err }()
	h.wait("pending search", func() bool { return h.ui.said("started") })
	if _, err := r.SearchCatalog(t.Context(), src, "reject"); err == nil {
		t.Fatal("missing rejection")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	got, err := r.SearchCatalog(t.Context(), src, "next")
	if err != nil || len(got.Tracks) != 1 || h.Failure("recover") != "" {
		t.Fatalf("next search: %+v %v, failure: %s", got, err, h.Failure("recover"))
	}
}
