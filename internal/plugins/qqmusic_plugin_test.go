package plugins

import (
	"encoding/base64"
	"encoding/json"
	"errors"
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

// TestQQMusicPluginInIsolatedMock loads an externally provided QQ Music plugin
// only when MIXMUSIC_QQMUSIC_PLUGIN_DIR points at its folder, and replaces its
// public gateway with a local mock server. It never contacts QQ Music.
func TestQQMusicPluginInIsolatedMock(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_QQMUSIC_PLUGIN_DIR")
	if dir == "" {
		t.Skip("MIXMUSIC_QQMUSIC_PLUGIN_DIR not set")
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	indexJS, err := os.ReadFile(filepath.Join(dir, "index.js"))
	if err != nil {
		t.Fatal(err)
	}
	const mid = "0039MnYb0qxYhV"
	lrcB64 := base64.StdEncoding.EncodeToString([]byte("[00:01.50]故事的小黄花\n[00:05.00]从出生那年就飘着"))
	var likeLists atomic.Int32
	var injectFailure atomic.Bool
	var searched, resolved, gotLyrics atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if req, ok := body["req"].(map[string]any); ok && req["method"] == "DoSearchForQQMusicMobile" {
			if injectFailure.Load() {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			param, _ := req["param"].(map[string]any)
			if param["page_num"] == float64(2) {
				fmt.Fprint(w, `{"code":0,"req":{"code":0,"data":{"meta":{"sum":26},"body":{"item_song":[{"mid":"00000000000001","name":"Next"}]}}}}`)
				return
			}
			searched.Store(true)
			fmt.Fprintf(w, `{"code":0,"req":{"code":0,"data":{"meta":{"sum":26},"body":{"item_song":[{"mid":%q,"name":"晴天","singer":[{"name":"周杰伦"}],"album":{"name":"叶惠美","pmid":"000MkMni19ClKG"},"interval":269}]}}}}`, mid)
			return
		}
		if req, ok := body["req"].(map[string]any); ok {
			param, _ := req["param"].(map[string]any)
			switch req["method"] {
			case "get_radio_track":
				if param["id"] != float64(99) || r.Header.Get("Cookie") == "" {
					t.Error("missing private feed session")
				}
				fmt.Fprintf(w, `{"code":0,"req":{"code":0,"data":{"tracks":[{"mid":%q,"name":"Private"}]}}}`, mid)
				return
			case "GetSimilarSongs":
				if param["songid"] != float64(123) || r.Header.Get("Cookie") != "" {
					t.Error("wrong radio seed or sent private cookie")
				}
				fmt.Fprint(w, `{"code":0,"req":{"code":0,"data":{"vecSong":[{"track":{"mid":"00000000000003","name":"Related"}}]}}}`)
				return
			case "GetPlaylistByUin":
				if likeLists.Add(1) != 1 {
					t.Error("re-read the list on continuation")
				}
				fmt.Fprint(w, `{"code":0,"req":{"code":0,"data":{"v_playlist":[{"dirId":201,"tid":9,"dirName":"Likes"}]}}}`)
				return
			case "CgiGetDiss":
				if !strings.Contains(r.Header.Get("Cookie"), "qqmusic_uin=42") || param["disstid"] != float64(9) || param["song_num"] != float64(100) {
					t.Error("wrong account, target or page limit")
				}
				if param["song_begin"] == float64(0) {
					fmt.Fprintf(w, `{"code":0,"req":{"code":0,"data":{"total_song_num":3,"songlist":[{"mid":%q,"name":"First"},{"mid":"bad","name":"Bad"}]}}}`, mid)
				} else if param["song_begin"] == float64(2) {
					fmt.Fprint(w, `{"code":0,"req":{"code":0,"data":{"total_song_num":3,"songlist":[{"mid":"00000000000002","name":"Second"}]}}}`)
				} else {
					t.Error("wrong raw offset")
				}
				return
			case "get_song_detail_yqq":
				fmt.Fprintf(w, `{"code":0,"req":{"code":0,"data":{"track_info":{"mid":%q,"id":123}}}}`, mid)
				return
			case "GetNewCommentList":
				if param["BizId"] != "123" || r.Header.Get("Cookie") != "" {
					t.Error("wrong song or sent private cookie")
				}
				if param["LastCommentSeqNo"] == "seq" && param["PageNum"] == float64(1) {
					fmt.Fprint(w, `{"code":0,"req":{"code":0,"data":{"CommentList":{"Comments":[{"CmId":"2","Content":"Second"}]}}}}`)
				} else {
					fmt.Fprint(w, `{"code":0,"req":{"code":0,"data":{"CommentList":{"HasMore":1,"Comments":[{"CmId":"1","Content":"First","SeqNo":"seq"}]}}}}`)
				}
				return
			}
		}
		if req1, ok := body["req_1"].(map[string]any); ok && req1["method"] == "CgiGetVkey" {
			resolved.Store(true)
			fmt.Fprintf(w, `{"code":0,"req_0":{"data":{"track_info":{"name":"晴天","interval":269}}},"req_1":{"data":{"sip":["https://ws.stream.qqmusic.qq.com/"],"midurlinfo":[{"purl":"M800%s.mp3?vkey=test"}]}}}`, mid)
			return
		}
		if req0, ok := body["req_0"].(map[string]any); ok && req0["method"] == "GetPlayLyricInfo" {
			gotLyrics.Store(true)
			fmt.Fprintf(w, `{"code":0,"req_0":{"code":0,"data":{"lyric":%q,"trans":""}}}`, lrcB64)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	pluginJS := strings.ReplaceAll(string(indexJS), "https://u.y.qq.com/cgi-bin/musicu.fcg", srv.URL+"/cgi-bin/musicu.fcg")
	h := newTestHost(t)
	h.install("qqmusic", string(manifest), map[string]string{"index.js": pluginJS})
	if err := h.a.Services().Addons.StorageSet("qqmusic", "session", `{"uin":"42","key":"sample"}`); err != nil {
		t.Fatal(err)
	}
	h.enable("qqmusic")
	source := media.PluginSource("qqmusic", "qqmusic")
	h.wait("the qqmusic source", func() bool { return h.a.PluginSources().Has(source) })
	if len(h.SidebarItems()) != 0 || h.Page("/plugin/qqmusic/search") != nil {
		t.Fatal("the audio source added a standalone page")
	}
	if shelves, err := h.a.PluginSources().Home(t.Context(), source); err != nil || len(shelves) != 1 || shelves[0].Key != "for-you" || len(shelves[0].Items) != 1 || shelves[0].Items[0].Track.ID != media.ID(source, mid) {
		t.Fatalf("recommendations: %+v, %v", shelves, err)
	}
	likes, err := h.a.PluginSources().LikedFirst(t.Context(), source)
	if err != nil || len(likes.Tracks) != 1 || likes.Tracks[0].ID != media.ID(source, mid) || likes.Next == nil {
		t.Fatalf("liked: %+v, %v", likes, err)
	}
	rest, err := likes.Next(t.Context())
	if err != nil || len(rest.Tracks) != 1 || rest.Tracks[0].ID != media.ID(source, "00000000000002") || rest.Next != nil {
		t.Fatalf("next likes: %+v, %v", rest, err)
	}
	likeLists.Store(0)
	catalog := h.a.Services().Catalog
	head, err := catalog.PlaylistStart(t.Context(), media.ID(source, "list.42.9"))
	if err != nil || head.NextPage == nil || len(head.Tracks) != 1 || head.TrackCount != 3 {
		t.Fatalf("playlist start: %d, %v", len(head.Tracks), err)
	}
	done, err := catalog.ReadOn(t.Context(), head, nil)
	if err != nil || done.NextPage != nil || len(done.Tracks) != 2 || done.Tracks[1].ID != media.ID(source, "00000000000002") {
		t.Fatalf("playlist read: %d, %v", len(done.Tracks), err)
	}
	if err := h.a.PluginSources().SignOut(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	injectFailure.Store(true)
	_, err = h.a.PluginSources().Search(t.Context(), source, "probe")
	injectFailure.Store(false)
	var failure *SourceError
	if !errors.As(err, &failure) || failure.Code != "RATE_LIMITED" {
		t.Fatalf("source error: %v", err)
	}
	first, err := h.a.PluginSources().SearchCatalog(t.Context(), source, "晴天")
	tracks := first.Tracks
	if err != nil || len(tracks) != 1 || !searched.Load() {
		t.Fatalf("search = %+v, %v, searched=%v", tracks, err, searched.Load())
	}
	if first.NextTracks == nil {
		t.Fatal("missing next page")
	}
	next, err := first.NextTracks(t.Context())
	if err != nil || len(next.Tracks) != 1 || next.Tracks[0].ID != media.ID(source, "00000000000001") || next.NextTracks != nil {
		t.Fatalf("next page: %+v, %v", next, err)
	}
	track := tracks[0]
	if shelves, err := h.a.PluginSources().Home(t.Context(), source); err != nil || len(shelves) != 0 {
		t.Fatalf("signed-out home: %+v, %v", shelves, err)
	}
	if related, err := h.a.PluginSources().Radio(t.Context(), source, track); err != nil || len(related) != 1 || related[0].ID != media.ID(source, "00000000000003") {
		t.Fatalf("radio: %+v, %v", related, err)
	}
	comments, err := h.a.PluginSources().TrackComments(t.Context(), track)
	if err != nil || len(comments.Items) != 1 || comments.Items[0].Text != "First" || comments.Next == nil {
		t.Fatalf("comments: %+v %v", comments, err)
	}
	more, err := comments.Next(t.Context())
	if err != nil || len(more.Items) != 1 || more.Items[0].Text != "Second" || more.Next != nil {
		t.Fatalf("more comments: %+v %v", more, err)
	}

	if track.ID != "pl:qqmusic/qqmusic:"+mid || track.Title != "晴天" || track.DurationMs != 269000 ||
		len(track.Artwork) != 1 || track.Artwork[0].URL != "https://y.gtimg.cn/music/photo_new/T002R300x300M000000MkMni19ClKG.jpg" {
		t.Fatalf("track = %+v", track)
	}
	prepared, err := h.a.Services().Player.PrepareStream(t.Context(), track)
	if err != nil || !resolved.Load() {
		t.Fatalf("prepare = %+v, %v, resolved=%v", prepared, err, resolved.Load())
	}
	token := prepared.URL[strings.LastIndex(prepared.URL, "/")+1:]
	held, ok := h.a.PluginSources().Held(token)
	if !ok || held.Audio.Quality.Tier != "high" || held.Audio.URL != "https://ws.stream.qqmusic.qq.com/M800"+mid+".mp3?vkey=test" || held.Audio.Headers["Referer"] != "https://y.qq.com/" {
		t.Fatalf("held = %+v, ok=%v", held, ok)
	}
	lyr, ok, err := h.a.PluginSources().Lyrics(t.Context(), track)
	if err != nil || !ok || !gotLyrics.Load() || !lyr.Synced || len(lyr.Lines) != 2 || lyr.Lines[0].Text != "故事的小黄花" {
		t.Fatalf("lyrics = %+v, ok=%v, %v, gotLyrics=%v", lyr, ok, err, gotLyrics.Load())
	}
	h.enable()
	h.wait("the qqmusic source to stop", func() bool { return !h.a.PluginSources().Has(source) })
	if _, ok := h.a.PluginSources().Held(token); ok {
		t.Fatal("held audio survived plugin disable")
	}
}
