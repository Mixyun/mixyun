package plugins

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestCapabilityDiagnostics(t *testing.T) {
	h := newTestHost(t)
	h.install("stats", sourceManifest("stats", "network", "playback"), map[string]string{"index.js": `
export default api => {
 api.sources.register({id:"test",name:"Test",hosts:["example.org"],
  search(q){
   if(q==="bad")return 42;
   if(q==="ok")return [];
   if(q==="wait"){api.ui.toast("waiting");return new Promise(()=>{});}
   if(q==="getter")throw {get code(){throw new Error("private");}};
   if(q==="async")return Promise.reject(Object.assign(new Error("private"),{code:"RATE_LIMITED"}));
   throw Object.assign(new Error("private"),{code:q});
  },
  auth:{status:async()=>({signedIn:false}),signOut:async()=>{}},
  resolve:()=>({})
 });
};`})
	start := func() { h.SyncAndWait([]string{"stats"}, h.a.Services().Addons.List().Plugins) }
	start()
	reg := h.a.PluginSources()
	src := media.PluginSource("stats", "test")
	query := func(q string) error { _, err := reg.SearchCatalog(t.Context(), src, q); return err }
	for _, tc := range []struct{ q, code string }{
		{"AUTH_EXPIRED", "AUTH_EXPIRED"}, {"async", "RATE_LIMITED"}, {"private-code", "PLUGIN_ERROR"}, {"getter", "PLUGIN_ERROR"}, {"bad", "INVALID_RESPONSE"},
	} {
		var e *SourceError
		if err := query(tc.q); !errors.As(err, &e) || e.Code != tc.code {
			t.Fatalf("%s: %v (%+v)", tc.q, err, e)
		}
		d := h.Diagnostics("stats")
		if len(d.Capabilities) != 1 || d.Capabilities[0].LastCode != tc.code || strings.Contains(fmt.Sprint(d), "private") {
			t.Fatalf("unexpected diagnostics: %+v", d)
		}
	}
	if _, err := reg.Account(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := reg.SearchCatalog(ctx, src, "wait"); done <- err }()
	h.wait("pending request", func() bool { return h.ui.said("waiting") })
	before := h.Diagnostics("stats")
	if len(before.Capabilities) != 2 || before.Capabilities[0].Name != "auth.status" || before.Capabilities[0].LastCode != "" || before.Capabilities[1].Pending != 1 {
		t.Fatalf("pending: %+v", before)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := query("ok"); err != nil {
		t.Fatal(err)
	}
	after := h.Diagnostics("stats")
	got := after.Capabilities[1]
	if got.Name != "search" || got.Calls != 6 || got.Failures != 5 || got.LastCode != "" || got.Total <= 0 || got.Pending != 0 || before.Capabilities[1].LastCode != "INVALID_RESPONSE" {
		t.Fatalf("recovery: %+v -> %+v", before, after)
	}
	h.enable()
	start()
	if d := h.Diagnostics("stats"); d.State != "running" || len(d.Capabilities) != 0 {
		t.Fatalf("replacement: %+v", d)
	}
}

func TestDiagnosticsRetryOneVersion(t *testing.T) {
	h := newTestHost(t)
	for _, id := range []string{"one", "two"} {
		h.install(id, manifest(id), map[string]string{"index.js": `export default () => {throw new Error("private")};`})
	}
	start := func() { h.SyncAndWait([]string{"one", "two"}, h.a.Services().Addons.List().Plugins) }
	start()
	if h.Diagnostics("one").State != "failed" || h.RetryFailed("one", "0.0.0") || !h.RetryFailed("one", "1.0.0") {
		t.Fatal("wrong retry scope")
	}
	h.install("one", manifest("one"), map[string]string{"index.js": `export default () => {};`})
	start()
	if h.Diagnostics("two").State != "failed" || h.Diagnostics("one").State != "running" || h.RetryFailed("one", "1.0.0") {
		t.Fatal("retry affected the wrong instance")
	}
}

func TestDiagnosticsDeadline(t *testing.T) {
	h := newTestHost(t)
	h.install("deadline", sourceManifest("deadline", "network", "playback"), map[string]string{"index.js": `export default api => {api.sources.register({id:"test",name:"Test",hosts:["example.org"], search: () => new Promise(()=>{}),resolve:()=>({})})};`})
	h.SyncAndWait([]string{"deadline"}, h.a.Services().Addons.List().Plugins)
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	_, err := h.a.PluginSources().SearchCatalog(ctx, media.PluginSource("deadline", "test"), "deadline")
	var e *SourceError
	if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &e) || e.Code != "TIMEOUT" {
		t.Fatal(err)
	}
}

