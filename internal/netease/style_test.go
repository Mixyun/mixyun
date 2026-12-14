package netease

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRoamStyleDirectory(t *testing.T) {
	var pages atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/weapi/tag/list/get":
			fmt.Fprint(w, `{"code":200,"data":[{}, {"tagId":1,"tagName":" 流行 ","childrenTags":[{"tagId":2,"tagName":"华语流行"},{"tagId":2,"tagName":"重复"},{}]}]}`)
		case "/weapi/style-tag/home/song":
			pages.Add(1)
			fmt.Fprint(w, `{"code":200,"data":{"page":{"total":200},"songs":[{"id":1},{"id":2}]}}`)
		case "/weapi/v3/song/detail":
			fmt.Fprint(w, `{"code":200,"songs":[{"id":1},{"id":2}],"privileges":[{"id":1,"pl":0}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := New()
	client.BaseURL = server.URL
	styles, err := client.Styles(t.Context())
	if err != nil || len(styles) != 1 || styles[0].Name != "流行" || len(styles[0].Children) != 1 || styles[0].Children[0].Tag() != "style:2" {
		t.Fatalf("styles: %v, %v", styles, err)
	}
	for _, style := range []Style{styles[0], styles[0].Children[0]} {
		tracks, err := client.Roam(t.Context(), style.Tag())
		if err != nil || len(tracks) != 1 || tracks[0].ID != id(2) {
			t.Fatalf("%s: %v, %v", style.Name, tracks, err)
		}
	}
	if pages.Load() != 4 {
		t.Fatalf("pages %d", pages.Load())
	}
}

func TestRoamStyleUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"code":200,"data":[]}`) }))
	defer server.Close()
	client := New()
	client.BaseURL = server.URL
	if _, err := client.Styles(t.Context()); !errors.Is(err, ErrNoStyles) {
		t.Fatalf("empty: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	if _, err := client.Styles(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}
