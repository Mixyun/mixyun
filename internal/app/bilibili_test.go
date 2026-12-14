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
