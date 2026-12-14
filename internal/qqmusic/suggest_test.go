package qqmusic

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const suggestBody = `{"code":0,"data":{"song":{"itemlist":[
 {"mid":"004Fy3wu3A1gHG","name":"春日影","singer":"MyGO!!!!!"},
 {"mid":"004Fy3wu3A1gHG","name":"春日影 (repeat)","singer":"MyGO!!!!!"},
 {"mid":"0001","name":"   ","singer":"nobody"},
 {"mid":"bad mid!","name":"invalid"},
 {"name":"no mid"}
]}}}`

// toServer is a transport that sends every request to srv instead.
type toServer struct{ srv *httptest.Server }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	u, err := url.Parse(t.srv.URL)
	if err != nil {
		return nil, err
	}
	r = r.Clone(r.Context())
	r.URL.Scheme = u.Scheme
	r.URL.Host = u.Host
	return t.srv.Client().Transport.RoundTrip(r)
}

func TestSuggest(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		if r.Method != http.MethodGet || r.URL.Path != "/splcloud/fcgi-bin/smartbox_new.fcg" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Write([]byte(suggestBody))
	}))
	defer srv.Close()

	c := &Client{HTTP: &http.Client{Transport: toServer{srv}}}
	songs, err := c.Suggest(context.Background(), "  春日影  ", 5)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("no request")
	}
	if q := got.URL.Query(); q.Get("key") != "春日影" || q.Get("format") != "json" {
		t.Errorf("query = %v", got.URL.RawQuery)
	}
	if len(songs) != 1 {
		t.Fatalf("songs = %d, want 1: %+v", len(songs), songs)
	}
	s := songs[0]
	if s.MID != "004Fy3wu3A1gHG" || s.Title != "春日影" {
		t.Errorf("song = %+v", s)
	}
	if len(s.Singers) != 1 || s.Singers[0] != "MyGO!!!!!" {
		t.Errorf("singers = %v", s.Singers)
	}
	if s.URL != "https://y.qq.com/n/ryqq/songDetail/004Fy3wu3A1gHG" || s.Album != "" || s.Artwork != "" {
		t.Errorf("song = %+v", s)
	}
}

func TestSuggestLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"code":0,"data":{"song":{"itemlist":[
		 {"mid":"0001","name":"一"},{"mid":"0002","name":"二"},{"mid":"0003","name":"三"}]}}}`))
	}))
	defer srv.Close()

	c := &Client{HTTP: &http.Client{Transport: toServer{srv}}}
	songs, err := c.Suggest(context.Background(), "歌", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 || songs[1].MID != "0002" {
		t.Fatalf("songs = %+v", songs)
	}
	if songs, err := c.Suggest(context.Background(), "   ", 2); err != nil || songs != nil {
		t.Errorf("blank query = %+v, %v", songs, err)
	}
}

func TestSuggestAnswerErrors(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"status", "", "HTTP 500"},
		{"code", `{"code":2001}`, "suggest code 2001"},
		{"no code", `{}`, "missing suggest code"},
		{"not json", `<html>`, "reading the suggest answer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.body == "" {
					http.Error(w, "boom", http.StatusInternalServerError)
					return
				}
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := &Client{HTTP: &http.Client{Transport: toServer{srv}}}
			_, err := c.Suggest(context.Background(), "春日影", 3)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSuggestSingerForms(t *testing.T) {
	songs, err := parseSuggest([]byte(`{"code":0,"data":{"song":{"itemlist":[
	 {"mid":"0001","name":"一","singer":["甲"," 乙 "]},
	 {"mid":"0002","name":"二","singer":[{"name":"丙"}]}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 || strings.Join(songs[0].Singers, ",") != "甲,乙" || songs[1].Singers[0] != "丙" {
		t.Fatalf("songs = %+v", songs)
	}
}
