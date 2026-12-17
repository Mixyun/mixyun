package kugou

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

// The answers below are made up and compose the two endpoints the way a
// caller would use them: search for a recording, then ask for that
// recording's audio by the hash the search returned. They pin the contract
// between the two halves, which is what a product integration would rely on.
const (
	chainFreeHash = "0123456789abcdef0123456789abcdef"
	chainPaidHash = "fedcba9876543210fedcba9876543210"

	chainSearchHead = `{"status":1,"error_code":0,"error_msg":"","data":{"total":2,"lists":[`
	chainSearchTail = `]}}`
	chainFreeRecord = `{"SongName":"免费示例曲","SingerName":"示例歌手","FileHash":"0123456789abcdef0123456789abcdef","Duration":256,"Privilege":8}`
	chainPaidRecord = `{"SongName":"付费示例曲","SingerName":"示例歌手","FileHash":"fedcba9876543210fedcba9876543210","Duration":269,"Privilege":10}`

	// chainFreeAnswer is the legacy endpoint answering for chainFreeHash.
	chainFreeAnswer = `{"status":1,"errcode":0,"error":"",
 "url":"https://sharefs.kugou.com/202612141622/abcdef/v3/0123456789abcdef0123456789abcdef/yp/full/song.mp3",
 "backup_url":["https://sharefs.tx.kugou.com/202612141622/123456/v3/0123456789abcdef0123456789abcdef/yp/full/song.mp3"],
 "timeLength":256,"bitRate":128,"fileSize":4107073,"extName":"mp3",
 "hash":"0123456789ABCDEF0123456789ABCDEF","req_hash":"0123456789ABCDEF0123456789ABCDEF",
 "songName":"免费示例曲","author_name":"示例歌手","albumid":"79861699",
 "privilege":8,"pay_type":0}`

	// chainPaidAnswer is the legacy endpoint refusing chainPaidHash.
	chainPaidAnswer = `{"status":0,"errcode":0,"error":"需要付费","url":"",
 "backup_url":{},"timeLength":0,"bitRate":0,"fileSize":0,"extName":"",
 "hash":"FEDCBA9876543210FEDCBA9876543210","req_hash":"FEDCBA9876543210FEDCBA9876543210",
 "songName":"付费示例曲","author_name":"示例歌手","privilege":10,"pay_type":3}`

	chainRefusedBody = `{"status":0,"error_code":20010,"error_msg":"签名校验失败","data":[]}`
)

// chainSearch builds the answer for the given records.
func chainSearch(records ...string) string {
	return chainSearchHead + strings.Join(records, ",") + chainSearchTail
}

// chainServer serves search and playback from one place and counts the
// requests each half saw.
type chainServer struct {
	searchBody      string
	searches, plays atomic.Int32
	lastPlayHash    atomic.Value
}

