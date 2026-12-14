package jellyfin

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// tone is the repository's own test audio: a short, silent file whose
// bytes these tests compare as they came back.
func tone(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "audio", "testdata", "tone.mp3"))
	if err != nil {
		t.Fatalf("read the test audio: %v", err)
	}
	return data
}

// libraryServer answers the item and stream methods for one library, and
// records the ranges it was asked for.
type libraryServer struct {
	serverID string
	library  string
	item     string // JSON of the one item; "" means no items
	missing  bool   // the stream endpoint answers 404
	refuse   bool   // every request answers 401
	noRange  bool   // the stream endpoint ignores Range
	block    bool   // the stream endpoint waits for the caller to go away

	mu      sync.Mutex
	ranges  []string
	paths   []string
	queries []string
}

func (l *libraryServer) handler(t *testing.T, audio []byte) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.paths = append(l.paths, r.URL.Path)
		l.queries = append(l.queries, r.URL.RawQuery)
		l.mu.Unlock()
		if l.refuse {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/System/Info/Public":
			io.WriteString(w, `{"ServerName":"Home","Version":"10.9.11","Id":"`+l.serverID+`"}`)
		case r.URL.Path == "/Items":
			io.WriteString(w, l.item)
		case strings.HasPrefix(r.URL.Path, "/Audio/"):
			item := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/Audio/"), "/stream")
			if l.missing || item == "" {
				http.NotFound(w, r)
				return
			}
			if l.block {
				<-r.Context().Done()
				return
			}
			if l.noRange {
				w.Header().Set("Content-Type", "audio/mpeg")
				w.Write(audio)
				return
			}
			l.mu.Lock()
			l.ranges = append(l.ranges, r.Header.Get("Range"))
			l.mu.Unlock()
			http.ServeContent(w, r, "tone.mp3", time.Time{}, bytes.NewReader(audio))
		default:
			http.NotFound(w, r)
		}
	}
}

func (l *libraryServer) seen(kind string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []string{}
	for _, p := range l.paths {
		if strings.HasPrefix(p, kind) {
			out = append(out, p)
		}
	}
	return out
}

func libraryFor(t *testing.T, l *libraryServer, audio []byte) (*httptest.Server, []byte) {
	t.Helper()
	s := httptest.NewServer(l.handler(t, audio))
	t.Cleanup(s.Close)
	return s, audio
}

const oneSong = `{"Items":[{"Id":"song1","Name":"Blue in Green","Album":"Kind of Blue",` +
	`"AlbumId":"alb1","AlbumArtist":"Miles Davis","Artists":["Miles Davis"],` +
	`"RunTimeTicks":3370000000,"IndexNumber":3,"ParentIndexNumber":1,` +
	`"ProductionYear":1959,"ServerId":"srv-home","Container":"mp3"}],"TotalRecordCount":1}`

func TestLookupIdentifiesSongInLibrary(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: oneSong}
	s, _ := libraryFor(t, l, tone(t))
	c := login(t, s, "test-token")
	item, err := c.Lookup(context.Background(), "lib-music", "song1")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if item.ID != "song1" || item.Name != "Blue in Green" || item.Album != "Kind of Blue" ||
		item.AlbumArtist != "Miles Davis" || item.ServerID != "srv-home" || item.Container != "mp3" {
		t.Fatalf("item = %+v", item)
	}
	if item.DurationMs() != 337000 || item.Track != 3 || item.Disc != 1 || item.Year != 1959 {
		t.Fatalf("metadata = %+v", item)
	}
	l.mu.Lock()
	query := ""
	for i, p := range l.paths {
		if p == "/Items" {
			query = l.queries[i]
		}
	}
	l.mu.Unlock()
	for _, want := range []string{"Ids=song1", "ParentId=lib-music", "IncludeItemTypes=Audio", "Recursive=true"} {
		if !strings.Contains(query, want) {
			t.Fatalf("lookup query %q lacks %q", query, want)
		}
	}
	if strings.Contains(query, "test-token") {
		t.Fatalf("token in the address: %q", query)
	}
}

func TestLookupRefusesForeignServerItem(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: strings.Replace(oneSong, "srv-home", "srv-other", 1)}
	s, _ := libraryFor(t, l, tone(t))
	if _, err := login(t, s, "t").Lookup(context.Background(), "lib-music", "song1"); !errors.Is(err, ErrForeignItem) {
		t.Fatalf("err = %v", err)
	}
}

func TestLookupMissingSong(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: `{"Items":[],"TotalRecordCount":0}`}
	s, _ := libraryFor(t, l, tone(t))
	if _, err := login(t, s, "t").Lookup(context.Background(), "lib-music", "song1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty page: err = %v", err)
	}
	l = &libraryServer{serverID: "srv-home", item: oneSong}
	s, _ = libraryFor(t, l, tone(t))
	s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	if _, err := login(t, s, "t").Lookup(context.Background(), "lib-music", "song1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("404: err = %v", err)
	}
}

func TestLookupBadIDsAskNothing(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: oneSong}
	s, _ := libraryFor(t, l, tone(t))
	c := login(t, s, "t")
	for _, ids := range [][2]string{{"../x", "song1"}, {"lib-music", "../song1"}, {"", "song1"}, {"lib-music", ""}} {
		if _, err := c.Lookup(context.Background(), ids[0], ids[1]); !errors.Is(err, ErrBadItemID) {
			t.Fatalf("%v: err = %v", ids, err)
		}
	}
	if seen := l.seen("/Items"); len(seen) != 0 {
		t.Fatalf("bad IDs reached the server %d times", len(seen))
	}
}

