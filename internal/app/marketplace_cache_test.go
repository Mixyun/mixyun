package app

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

// blockingRegistryTransport holds a registry request until released.
type blockingRegistryTransport struct {
	started chan struct{}
	release chan struct{}
}

func (t *blockingRegistryTransport) RoundTrip(*http.Request) (*http.Response, error) {
	select {
	case <-t.started:
	default:
		close(t.started)
	}
	<-t.release
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(`{"version":2,"themes":[],"plugins":[]}`)),
	}, nil
}

func marketplaceTestAddons(t *testing.T, client *http.Client) *Addons {
	t.Helper()
	dir := t.TempDir()
	sf, err := store.OpenWith(filepath.Join(dir, "settings.json"), settings.Default(), settings.Decode)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{settings: sf, addons: addons.NewManager(filepath.Join(dir, "addons"), nil)}
	a.addons.HTTP = client
	return &Addons{a: a}
}

// TestRegistryFetchOutsideCacheLock clears the cache while a registry fetch
// is in flight, as turning the marketplace off does: the clear must not wait
// on the network, and the late answer must not be written back.
func TestRegistryFetchOutsideCacheLock(t *testing.T) {
	clearRegistryCache()
	tr := &blockingRegistryTransport{started: make(chan struct{}), release: make(chan struct{})}
	svc := marketplaceTestAddons(t, &http.Client{Transport: tr})

	fetched := make(chan struct{})
	go func() {
		svc.Registry(context.Background(), true)
		close(fetched)
	}()
	<-tr.started

	cleared := make(chan struct{})
	go func() {
		clearRegistryCache()
		close(cleared)
	}()
	select {
	case <-cleared:
	case <-time.After(3 * time.Second):
		t.Fatal("clearing the registry cache blocked on the in-flight fetch")
	}

	close(tr.release)
	<-fetched

	registryCache.Lock()
	url := registryCache.url
	registryCache.Unlock()
	if url != "" {
		t.Errorf("the invalidated answer was cached for %q", url)
	}
}
