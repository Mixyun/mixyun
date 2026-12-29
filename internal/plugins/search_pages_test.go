package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

func TestSearchPages(t *testing.T) {
	h := newTestHost(t)
	h.install("pages", sourceManifest("pages", "network", "playback"), map[string]string{"index.js": `
export default api => {
 api.sources.register({id:"demo",name:"Demo",hosts:["example.org"],
  async search(q,{cursor,limit}) {
   if (limit !== 50) throw new Error("unexpected limit");
   if(q==="invalid")return {tracks:[],nextCursor:"x".repeat(513)};
   if(q!=="needle")throw new Error("wrong query");
   if(cursor===undefined)return {tracks:[{id:"one",title:"First"}],nextCursor:"private+A=="};
   if(cursor==="private+A==")return {tracks:[{id:"../unsafe",title:"Bad"},{id:"two",title:"Second"}],nextCursor:"next"};
   if(cursor==="next")return {tracks:[{id:"three",title:"Third"}],nextCursor:"private+A=="};
   throw new Error("wrong cursor");
  },resolve:()=>({})
 });
};`})
	start := func() { h.SyncAndWait([]string{"pages"}, h.a.Services().Addons.List().Plugins) }
	start()
	reg := h.a.PluginSources()
	src := media.PluginSource("pages", "demo")
	first, err := reg.SearchCatalog(t.Context(), src, " needle ")
	if err != nil || len(first.Tracks) != 1 || first.NextTracks == nil {
		t.Fatalf("first: %+v %v", first, err)
	}
	data, err := json.Marshal(first)
	if err != nil || strings.Contains(string(data), "private") {
		t.Fatalf("serialized cursor: %s, %v", data, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := first.NextTracks(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	second, err := first.NextTracks(t.Context())
	if err != nil || len(second.Tracks) != 1 || second.Tracks[0].ID != media.ID(src, "two") || second.NextTracks == nil {
		t.Fatalf("second: %+v %v", second, err)
	}
	third, err := second.NextTracks(t.Context())
	if err != nil || len(third.Tracks) != 1 || third.NextTracks != nil {
		t.Fatalf("third: %+v %v", third, err)
	}
	var invalid *SourceError
	if _, err := reg.SearchCatalog(t.Context(), src, "invalid"); !errors.As(err, &invalid) || invalid.Code != "INVALID_RESPONSE" {
		t.Fatalf("bad cursor: %v", err)
	}
	if calls := h.Diagnostics("pages").Capabilities[0].Calls; calls != 4 {
		t.Fatalf("unexpected search count: %d", calls)
	}
	h.enable()
	start()
	if _, err := first.NextTracks(t.Context()); !errors.Is(err, pluginsources.ErrAccountChanged) {
		t.Fatalf("stale cursor: %v", err)
	}
	if len(h.Diagnostics("pages").Capabilities) != 0 {
		t.Fatal("old cursor reached the new plugin")
	}
}