func (s *chainServer) start(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/song_search_v2", func(w http.ResponseWriter, r *http.Request) {
		s.searches.Add(1)
		_, _ = w.Write([]byte(s.searchBody))
	})
	mux.HandleFunc("/app/i/getSongInfo.php", func(w http.ResponseWriter, r *http.Request) {
		s.plays.Add(1)
		hash := r.URL.Query().Get("hash")
		s.lastPlayHash.Store(hash)
		if !strings.EqualFold(hash, chainFreeHash) && !strings.EqualFold(hash, chainPaidHash) {
			t.Errorf("playback asked for hash %q", hash)
		}
		if strings.EqualFold(hash, chainPaidHash) {
			_, _ = w.Write([]byte(chainPaidAnswer))
			return
		}
		_, _ = w.Write([]byte(chainFreeAnswer))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func (s *chainServer) client(srv *httptest.Server) *Client {
	return &Client{BaseURL: srv.URL + "/song_search_v2", PlayURL: srv.URL + "/app/i/getSongInfo.php"}
}

// TestChainSearchThenPlayback walks the pair the way a caller does: the hash
// a search hands out is the hash playback takes, whichever case it was
// written in, and the audio it describes is the recording the search
// described.
func TestChainSearchThenPlayback(t *testing.T) {
	s := &chainServer{searchBody: chainSearch(chainFreeRecord, chainPaidRecord)}
	srv := s.start(t)
	c := s.client(srv)

	songs, err := c.Search(context.Background(), "示例", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(songs) != 2 {
		t.Fatalf("songs = %d, want 2", len(songs))
	}
	free := songs[0]
	if free.Hash != strings.ToUpper(chainFreeHash) {
		t.Fatalf("search hash = %q, want the upper-cased file hash", free.Hash)
	}

	pb, err := c.Playback(context.Background(), free.Hash)
	if err != nil {
		t.Fatalf("Playback: %v", err)
	}
	if pb.Restricted || pb.URL == "" {
		t.Fatalf("free recording = %+v, want an address", pb)
	}
	// The document->playback pair must agree on the recording: same length,
	// same hash, and the request carried the normalized hash.
	if pb.DurationMS != free.DurationMS {
		t.Errorf("played %d ms, searched %d ms", pb.DurationMS, free.DurationMS)
	}
	if pb.Hash != free.Hash {
		t.Errorf("played hash %q, searched %q", pb.Hash, free.Hash)
	}
	if got := s.lastPlayHash.Load(); got != free.Hash {
		t.Errorf("playback request hash = %v, want %q", got, free.Hash)
	}

	// The address must not be part of what a caller could store.
	encoded, err := json.Marshal(pb)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	for _, key := range []string{"url", "backup_urls", "backup_url"} {
		if _, ok := fields[key]; ok {
			t.Errorf("serialised playback carries %q: %s", key, encoded)
		}
	}
}

// TestChainSearchLowercaseHashPlaysAsIs pins the case rule: a hash written in
// lower case by the search is accepted by playback unchanged.
func TestChainSearchLowercaseHashPlaysAsIs(t *testing.T) {
	s := &chainServer{searchBody: chainSearch(chainPaidRecord)}
	srv := s.start(t)
	c := s.client(srv)

	songs, err := c.Search(context.Background(), "示例", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if _, err := c.Playback(context.Background(), strings.ToLower(songs[0].Hash)); err != nil {
		t.Fatalf("Playback with a lower-case hash: %v", err)
	}
	if got := s.lastPlayHash.Load(); got != strings.ToUpper(chainPaidHash) {
		t.Errorf("playback asked for %v, want the upper-cased hash", got)
	}
}

// TestChainRestrictedRecordingIsNotAnError is the feedback a caller shows: a
// paid recording is a state, not a failure, and it carries no address to
// play.
func TestChainRestrictedRecordingIsNotAnError(t *testing.T) {
	s := &chainServer{searchBody: chainSearch(chainPaidRecord)}
	srv := s.start(t)
	c := s.client(srv)

	songs, err := c.Search(context.Background(), "示例", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	pb, err := c.Playback(context.Background(), songs[0].Hash)
	if err != nil {
		t.Fatalf("Playback of a paid recording returned an error: %v", err)
	}
	if !pb.Restricted {
		t.Error("Restricted = false, want true")
	}
	if pb.URL != "" || len(pb.BackupURLs) != 0 {
		t.Errorf("restricted recording carries an address: %+v", pb)
	}
	if pb.Reason == "" {
		t.Error("restricted recording carries no reason to show")
	}
}

// TestChainSearchRefusalStopsTheWalk: a refused search leaves no hash behind,
// so no playback request is made.
func TestChainSearchRefusalStopsTheWalk(t *testing.T) {
	s := &chainServer{searchBody: chainRefusedBody}
	srv := s.start(t)
	c := s.client(srv)

	songs, err := c.Search(context.Background(), "示例", 10)
	var refusal *Error
	if !errors.As(err, &refusal) {
		t.Fatalf("Search error = %v, want *Error", err)
	}
	if len(songs) != 0 {
		t.Errorf("refused search returned %d songs", len(songs))
	}
	if n := s.plays.Load(); n != 0 {
		t.Errorf("playback requests after a refused search = %d, want 0", n)
	}
}

// TestChainCancelledBetweenHalves: cancelling after the search keeps the
// playback half from reaching the network at all.
func TestChainCancelledBetweenHalves(t *testing.T) {
	s := &chainServer{searchBody: chainSearch(chainFreeRecord)}
	srv := s.start(t)
	c := s.client(srv)

	songs, err := c.Search(context.Background(), "示例", 10)
	if err != nil || len(songs) != 1 {
		t.Fatalf("Search: %v, %d songs", err, len(songs))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Playback(ctx, songs[0].Hash); !errors.Is(err, context.Canceled) {
		t.Fatalf("Playback after cancel = %v, want context.Canceled", err)
	}
	if n := s.plays.Load(); n != 0 {
		t.Errorf("playback requests after cancel = %d, want 0", n)
	}
}

// TestChainAddressExpiryIsTheCaller'sProblem documents the shape a caller
// gets when a handed-out address has expired: the address is a plain URL the
// player will fail on, and asking again is the only remedy. Nothing here
// pretends to cache it.
func TestChainAddressExpiryIsTheCallerSProblem(t *testing.T) {
	var hits atomic.Int32
	var expired atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if expired.Load() {
			http.Error(w, "gone", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(playableAnswer))
	}))
	defer srv.Close()
	c := &Client{PlayURL: srv.URL}

	first, err := c.Playback(context.Background(), chainFreeHash)
	if err != nil {
		t.Fatalf("first Playback: %v", err)
	}
	u, err := url.Parse(first.URL)
	if err != nil || !strings.HasSuffix(u.Host, ".kugou.com") {
		t.Fatalf("address = %q, %v", first.URL, err)
	}

	expired.Store(true)
	if _, err := c.Playback(context.Background(), chainFreeHash); err == nil {
		t.Fatal("expired address was answered without an error")
	}
	if n := hits.Load(); n != 2 {
		t.Errorf("playback requests = %d, want 2 (no cache)", n)
	}
}
