package plugins

import (
	"context"
	"testing"
	"time"
)

func installStuckActivate(h *testHost) {
	h.t.Helper()
	h.install("stuck", manifest("stuck"), map[string]string{"index.js": `
export default (api) => { for (;;) {} };`})
}

func TestSyncAndWaitContextCanBeCanceled(t *testing.T) {
	old := stopWait
	stopWait = 50 * time.Millisecond
	t.Cleanup(func() { stopWait = old })

	h := newTestHost(t)
	installStuckActivate(h)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		h.SyncAndWaitContext(ctx, []string{"stuck"}, h.a.Services().Addons.List().Plugins)
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("SyncAndWaitContext returned while activate was still stuck")
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("SyncAndWaitContext ignored cancellation")
	}
}

func TestCloseUnblocksSyncAndWait(t *testing.T) {
	old := stopWait
	stopWait = 50 * time.Millisecond
	t.Cleanup(func() { stopWait = old })

	h := newTestHost(t)
	installStuckActivate(h)
	synced := make(chan struct{})
	go func() {
		h.SyncAndWait([]string{"stuck"}, h.a.Services().Addons.List().Plugins)
		close(synced)
	}()
	h.wait("the stuck plugin to run", func() bool { return h.Running("stuck") })
	closed := make(chan struct{})
	go func() {
		h.Close()
		close(closed)
	}()
	for name, ch := range map[string]chan struct{}{"SyncAndWait": synced, "Close": closed} {
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s deadlocked with the other", name)
		}
	}
}
