package kugou

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The answer below is made up: a short page with a structured singer list, a
// joined singer name, a repeated hash in another case, a record without a
// usable hash and one that is not a record at all.
const searchAnswer = `{"status":1,"error_code":0,"error_msg":"","data":{"total":3,"lists":[
 {"SongName":"示例曲甲","SingerName":"示例歌手、第二位",
  "Singers":[{"name":"示例歌手"},{"name":"  "},{"name":"示例歌手"}],
  "AlbumName":"示例专辑","AlbumID":12345,
  "FileHash":"0123456789abcdef0123456789abcdef",
  "MixSongID":"900001","Audioid":800001,"Duration":256,
  "Image":"http://imge.kugou.com/stdmusic/{size}/cover.jpg","Privilege":8},
 {"SongName":"示例曲乙","SingerName":"歌手甲、歌手乙、歌手甲",
  "FileHash":"fedcba9876543210fedcba9876543210",
  "MixSongID":900002,"Audioid":"800002","Duration":"199","Privilege":"0"},
 {"SongName":"示例曲甲（另一份）","FileHash":"0123456789ABCDEF0123456789ABCDEF","Duration":256},
 {"SongName":"no usable hash","FileHash":"short"},
 "not a record"
]}}`

func TestSearch(t *testing.T) {
	var query map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/song_search_v2" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent")
		}
		query = make(map[string]string, len(r.URL.Query()))
		for k := range r.URL.Query() {
			query[k] = r.URL.Query().Get(k)
		}
		_, _ = w.Write([]byte(searchAnswer))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL + "/song_search_v2"}
	songs, err := c.Search(context.Background(), "  示例曲甲  ", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 {
		t.Fatalf("songs = %d, want 2: %+v", len(songs), songs)
	}

	want := map[string]string{
		"keyword": "示例曲甲", "page": "1", "pagesize": "5",
		"platform": "WebFilter", "userid": "0", "clientver": "2000",
		"iscorrection": "1", "privilege_filter": "0", "filter": "10",
	}
	for k, v := range want {
		if query[k] != v {
			t.Errorf("query[%s] = %q, want %q", k, query[k], v)
		}
	}

	first := songs[0]
	if first.Hash != "0123456789ABCDEF0123456789ABCDEF" {
		t.Errorf("hash = %q", first.Hash)
	}
	if first.Title != "示例曲甲" || first.Album != "示例专辑" || first.AlbumID != "12345" {
		t.Errorf("song = %+v", first)
	}
	if first.DurationMS != 256000 || first.Privilege != 8 {
		t.Errorf("duration/privilege = %d/%d", first.DurationMS, first.Privilege)
	}
	if first.MixID != "900001" || first.AudioID != "800001" {
		t.Errorf("ids = %q/%q", first.MixID, first.AudioID)
	}
	if first.Artwork != "https://imge.kugou.com/stdmusic/480/cover.jpg" {
		t.Errorf("artwork = %q", first.Artwork)
	}
	if len(first.Singers) != 1 || first.Singers[0] != "示例歌手" {
		t.Errorf("singers = %v", first.Singers)
	}

	second := songs[1]
	if second.Hash != "FEDCBA9876543210FEDCBA9876543210" {
		t.Errorf("hash = %q", second.Hash)
	}
	if second.DurationMS != 199000 || second.Privilege != 0 {
		t.Errorf("duration/privilege = %d/%d", second.DurationMS, second.Privilege)
	}
	if second.AlbumID != "" || second.Artwork != "" {
		t.Errorf("album/artwork = %q/%q", second.AlbumID, second.Artwork)
	}
	if second.MixID != "900002" || second.AudioID != "800002" {
		t.Errorf("ids = %q/%q", second.MixID, second.AudioID)
	}
	if len(second.Singers) != 2 || second.Singers[0] != "歌手甲" || second.Singers[1] != "歌手乙" {
		t.Errorf("singers = %v", second.Singers)
	}
}

func TestSearchClampsThePage(t *testing.T) {
	cases := []struct {
		limit int
		want  string
	}{
		{0, "1"},
		{-3, "1"},
		{7, "7"},
		{99, "10"},
	}
	for _, tc := range cases {
		var got string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.URL.Query().Get("pagesize")
			_, _ = w.Write([]byte(`{"status":1,"data":{"lists":[]}}`))
		}))
		c := &Client{BaseURL: srv.URL}
		songs, err := c.Search(context.Background(), "示例", tc.limit)
		srv.Close()
		if err != nil {
			t.Fatalf("limit %d: %v", tc.limit, err)
		}
		if got != tc.want {
			t.Errorf("limit %d: pagesize = %q, want %q", tc.limit, got, tc.want)
		}
		if len(songs) != 0 {
			t.Errorf("limit %d: songs = %d", tc.limit, len(songs))
		}
	}
}

func TestSearchRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":0,"error_code":20010,"error_msg":"参数错误","data":[]}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	_, err := c.Search(context.Background(), "示例", 5)
	var refusal *Error
	if !errors.As(err, &refusal) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if refusal.Code != 20010 || refusal.Message != "参数错误" {
		t.Errorf("refusal = %+v", refusal)
	}
	if !strings.Contains(refusal.Error(), "20010") {
		t.Errorf("Error() = %q", refusal.Error())
	}
}

func TestSearchTransportFailures(t *testing.T) {
	cases := []struct {
		name string
		code int
		body string
		want string
	}{
		{"http error", http.StatusBadGateway, `{"status":1}`, "HTTP 502"},
		{"malformed json", http.StatusOK, `{"status":1,"data":`, "reading the answer"},
		{"missing status", http.StatusOK, `{"error_code":123}`, "missing response status"},
		{"missing body", http.StatusOK, `{"status":1}`, "missing search body"},
		{"wrong body shape", http.StatusOK, `{"status":1,"data":[]}`, "reading the search page"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := &Client{BaseURL: srv.URL}
			_, err := c.Search(context.Background(), "示例", 5)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			var refusal *Error
			if errors.As(err, &refusal) {
				t.Errorf("transport failure reported as a refusal: %v", err)
			}
		})
	}
}

func TestSearchEmptyPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":1,"error_code":0,"data":{"total":0,"lists":[]}}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	songs, err := c.Search(context.Background(), "没有这首", 10)
	if err != nil {
		t.Fatal(err)
	}
	if songs == nil || len(songs) != 0 {
		t.Fatalf("songs = %#v, want an empty slice", songs)
	}
}

func TestSearchBlankQueryAsksNothing(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"status":1,"data":{"lists":[]}}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	songs, err := c.Search(context.Background(), "   ", 10)
	if err != nil || songs != nil {
		t.Fatalf("songs/err = %v/%v", songs, err)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}

func TestSearchCanceled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":1,"data":{"lists":[]}}`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := &Client{BaseURL: srv.URL}
	if _, err := c.Search(ctx, "示例", 5); err == nil {
		t.Fatal("a canceled search returned no error")
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`{"status":1,"data":{"lists":[]}}`))
	}))
	defer slow.Close()
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	c = &Client{BaseURL: slow.URL}
	_, err := c.Search(ctx, "示例", 5)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
}

func TestSearchOversizedAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(make([]byte, bodyCap+16))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	_, err := c.Search(context.Background(), "示例", 5)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("err = %v, want a size error", err)
	}
}

