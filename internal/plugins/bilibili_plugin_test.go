package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestBilibiliPluginInIsolatedMock loads an externally provided Bilibili
// plugin only when MIXMUSIC_BILIBILI_PLUGIN_DIR points at its folder, and
// replaces its public API with a local mock server. It never contacts
// Bilibili or uses an account.
func TestBilibiliPluginInIsolatedMock(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_BILIBILI_PLUGIN_DIR")
	if dir == "" {
		t.Skip("MIXMUSIC_BILIBILI_PLUGIN_DIR not set")
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	indexJS, err := os.ReadFile(filepath.Join(dir, "index.js"))
	if err != nil {
		t.Fatal(err)
	}
	const bvid = "BV1xx411c7mD"
	const multi = "BV19P4y1P75w"
	var searched, resolved atomic.Bool
	var searchURL, playURL atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/web-interface/search/all/v2":
			searched.Store(true)
			searchURL.Store(r.URL.String())
			if r.URL.Query().Get("keyword") != "晴天" {
				http.Error(w, "bad query", http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"code":0,"data":{"result":[{"result_type":"video","data":[{"bvid":%q,"title":"<em class=\"keyword\">晴天</em> Live","author":"音乐现场","pic":"//i0.hdslb.com/bfs/archive/cover.jpg","duration":"4:29"}]}]}}`, bvid)
		case "/x/player/pagelist":
			fmt.Fprint(w, `{"code":0,"data":[{"cid":12345,"duration":269}]}`)
		case "/x/web-interface/view":
			if r.URL.Query().Get("bvid") == multi {
				fmt.Fprintf(w, `{"code":0,"data":{"bvid":%q,"title":"合集","pages":[{"cid":11,"part":"第一首","duration":180},{"cid":22,"part":"第二首","duration":269}]}}`, multi)
				return
			}
			if r.URL.Query().Get("bvid") != bvid {
				http.Error(w, "bad bvid", http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"code":0,"data":{"bvid":%q,"cid":12345,"pages":[{"cid":12345,"part":"P1","duration":269}]}}`, bvid)
		case "/x/player/playurl":
			resolved.Store(true)
			playURL.Store(r.URL.String())
			q := r.URL.Query()
			if q.Get("fnval") != "16" || !(q.Get("bvid") == bvid && q.Get("cid") == "12345" || q.Get("bvid") == multi && q.Get("cid") == "22") {
				http.Error(w, "bad play query", http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, `{"code":0,"data":{"timelength":269000,"dash":{"audio":[{"codecs":"mp4a.40.2","bandwidth":64000,"baseUrl":"https://upos-sz.bilivideo.com/low.m4s"},{"codecs":"mp4a.40.2","bandwidth":192000,"baseUrl":"https://upos-sz.bilivideo.com/high.m4s"}]}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	pluginJS := strings.ReplaceAll(string(indexJS), "https://api.bilibili.com/x/", srv.URL+"/x/")
	h := newTestHost(t)
	h.install("bilibili", string(manifest), map[string]string{"index.js": pluginJS})
	h.enable("bilibili")
	source := media.PluginSource("bilibili", "bilibili")
	h.wait("the bilibili source", func() bool { return h.a.PluginSources().Has(source) })
	if len(h.SidebarItems()) != 0 || h.Page("/plugin/bilibili/search") != nil {
		t.Fatal("the audio source added a standalone page")
	}
	tracks, err := h.a.PluginSources().Search(t.Context(), source, "晴天")
	if err != nil || len(tracks) != 1 || !searched.Load() {
		t.Fatalf("search = %+v, %v, searched=%v", tracks, err, searched.Load())
	}
	track := tracks[0]
	if track.ID != "pl:bilibili/bilibili:"+bvid || track.Source != source || track.Title != "晴天 Live" ||
		len(track.Artists) != 1 || track.Artists[0].Name != "音乐现场" || track.DurationMs != 269000 ||
		len(track.Artwork) != 1 || track.Artwork[0].URL != "https://i0.hdslb.com/bfs/archive/cover.jpg" {
		t.Fatalf("track = %+v", track)
	}
	searchRequest, _ := searchURL.Load().(string)
	if !strings.Contains(searchRequest, "/x/web-interface/search/all/v2") || !strings.Contains(searchRequest, "keyword=") {
		t.Fatalf("search request = %q", searchRequest)
	}
	prepared, err := h.a.Services().Player.PrepareStream(t.Context(), track)
	if err != nil || !resolved.Load() {
		t.Fatalf("prepare = %+v, %v, resolved=%v", prepared, err, resolved.Load())
	}
	if !strings.Contains(prepared.URL, "/plugin/") {
		t.Fatalf("prepared URL = %q", prepared.URL)
	}
	token := prepared.URL[strings.LastIndex(prepared.URL, "/")+1:]
	held, ok := h.a.PluginSources().Held(token)
	playRequest, _ := playURL.Load().(string)
	if !ok || !strings.Contains(playRequest, "fnval=16") ||
		held.Audio.URL != "https://upos-sz.bilivideo.com/high.m4s" ||
		held.Audio.Headers["Referer"] != "https://www.bilibili.com/" {
		t.Fatalf("held = %+v ok=%v playURL=%q", held, ok, playRequest)
	}
	results, err := h.a.PluginSources().SearchCatalog(t.Context(), source, multi)
	if err != nil || len(results.Tracks) != 0 || len(results.Playlists) != 1 || results.Playlists[0].TrackCount != 2 {
		t.Fatalf("multipart search = %+v, %v", results, err)
	}
	list, err := h.a.Services().Catalog.Playlist(t.Context(), results.Playlists[0].ID)
	if err != nil || len(list.Tracks) != 2 || list.Tracks[1].Title != "第二首" {
		t.Fatalf("playlist = %+v, %v", list, err)
	}
	if _, err := h.a.Services().Player.PrepareStream(t.Context(), list.Tracks[1]); err != nil || !strings.Contains(playURL.Load().(string), "cid=22") {
		t.Fatalf("P2 playback = %v, %v", playURL.Load(), err)
	}
	h.enable()
	h.wait("the bilibili source to stop", func() bool { return !h.a.PluginSources().Has(source) })
	if _, ok := h.a.PluginSources().Held(token); ok {
		t.Fatal("held audio survived plugin disable")
	}
}
