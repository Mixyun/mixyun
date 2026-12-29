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

func TestSourcePlaylistPages(t *testing.T) {
	h := newTestHost(t)
	h.install("paged", sourceManifest("paged", "network", "playback"), map[string]string{"index.js": `
 export default api=>{
 let calls=0;
 api.sources.register({id:"demo",name:"Demo",hosts:["example.org"],search:()=>[],resolve:()=>({}),
 playlist:id=>({id,title:"Standalone",tracks:[]}),
 async playlistPage(id,{limit,cursor}){
  if(limit!==100)throw Error("limit");
  const a={id:"a",title:"A"};
  if(id==="wrong")return {id:"other",tracks:[a]};
  if(id==="empty")return {id,tracks:[],nextCursor:"more"};
  if(id==="large")return {id,tracks:Array(101).fill(a)};
  if(id==="endless")return {id,tracks:Array(100).fill(a),nextCursor:String(Number(cursor||0)+1)};
  if(id!=="list")throw Error("bad id");
  if(cursor===undefined)return {id,title:"List",tracks:[a],nextCursor:"private-token"};
  if(cursor==="private-token")return {tracks:[a],nextCursor:"last"};
  if(cursor!=="last")throw Error("bad cursor");
  calls++;
  if(calls===1)throw Object.assign(Error("private-error"),{code:"RATE_LIMITED"});
  if(calls===2)return {tracks:[a],nextCursor:"private-token"};
  return {tracks:[{id:"b",title:"B"}]};
 }});
 };`})
	start := func() { h.SyncAndWait([]string{"paged"}, h.a.Services().Addons.List().Plugins) }
	start()
	r := h.a.PluginSources()
	src := media.PluginSource("paged", "demo")
	if d := h.Diagnostics("paged"); len(d.Sources) != 1 || !slices.Contains(d.Sources[0].Operations, "playlistPage") {
		t.Fatal(d)
	}
	c := h.a.Services().Catalog
	for _, bad := range []string{"wrong", "empty", "large"} {
		var invalid *SourceError
		if _, err := c.PlaylistStart(t.Context(), media.ID(src, bad)); !errors.As(err, &invalid) || invalid.Code != "INVALID_RESPONSE" {
			t.Fatalf("%s: %v", bad, err)
		}
	}
	id := media.ID(src, "list")
	first, err := c.PlaylistStart(t.Context(), id)
	if err != nil || first.NextPage == nil || first.Title != "List" || first.TrackCount != 0 || len(first.Tracks) != 1 {
		t.Fatalf("first: %+v %v", first, err)
	}
	data, err := json.Marshal(first)
	if err != nil || strings.Contains(string(data), "private-token") {
		t.Fatal(string(data), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.ReadOn(ctx, first, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var progress []int
	report := func(p media.Playlist) { progress = append(progress, len(p.Tracks)) }
	partial, err := c.ReadOn(t.Context(), first, report)
	var failure *SourceError
	if !errors.As(err, &failure) || failure.Code != "RATE_LIMITED" || partial.NextPage == nil || len(partial.Tracks) != 2 {
		t.Fatalf("partial: %+v %v", partial, err)
	}
	if partial, err = c.ReadOn(t.Context(), partial, report); err == nil || len(partial.Tracks) != 2 {
		t.Fatal("accepted cursor cycle")
	}
	done, err := c.ReadOn(t.Context(), partial, report)
	if err != nil || done.NextPage != nil || done.Title != "List" || done.TrackCount != 3 || len(done.Tracks) != 3 || done.Tracks[0].ID != done.Tracks[1].ID || done.Tracks[2].ID != media.ID(src, "b") || !slices.Equal(progress, []int{2, 3}) {
		t.Fatalf("resume: %+v %v %v", done, progress, err)
	}
	if _, ok := r.LookupTrack(media.ID(src, "b")); !ok {
		t.Fatal("missing track")
	}
	if full, err := c.Playlist(t.Context(), id); err != nil || len(full.Tracks) != 3 {
		t.Fatal(err)
	}
	if standalone, err := r.Playlist(t.Context(), src, "list"); err != nil || standalone.Title != "Standalone" {
		t.Fatal(err)
	}
	if cut, err := c.Playlist(t.Context(), media.ID(src, "endless")); err != nil || !cut.Cut || cut.NextPage != nil || len(cut.Tracks) != 5000 {
		t.Fatal(len(cut.Tracks), cut.Cut, err)
	}
	h.enable()
	start()
	if _, err := c.ReadOn(t.Context(), first, nil); !errors.Is(err, pluginsources.ErrAccountChanged) {
		t.Fatal(err)
	}
}