func TestOpenPlaysOriginalFileAndSeeks(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: oneSong}
	audio := bytes.Repeat(tone(t), 80)
	s, _ := libraryFor(t, l, audio)
	c := login(t, s, "test-token")
	item, err := c.Lookup(context.Background(), "lib-music", "song1")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	playback, err := c.Open(context.Background(), item)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer playback.Close()
	if ct := playback.ContentType(); ct != "audio/mpeg" {
		t.Fatalf("Content-Type = %q", ct)
	}
	head := make([]byte, 100)
	if n, err := io.ReadFull(playback, head); err != nil || n != len(head) {
		t.Fatalf("read head: %d, %v", n, err)
	}
	if !bytes.Equal(head, audio[:len(head)]) {
		t.Fatal("the first bytes differ from the file")
	}
	const from = 70_000
	if pos, err := playback.Seek(from, io.SeekStart); err != nil || pos != from {
		t.Fatalf("Seek = %d, %v", pos, err)
	}
	part := make([]byte, 16)
	if n, err := io.ReadFull(playback, part); err != nil || n != len(part) {
		t.Fatalf("read after seek: %d, %v", n, err)
	}
	if !bytes.Equal(part, audio[from:from+int64(len(part))]) {
		t.Fatal("the bytes after the seek differ from the file")
	}
	if pos, err := playback.Seek(0, io.SeekStart); err != nil || pos != 0 {
		t.Fatalf("Seek home = %d, %v", pos, err)
	}
	whole, err := io.ReadAll(playback)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(whole, audio) {
		t.Fatalf("played %d bytes, the file is %d", len(whole), len(audio))
	}
	if end, err := playback.Seek(0, io.SeekEnd); err != nil || end != int64(len(audio)) {
		t.Fatalf("SeekEnd = %d, %v", end, err)
	}
	if n, err := playback.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Fatalf("read at the end = %d, %v", n, err)
	}
	if n, err := playback.Seek(-10, io.SeekEnd); err != nil || n != int64(len(audio))-10 {
		t.Fatalf("SeekEnd -10 = %d, %v", n, err)
	}
	if _, err := playback.Seek(-1, io.SeekStart); err == nil {
		t.Fatal("a negative position was accepted")
	}
	l.mu.Lock()
	asked := append([]string{}, l.ranges...)
	l.mu.Unlock()
	if len(asked) == 0 || !strings.HasPrefix(asked[0], "bytes=0-") {
		t.Fatalf("ranges asked = %v", asked)
	}
	seeked := false
	for _, r := range asked {
		if strings.HasPrefix(r, "bytes="+strconv.Itoa(from)+"-") {
			seeked = true
		}
	}
	if !seeked {
		t.Fatalf("no range from %d after the seek: %v", from, asked)
	}
}

func TestOpenRefusesForeignItem(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: oneSong}
	s, _ := libraryFor(t, l, tone(t))
	c := login(t, s, "t")
	foreign := Item{ID: "song1", ServerID: "srv-other"}
	if _, err := c.Open(context.Background(), foreign); !errors.Is(err, ErrForeignItem) {
		t.Fatalf("err = %v", err)
	}
	if seen := l.seen("/Audio/"); len(seen) != 0 {
		t.Fatalf("another server's item reached the stream %d times", len(seen))
	}
}

func TestOpenMissingSong(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: oneSong, missing: true}
	s, _ := libraryFor(t, l, tone(t))
	c := login(t, s, "test-token")
	playback, err := c.Open(context.Background(), Item{ID: "gone", ServerID: "srv-home"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if playback != nil {
		t.Fatal("a stream for a missing song")
	}
	if strings.Contains(err.Error(), "test-token") {
		t.Fatalf("the token is in the error: %v", err)
	}
}

func TestOpenUnauthorized(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: oneSong, refuse: true}
	s, _ := libraryFor(t, l, tone(t))
	c := login(t, s, "test-token")
	playback, err := c.Open(context.Background(), Item{ID: "song1", ServerID: "srv-home"})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v", err)
	}
	if playback != nil {
		t.Fatal("a stream with a refused token")
	}
	l.mu.Lock()
	paths, queries := append([]string{}, l.paths...), append([]string{}, l.queries...)
	l.mu.Unlock()
	if len(paths) == 0 {
		t.Fatal("the server was never asked")
	}
	for i := range paths {
		if strings.Contains(paths[i], "test-token") || strings.Contains(queries[i], "test-token") {
			t.Fatalf("the token is in the address: %s?%s", paths[i], queries[i])
		}
	}
}

func TestOpenWithoutRange(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: oneSong, noRange: true}
	s, _ := libraryFor(t, l, tone(t))
	c := login(t, s, "t")
	playback, err := c.Open(context.Background(), Item{ID: "song1", ServerID: "srv-home"})
	if !errors.Is(err, ErrNoRange) {
		t.Fatalf("err = %v", err)
	}
	if playback != nil {
		t.Fatal("a stream that cannot seek")
	}
}

func TestOpenCanceled(t *testing.T) {
	l := &libraryServer{serverID: "srv-home", item: oneSong, block: true}
	s, _ := libraryFor(t, l, tone(t))
	c := login(t, s, "t")
	c.HTTP.Timeout = 5 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	_, err := c.Open(ctx, Item{ID: "song1", ServerID: "srv-home"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("waited %v for a canceled stream", time.Since(start))
	}
}

func TestOpenSignedOut(t *testing.T) {
	if _, err := New().Open(context.Background(), Item{ID: "song1"}); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v", err)
	}
}
