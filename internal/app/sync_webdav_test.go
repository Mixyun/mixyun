package app

import (
	"errors"
	"testing"

	"github.com/mixyun/mixyun/internal/gitsync"
)

func TestWebDAVCredentialScope(t *testing.T) {
	keeper := newKeeper()
	application := openSyncing(t, gitsync.NewMemory(), keeper)
	service := &Sync{application}
	if err := service.Stop(); err != nil {
		t.Fatal(err)
	}
	config, err := service.davConfig("https://nas.example/home/", "user", "pass")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.keepWebDAV(config, "pass"); err != nil {
		t.Fatal(err)
	}
	if !service.Status().WebDAV || keeper.kept[syncSecret] != nil {
		t.Fatal("WebDAV reused GitHub credentials")
	}
	if _, err := application.syncRemote(config, ""); err != nil {
		t.Fatal(err)
	}
	config.Repo = "https://other.example/"
	if _, err := application.syncRemote(config, ""); !errors.Is(err, gitsync.ErrBadToken) {
		t.Fatal("credentials not bound to folder")
	}
	if err := service.Stop(); err != nil || keeper.kept["webdav-sync"] != nil {
		t.Fatal("stop did not clear WebDAV credentials")
	}
}
