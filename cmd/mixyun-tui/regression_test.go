package main

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/datalock"
)

// TestCLIScriptExitCodes keeps the exit codes scripts already depend on:
// 2 for a malformed command line, 1 when no player answers, 0 with JSON
// output for a command the running process handles. No server here: every
// well-formed command must fail fast instead of hanging.
func TestCLIScriptExitCodes(t *testing.T) {
	t.Setenv("MIXMUSIC_DATA_DIR", t.TempDir())
	start := time.Now()
	bad := [][]string{
		{"status", "extra"},
		{"queue-foo"},
		{"queue", "add"},
		{"queue", "remove", "-1"},
		{"queue", "move", "0"},
		{"seek"},
		{"seek", "NaN"},
		{"seek", "1", "2"},
		{"volume", "101"},
		{"search"},
		{"search", "song", "--limit", "0"},
		{"search", "song", "--bogus", "x"},
		{"play", "--id", "ne:1", "--query", "x"},
		{"playlist"},
		{"playlists", "--limit", "101"},
		{"lyrics", "extra"},
		{"unknown"},
	}
	for _, args := range bad {
		var out, errOut bytes.Buffer
		if code := command(t.Context(), args, &out, &errOut); code != 2 {
			t.Errorf("%v: exit %d, want 2 (stderr %q)", args, code, errOut.String())
		}
		if out.Len() != 0 {
			t.Errorf("%v: unexpected stdout %q", args, out.String())
		}
	}
	orphan := [][]string{
		{"status"}, {"queue"}, {"queue", "list"}, {"queue", "remove", "0"},
		{"seek", "30"}, {"volume", "40"}, {"search", "song"}, {"lyrics"},
		{"playlists"}, {"playlist", "mx:1"},
	}
	for _, args := range orphan {
		var out, errOut bytes.Buffer
		code := command(t.Context(), append(args, "--json"), &out, &errOut)
		if code != 1 {
			t.Errorf("%v: exit %d, want 1 (stdout %q)", args, code, out.String())
		}
		var res control.Response
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("%v: invalid JSON %q", args, out.String())
		}
		if res.OK || !strings.Contains(res.Error, "no active CLI endpoint") {
			t.Errorf("%v: %+v", args, res)
		}
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("no-endpoint failures took %v", elapsed)
	}
}

// TestCLIEndpointRecovery covers an endpoint file left behind by a killed
// process: the CLI must report a useful error, never hang, and a new
// listener on the same data directory must replace it and rotate the token.
func TestCLIEndpointRecovery(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIXMUSIC_DATA_DIR", dir)
	file := filepath.Join(dir, "cli-instance.json")
	call := func() (control.Response, string, time.Duration) {
		t.Helper()
		start := time.Now()
		res, err := control.Call(t.Context(), dir, control.Request{Command: "status"})
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		return res, msg, time.Since(start)
	}

	// A malformed file is reported, not decoded into a zero endpoint.
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, msg, _ := call(); !strings.Contains(msg, "invalid CLI endpoint") {
		t.Fatalf("malformed endpoint: %q", msg)
	}

	// A dead port from a killed process fails fast with a dial error.
	dead, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := dead.Addr().String()
	dead.Close()
	writeEndpoint(t, file, addr, "tok")
	if _, msg, elapsed := call(); msg == "" || elapsed > 3*time.Second {
		t.Fatalf("dead endpoint: %q after %v", msg, elapsed)
	}

	// A non-loopback address is refused before any connection is attempted.
	writeEndpoint(t, file, "192.0.2.1:9", "tok")
	if _, msg, _ := call(); !strings.Contains(msg, "expected a local CLI endpoint") {
		t.Fatalf("remote endpoint: %q", msg)
	}

	// A new listener replaces the stale file; the old token stays invalid.
	old := "stale-token"
	stop, err := control.Listen(dir, "daemon", control.Service{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := control.Call(t.Context(), dir, control.Request{Command: "status"})
	if err != nil || res.OK || !strings.Contains(res.Error, "player is starting") {
		t.Fatalf("after restart: %+v %v", res, err)
	}
	var ep struct{ Address, Token string }
	raw, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(raw, &ep) != nil {
		t.Fatalf("endpoint: %v %q", err, raw)
	}
	if ep.Token == "" || ep.Token == old {
		t.Fatalf("token not rotated: %q", ep.Token)
	}
	conn, err := net.DialTimeout("tcp4", ep.Address, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewEncoder(conn).Encode(map[string]any{"Token": old, "Request": map[string]any{"command": "status"}})
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	var reply control.Response
	if err := json.NewDecoder(conn).Decode(&reply); err == nil {
		t.Fatal("stale token was accepted")
	}
	conn.Close()

	stop()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("endpoint file survived shutdown")
	}
}

// TestDataLockIsolation checks that two data directories are independent and
// that a released lock can be taken again, as after an unclean exit.
func TestDataLockIsolation(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	a, _, err := datalock.Acquire(first, datalock.KindTUI)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := datalock.Acquire(second, datalock.KindTUI)
	if err != nil {
		t.Fatalf("second directory not isolated: %v", err)
	}
	defer b.Close()
	if _, _, err := datalock.Acquire(first, datalock.KindDesktop); err == nil {
		t.Fatal("same directory locked twice")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	again, _, err := datalock.Acquire(first, datalock.KindTUI)
	if err != nil {
		t.Fatalf("lock not recoverable after release: %v", err)
	}
	again.Close()
}

func writeEndpoint(t *testing.T, file, addr, token string) {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"Address": addr, "Token": token})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