func TestDiagnosticsFetchFailure(t *testing.T) {
	original := fetchClient
	fetchClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/timeout" {
			return nil, context.DeadlineExceeded
		}
		return nil, errors.New("private transport failure")
	})}
	t.Cleanup(func() { fetchClient = original })
	h := newTestHost(t)
	h.install("offline", sourceManifest("offline", "network", "playback"), map[string]string{"index.js": `
export default api => {
 api.sources.register({id:"test",name:"Test",hosts:["example.org"],
  search:async q=>{await fetch("https://example.org/"+q);return []},resolve:()=>({})
 });
};`})
	h.SyncAndWait([]string{"offline"}, h.a.Services().Addons.List().Plugins)
	for _, tc := range []struct{ path, code string }{{"private", "NETWORK_ERROR"}, {"timeout", "TIMEOUT"}} {
		_, err := h.a.PluginSources().SearchCatalog(t.Context(), media.PluginSource("offline", "test"), tc.path)
		var e *SourceError
		if !errors.As(err, &e) || e.Code != tc.code {
			t.Fatalf("%s: %v", tc.path, err)
		}
		d := h.Diagnostics("offline")
		if len(d.Capabilities) != 1 || d.Capabilities[0].LastCode != tc.code || strings.Contains(fmt.Sprint(d), "private") {
			t.Fatalf("diagnostics: %+v", d)
		}
	}
}

func TestDiagnosticsHostValidation(t *testing.T) {
	h := newTestHost(t)
	h.install("validation", sourceManifest("validation", "network", "playback"), map[string]string{"index.js": `
 export default api=>{
 api.sources.register({id:"test",name:"Test",hosts:["example.org"],search:()=>[],
 resolve:({title})=>{
 const ok={url:"https://example.org/private?token=secret",mimeType:"audio/mpeg"};
 switch(title){case "empty":return {};case "identity":return {...ok,trackId:"private-account"};case "mime":return {...ok,mimeType:"text/html"};case "headers":return {...ok,headers:{Cookie:"private"}};default:return ok;}
 },playlist:id=>({id}),playlistPage:id=>({id,tracks:[{id:"a",title:"A"}],nextCursor:"secret"})});};`})
	h.SyncAndWait([]string{"validation"}, h.a.Services().Addons.List().Plugins)
	r := h.a.PluginSources()
	src := media.PluginSource("validation", "test")
	for i, title := range []string{"empty", "identity", "mime", "headers", "ok"} {
		_, err := r.Resolve(t.Context(), media.Track{ID: media.ID(src, "song"), Title: title})
		if (err == nil) != (title == "ok") {
			t.Fatalf("%s: %v", title, err)
		}
		d := h.Diagnostics("validation")
		row := d.Capabilities[0]
		code := "INVALID_RESPONSE"
		if title == "ok" {
			code = ""
		}
		if row.Calls != i+1 || row.Failures != min(i+1, 4) || row.Pending != 0 || row.LastCode != code || strings.Contains(fmt.Sprint(d), "private") || strings.Contains(fmt.Sprint(d), "secret") {
			t.Errorf("%s: %+v", title, d)
		}
	}
	p, err := r.PlaylistStart(t.Context(), src, "list")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.NextPage(t.Context()); err == nil {
		t.Fatal("accepted repeated cursor")
	}
	row := h.Diagnostics("validation").Capabilities[0]
	if row.Name != "playlistPage" || row.Calls != 2 || row.Failures != 1 || row.LastCode != "INVALID_RESPONSE" || row.Pending != 0 {
		t.Errorf("cycle: %+v", row)
	}
}