func TestSearchOrderAndLimitCut(t *testing.T) {
	body := map[string]any{
		"status": 1,
		"data": map[string]any{"lists": []any{
			map[string]any{"SongName": "一", "FileHash": strings.Repeat("1", 32)},
			map[string]any{"SongName": "二", "FileHash": strings.Repeat("2", 32)},
			map[string]any{"SongName": "三", "FileHash": strings.Repeat("3", 32)},
		}},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	songs, err := c.Search(context.Background(), "示例", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 || songs[0].Title != "一" || songs[1].Title != "二" {
		t.Fatalf("songs = %+v", songs)
	}
}

func TestArtworkURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"http://imge.kugou.com/stdmusic/{size}/a.jpg", "https://imge.kugou.com/stdmusic/480/a.jpg"},
		{"https://imge.kugou.com/stdmusic/{size}/a.jpg?x=1", "https://imge.kugou.com/stdmusic/480/a.jpg?x=1"},
		{" imge.kugou.com/stdmusic/{size}/a.jpg ", "imge.kugou.com/stdmusic/480/a.jpg"},
	}
	for _, tc := range cases {
		if got := artworkURL(tc.in); got != tc.want {
			t.Errorf("artworkURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeHash(t *testing.T) {
	cases := []struct{ in, want string }{
		{strings.Repeat("ab", 16), strings.Repeat("AB", 16)},
		{" " + strings.Repeat("A", 32) + " ", strings.Repeat("A", 32)},
		{strings.Repeat("g", 32), ""},
		{strings.Repeat("A", 31), ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := normalizeHash(tc.in); got != tc.want {
			t.Errorf("normalizeHash(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSearchPageWalksPages(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Query().Get("page")+"/"+r.URL.Query().Get("pagesize"))
		page := r.URL.Query().Get("page")
		title := "第" + page + "页"
		hash := strings.Repeat(page, 32)
		body, err := json.Marshal(map[string]any{
			"status": 1,
			"data": map[string]any{"total": 12, "lists": []any{
				map[string]any{"SongName": title, "FileHash": hash,
					"Singers": []any{map[string]any{"name": "示例歌手"}}, "Duration": 200},
			}},
		})
		if err != nil {
			t.Errorf("marshal: %v", err)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	for _, want := range []struct {
		page int
		size int
	}{{1, 5}, {2, 5}, {3, 7}} {
		p, err := c.SearchPage(context.Background(), "示例", want.page, want.size)
		if err != nil {
			t.Fatalf("page %d: %v", want.page, err)
		}
		if p.Page != want.page || p.PageSize != want.size || p.Total != 12 {
			t.Errorf("page %d: page/size/total = %d/%d/%d", want.page, p.Page, p.PageSize, p.Total)
		}
		if len(p.Songs) != 1 || p.Songs[0].Title != "第"+strconv.Itoa(want.page)+"页" {
			t.Errorf("page %d: songs = %+v", want.page, p.Songs)
		}
	}
	wantAsked := []string{"1/5", "2/5", "3/7"}
	if strings.Join(asked, ",") != strings.Join(wantAsked, ",") {
		t.Errorf("asked = %v, want %v", asked, wantAsked)
	}
}

func TestSearchPageClampsPage(t *testing.T) {
	cases := []struct {
		page int
		want string
	}{
		{0, "1"},
		{-4, "1"},
		{1, "1"},
		{9, "9"},
	}
	for _, tc := range cases {
		var got string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.URL.Query().Get("page")
			_, _ = w.Write([]byte(`{"status":1,"data":{"total":0,"lists":[]}}`))
		}))
		c := &Client{BaseURL: srv.URL}
		p, err := c.SearchPage(context.Background(), "示例", tc.page, 99)
		srv.Close()
		if err != nil {
			t.Fatalf("page %d: %v", tc.page, err)
		}
		if got != tc.want || p.Page != int(mustAtoi(tc.want)) || p.PageSize != 10 {
			t.Errorf("page %d: asked %q, page/size = %d/%d", tc.page, got, p.Page, p.PageSize)
		}
	}
}

func mustAtoi(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		panic(err)
	}
	return n
}

// Kugou answered page 999 of a 480-result query with total=0, so an empty
// page must be an empty result, not a refusal and not a promise of more.
func TestSearchPagePastTheEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":1,"error_code":0,"data":{"total":0,"lists":[]}}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	p, err := c.SearchPage(context.Background(), "示例", 9, 10)
	if err != nil {
		t.Fatal(err)
	}
	if p.Songs == nil || len(p.Songs) != 0 {
		t.Fatalf("songs = %#v, want an empty slice", p.Songs)
	}
	if p.Total != 0 || p.Page != 9 {
		t.Errorf("total/page = %d/%d", p.Total, p.Page)
	}
}

func TestSearchPageDistinguishesVersions(t *testing.T) {
	body := `{"status":1,"data":{"total":3,"lists":[
	 {"SongName":"同名曲","SingerName":"歌手甲","AlbumName":"专辑甲",
	  "FileHash":"11111111111111111111111111111111","Duration":256,"MixSongID":"1"},
	 {"SongName":"同名曲","SingerName":"歌手乙","AlbumName":"专辑乙",
	  "FileHash":"22222222222222222222222222222222","Duration":199,"MixSongID":"2"},
	 {"SongName":"同名曲","SingerName":"歌手甲","AlbumName":"专辑甲",
	  "FileHash":"11111111111111111111111111111111","Duration":256}
	]}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	p, err := c.SearchPage(context.Background(), "同名曲", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Songs) != 2 {
		t.Fatalf("songs = %d, want two versions: %+v", len(p.Songs), p.Songs)
	}
	if p.Songs[0].Hash == p.Songs[1].Hash ||
		p.Songs[0].Singers[0] == p.Songs[1].Singers[0] ||
		p.Songs[0].DurationMS == p.Songs[1].DurationMS ||
		p.Songs[0].Album == p.Songs[1].Album {
		t.Errorf("versions not told apart: %+v", p.Songs)
	}
}

func TestSearchPageBlankQueryAsksNothing(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"status":1,"data":{"total":0,"lists":[]}}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	p, err := c.SearchPage(context.Background(), "  ", 2, 5)
	if err != nil || p.Songs != nil {
		t.Fatalf("songs/err = %v/%v", p.Songs, err)
	}
	if p.Page != 2 || p.PageSize != 5 || p.Total != 0 {
		t.Errorf("page = %+v", p)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}
