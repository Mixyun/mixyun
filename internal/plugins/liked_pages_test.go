package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

func TestSourceLikedPages(t *testing.T) {
	h := newTestHost(t)
	h.install("liked", sourceManifest("liked", "network", "playback"), map[string]string{"index.js": `
 export default api=>{
 let calls=0;
 api.sources.register({id:"demo",name:"Demo",hosts:["example.org"],search:()=>[],resolve:()=>({}),library:{
 liked:()=>[{id:"whole",title:"All"}],
 async likedPage({limit,cursor}){
  if(limit!==100)throw Error("wrong limit");
  const a={id:"a",title:"A"};
  if(cursor===undefined)return {tracks:[a,a,{id:"../wrong",title:"Bad"}],nextCursor:"private-token"};
  if(cursor!=="private-token")throw Error("wrong cursor");
  if(++calls===1)return {tracks:Array(101).fill(a)};
  if(calls===2)return {tracks:[],nextCursor:"x".repeat(513)};
  if(calls===3)return {};
  return {tracks:[a,{id:"b",title:"B"}],nextCursor:cursor};
 }}});
 };`})
	start := func() { h.SyncAndWait([]string{"liked"}, h.a.Services().Addons.List().Plugins) }
	start()
	reg := h.a.PluginSources()
	src := media.PluginSource("liked", "demo")
	d := h.Diagnostics("liked")
	if len(d.Sources) != 1 || !slices.Contains(d.Sources[0].Operations, "library.likedPage") {
		t.Fatalf("missing capability: %+v", d)
	}
	first, err := reg.LikedFirst(t.Context(), src)
	if err != nil || len(first.Tracks) != 1 || first.Tracks[0].ID != media.ID(src, "a") || first.Next == nil || !first.Current(reg) {
		t.Fatalf("first: %+v %v", first, err)
	}
	data, err := json.Marshal(first)
	if err != nil || strings.Contains(string(data), "private-token") {
		t.Fatalf("exported cursor: %s %v", data, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := first.Next(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for range 3 {
		var bad *SourceError
		if _, err := first.Next(t.Context()); !errors.As(err, &bad) || bad.Code != "INVALID_RESPONSE" {
			t.Fatalf("bad page: %v", err)
		}
	}
	second, err := first.Next(t.Context())
	if err != nil || len(second.Tracks) != 1 || second.Tracks[0].ID != media.ID(src, "b") || second.Next != nil {
		t.Fatalf("second: %+v %v", second, err)
	}
	if _, ok := reg.LookupTrack(second.Tracks[0].ID); !ok {
		t.Fatal("page not cached")
	}
	row := h.Diagnostics("liked").Capabilities[0]
	if row.Name != "library.likedPage" || row.Calls != 5 || row.Failures != 3 || row.LastCode != "" {
		t.Fatal(row)
	}
	all, err := reg.Liked(t.Context(), src)
	if err != nil || len(all) != 1 || all[0].ID != media.ID(src, "whole") {
		t.Fatalf("one-shot: %+v %v", all, err)
	}
	h.enable()
	start()
	if _, err := first.Next(t.Context()); !errors.Is(err, pluginsources.ErrAccountChanged) || first.Current(reg) || len(h.Diagnostics("liked").Capabilities) != 0 {
		t.Fatalf("expired page: %v", err)
	}
}
