package bilibili

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fixture(t *testing.T, reply func(*http.Request) string) {
	t.Helper()
	old := client
	t.Cleanup(func() { client = old })
	client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply(r)))}, nil
	})}
}

func TestSearchAndParts(t *testing.T) {
	const bv = "BV1Yiz3YxEJM"
	fixture(t, func(r *http.Request) string {
		switch r.URL.Path {
		case "/x/web-interface/search/all/v2":
			if r.URL.Query().Get("keyword") != "A & B" {
				t.Fatal(r.URL)
			}
			return `{"code":0,"data":{"result":[{"result_type":"live","data":{}},{"result_type":"video","data":[{"bvid":"BV1Yiz3YxEJM","author":"Band","title":"<em class=\"keyword\">A</em> &amp; B","play":123,"duration":"120:2","pic":"//i0.hdslb.com/cover"},{"bvid":"BV1Yiz3YxEJM"},{"bvid":"bad"}]}]}}`
		case "/x/web-interface/view":
			return `{"code":0,"data":{"bvid":"BV1Yiz3YxEJM","title":"Album","owner":{"name":"Band"},"pages":[{"page":1,"cid":27041204717,"part":"One","duration":120},{"page":2,"cid":27041205413,"part":"Two","duration":130}]}}`
		case "/x/player/playurl":
			if r.URL.Query().Get("cid") != "27041205413" || r.URL.Query().Get("bvid") != bv {
				t.Fatal(r.URL)
			}
			return `{"code":0,"data":{"timelength":130000,"dash":{"audio":[{"baseUrl":"https://a.bilivideo.cn/audio?deadline=2000000000","codecs":"mp4a.40.2","bandwidth":160000},{"base_url":"https://b.bilivideo.com/audio","codecs":"mp4a.40.2","bandwidth":64000}]}}}`
		}
		t.Fatal(r.URL)
		return ""
	})
	ctx := t.Context()
	result, err := Search(ctx, " A & B ")
	if err != nil || len(result.Tracks) != 1 {
		t.Fatal(result, err)
	}
	tr := result.Tracks[0]
	if tr.Title != "A & B" || tr.DurationMs != 7202000 || tr.Source != media.SourceBilibili || tr.ID != "bv:"+bv || tr.Plays != 123 || tr.Artwork[0].URL != "https://i0.hdslb.com/cover" {
		t.Fatal(tr)
	}
	result, err = Search(ctx, bv)
	if err != nil || len(result.Tracks) != 2 {
		t.Fatal(result, err)
	}
	id := bv + ".27041205413"
	part, err := Lookup(ctx, id)
	if err != nil || part.ID != result.Tracks[1].ID || part.ID != "bv:"+id || !strings.Contains(part.Title, "P2 Two") || !strings.HasSuffix(part.URL, "?p=2") {
		t.Fatal(part, err)
	}
	if _, err := Lookup(ctx, bv+".999"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	for saver, want := range map[bool]int{true: 64000, false: 160000} {
		a, err := Resolve(ctx, id, saver)
		if err != nil || a.Bandwidth != want || a.Duration != 130*time.Second || !saver && a.Expires.Unix() != 2000000000 {
			t.Fatal(a, err)
		}
	}
}

func TestUnavailable(t *testing.T) {
	for _, id := range []string{"BV1Yiz3YxEJM.0", "BV1Yiz3YxEJM.-1", "BV1Yiz3YxEJM.1/2", "BV1Yiz3YxEJM.", "bad"} {
		if ValidID(id) {
			t.Fatal(id)
		}
	}
	fixture(t, func(*http.Request) string { return `{"code":-403,"data":null}` })
	if _, err := Search(t.Context(), "denied"); err == nil {
		t.Fatal("expected API error")
	}
	if _, err := selectAudio([]representation{{BaseURL: "https://other.example/audio", Codecs: "mp4a.40.2", Bandwidth: 120000}}, 1, false); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestPartsOrderAndDuplicates(t *testing.T) {
	const bv = "BV1Yiz3YxEJM"
	fixture(t, func(r *http.Request) string {
		switch r.URL.Path {
		case "/x/player/playurl":
			// A bare BV plays the first page in page order, whatever the
			// order the view listed its pages in.
			if cid := r.URL.Query().Get("cid"); cid != "101" {
				t.Fatalf("default CID %s, want 101", cid)
			}
			return `{"code":0,"data":{"timelength":10000,"dash":{"audio":[{"baseUrl":"https://a.bilivideo.com/a","codecs":"mp4a.40.2","bandwidth":64000}]}}}`
		case "/x/web-interface/view":
			if r.URL.Query().Get("bvid") != bv {
				t.Fatal(r.URL)
			}
		default:
			t.Fatal(r.URL)
		}
		return `{"code":0,"data":{"bvid":"BV1Yiz3YxEJM","title":"Album","owner":{"name":"Band"},"stat":{"view":9},"pages":[
			{"page":3,"cid":303,"part":"Three","duration":30},
			{"page":1,"cid":101,"part":"One","duration":10},
			{"page":2,"cid":202,"part":"Two","duration":20},
			{"page":2,"cid":202,"part":"Two again","duration":20},
			{"page":4,"cid":0,"part":"Broken","duration":1},
			{"page":0,"cid":505,"part":"Bad page","duration":1}]}}`
	})
	tracks, err := Parts(t.Context(), bv)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 3 {
		t.Fatalf("want 3 distinct pages, got %d", len(tracks))
	}
	for i, want := range []string{bv + ".101", bv + ".202", bv + ".303"} {
		if tracks[i].ID != "bv:"+want || !strings.Contains(tracks[i].URL, "?p="+strconv.Itoa(i+1)) {
			t.Fatalf("page %d: %+v", i+1, tracks[i])
		}
	}
	// A CID selects where playback starts, not which pages are listed.
	fromCID, err := Parts(t.Context(), bv+".202")
	if err != nil || len(fromCID) != 3 {
		t.Fatal(fromCID, err)
	}
	// The ordinary bare-BV search keeps listing every page unchanged.
	result, err := Search(t.Context(), bv)
	if err != nil || len(result.Tracks) != 3 || result.Tracks[0].ID != tracks[0].ID {
		t.Fatal(result, err)
	}
	// The bare BV's metadata names the same page playback starts from: P1,
	// though the API listed it second.
	bare, err := Lookup(t.Context(), bv)
	if err != nil || bare.ID != "bv:"+bv || !strings.Contains(bare.Title, "P1 One") || !strings.HasSuffix(bare.URL, "?p=1") {
		t.Fatalf("bare BV metadata %+v, %v", bare, err)
	}
	if _, err := Resolve(t.Context(), bv, false); err != nil {
		t.Fatalf("bare BV playback: %v", err)
	}
	if _, err := Parts(t.Context(), "BVbad"); !errors.Is(err, media.ErrBadID) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Parts(canceled, bv); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel ignored: %v", err)
	}
}

// TestViewKeepsLaterPages drops a broken first page before selecting the
// default CID, so a video with a broken P1 still lists and plays P2.
func TestViewKeepsLaterPages(t *testing.T) {
	const bv = "BV1Yiz3YxEJM"
	fixture(t, func(r *http.Request) string {
		if r.URL.Path != "/x/web-interface/view" {
			t.Fatal(r.URL)
		}
		return `{"code":0,"data":{"bvid":"BV1Yiz3YxEJM","title":"Album","owner":{"name":"Band"},"pages":[
			{"page":1,"cid":0,"part":"Broken","duration":1},
			{"page":2,"cid":202,"part":"Two","duration":20},
			{"page":3,"cid":303,"part":"Three","duration":30}]}}`
	})
	tracks, err := Parts(t.Context(), bv)
	if err != nil || len(tracks) != 2 || tracks[0].ID != "bv:"+bv+".202" || !strings.HasSuffix(tracks[0].URL, "?p=2") {
		t.Fatalf("pages %+v, %v", tracks, err)
	}
	bare, err := Lookup(t.Context(), bv)
	if err != nil || !strings.Contains(bare.Title, "P2 Two") || !strings.HasSuffix(bare.URL, "?p=2") {
		t.Fatalf("bare BV metadata %+v, %v", bare, err)
	}
}

func TestPartsAllInvalid(t *testing.T) {
	fixture(t, func(*http.Request) string {
		return `{"code":0,"data":{"bvid":"BV1Yiz3YxEJM","title":"Empty","pages":[{"page":1,"cid":0},{"page":2,"cid":0}]}}`
	})
	if _, err := Parts(t.Context(), "BV1Yiz3YxEJM"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

// TestStart picks a page by its CID, the first page of a bare BV, and
// refuses a CID the pages no longer hold.
func TestStart(t *testing.T) {
	const bv = "BV1Yiz3YxEJM"
	tracks := []media.Track{
		{ID: "bv:" + bv + ".101", Source: media.SourceBilibili},
		{ID: "bv:" + bv + ".202", Source: media.SourceBilibili},
		{ID: "bv:" + bv + ".303", Source: media.SourceBilibili},
	}
	if i, err := Start(tracks, bv+".202"); err != nil || i != 1 {
		t.Fatalf("CID start %d, %v", i, err)
	}
	if i, err := Start(tracks, bv); err != nil || i != 0 {
		t.Fatalf("bare BV start %d, %v", i, err)
	}
	if _, err := Start(tracks, bv+".999"); !errors.Is(err, ErrPartUnavailable) {
		t.Fatalf("vanished CID: %v", err)
	}
	if _, err := Start(nil, bv); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("empty video: %v", err)
	}
}
