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

// TestKugouPluginInIsolatedMock loads an externally provided Kugou plugin
// only when MIXMUSIC_KUGOU_PLUGIN_DIR points at its folder, and replaces its
// two public endpoints with a local mock server. It never contacts Kugou or
// uses an account.
func TestKugouPluginInIsolatedMock(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_KUGOU_PLUGIN_DIR")
	if dir == "" {
		t.Skip("MIXMUSIC_KUGOU_PLUGIN_DIR not set")
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	indexJS, err := os.ReadFile(filepath.Join(dir, "index.js"))
	if err != nil {
		t.Fatal(err)
	}
	const hash = "ABCDEF0123456789ABCDEF0123456789"
	var searched, resolved atomic.Bool
	var searchURL, playURL atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/song_search_v2":
			searched.Store(true)
			searchURL.Store(r.URL.String())
			if r.URL.Query().Get("keyword") != "晴天" || r.URL.Query().Get("pagesize") != "10" {
				http.Error(w, "bad query", http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"status":1,"error_code":0,"data":{"total":1,"lists":[{"SongName":"晴天","SingerName":"周杰伦","Singers":[{"name":"周杰伦"}],"AlbumName":"叶惠美","AlbumID":"123","FileHash":"%s","Duration":269,"Image":"http://img.kugou.com/{size}/cover.jpg"}]}}`, strings.ToLower(hash))
		case "/app/i/getSongInfo.php":
			resolved.Store(true)
			playURL.Store(r.URL.String())
			if r.URL.Query().Get("cmd") != "playInfo" || r.URL.Query().Get("hash") != hash {
				http.Error(w, "bad play query", http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"status":1,"errcode":0,"url":"https://audio.kugou.com/song.mp3?sign=temp","backup_url":{},"timeLength":269,"bitRate":128,"fileSize":100,"extName":"mp3","hash":%q,"req_hash":%q,"songName":"晴天","author_name":"周杰伦","albumid":"123","privilege":0,"pay_type":0}`, hash, hash)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	pluginJS := strings.ReplaceAll(string(indexJS), "https://songsearch.kugou.com/song_search_v2", srv.URL+"/song_search_v2")
	pluginJS = strings.ReplaceAll(pluginJS, "https://m.kugou.com/app/i/getSongInfo.php", srv.URL+"/app/i/getSongInfo.php")
	h := newTestHost(t)
	h.install("kugou", string(manifest), map[string]string{"index.js": pluginJS})
	h.enable("kugou")
	source := media.PluginSource("kugou", "kugou")
	h.wait("the kugou source and page", func() bool {
		return h.a.PluginSources().Has(source) && h.Page("/plugin/kugou/search") != nil
	})
	if len(h.SidebarItems()) != 1 || h.SidebarItems()[0].Label != "酷狗音乐" {
		t.Fatalf("sidebar = %+v", h.SidebarItems())
	}
	tracks, err := h.a.PluginSources().Search(t.Context(), source, "晴天")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("search = %+v, %v", tracks, err)
	}
	track := tracks[0]
	if track.ID != "pl:kugou/kugou:"+hash || track.Source != source || track.Title != "晴天" ||
		len(track.Artists) != 1 || track.Artists[0].Name != "周杰伦" || track.DurationMs != 269000 ||
		len(track.Artwork) != 1 || track.Artwork[0].URL != "https://img.kugou.com/480/cover.jpg" {
		t.Fatalf("track = %+v", track)
	}
	searchRequest, _ := searchURL.Load().(string)
	if !searched.Load() || !strings.Contains(searchRequest, "platform=WebFilter") || !strings.Contains(searchRequest, "privilege_filter=0") {
		t.Fatalf("search request = %q, searched=%v", searchRequest, searched.Load())
	}
	prepared, err := h.a.Services().Player.PrepareStream(t.Context(), track)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prepared.URL, "/plugin/") {
		t.Fatalf("prepared URL = %q", prepared.URL)
	}
	token := prepared.URL[strings.LastIndex(prepared.URL, "/")+1:]
	held, ok := h.a.PluginSources().Held(token)
	playRequest, _ := playURL.Load().(string)
	if !ok || !resolved.Load() || !strings.Contains(playRequest, "cmd=playInfo") || held.Audio.URL != "https://audio.kugou.com/song.mp3?sign=temp" {
		t.Fatalf("held = %+v ok=%v resolved=%v playURL=%q", held, ok, resolved.Load(), playRequest)
	}
	h.enable()
	h.wait("the kugou source to stop", func() bool { return !h.a.PluginSources().Has(source) })
	if _, ok := h.a.PluginSources().Held(token); ok {
		t.Fatal("held audio survived plugin disable")
	}
}
