package stream

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/kugou"
)

func TestKugouKey(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	key := KugouKey(hash)
	if key != "kg."+strings.ToUpper(hash) || !ValidVideoID(key) || !IsKugouKey(key) {
		t.Fatalf("KugouKey(%q) = %q, valid=%v is=%v", hash, key, ValidVideoID(key), IsKugouKey(key))
	}
	for _, bad := range []string{"kg.", "kg:abc", "kg.short", "kg." + hash + "x", "bv." + hash} {
		if ValidVideoID(bad) || IsKugouKey(bad) {
			t.Errorf("accepted invalid Kugou key %q", bad)
		}
	}
}

func TestKugouFailureMessage(t *testing.T) {
	p := NewProxy(&Resolver{})
	key := KugouKey("0123456789abcdef0123456789abcdef")
	for _, tc := range []struct {
		err  error
		want string
	}{
		{kugou.ErrRestricted, "paid or restricted"},
		{kugou.ErrUnavailable, "no playable audio"},
		{kugou.ErrUnverified, "can't confirm"},
		{kugou.ErrTransport, "unavailable"},
	} {
		p.fail(nil, key, tc.err)
		if got := p.Failure(key); !strings.Contains(got, tc.want) {
			t.Errorf("failure of %v = %q, want %q", tc.err, got, tc.want)
		}
	}
}

type kugouRedirectTransport struct {
	requests atomic.Int32
}

func (t *kugouRedirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.requests.Add(1)
	return &http.Response{
		StatusCode: http.StatusFound,
		Header:     http.Header{"Location": []string{"https://evil.invalid/audio.mp3"}},
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    req,
	}, nil
}

// TestKugouAudioRedirectStaysOnKugou refuses a Kugou audio redirect to
// another host before that host is contacted.
func TestKugouAudioRedirectStaysOnKugou(t *testing.T) {
	tr := &kugouRedirectTransport{}
	p := NewProxy(&Resolver{})
	p.HTTP = &http.Client{Transport: tr}
	_, err := p.request(context.Background(), "https://sharefs.kugou.com/audio.mp3", nil, 0, 1023)
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("redirect error = %v", err)
	}
	if n := tr.requests.Load(); n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}
	if errors.Is(err, context.Canceled) {
		t.Errorf("redirect error was cancellation: %v", err)
	}
}
