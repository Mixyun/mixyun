package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/flac"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/stream"
)

func TestNASNativePlayback(t *testing.T) {
	data := flacTagged(t, "TITLE="+strings.Repeat("x", 180000))
	var reads atomic.Int32
	var interrupted atomic.Bool
	pending := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		user, password, ok := request.BasicAuth()
		if !ok || user != "listener" || password != "sample-password" {
			t.Error("missing credentials")
			writer.WriteHeader(401)
			return
		}
		if request.Method == "PROPFIND" {
			writer.WriteHeader(207)
			fmt.Fprint(writer, davStart, davItem("/music/", true), davItem("/music/中文%20%23.flac", false), "</d:multistatus>")
			return
		}
		if request.Method != "GET" || request.URL.Path != "/music/中文 #.flac" || request.Header.Get("Range") == "" {
			t.Error("unexpected audio request")
			writer.WriteHeader(400)
			return
		}
		switch reads.Add(1) {
		case 1:
			writer.WriteHeader(503)
			return
		case 3:
			close(pending)
			<-request.Context().Done()
			return
		}
		writer.Header().Set("ETag", `"track"`)
		http.ServeContent(writer, request, "track.flac", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	application := &App{nasStore: jsonSecret[nasCredential]{testSecret(t, newKeeper(), nil)}, nasTransport: server.Client().Transport}
	accounts := Accounts{application}
	account := NASAccount{server.URL + "/music/", "listener"}
	ctx := t.Context()
	entries, err := accounts.NASConnect(ctx, account, "sample-password")
	if err != nil || len(entries) != 1 {
		t.Fatalf("connect: %v %v", entries, err)
	}
	saved, err := accounts.NASAccount(ctx)
	if err != nil || saved != account {
		t.Fatal("saved account mismatch")
	}
	track := saved.Track("", entries[0].Name)
	playback := Player{application}
	prepared, err := playback.Prepare(ctx, track)
	if err != nil || strings.Contains(prepared.URL, "listener") || strings.Contains(prepared.URL, server.URL) {
		t.Fatal("invalid playback URL", err)
	}
	source, err := application.openNative(ctx, prepared.URL, interrupted.Load)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if _, err := source.Seek(-32, io.SeekEnd); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, err := source.Read(make([]byte, 32)); result <- err }()
	select {
	case <-pending:
	case <-time.After(5 * time.Second):
		t.Fatal("seek never requested another range")
	}
	interrupted.Store(true)
	source.Wake()
	select {
	case err := <-result:
		if !errors.Is(err, stream.ErrInterrupted) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("read not interrupted")
	}
	interrupted.Store(false)
	tail := make([]byte, 32)
	if _, err := io.ReadFull(source, tail); err != nil || !bytes.Equal(tail, data[len(data)-32:]) {
		t.Fatal("wrong bytes after seek", err)
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if duration, err := audio.Probe(source); err != nil || duration <= 0 {
		t.Fatal("FLAC probe", duration, err)
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	decoder, err := flac.NewReader(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decoder.SeekSample(decoder.Info().Samples / 2); err != nil {
		t.Fatal(err)
	}
	if _, err := decoder.ReadFrame(); err != nil {
		t.Fatal(err)
	}
	if err := accounts.NASDisconnect(); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Read(make([]byte, 1)); !errors.Is(err, ErrNASAccess) {
		t.Fatal("disconnected stream still readable", err)
	}
	if _, err := playback.Prepare(ctx, track); !errors.Is(err, ErrNASAccess) {
		t.Fatal("disconnected track reopened", err)
	}
}

func TestNASRejectsBadRanges(t *testing.T) {
	for _, status := range []int{200, 206, 401, 403, 416} {
		server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Content-Range", "bytes 2-4/8")
			writer.WriteHeader(status)
			fmt.Fprint(writer, "abc")
		}))
		request, err := http.NewRequest(http.MethodGet, server.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		reader := nasAudio{request: request, client: server.Client()}
		_, _, err = reader.readBlock(t.Context(), 0, 3)
		server.Close()
		expected := errNASRange
		if status == 401 || status == 403 {
			expected = ErrNASAccess
		}
		if !errors.Is(err, expected) {
			t.Errorf("status %d: %v", status, err)
		}
	}
}
