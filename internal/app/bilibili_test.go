package app

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/fzn0x/mixmusic/internal/bilibili"
)

func TestBilibiliSessionLifecycle(t *testing.T) {
	dir := t.TempDir()
	keeper := newKeeper()
	var b biliAccount
	b.init(dir)
	b.secret = jsonSecret[bilibili.Session]{testSecret(t, keeper, nil)}
	candidate := bilibili.Session{Cookie: "sample", MID: 123, Name: "test"}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := b.commit(canceled, 0, candidate); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	keeper.setErr = errRefused
	if err := b.commit(t.Context(), 0, candidate); !errors.Is(err, errRefused) || b.connected() {
		t.Fatal("failed write published account")
	}
	keeper.setErr = nil
	if err := b.commit(t.Context(), 0, candidate); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(b.marker); err != nil || string(data) != "1" {
		t.Fatal("unexpected marker")
	}
	var restored biliAccount
	restored.init(dir)
	restored.secret = b.secret
	if !restored.connected() || keeper.gets != 0 {
		t.Fatal("startup read credential store")
	}
	got, gen, err := restored.load()
	if err != nil || got != candidate || keeper.gets != 1 {
		t.Fatal("failed to restore session")
	}
	if err := restored.finish(gen+1, bilibili.ErrSignedOut); !errors.Is(err, context.Canceled) || !restored.connected() {
		t.Fatal("stale reply cleared account")
	}
	if err := restored.finish(gen, bilibili.ErrFolder); !errors.Is(err, bilibili.ErrFolder) || !restored.connected() {
		t.Fatal("folder error cleared account")
	}
	if err := restored.finish(gen, bilibili.ErrSignedOut); !errors.Is(err, bilibili.ErrSignedOut) || restored.connected() {
		t.Fatal("expired session retained")
	}
	if err := restored.commit(t.Context(), gen, candidate); !errors.Is(err, context.Canceled) {
		t.Fatal("stale login accepted")
	}
	if _, err := os.Stat(b.marker); !os.IsNotExist(err) || len(keeper.kept) != 0 {
		t.Fatal("credentials survived expiry")
	}
}

// Switching accounts, in the app or between runs, leaves no room for the
// first account's folders: a reply that arrives after the switch is
// dropped, and the next start reads the account signed in last.
func TestBilibiliAccountSwitch(t *testing.T) {
	dir := t.TempDir()
	keeper := newKeeper()
	var first biliAccount
	first.init(dir)
	first.secret = jsonSecret[bilibili.Session]{testSecret(t, keeper, nil)}
	a := bilibili.Session{Cookie: "a", MID: 123, Name: "A"}
	if err := first.commit(t.Context(), 0, a); err != nil {
		t.Fatal(err)
	}
	// A restart shows the saved account without opening the store, and
	// loads it once, for the requests that need it.
	var restarted biliAccount
	restarted.init(dir)
	restarted.secret = first.secret
	if !restarted.connected() || keeper.gets != 0 {
		t.Fatal("startup read the credential store")
	}
	got, staleGeneration, err := restarted.load()
	if err != nil || got != a || keeper.gets != 1 {
		t.Fatal("failed to restore the account", err)
	}
	// Signing out and in again, with another account, is another session.
	if err := restarted.clear(); err != nil {
		t.Fatal(err)
	}
	b := bilibili.Session{Cookie: "b", MID: 456, Name: "B"}
	if err := restarted.commit(t.Context(), restarted.generation, b); err != nil {
		t.Fatal(err)
	}
	if got, _, err := restarted.load(); err != nil || got != b {
		t.Fatal("switch kept the first account", err)
	}
	// A reply of the first account that comes late reads as canceled and
	// clears nothing of the second.
	if err := restarted.finish(staleGeneration, bilibili.ErrSignedOut); !errors.Is(err, context.Canceled) {
		t.Fatalf("late reply: %v", err)
	}
	if !restarted.connected() {
		t.Fatal("late reply signed the second account out")
	}
	if got, _, err := restarted.load(); err != nil || got != b {
		t.Fatal("late reply changed the session", err)
	}
	// The next run reads the second account, not the first.
	var again biliAccount
	again.init(dir)
	again.secret = restarted.secret
	got, _, err = again.load()
	if err != nil || got != b {
		t.Fatal("restart read the first account", err)
	}
}
