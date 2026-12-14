package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

const searchAnswer = `{"code":0,"req":{"code":0,"data":{"body":{"item_song":[
 {"mid":"0039MnYb0qxYhV","id":97773,"name":"晴天","title":"晴天","interval":269,
  "singer":[{"mid":"0025NhlN2yWrP4","name":"周杰伦"}],
  "album":{"mid":"000MkMni19ClKG","name":"叶惠美"}},
 {"mid":"0027oMO61wWi55","id":718475,"name":"发如雪","interval":"299",
  "singer":[{"name":"周杰伦"},{"name":"  "}],
  "album":{"mid":"0024bjiL2aocxT","name":"十一月的萧邦"}},
 {"mid":"0039MnYb0qxYhV","name":"晴天 (repeat)"},
 {"id":1,"name":"no mid here"},
 {"mid":"","name":"empty mid"}
]}}}}`

func TestSearch(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/cgi-bin/musicu.fcg" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("request body: %v", err)
		}
		io.WriteString(w, searchAnswer)
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL + "/cgi-bin/musicu.fcg"}
	songs, err := c.Search(context.Background(), "  晴天  ", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 {
		t.Fatalf("songs = %d, want 2: %+v", len(songs), songs)
	}
	req := got["req"].(map[string]any)
	if req["module"] != "music.search.SearchCgiService" || req["method"] != "DoSearchForQQMusicMobile" {
		t.Errorf("req = %v", req)
	}
	p := req["param"].(map[string]any)
	if p["query"] != "晴天" || p["num_per_page"] != float64(5) || p["page_num"] != float64(1) {
		t.Errorf("param = %v", p)
	}

	first := songs[0]
	if first.MID != "0039MnYb0qxYhV" || first.Title != "晴天" || first.Album != "叶惠美" || first.AlbumMID != "000MkMni19ClKG" {
		t.Errorf("song = %+v", first)
	}
	if first.URL != "https://y.qq.com/n/ryqq/songDetail/0039MnYb0qxYhV" {
		t.Errorf("url = %q", first.URL)
	}
	if first.Artwork != "https://y.qq.com/music/photo_new/T002R300x300M000000MkMni19ClKG.jpg" {
		t.Errorf("artwork = %q", first.Artwork)
	}
	if first.DurationMS != 269000 || len(first.Singers) != 1 || first.Singers[0] != "周杰伦" {
		t.Errorf("song = %+v", first)
	}
	if second := songs[1]; second.MID != "0027oMO61wWi55" || second.DurationMS != 299000 || len(second.Singers) != 1 {
		t.Errorf("second = %+v", second)
	}
}

func TestSearchCounts(t *testing.T) {
	for _, tc := range []struct{ limit, want int }{{0, 1}, {-3, 1}, {7, 7}, {500, maxPerPage}} {
		if got := clampLimit(tc.limit); got != tc.want {
			t.Errorf("limit %d = %d, want %d", tc.limit, got, tc.want)
		}
		if got := searchRequest("晴天", clampLimit(tc.limit)).Req.Param.NumPerPage; got != tc.want {
			t.Errorf("request page size %d, want %d", got, tc.want)
		}
	}
}

func TestSearchBlankQuery(t *testing.T) {
	c := &Client{BaseURL: "http://example.invalid/", HTTP: &http.Client{Transport: failTransport{t}}}
	songs, err := c.Search(context.Background(), " \t ", 10)
	if err != nil || songs != nil {
		t.Fatalf("songs = %v, err = %v", songs, err)
	}
}

type failTransport struct{ t *testing.T }

func (f failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Error("a blank query asked QQ Music")
	return nil, errors.New("no")
}

func TestSearchRefused(t *testing.T) {
	srv := answerServer(t, `{"code":0,"req":{"code":2001,"data":{"body":{}}}}`)
	defer srv.Close()
	_, err := (&Client{BaseURL: srv.URL}).Search(context.Background(), "晴天", 5)
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("err = %v, want ErrRefused", err)
	}
}

func TestSearchBadCodes(t *testing.T) {
	for _, body := range []string{
		`{}`, `{"code":0,"req":{"code":0}}`,
		`{"code":500,"req":{"code":0}}`,
		`{"code":0,"req":{"code":500003}}`,
	} {
		srv := answerServer(t, body)
		_, err := (&Client{BaseURL: srv.URL}).Search(context.Background(), "晴天", 5)
		srv.Close()
		if err == nil || errors.Is(err, ErrRefused) {
			t.Errorf("body %s: err = %v", body, err)
		}
	}
}

func TestSearchMalformedAnswer(t *testing.T) {
	srv := answerServer(t, `{"code":0,"req":`)
	defer srv.Close()
	if _, err := (&Client{BaseURL: srv.URL}).Search(context.Background(), "晴天", 5); err == nil {
		t.Fatal("malformed answer accepted")
	}
}

func TestSearchEmptyAnswer(t *testing.T) {
	srv := answerServer(t, `{"code":0,"req":{"code":0,"data":{"body":{"meta":{"sum":0}}}}}`)
	defer srv.Close()
	songs, err := (&Client{BaseURL: srv.URL}).Search(context.Background(), "zzzzqqqqnope", 5)
	if err != nil || len(songs) != 0 {
		t.Fatalf("songs = %v, err = %v", songs, err)
	}
}

func TestSearchHTTPStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusForbidden)
	}))
	defer srv.Close()
	if _, err := (&Client{BaseURL: srv.URL}).Search(context.Background(), "晴天", 5); err == nil {
		t.Fatal("HTTP 403 accepted")
	}
}

func TestSearchCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	srv := answerServer(t, searchAnswer)
	defer srv.Close()
	if _, err := (&Client{BaseURL: srv.URL}).Search(ctx, "晴天", 5); err == nil {
		t.Fatal("cancelled search succeeded")
	}
}

func answerServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, body)
	}))
}
