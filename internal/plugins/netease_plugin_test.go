package plugins

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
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
	var injectFailure, nextPage atomic.Bool
	var searched, resolved, gotLyrics, gotRadio, gotSuggestion atomic.Bool
	var weapiOK, eapiOK atomic.Bool
	var commentsRead atomic.Int32
	var pagedLikes atomic.Bool
	var likeLists, likeDetails atomic.Int32
	var changes atomic.Int32
	var confirmations atomic.Int32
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
		case "/weapi/login/qrcode/unikey", "/eapi/login/qrcode/unikey":
			fmt.Fprint(w, `{"code":200,"unikey":"mock-key"}`)
		case "/weapi/login/qrcode/client/login", "/eapi/login/qrcode/client/login":
			http.SetCookie(w, &http.Cookie{Name: "MUSIC_U", Value: "mock-session"})
			fmt.Fprint(w, `{"code":803}`)
		case "/weapi/w/nuser/account/get":
			if c, err := r.Cookie("MUSIC_U"); err != nil || c.Value != "mock-session" {
				fmt.Fprint(w, `{"code":301}`)
				return
			}
			fmt.Fprint(w, `{"code":200,"profile":{"userId":7,"nickname":"Listener","vipType":1,"avatarUrl":"https://p1.music.126.net/avatar.jpg"}}`)
		case "/weapi/radio/like":
			if c, err := r.Cookie("MUSIC_U"); err != nil || c.Value != "mock-session" {
				fmt.Fprint(w, `{"code":301}`)
				return
			}
			changes.Add(1)
			fmt.Fprint(w, `{"code":200}`)
		case "/weapi/song/like/get":
			if c, err := r.Cookie("MUSIC_U"); err != nil || c.Value != "mock-session" {
				fmt.Fprint(w, `{"code":301}`)
				return
			}
			confirmations.Add(1)
			if changes.Load() == 1 {
				fmt.Fprint(w, `{"code":200,"ids":[]}`)
			} else {
				fmt.Fprintf(w, `{"code":200,"ids":[%s]}`, songID)
			}
		case "/weapi/v1/resource/comments/R_SO_4_" + songID:
			if _, err := r.Cookie("MUSIC_U"); err == nil {
				t.Error("sent private cookie")
			}
			if commentsRead.Add(1) == 1 {
				fmt.Fprint(w, `{"code":200,"more":true,"comments":[{"commentId":1,"content":"First"}]}`)
			} else {
				fmt.Fprint(w, `{"code":200,"comments":[{"commentId":2,"content":"Second"}]}`)
			}
		case "/weapi/v3/discovery/recommend/songs":
			fmt.Fprintf(w, `{"code":200,"data":{"dailySongs":[{"id":%s,"name":"Daily","ar":[{"name":"Artist"}],"dt":269000}]}}`, songID)
		case "/weapi/v1/discovery/recommend/resource":
			fmt.Fprint(w, `{"code":200,"recommend":[]}`)
		case "/weapi/toplist":
			fmt.Fprint(w, `{"code":200,"list":[]}`)
		case "/weapi/user/playlist":
			fmt.Fprint(w, `{"code":200,"playlist":[{"id":100,"name":"Favorites","trackCount":1,"creator":{"userId":7,"nickname":"Listener"}}]}`)
		case "/weapi/playlist/list":
			fmt.Fprint(w, `{"code":200,"playlists":[{"id":100}]}`)
		case "/weapi/v6/playlist/detail":
			if pagedLikes.Load() {
				if _, err := r.Cookie("MUSIC_U"); err != nil {
					t.Error("missing session")
				}
				if likeLists.Add(1) != 1 {
					t.Error("re-read the ID list on continuation")
				}
				var ids []string
				for i := 1; i <= 101; i++ {
					ids = append(ids, fmt.Sprintf(`{"id":%d}`, i))
				}
				fmt.Fprintf(w, `{"code":200,"playlist":{"id":100,"trackIds":[%s]}}`, strings.Join(ids, ","))
				return
			}

			if changes.Load() == 1 {
				fmt.Fprint(w, `{"code":200,"playlist":{"id":100,"name":"Favorites","trackCount":0,"trackIds":[]}}`)
				return
			}
			fmt.Fprintf(w, `{"code":200,"playlist":{"id":100,"name":"Favorites","trackCount":1,"trackIds":[{"id":%s}]}}`, songID)
		case "/weapi/v3/song/detail":
			if pagedLikes.Load() {
				n := likeDetails.Add(1)
				lo, hi := 1, 100
				if n == 2 {
					lo, hi = 101, 101
				}
				var rows []string
				for i := hi; i >= lo; i-- {
					rows = append(rows, fmt.Sprintf(`{"id":%d,"name":"Row %d"}`, i, i))
				}
				fmt.Fprintf(w, `{"code":200,"songs":[%s]}`, strings.Join(rows, ","))
				return
			}

			fmt.Fprintf(w, `{"code":200,"songs":[{"id":%s,"name":"晴天","ar":[{"name":"周杰伦"}],"dt":269000}],"privileges":[{"id":%s,"pl":320000}]}`, songID, songID)
		case "/weapi/cloudsearch/get/web":
			if injectFailure.Load() {
				fmt.Fprint(w, `{"code":301}`)
				return
			}
			if nextPage.Load() {
				fmt.Fprint(w, `{"code":200,"result":{"songCount":2,"songs":[{"id":999,"name":"Next","al":{"id":1}}]}}`)
				return
			}
			searched.Store(true)
			weapiOK.Store(formErr == nil && values.Get("params") != "" && len(values.Get("encSecKey")) == 256)
			fmt.Fprintf(w, `{"code":200,"result":{"songCount":2,"songs":[{"id":%s,"name":"晴天","ar":[{"id":6452,"name":"周杰伦"}],"al":{"id":18900,"name":"叶惠美","picUrl":"https://p1.music.126.net/cover.jpg"},"dt":269000}]}}`, songID)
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
	// Redirect the transport while keeping the provider-issued HTTPS QR URL.
	pluginJS = strings.ReplaceAll(pluginJS, "(options.baseUrl || ORIGIN)", fmt.Sprintf("%q", srv.URL))
	pluginJS = strings.ReplaceAll(pluginJS, "https://interface.music.163.com", srv.URL)
	pluginJS = strings.ReplaceAll(pluginJS, "https://interfacepc.music.163.com", srv.URL)
	h := newTestHost(t)
	h.install("netease", string(manifest), map[string]string{"index.js": pluginJS})
	h.enable("netease")
	source := media.PluginSource("netease", "netease")
	reg := h.a.PluginSources()
	h.wait("the netease source", func() bool { return reg.Has(source) })
	if len(h.SidebarItems()) != 0 || h.Page("/plugin/netease/search") != nil || h.Page("/plugin/netease/roam") != nil {
		t.Fatal("the audio source added a standalone page")
	}
	ctx := t.Context()
	if account, err := reg.Account(ctx, source); err != nil || account.SignedIn {
		t.Fatalf("initial account = %+v, %v", account, err)
	}
	entry, _ := reg.Get(source)
	qr, err := reg.QRStart(ctx, source, entry.Generation)
	if err != nil || qr.URL != "https://music.163.com/login?codekey=mock-key" || qr.Key != "mock-key" {
		t.Fatalf("QR start = %+v, %v", qr, err)
	}
	if result, err := reg.QRPoll(ctx, source, entry.Generation, qr.Key); err != nil || result.Status != pluginsources.QRSignedIn {
		t.Fatalf("QR poll = %+v, %v", result, err)
	}
	if account, err := reg.Account(ctx, source); err != nil || !account.SignedIn || account.Name != "Listener" || account.Benefit != "VIP" || account.Avatar == "" {
		t.Fatalf("signed-in account = %+v, %v", account, err)
	}
	shelves, err := reg.Home(ctx, source)
	if err != nil || len(shelves) != 2 || shelves[0].Key != "recommend" || shelves[1].Key != "for-you" || len(shelves[1].Items) != 1 || shelves[1].Items[0].Track.ID != media.ID(source, songID) {
		t.Fatalf("daily: %+v, %v", shelves, err)
	}
	lists, err := reg.PersonalPlaylists(ctx, source)
	if err != nil || len(lists) != 1 || lists[0].ID != media.ID(source, "100") || !lists[0].Mine {
		t.Fatalf("personal playlists = %+v, %v", lists, err)
	}
	id := media.ID(source, songID)
	p, err := h.a.Services().Catalog.Playlist(ctx, lists[0].ID)
	if err != nil || len(p.Tracks) != 1 || p.Tracks[0].ID != id {
		t.Fatalf("native playlist detail = %+v, %v", p, err)
	}
	if tracks, err := reg.Liked(ctx, source); err != nil || len(tracks) != 1 || tracks[0].ID != id {
		t.Fatalf("liked = %+v, %v", tracks, err)
	}
	pagedLikes.Store(true)
	likes, err := reg.LikedFirst(ctx, source)
	if err != nil || len(likes.Tracks) != 100 || likes.Tracks[0].ID != media.ID(source, "1") || likes.Next == nil || likeDetails.Load() != 1 {
		t.Fatalf("first likes: %d tracks, %v", len(likes.Tracks), err)
	}
	rest, err := likes.Next(ctx)
	if err != nil || len(rest.Tracks) != 1 || rest.Tracks[0].ID != media.ID(source, "101") || rest.Next != nil || likeDetails.Load() != 2 {
		t.Fatalf("next likes: %d tracks, %v", len(rest.Tracks), err)
	}
	likeLists.Store(0)
	likeDetails.Store(0)
	catalog := h.a.Services().Catalog
	head, err := catalog.PlaylistStart(ctx, media.ID(source, "100"))
	if err != nil || head.NextPage == nil || len(head.Tracks) != 100 || head.TrackCount != 101 || likeDetails.Load() != 1 {
		t.Fatalf("playlist start: %d, %v", len(head.Tracks), err)
	}
	done, err := catalog.ReadOn(ctx, head, nil)
	if err != nil || done.NextPage != nil || len(done.Tracks) != 101 || done.Tracks[100].ID != media.ID(source, "101") || likeDetails.Load() != 2 {
		t.Fatalf("playlist read: %d, %v", len(done.Tracks), err)
	}
	pagedLikes.Store(false)
	if tags, err := reg.Tags(ctx, source); err != nil || !slices.Contains(tags, "摇滚") {
		t.Fatalf("tags = %+v, %v", tags, err)
	}
	if tracks, err := reg.Roam(ctx, source, "摇滚"); err != nil || len(tracks) != 1 || tracks[0].ID != id {
		t.Fatalf("roam = %+v, %v", tracks, err)
	}
	injectFailure.Store(true)
	_, err = h.a.PluginSources().Search(t.Context(), source, "probe")
	injectFailure.Store(false)
	var failure *SourceError
	if !errors.As(err, &failure) || failure.Code != "AUTH_EXPIRED" {
		t.Fatalf("source error: %v", err)
	}
	first, err := h.a.PluginSources().SearchCatalog(t.Context(), source, "晴天")
	tracks := first.Tracks
	if err != nil || len(tracks) != 1 || !searched.Load() || !weapiOK.Load() {
		t.Fatalf("search = %+v, %v, searched=%v weapi=%v", tracks, err, searched.Load(), weapiOK.Load())
	}
	if first.NextTracks == nil {
		t.Fatal("missing next page")
	}
	nextPage.Store(true)
	next, err := first.NextTracks(t.Context())
	nextPage.Store(false)
	if err != nil || len(next.Tracks) != 1 || next.Tracks[0].ID != media.ID(source, "999") || next.NextTracks != nil {
		t.Fatalf("next page: %+v, %v", next, err)
	}
	track := tracks[0]
	comments, err := h.a.PluginSources().TrackComments(t.Context(), track)
	if err != nil || len(comments.Items) != 1 || comments.Items[0].Text != "First" || comments.Next == nil {
		t.Fatalf("comments: %+v %v", comments, err)
	}
	more, err := comments.Next(t.Context())
	if err != nil || len(more.Items) != 1 || more.Items[0].Text != "Second" || more.Next != nil {
		t.Fatalf("more comments: %+v %v", more, err)
	}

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
	if err != nil || !has || !gotLyrics.Load() || !l.Synced || len(l.Lines) != 2 || l.Lines[0].Text != "故事的小黄花" || l.Lines[0].Translation != "Little yellow flower" {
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
	// Older external fixtures expose only the read-only library.
	if entry.CanSetLiked {
		shown, err := reg.Account(ctx, source)
		if err != nil || shown.ID != "7" {
			t.Fatalf("account identity: %v", err)
		}
		for _, liked := range []bool{false, true} {
			grant, err := reg.AllowLikes(source, shown)
			if err != nil {
				t.Fatal(err)
			}
			if err := reg.SetLiked(ctx, grant, track, liked); err != nil {
				t.Fatal(err)
			}
			reg.ReleaseLikes(grant)
			got, err := reg.Liked(ctx, source)
			if err != nil || (liked && (len(got) != 1 || got[0].ID != id)) || (!liked && len(got) != 0) {
				t.Fatalf("refresh after liked=%v: %+v, %v", liked, got, err)
			}
			if err := reg.SetLiked(ctx, grant, track, liked); err != pluginsources.ErrLikeConsent {
				t.Fatalf("reused approval: %v", err)
			}
		}
		if changes.Load() != 2 || confirmations.Load() != 2 {
			t.Fatalf("got %d favorite requests and %d confirmations", changes.Load(), confirmations.Load())
		}
	}
	resolvedBeforeSignOut, err := reg.Resolve(ctx, track)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.SignOut(ctx, source); err != nil {
		t.Fatal(err)
	}
	if account, err := reg.Account(ctx, source); err != nil || account.SignedIn {
		t.Fatalf("signed-out account = %+v, %v", account, err)
	}
	if _, ok := reg.Held(token); ok {
		t.Fatal("held audio survived sign-out")
	}
	if _, err := reg.Hold(track, resolvedBeforeSignOut); err == nil {
		t.Fatal("audio resolved under the signed-out account could still be held")
	}
	h.enable()
	h.wait("the netease source to stop", func() bool { return !h.a.PluginSources().Has(source) })
	if _, ok := h.a.PluginSources().Held(token); ok {
		t.Fatal("held audio survived plugin disable")
	}
}
