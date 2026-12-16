package engine

import (
	"context"
	"crypto/aes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// eapiRequest is the level and path of one sealed eapi request.
type eapiRequest struct {
	path  string
	level string
}

// fakeEAPI answers the desktop eapi with respond, which gets each request.
// A non-nil error from respond fails the request as a network error.
type fakeEAPI struct {
	requests []eapiRequest
	respond  func(eapiRequest) (int, string, error)
}

func (f *fakeEAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, err
	}
	raw, err := hex.DecodeString(form.Get("params"))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher([]byte("e82ckenh8dichen8"))
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(raw))
	for i := 0; i < len(raw); i += aes.BlockSize {
		block.Decrypt(out[i:i+aes.BlockSize], raw[i:i+aes.BlockSize])
	}
	pad := int(out[len(out)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(out) {
		return nil, fmt.Errorf("bad padding %d", pad)
	}
	parts := strings.Split(string(out[:len(out)-pad]), "-36cd479b6b5-")
	if len(parts) != 3 {
		return nil, errors.New("malformed eapi body")
	}
	var params struct {
		Level string `json:"level"`
	}
	if err := json.Unmarshal([]byte(parts[1]), &params); err != nil {
		return nil, err
	}
	r := eapiRequest{path: parts[0], level: params.Level}
	f.requests = append(f.requests, r)
	status, answer, err := f.respond(r)
	if err != nil {
		return nil, err
	}
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(answer)),
		Request:    req,
	}, nil
}

func netEaseClient(f *fakeEAPI) *netease.Client {
	c := netease.New()
	c.HTTP = &http.Client{Transport: f}
	c.SetSession("SESSION")
	return c
}

func audioAnswer(id, typ, level string, br int) string {
	return fmt.Sprintf(`{"code":200,"data":[{"id":%s,"url":"https://m7.music.126.net/a.%s","size":1000,"type":%q,"br":%d,"level":%q}]}`,
		id, typ, typ, br, level)
}

func unavailableAnswer(level string) string {
	return fmt.Sprintf(`{"code":200,"data":[{"id":1,"url":"https://m7.music.126.net/preview.mp3","type":"mp3","br":128000,"freeTrialInfo":{"start":0}}]}`)
}

func TestResolveNetEaseStreamFallsBackToEntitledLevel(t *testing.T) {
	f := &fakeEAPI{respond: func(r eapiRequest) (int, string, error) {
		switch r.level {
		case "hires":
			return 200, unavailableAnswer(r.level), nil
		case "lossless":
			return 200, unavailableAnswer(r.level), nil
		default:
			return 200, audioAnswer("1", "mp3", "exhigh", 320000), nil
		}
	}}
	s, err := ResolveNetEaseStream(context.Background(), netEaseClient(f), "1", "hires")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"hires", "lossless", "exhigh"}
	if len(f.requests) != len(want) {
		t.Fatalf("levels asked = %+v, want %v", f.requests, want)
	}
	for i, req := range f.requests {
		if req.level != want[i] || req.path != "/api/song/enhance/player/url/v1" {
			t.Errorf("request %d = %+v, want level %s", i, req, want[i])
		}
	}
	if s.Level != "exhigh" || s.MimeType != "audio/mpeg" || s.Bitrate != 320 || s.Size != 1000 {
		t.Errorf("stream = %+v", s)
	}
}

func TestResolveNetEaseStreamDegradesToStandard(t *testing.T) {
	f := &fakeEAPI{respond: func(r eapiRequest) (int, string, error) {
		if r.level == "standard" {
			return 200, audioAnswer("1", "mp3", "standard", 128000), nil
		}
		return 200, `{"code":200,"data":[]}`, nil
	}}
	s, err := ResolveNetEaseStream(context.Background(), netEaseClient(f), "1", "hires")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != 5 || s.Level != "standard" || s.MimeType != "audio/mpeg" {
		t.Errorf("asked %+v, got %+v", f.requests, s)
	}
}

func TestResolveNetEaseStreamSaverAsksStandardOnly(t *testing.T) {
	f := &fakeEAPI{respond: func(r eapiRequest) (int, string, error) {
		return 200, audioAnswer("1", "mp3", "standard", 128000), nil
	}}
	if _, err := ResolveNetEaseStream(context.Background(), netEaseClient(f), "1", "standard"); err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != 1 || f.requests[0].level != "standard" {
		t.Errorf("asked %+v, want standard alone", f.requests)
	}
}

func TestResolveNetEaseStreamKeepsVerifiedStreamOnTransientError(t *testing.T) {
	down := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	f := &fakeEAPI{respond: func(r eapiRequest) (int, string, error) {
		switch r.level {
		case "hires":
			// NetEase gave exhigh for the Hi-Res request: try lossless next.
			return 200, audioAnswer("1", "mp3", "exhigh", 320000), nil
		case "lossless":
			return 0, "", down
		default:
			t.Errorf("asked %s after a verified lower stream", r.level)
			return 200, unavailableAnswer(r.level), nil
		}
	}}
	s, err := ResolveNetEaseStream(context.Background(), netEaseClient(f), "1", "hires")
	if err != nil {
		t.Fatal(err)
	}
	if s.Level != "exhigh" || len(f.requests) != 2 {
		t.Errorf("stream = %+v, asked %+v", s, f.requests)
	}
}

func TestResolveNetEaseStreamStopsOnRefusal(t *testing.T) {
	f := &fakeEAPI{respond: func(r eapiRequest) (int, string, error) {
		return 200, `{"code":200,"data":[{"id":1,"code":-110}]}`, nil
	}}
	_, err := ResolveNetEaseStream(context.Background(), netEaseClient(f), "1", "hires")
	if !errors.Is(err, netease.ErrRefused) {
		t.Fatalf("err = %v, want ErrRefused", err)
	}
	if len(f.requests) != 1 {
		t.Errorf("refusal asked %d levels: %+v", len(f.requests), f.requests)
	}
}

func TestResolveNetEaseStreamDoesNotFallBackOnOtherRecording(t *testing.T) {
	f := &fakeEAPI{respond: func(r eapiRequest) (int, string, error) {
		return 200, audioAnswer("2", "mp3", "standard", 128000), nil
	}}
	_, err := ResolveNetEaseStream(context.Background(), netEaseClient(f), "1", "hires")
	if !errors.Is(err, netease.ErrOtherRecording) || len(f.requests) != 1 {
		t.Fatalf("err = %v, asked %d levels", err, len(f.requests))
	}
}

func TestNetEaseStreamMime(t *testing.T) {
	for _, c := range []struct{ typ, mime string }{
		{"flac", "audio/flac"},
		{"mp3", "audio/mpeg"},
		{"m4a", "audio/mp4"},
		{"mp4", "audio/mp4"},
		{"aac", "audio/mp4"},
	} {
		s := netEaseStream(netease.Audio{URL: "https://x/a", Type: c.typ, Bitrate: 320000, Level: "exhigh"})
		if s.MimeType != c.mime || s.Bitrate != 320 || s.Level != "exhigh" {
			t.Errorf("%s: %+v", c.typ, s)
		}
	}
}

func TestNetEaseLevel(t *testing.T) {
	if got := NetEaseLevel(stream.QualityBest); got != "hires" {
		t.Errorf("best = %q, want hires", got)
	}
	if got := NetEaseLevel(stream.QualitySaver); got != "standard" {
		t.Errorf("saver = %q, want standard", got)
	}
}
