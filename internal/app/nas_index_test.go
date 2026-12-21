package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
)

func TestNASIncrementalLibrary(t *testing.T) {
	var version, rootReads, childReads atomic.Int32
	var offline, removed, partial atomic.Bool
	var imageVersion, imageReads atomic.Int32
	cover := pngCover(32)
	first := flacTagged(t, "TITLE=初雪", "GENRE=Rock", "DATE=2023", "ARTIST=Winter", "ALBUM=冬日", "COVERARTMIME=image/png", "COVERART="+base64.StdEncoding.EncodeToString(cover))
	revised := flacTagged(t, "TITLE=新雪", "ARTIST=Winter", "ALBUM=冬日")
	item := func(name string, revision int32) string {
		return strings.Replace(davItem(name, false), "</d:prop>", fmt.Sprintf("<d:getetag>\"%d\"</d:getetag></d:prop>", revision), 1)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/music/":
			writer.WriteHeader(207)
			fmt.Fprint(writer, davStart, davItem("/music/", true), davItem("专辑/", true), item("a.flac", 0), "</d:multistatus>")
		case "/music/专辑/":
			if offline.Load() {
				writer.WriteHeader(503)
				return
			}
			writer.WriteHeader(207)
			fmt.Fprint(writer, davStart, davItem("/music/专辑/", true))
			if partial.Load() {
				fmt.Fprint(writer, `<d:response><d:href>/music/专辑/b.flac</d:href><d:status>HTTP/1.1 403 Forbidden</d:status></d:response>`)
			} else if !removed.Load() {
				fmt.Fprint(writer, item("b.flac", version.Load()))
				if v := imageVersion.Load(); v > 0 {
					fmt.Fprint(writer, item("Cover.PNG", v))
				}
			}
			fmt.Fprint(writer, "</d:multistatus>")
		case "/music/专辑/Cover.PNG":
			imageReads.Add(1)
			if imageVersion.Load() == 1 {
				fmt.Fprint(writer, "not an image")
				return
			}
			writer.Write(pngCover(int(imageVersion.Load())))
		case "/music/a.flac":
			rootReads.Add(1)
			http.ServeContent(writer, request, "a.flac", time.Time{}, bytes.NewReader(first))
		case "/music/专辑/b.flac":
			childReads.Add(1)
			data := first
			if version.Load() > 0 {
				data = revised
			}
			http.ServeContent(writer, request, "b.flac", time.Time{}, bytes.NewReader(data))
		default:
			writer.WriteHeader(404)
		}
	}))
	defer server.Close()
	collection, err := library.Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	application := &App{opts: Options{CacheDir: t.TempDir()}, library: collection, nasStore: jsonSecret[nasCredential]{testSecret(t, newKeeper(), nil)}, nasTransport: server.Client().Transport}
	application.opts.DataDir = t.TempDir()
	if err := application.openLocalFiles(); err != nil {
		t.Fatal(err)
	}
	defer application.localScans.cancel()
	accounts := Accounts{application}
	account := NASAccount{server.URL + "/music/", "test"}
	ctx := t.Context()
	if _, err := accounts.NASConnect(ctx, account, "sample"); err != nil {
		t.Fatal(err)
	}
	scan := func() *NASLibrary {
		index, err := accounts.ScanNAS(ctx, account)
		if err != nil {
			t.Fatal(err)
		}
		return index
	}
	cache, err := accounts.nasCache(account)
	if err != nil {
		t.Fatal(err)
	}
	// A previous build saved the same ETag without extracting artwork.
	if err := cache.Set([]nasRecord{{Version: `"0"`, Track: account.Track("", "a.flac")}}); err != nil {
		t.Fatal(err)
	}
	legacy, err := accounts.NASLibrary(ctx)
	if err != nil || !legacy.NeedsArtworkScan {
		t.Fatal("legacy artwork scan not requested", err)
	}
	imageVersion.Store(2)
	index := scan()
	if index.NeedsArtworkScan || imageReads.Load() != 0 {
		t.Fatal("embedded covers should complete the scan without fetching folder artwork")
	}
	imageVersion.Store(0)
	if len(index.Tracks) != 2 || len(index.Search("WINter 冬日 初雪")) != 2 || index.Tracks[0].DurationMs <= 0 {
		t.Fatalf("metadata: %+v", index.Tracks)
	}
	track := index.Track("专辑", "b.flac")
	if track.Genre != "Rock" || track.ReleaseYear != 2023 {
		t.Fatalf("NAS tags: %+v", track)
	}
	if len(track.Artwork) != 1 {
		t.Fatal("missing embedded artwork")
	}
	file, ok := application.localFiles.ArtFile(track.Artwork[0].URL)
	if data, err := os.ReadFile(file); !ok || err != nil || !bytes.Equal(data, cover) {
		t.Fatal("wrong cached picture", err)
	}
	likes := Collection{application}
	if err := likes.SetLiked(ctx, track, true); err != nil {
		t.Fatal(err)
	}
	beforeRoot, beforeChild := rootReads.Load(), childReads.Load()
	scan()
	if rootReads.Load() != beforeRoot || childReads.Load() != beforeChild {
		t.Fatal("unchanged files downloaded again")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	scan()
	if _, err := os.Stat(file); err != nil {
		t.Fatal("missing cover was not restored", err)
	}
	beforeRoot, beforeChild = rootReads.Load(), childReads.Load()
	version.Add(1)
	index = scan()
	if rootReads.Load() != beforeRoot || childReads.Load() <= beforeChild || len(index.Search("新雪")) != 1 || index.Track("专辑", "b.flac").ID != track.ID {
		t.Fatal("changed track not refreshed in isolation")
	}
	if len(index.Track("专辑", "b.flac").Artwork) != 0 {
		t.Fatal("stale cover after tag change")
	}
	beforeChild = childReads.Load()
	imageVersion.Store(1)
	if len(scan().Track("专辑", "b.flac").Artwork) != 0 {
		t.Fatal("accepted invalid image")
	}
	imageVersion.Store(2)
	art := scan().Track("专辑", "b.flac").Artwork
	if len(art) != 1 || len(scan().Tracks) != 2 || imageReads.Load() != 2 {
		t.Fatal("missing or repeatedly fetched folder image")
	}
	imageVersion.Store(3)
	changed := scan().Track("专辑", "b.flac").Artwork
	if len(changed) != 1 || changed[0].URL == art[0].URL {
		t.Fatal("stale folder image")
	}
	imageVersion.Store(0)
	if len(scan().Track("专辑", "b.flac").Artwork) != 0 || childReads.Load() != beforeChild {
		t.Fatal("folder image removal left stale art or reloaded audio")
	}
	offline.Store(true)
	if _, err := accounts.ScanNAS(ctx, account); err == nil {
		t.Fatal("incomplete scan succeeded")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := accounts.ScanNAS(canceled, account); err == nil {
		t.Fatal("canceled scan succeeded")
	}
	restored, err := accounts.NASLibrary(ctx)
	if err != nil || len(restored.Tracks) != 2 || len(restored.Search("新雪")) != 1 {
		t.Fatal("previous snapshot lost", err)
	}
	offline.Store(false)
	partial.Store(true)
	if _, err := accounts.ScanNAS(ctx, account); err == nil {
		t.Fatal("partial response replaced complete index")
	}
	partial.Store(false)
	removed.Store(true)
	if len(scan().Tracks) != 1 || !collection.IsLiked(track.ID) {
		t.Fatal("removal affected favorites or index")
	}
	if _, err := accounts.NASConnect(ctx, NASAccount{account.Folder, "other"}, "sample"); err != nil {
		t.Fatal(err)
	}
	other, err := accounts.NASLibrary(ctx)
	if err != nil || len(other.Tracks) != 0 {
		t.Fatal("account cache leaked", err)
	}
}

// TestNASLibraryCacheNeedsNoNetwork restores the index a scan kept, with
// the server gone: the library is read from the cache alone.
func TestNASLibraryCacheNeedsNoNetwork(t *testing.T) {
	var offline, requests atomic.Bool
	data := flacTagged(t, "TITLE=初雪", "ARTIST=Winter")
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Store(true)
		if offline.Load() {
			writer.WriteHeader(503)
			return
		}
		if request.Method == "PROPFIND" {
			writer.WriteHeader(207)
			fmt.Fprint(writer, davStart, davItem("/music/", true), davItem("a.flac", false), "</d:multistatus>")
			return
		}
		http.ServeContent(writer, request, "a.flac", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	application := &App{opts: Options{CacheDir: t.TempDir()}, nasStore: jsonSecret[nasCredential]{testSecret(t, newKeeper(), nil)}, nasTransport: server.Client().Transport}
	accounts := Accounts{application}
	account := NASAccount{server.URL + "/music/", "test"}
	ctx := t.Context()
	if _, err := accounts.NASConnect(ctx, account, "sample"); err != nil {
		t.Fatal(err)
	}
	scanned, err := accounts.ScanNAS(ctx, account)
	if err != nil || len(scanned.Tracks) != 1 {
		t.Fatalf("scan: %v %v", scanned, err)
	}
	offline.Store(true)
	requests.Store(false)
	restored, err := accounts.NASLibrary(ctx)
	if err != nil || len(restored.Tracks) != 1 || restored.Tracks[0].ID != scanned.Tracks[0].ID {
		t.Fatalf("restore: %v %v", restored, err)
	}
	if requests.Load() {
		t.Error("reading the cached library asked the server")
	}
}

// TestNASLibrarySameNameAcrossDirectories keeps two files of one name in
// different folders as two songs, counted once each, and drops the same
// file listed twice.
func TestNASLibrarySameNameAcrossDirectories(t *testing.T) {
	account := NASAccount{Folder: "https://nas.example/music/", Username: "user"}
	first := account.Track("A", "Snowfall.flac")
	second := account.Track("B", "Snowfall.flac")
	if first.ID == second.ID {
		t.Fatal("different folders share an ID")
	}
	index := NewNASLibrary(account, []media.Track{first, second, first})
	if len(index.Tracks) != 2 {
		t.Fatalf("tracks = %d, want 2", len(index.Tracks))
	}
	if got := len(index.Search("Snowfall")); got != 2 {
		t.Fatalf("search found %d, want 2", got)
	}
	if index.Track("A", "Snowfall.flac").ID != first.ID || index.Track("B", "Snowfall.flac").ID != second.ID {
		t.Fatal("folders lost their own song")
	}
}
