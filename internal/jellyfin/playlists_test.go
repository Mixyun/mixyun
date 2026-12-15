package jellyfin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCurrentUserAndAPIKeyNoUser(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path != "/Users/Me" {
			http.NotFound(w, q)
			return
		}
		if q.Header.Get("X-Emby-Token") == "api-key" {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"Message":"Token is not owned by a user."}`))
			return
		}
		w.Write([]byte(`{"Id":"user-a","Name":"Alice"}`))
	}))
	t.Cleanup(s.Close)

	user, err := login(t, s, "user-token").CurrentUser(context.Background())
	if err != nil || user.ID != "user-a" || user.Name != "Alice" {
		t.Fatalf("CurrentUser = %+v, %v", user, err)
	}
	if _, err := login(t, s, "api-key").CurrentUser(context.Background()); !errors.Is(err, ErrNoUser) {
		t.Fatalf("API key CurrentUser = %v, want ErrNoUser", err)
	}
}

func TestPlaylistRequestsPermissionsAndPagination(t *testing.T) {
	var gotQuery map[string]string
	var gotPaths []string
	var gotTokens []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		gotPaths = append(gotPaths, q.URL.Path)
		gotTokens = append(gotTokens, q.Header.Get("X-Emby-Token"))
		switch {
		case q.URL.Path == "/System/Info/Public":
			w.Write([]byte(`{"ServerName":"Home","Id":"srv-a"}`))
		case q.URL.Path == "/Items":
			gotQuery = map[string]string{
				"IncludeItemTypes": q.URL.Query().Get("IncludeItemTypes"),
				"userId":           q.URL.Query().Get("userId"),
				"StartIndex":       q.URL.Query().Get("StartIndex"),
				"Limit":            q.URL.Query().Get("Limit"),
				"Fields":           q.URL.Query().Get("Fields"),
			}
			w.Write([]byte(`{"Items":[{"Id":"evening","Name":"Evening Mix","Overview":"Read-only","ChildCount":4,"OwnerUserId":"user-a","ServerId":"srv-a"}],"TotalRecordCount":3,"StartIndex":1}`))
		case q.URL.Path == "/Playlists/evening":
			w.Write([]byte(`{"Id":"evening","Name":"Evening Mix","OwnerUserId":"user-a","ChildCount":4,"ServerId":"srv-a"}`))
		case q.URL.Path == "/Playlists/evening/Items":
			gotQuery = map[string]string{
				"userId":     q.URL.Query().Get("userId"),
				"StartIndex": q.URL.Query().Get("StartIndex"),
				"Limit":      q.URL.Query().Get("Limit"),
				"Fields":     q.URL.Query().Get("Fields"),
			}
			w.Write([]byte(`{"Items":[{"Id":"song1","Name":"Blue in Green","ServerId":"srv-a"}],"TotalRecordCount":2,"StartIndex":1}`))
		case q.URL.Path == "/Playlists/forbidden/Items":
			w.WriteHeader(http.StatusForbidden)
		case q.URL.Path == "/Playlists/refused/Items":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			http.NotFound(w, q)
		}
	}))
	t.Cleanup(s.Close)
	c := login(t, s, "user-token")
	if _, err := c.ServerInfo(context.Background()); err != nil {
		t.Fatal(err)
	}

	pls, err := c.UserPlaylists(context.Background(), "user-a", 2, 1)
	if err != nil || len(pls.Items) != 1 || pls.Items[0].ID != "evening" || pls.Total != 3 || pls.Start != 1 || pls.Limit != 2 {
		t.Fatalf("UserPlaylists = %+v, %v", pls, err)
	}
	if gotQuery["IncludeItemTypes"] != "Playlist" || gotQuery["userId"] != "user-a" || gotQuery["StartIndex"] != "1" ||
		gotQuery["Limit"] != "2" || !strings.Contains(gotQuery["Fields"], "ChildCount") || !strings.Contains(gotQuery["Fields"], "Overview") {
		t.Fatalf("playlists query = %v", gotQuery)
	}

	info, err := c.PlaylistInfo(context.Background(), "evening")
	if err != nil || info.ID != "evening" || info.Name != "Evening Mix" || info.OwnerID != "user-a" {
		t.Fatalf("PlaylistInfo = %+v, %v", info, err)
	}
	page, err := c.PlaylistItems(context.Background(), "evening", "user-a", 2, 1)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != "song1" || page.Total != 2 || page.Start != 1 {
		t.Fatalf("PlaylistItems = %+v, %v", page, err)
	}
	if gotQuery["userId"] != "user-a" || gotQuery["StartIndex"] != "1" || gotQuery["Limit"] != "2" ||
		!strings.Contains(gotQuery["Fields"], "Album") || !strings.Contains(gotQuery["Fields"], "RunTimeTicks") {
		t.Fatalf("playlist items query = %v", gotQuery)
	}
	if _, err := c.PlaylistItems(context.Background(), "forbidden", "user-a", 2, 0); !errors.Is(err, ErrForbidden) {
		t.Fatalf("forbidden playlist items = %v", err)
	}
	if _, err := c.PlaylistItems(context.Background(), "refused", "user-a", 2, 0); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("refused playlist items = %v", err)
	}
	if _, err := c.PlaylistItems(context.Background(), "missing", "user-a", 2, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing playlist items = %v", err)
	}
	for _, bad := range [][2]string{{"../x", "user-a"}, {"evening", "../x"}, {"", "user-a"}, {"evening", ""}} {
		if _, err := c.PlaylistItems(context.Background(), bad[0], bad[1], 2, 0); !errors.Is(err, ErrBadItemID) {
			t.Fatalf("bad IDs %v: %v", bad, err)
		}
	}
	for i, path := range gotPaths {
		if strings.Contains(path, "user-token") || strings.Contains(gotTokens[i], "user-a") {
			t.Fatalf("token leaked in path %q header %q", path, gotTokens[i])
		}
		if gotTokens[i] != "user-token" {
			t.Fatalf("request %s token = %q", path, gotTokens[i])
		}
	}
}
