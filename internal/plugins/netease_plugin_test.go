package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestNeteasePluginInIsolatedMock loads an externally provided NetEase
// plugin only when MIXMUSIC_NETEASE_PLUGIN_DIR points at its folder, and
// replaces its public endpoints with a local mock server. It never contacts
// NetEase Cloud Music or uses an account.
func TestNeteasePluginInIsolatedMock(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_NETEASE_PLUGIN_DIR")
	if dir == "" {
		t.Skip("MIXMUSIC_NETEASE_PLUGIN_DIR not set")
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	indexJS, err := os.ReadFile(filepath.Join(dir, "index.js"))
	if err != nil {
		t.Fatal(err)
	}
	const songID = "186016"
	var searched, resolved, gotLyrics, gotRadio, gotSuggestion atomic.Bool
	var weapiOK, eapiOK atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		body := new(strings.Builder)
		buf := make([]byte, 1<<20)
		for {
			n, err := r.Body.Read(buf)
			body.Write(buf[:n])
			if err != nil {
				break
			}
		}
		form := body.String()
		values, formErr := url.ParseQuery(form)
		switch r.URL.Path {
		case "/weapi/cloudsearch/get/web":
			searched.Store(true)
			weapiOK.Store(formErr == nil && values.Get("params") != "" && len(values.Get("encSecKey")) == 256)
			fmt.Fprintf(w, `{"code":200,"result":{"songs":[{"id":%s,"name":"晴天","ar":[{"id":6452,"name":"周杰伦"}],"al":{"id":18900,"name":"叶惠美","picUrl":"https://p1.music.126.net/cover.jpg"},"dt":269000}]}}`, songID)
		case "/eapi/song/enhance/player/url/v1":
			resolved.Store(true)
			eapiOK.Store(formErr == nil && strings.HasPrefix(form, "params=") && !strings.Contains(form, " "))
			fmt.Fprintf(w, `{"code":200,"data":[{"id":%s,"code":200,"url":"https://m7.music.126.net/audio.mp3","type":"mp3","level":"exhigh","br":320000,"expi":1200}]}`, songID)
		case "/weapi/song/lyric/v1":
			gotLyrics.Store(true)
			fmt.Fprint(w, `{"code":200,"lrc":{"lyric":"[00:01.00]故事的小黄花\n[00:05.00]从出生那年就飘着"},"tlyric":{"lyric":"[00:01.00]Little yellow flower"},"yrc":{"lyric":""}}`)
		case "/weapi/v1/discovery/simiSong":
			gotRadio.Store(true)
			fmt.Fprintf(w, `{"code":200,"songs":[{"id":186017,"name":"相似晴天","ar":[{"name":"周杰伦"}],"al":{"id":18900,"name":"叶惠美","picUrl":"https://p1.music.126.net/cover.jpg"},"dt":269000}]}`)
		case "/weapi/v1/album/18900":
			fmt.Fprintf(w, `{"code":200,"album":{"id":18900,"name":"叶惠美","picUrl":"https://p1.music.126.net/cover.jpg","size":1,"artists":[{"id":6452,"name":"周杰伦"}]},"songs":[{"id":%s,"name":"晴天","ar":[{"id":6452,"name":"周杰伦"}],"al":{"id":18900,"name":"叶惠美","picUrl":"https://p1.music.126.net/cover.jpg"},"dt":269000}]}`, songID)
		case "/weapi/search/suggest/keyword":
			gotSuggestion.Store(true)
			fmt.Fprint(w, `{"code":200,"result":{"allMatch":[{"keyword":"晴天"},{"keyword":"晴天 周杰伦"}]}}`)
		case "/weapi/search/suggest/web":
			fmt.Fprint(w, `{"code":200,"result":{"order":["songs"],"songs":[{"id":186018,"name":"晴天","ar":[{"name":"周杰伦"}],"al":{"id":18900,"name":"叶惠美","picUrl":"https://p1.music.126.net/cover.jpg"},"dt":269000}]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	pluginJS := string(indexJS)
	pluginJS = strings.ReplaceAll(pluginJS, "https://music.163.com", srv.URL)
	pluginJS = strings.ReplaceAll(pluginJS, "https://interface.music.163.com", srv.URL)
	h := newTestHost(t)
	h.install("netease", string(manifest), map[string]string{"index.js": pluginJS})
	h.enable("netease")
	source := media.PluginSource("netease", "netease")
	h.wait("the netease source and pages", func() bool {
		return h.a.PluginSources().Has(source) && h.Page("/plugin/netease/search") != nil && h.Page("/plugin/netease/roam") != nil
	})
	if len(h.SidebarItems()) != 2 {
		t.Fatalf("sidebar = %+v", h.SidebarItems())
	}
	tracks, err := h.a.PluginSources().Search(t.Context(), source, "晴天")
	if err != nil || len(tracks) != 1 || !searched.Load() || !weapiOK.Load() {
		t.Fatalf("search = %+v, %v, searched=%v weapi=%v", tracks, err, searched.Load(), weapiOK.Load())
	}
	track := tracks[0]
	if track.ID != "pl:netease/netease:"+songID || track.Source != source || track.Title != "晴天" ||
		track.DurationMs != 269000 || len(track.Artwork) != 2 || track.Artwork[0].URL != "https://p1.music.126.net/cover.jpg?param=120y120" {
		t.Fatalf("track = %+v", track)
	}
	prepared, err := h.a.Services().Player.PrepareStream(t.Context(), track)
	if err != nil || !resolved.Load() || !eapiOK.Load() {
		t.Fatalf("prepare = %+v, %v, resolved=%v eapi=%v", prepared, err, resolved.Load(), eapiOK.Load())
	}
	token := prepared.URL[strings.LastIndex(prepared.URL, "/")+1:]
	held, ok := h.a.PluginSources().Held(token)
	if !ok || held.Audio.URL != "https://m7.music.126.net/audio.mp3" || held.Audio.MimeType != "audio/mpeg" {
		t.Fatalf("held = %+v, ok=%v", held, ok)
	}
	l, has, err := h.a.PluginSources().Lyrics(t.Context(), track)
	if err != nil || !has || !gotLyrics.Load() || !l.Synced || len(l.Lines) != 2 || l.Lines[0].Text != "故事的小黄花" {
		t.Fatalf("lyrics = %+v, has=%v, %v", l, has, err)
	}
	radio, err := h.a.Services().Catalog.Radio(t.Context(), track)
	if err != nil || !gotRadio.Load() || len(radio) != 1 || radio[0].ID != "pl:netease/netease:186017" {
		t.Fatalf("radio = %+v, %v, asked=%v", radio, err, gotRadio.Load())
	}
	album, err := h.a.Services().Catalog.Album(t.Context(), media.ID(source, "18900"))
	if err != nil || album.Title != "叶惠美" || len(album.Tracks) != 1 {
		t.Fatalf("album = %+v, %v", album, err)
	}
	suggestions, err := h.a.PluginSources().Suggestions(t.Context(), source, "晴天")
	if err != nil || !gotSuggestion.Load() || len(suggestions.Searches) != 2 || len(suggestions.Items) != 1 {
		t.Fatalf("suggestions = %+v, %v, asked=%v", suggestions, err, gotSuggestion.Load())
	}
	h.enable()
	h.wait("the netease source to stop", func() bool { return !h.a.PluginSources().Has(source) })
	if _, ok := h.a.PluginSources().Held(token); ok {
		t.Fatal("held audio survived plugin disable")
	}
}
