package main

import (
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"
)

func watchNotices(t *testing.T, b *StandaloneBackend) <-chan player.Notice {
	t.Helper()
	ch := make(chan player.Notice, 8)
	cancel := b.Notices(func(n player.Notice) {
		select {
		case ch <- n:
		default:
		}
	})
	t.Cleanup(cancel)
	return ch
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; {
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func waitNotice(t *testing.T, ch <-chan player.Notice, want string) player.Notice {
	t.Helper()
	select {
	case n := <-ch:
		if !strings.Contains(n.Message, want) {
			t.Fatalf("notice %q, want %q", n.Message, want)
		}
		return n
	case <-time.After(5 * time.Second):
		t.Fatalf("no notice containing %q", want)
		return player.Notice{}
	}
}
