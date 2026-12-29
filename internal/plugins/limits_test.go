package plugins

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestPluginLimitsRecover(t *testing.T) {
	h := newTestHost(t)
	script := fmt.Sprintf(`export default api=>{
 let timers=[];
 api.sources.register({id:"test",name:"Test",hosts:["example.org"],resolve:()=>({}),
 async search(q){
  if(q==="timers"){
   for(let i=0;i<%d;i++)timers.push(setInterval(()=>{},60000));
   setTimeout(()=>{},60000);
  }
  if(q==="clear"){timers.forEach(clearInterval);clearTimeout(setTimeout(()=>{},60000))}
  if(q==="work"){
   const jobs=Array.from({length:%d},()=>api.storage.get("x"));
   const excess=api.storage.get("x").catch(e=>e.code);
   await Promise.all(jobs);
   const code=await excess;
   if(code)throw {code};
  }
  if(q==="resume")await api.storage.get("x");
  if(q==="big")return Array(%d).fill("a".repeat(1<<20));
  if(q==="sparse")return new Array(%d);
  return [];
 }});
};`, maxTimers, maxAsync, (maxResultBytes>>20)+1, maxResultValues)
	h.install("limited", sourceManifest("limited", "network", "playback", "storage"), map[string]string{"index.js": script})
	h.SyncAndWait([]string{"limited"}, h.a.Services().Addons.List().Plugins)
	src := media.PluginSource("limited", "test")
	for i, tc := range []struct{ q, code string }{{"timers", "RESOURCE_LIMIT"}, {"clear", ""}, {"work", "RESOURCE_LIMIT"}, {"resume", ""}, {"big", "RESPONSE_TOO_LARGE"}, {"sparse", "RESPONSE_TOO_LARGE"}, {"ok", ""}} {
		_, err := h.a.PluginSources().Search(t.Context(), src, tc.q)
		var failure *SourceError
		if (err == nil) != (tc.code == "") || err != nil && (!errors.As(err, &failure) || failure.Code != tc.code) {
			t.Fatalf("%s: %v (%+v)", tc.q, err, failure)
		}
		d := h.Diagnostics("limited")
		if d.State != "running" || len(d.Capabilities) != 1 || d.Capabilities[0].Calls != i+1 || d.Capabilities[0].LastCode != tc.code {
			t.Fatalf("%s: %+v", tc.q, d)
		}
	}
}

func TestNetworkBudgetIsolationAndReload(t *testing.T) {
	started := make(chan struct{}, maxNetwork+1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wait" {
			started <- struct{}{}
			<-r.Context().Done()
		}
	}))
	t.Cleanup(srv.Close)
	h := newTestHost(t)
	script := fmt.Sprintf(`export default api=>{
 api.sources.register({id:"test",name:"Test",hosts:["example.org"],resolve:()=>({}),
 async search(q){
 if(q==="hold"){setInterval(()=>{},60000);await Promise.all(Array.from({length:%d},()=>fetch("%s/wait")))}
 else await fetch("%s/ok");
 return [];
 }});
};`, maxNetwork, srv.URL, srv.URL)
	for _, id := range []string{"busy", "free"} {
		h.install(id, sourceManifest(id, "network", "playback"), map[string]string{"index.js": script})
	}
	start := func() { h.SyncAndWait([]string{"busy", "free"}, h.a.Services().Addons.List().Plugins) }
	start()
	h.mu.Lock()
	old := h.running["busy"]
	h.mu.Unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	search := func(id, q string) error {
		_, err := h.a.PluginSources().Search(ctx, media.PluginSource(id, "test"), q)
		return err
	}
	done := make(chan error, 1)
	go func() { done <- search("busy", "hold") }()
	for range maxNetwork {
		select {
		case <-started:
		case err := <-done:
			t.Fatalf("early return: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	var failure *SourceError
	if err := search("busy", "extra"); !errors.As(err, &failure) || failure.Code != "RESOURCE_LIMIT" {
		t.Fatalf("excess: %v", err)
	}
	if err := search("free", "ok"); err != nil {
		t.Fatal(err)
	}
	h.enable("free")
	start()
	if err := search("busy", "ok"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("old result accepted")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-old.ended():
	case <-ctx.Done():
		t.Fatal("old networking still running")
	}
	if len(old.timers)+len(old.sourceCalls)+len(old.calls)+old.asyncCount+old.networkCount != 0 {
		t.Fatal("resources retained after reload")
	}
}

func TestSourceCallLimitAndCancellation(t *testing.T) {
	h := newTestHost(t)
	h.install("busy", sourceManifest("busy", "network", "playback"), map[string]string{"index.js": `export default api=>{
 api.sources.register({id:"test",name:"Test",hosts:["example.org"],resolve:()=>({}),search:q=>q==="hold"?new Promise(()=>{}):[]});
 };`})
	h.SyncAndWait([]string{"busy"}, h.a.Services().Addons.List().Plugins)
	h.mu.Lock()
	pl := h.running["busy"]
	h.mu.Unlock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	search := func(ctx context.Context, q string) error {
		_, err := h.a.PluginSources().Search(ctx, media.PluginSource("busy", "test"), q)
		return err
	}
	done := make(chan error, maxSourceCalls)
	for range maxSourceCalls {
		go func() { done <- search(ctx, "hold") }()
	}
	h.wait("concurrent calls", func() bool { return len(pl.calls) == maxSourceCalls })
	if err := search(t.Context(), "extra"); !errors.Is(err, errSourceLimit) {
		t.Fatal(err)
	}
	cancel()
	for range maxSourceCalls {
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	if err := search(t.Context(), "ok"); err != nil {
		t.Fatal(err)
	}
	row := h.Diagnostics("busy").Capabilities[0]
	if row.Calls != 2 || row.Failures != 1 || row.Pending != 0 {
		t.Fatal(row)
	}
}
