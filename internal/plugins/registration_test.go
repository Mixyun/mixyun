package plugins

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestNamedSourceRegistration(t *testing.T) {
	h := newTestHost(t)
	h.install("named", sourceManifest("named", "network", "playback"), map[string]string{"index.js": `
export default api=>{
 const shared={resolve:()=>({}),name:"Named",hosts:["example.org"],search:()=>[]};
 for(const bad of [
   {search:null},{resolve:1},{selectQuality:"yes"},{album:{}},{auth:"wrong"},
   {auth:{status(){}}},{auth:{status(){},signOut(){},qr:{start(){}}}},
   {library:[]},{library:{likedPage(){}}},{library:{playlists(){}}},
   {playlistPage(){}},{roamTags(){}},{metadata:2,metadataBatch(){}},
 ]){
   try{api.sources.register({...shared,id:"invalid",...bad})}catch{continue}
   throw Error("accepted an invalid registration")
 }
 const source={
   library:{liked(){return [{id:"liked",title:"Saved"}]}},
   metadataBatch:()=>[],metadata:()=>({}),unknownField:()=>{},
   auth:{signOut(){},status:()=>({signedIn:true,id:"account"})},
   ...shared,id:"test"
 };
 api.sources.register(source);
 source.search=source.library.liked=()=>{throw Error("late mutation")};
};`})
	h.SyncAndWait([]string{"named"}, h.a.Services().Addons.List().Plugins)
	d := h.Diagnostics("named")
	want := []string{"search", "resolve", "auth.status", "auth.signOut", "library.liked", "metadataBatch"}
	if len(d.Sources) != 1 || d.Sources[0].ID != "test" || !slices.Equal(d.Sources[0].Operations, want) {
		t.Fatalf("registration: %+v %s", d, h.Failure("named"))
	}
	src := media.PluginSource("named", "test")
	r := h.a.PluginSources()
	if _, err := r.Search(t.Context(), src, "query"); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Liked(t.Context(), src); err != nil || len(got) != 1 || got[0].Title != "Saved" {
		t.Fatalf("liked: %v %v", got, err)
	}
	for _, row := range h.Diagnostics("named").Capabilities {
		if !slices.Contains(want, row.Name) {
			t.Fatal(row.Name)
		}
	}
}
