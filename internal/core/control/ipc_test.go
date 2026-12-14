package control

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalEndpoint(t *testing.T) {
	dir := t.TempDir()
	stop, err := Listen(dir, "test", Service{})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	file := filepath.Join(dir, endpointFile)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var ep endpoint
	if json.Unmarshal(raw, &ep) != nil || ep.Token == "" {
		t.Fatal("missing endpoint")
	}
	conn, err := net.DialTimeout("tcp4", ep.Address, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	if err := json.NewEncoder(conn).Encode(message{"wrong", Request{Command: "status"}}); err != nil {
		t.Fatal(err)
	}
	var result Response
	if json.NewDecoder(conn).Decode(&result) == nil {
		t.Fatal("unauthenticated request got a response")
	}
	if res, err := Call(t.Context(), dir, Request{Command: "status"}); err != nil || res.OK || res.Error == "" {
		t.Fatalf("starting player: %+v %v", res, err)
	}
	stop()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("stale endpoint")
	}
}

func TestLocalIdentityRotates(t *testing.T) {
	dir := t.TempDir()
	identity := func() string {
		t.Helper()
		id, err := LocalIdentity(dir)
		if err != nil {
			t.Fatal(err)
		}
		return id.Fingerprint().String()
	}
	first, err := Listen(dir, "desktop", Service{})
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	key := identity()
	if identity() != key {
		t.Fatal("client and desktop identities differ")
	}
	first()
	second, err := Listen(dir, "desktop", Service{})
	if err != nil {
		t.Fatal(err)
	}
	defer second()
	if identity() == key {
		t.Fatal("reused previous desktop session identity")
	}
}
