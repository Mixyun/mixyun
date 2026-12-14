package main

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/locales"
)

func TestBilibiliLoginDialog(t *testing.T) {
	s := newTestShell(t)
	w := testerOf(t, s, 390, 844)
	show(s, w, "/settings/accounts")
	if !w.HasText(locales.AccountSettingsBilibiliTitle()) {
		t.Fatalf("missing Bilibili sign-in: %q", w.Texts())
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.neteaseQR = neteaseQRState{open: true, seq: 3, cancel: cancel, bilibili: true, matrix: [][]bool{{true}}}
	s.netEaseLoginResult(3, netease.QRConfirm, nil)
	w.Frame()
	if !w.HasText(locales.AccountSettingsBilibiliConfirm()) {
		t.Fatalf("wrong confirmation: %q", w.Texts())
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if ctx.Err() == nil || s.neteaseQR.open {
		t.Fatal("login still active")
	}
	s.neteaseQR.open = true
	s.netEaseLoginResult(3, netease.QRSigned, nil)
	if !s.neteaseQR.open {
		t.Fatal("stale confirmation closed dialog")
	}
}

func TestBilibiliLibrary(t *testing.T) {
	s := newTestShell(t)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Bilibili: true}}
	s.loads["bilibili:favorites"] = &loaded[[]media.Playlist]{done: true, value: []media.Playlist{{ID: "bv:fav.123.99", Title: "Concerts", Source: media.SourceBilibili, TrackCount: 3}}}
	w := testerOf(t, s, 1280, 1000)
	show(s, w, "/library/bilibili")
	if !w.HasText("Concerts") || !w.HasText(locales.AccountSettingsBilibiliFolders()) {
		t.Fatalf("missing favorites: %q", w.Texts())
	}
}
