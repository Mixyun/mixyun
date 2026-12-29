package plugins

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

func TestSourceComments(t *testing.T) {
	h := newTestHost(t)
	h.install("reader", sourceManifest("reader", "network", "playback"), map[string]string{"index.js": `
 export default api=>api.sources.register({id:"test",name:"Reader",hosts:["example.org"],search:()=>[], resolve:()=>({}),
 async comments(id,{limit,cursor}){
  if(id==="broken")return {};
  if(id==="badcursor")return {items:[],nextCursor:"x".repeat(513)};
  if(id!=="song"||limit!==20)throw Error("wrong arguments");
  const a={id:"a",text:" private text ",author:" One\nTwo",timeMs:123,likes:2};
  if(cursor===undefined)return {items:[a,a,{id:"b",text:" "}],nextCursor:"private-cursor"};
  if(cursor!=="private-cursor")throw Error("wrong cursor");
  return {items:[a,{id:"c",text:"hello\u202eworld",author:"",likes:-1}],nextCursor:cursor};
 }});`})
	start := func() { h.SyncAndWait([]string{"reader"}, h.a.Services().Addons.List().Plugins) }
	start()
	reg := h.a.PluginSources()
	src := media.PluginSource("reader", "test")
	d := h.Diagnostics("reader")
	if len(d.Capabilities) != 0 || len(d.Sources) != 1 || d.Sources[0].ID != "test" || !slices.Equal(d.Sources[0].Operations, []string{"search", "resolve", "comments"}) {
		t.Fatalf("before calls: %+v", d)
	}
	read := func(id string) (pluginsources.Comments, error) {
		return reg.TrackComments(t.Context(), media.Track{Source: src, ID: media.ID(src, id)})
	}
	for _, id := range []string{"broken", "badcursor"} {
		var invalid *SourceError
		if _, err := read(id); !errors.As(err, &invalid) || invalid.Code != "INVALID_RESPONSE" {
			t.Fatalf("%s: %v", id, err)
		}
	}
	first, err := read("song")
	want := pluginsources.Comment{ID: "a", Author: "One Two", Text: "private text", TimeMs: 123, Likes: 2}
	if err != nil || len(first.Items) != 1 || first.Items[0] != want || first.Next == nil || !first.Current(reg) {
		t.Fatalf("first: %+v %v", first, err)
	}
	second, err := first.Next(t.Context())
	if err != nil || len(second.Items) != 1 || second.Items[0].Text != "helloworld" || second.Items[0].Likes != 0 || second.Next != nil {
		t.Fatalf("second: %+v %v", second, err)
	}
	d = h.Diagnostics("reader")
	b, err := json.Marshal(d)
	if err != nil || strings.Contains(string(b), "private") || len(d.Capabilities) != 1 || d.Capabilities[0].Name != "comments" || d.Capabilities[0].Calls != 4 || d.Capabilities[0].Failures != 2 || d.Capabilities[0].LastCode != "" {
		t.Fatalf("diagnostics: %s %v", b, err)
	}
	h.enable()
	start()
	if _, err := first.Next(t.Context()); !errors.Is(err, pluginsources.ErrAccountChanged) || first.Current(reg) || len(h.Diagnostics("reader").Capabilities) != 0 {
		t.Fatalf("expired page: %v", err)
	}
}
