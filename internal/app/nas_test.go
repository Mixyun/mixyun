package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func davItem(href string, folder bool) string {
	kind := ""
	if folder {
		kind = "<d:collection/>"
	}
	return fmt.Sprintf(`<d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype>%s</d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`, href, kind)
}

const davStart = `<d:multistatus xmlns:d="DAV:">`

func TestNASReadOnly(t *testing.T) {
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("followed redirect") }))
	defer target.Close()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "user" || password != "secret" || r.Method != "PROPFIND" || r.Header.Get("Depth") != "1" {
			t.Error("unexpected credentials or method")
		}
		switch r.URL.Path {
		case "/音乐/专辑 #1/":
			w.WriteHeader(207)
			fmt.Fprint(w, davStart, davItem(r.URL.EscapedPath(), true), davItem("歌%20曲.FLAC", false), davItem("子目录/", true), davItem("cover.jpg", false), davItem("歌%20曲.FLAC", false), davItem(target.URL+r.URL.EscapedPath()+"bad.mp3", false), davItem("../bad.mp3", false), davItem("x/y.mp3", false), "</d:multistatus>")
		case "/音乐/拒绝/":
			w.WriteHeader(403)
		default:
			http.Redirect(w, r, target.URL, 307)
		}
	}))
	defer server.Close()
	login := davCredential{server.URL + "/音乐", "user", "secret"}
	read := func(dir string) ([]NASEntry, error) {
		return listNAS(t.Context(), server.Client().Transport, login, dir)
	}
	got, err := read("专辑 #1")
	if err != nil || !slices.Equal(got, []NASEntry{{Name: "子目录", Directory: true}, {Name: "歌 曲.FLAC"}}) {
		t.Fatalf("got %v %v", got, err)
	}
	for dir, want := range map[string]error{"拒绝": ErrNASAccess, "redirect": ErrNASListing, "../other": ErrNASAddress, "/path": ErrNASAddress} {
		if _, err := read(dir); !errors.Is(err, want) {
			t.Errorf("%q: %v", dir, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := listNAS(ctx, server.Client().Transport, login, ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestNASLargeDirectory(t *testing.T) {
	root, _ := url.Parse("https://nas.example/music/")
	var body strings.Builder
	body.WriteString(davStart + davItem(root.Path, true))
	for i := range 10000 {
		body.WriteString(davItem(fmt.Sprintf("%05d.mp3", i), false))
	}
	body.WriteString("</d:multistatus>")
	got, err := parseNAS(root, strings.NewReader(body.String()))
	if err != nil || len(got) != 10000 || got[9999].Name != "09999.mp3" {
		t.Fatalf("%d %v", len(got), err)
	}
	for _, broken := range []string{davStart + davItem(root.Path, true), davStart + "</d:multistatus>", "<html/>"} {
		if _, err := parseNAS(root, strings.NewReader(broken)); err == nil {
			t.Fatal("accepted invalid response")
		}
	}
}
func TestNASAccountIsolation(t *testing.T) {
	store := jsonSecret[davCredential]{testSecret(t, newKeeper(), nil)}
	svc := Accounts{&App{nasStore: store}}
	original := davCredential{"https://example.org/music/", "user", "private"}
	if err := store.Save(original); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := svc.NASConnect(ctx, NASAccount{"http://example.org", "user"}, "other"); !errors.Is(err, ErrNASAddress) {
		t.Fatal(err)
	}
	if saved, err := store.Load(); err != nil || saved != original {
		t.Fatal("failed connection changed stored credentials")
	}
	if _, err := svc.NASList(ctx, NASAccount{"https://other.example/", "user"}, ""); !errors.Is(err, ErrNASAccess) {
		t.Fatal(err)
	}
	if err := svc.NASDisconnect(); err != nil {
		t.Fatal(err)
	}
	if saved, err := svc.NASAccount(ctx); err != nil || saved.Folder != "" {
		t.Fatal("account still present")
	}
}
