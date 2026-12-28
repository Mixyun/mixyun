package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/player"
)

func nasTestWAV(seconds int) []byte {
	data := make([]byte, 44+96000*seconds)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], 48000)
	binary.LittleEndian.PutUint32(data[28:], 96000)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(len(data)-44))
	return data
}

func TestNASAudioFormats(t *testing.T) {
	files := map[string][]byte{"file.wav": nasTestWAV(1), "file.flac": flacTagged(t, "TITLE=demo")}
	for name, fixture := range map[string]string{"file.mp3": "../audio/testdata/tone.mp3", "file.m4a": "../../mp4/testdata/progressive.m4a"} {
		data, err := os.ReadFile(fixture)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		name := strings.TrimPrefix(request.URL.Path, "/")
		http.ServeContent(writer, request, name, time.Time{}, bytes.NewReader(files[name]))
	}))
	defer server.Close()
	application := &App{nasTransport: server.Client().Transport, nasStore: jsonSecret[nasCredential]{testSecret(t, newKeeper(), nil)}}
	account := NASAccount{server.URL, "test"}
	if err := application.nasStore.Save(nasCredential{Folder: account.Folder, Username: account.Username, Password: "sample"}); err != nil {
		t.Fatal(err)
	}
	playback := Player{application}
	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			prepared, err := playback.Prepare(t.Context(), account.Track("", name))
			if err != nil {
				t.Fatal(err)
			}
			source, err := application.openNative(t.Context(), prepared.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer source.Close()
			duration, err := audio.Probe(source)
			if err != nil || duration <= 0 {
				t.Fatalf("decode: %v %v", duration, err)
			}
			for _, offset := range []int{len(data) - 16, 0, len(data) / 2} {
				if _, err := source.Seek(int64(offset), io.SeekStart); err != nil {
					t.Fatal(err)
				}
				block := make([]byte, 16)
				if _, err := io.ReadFull(source, block); err != nil || !bytes.Equal(block, data[offset:offset+16]) {
					t.Fatalf("seek %d: %v", offset, err)
				}
			}
		})
	}
}

func BenchmarkNASLibrary10000(bench *testing.B) {
	var listing strings.Builder
	listing.WriteString(davStart + davItem("/", true))
	for position := range 10000 {
		listing.WriteString(strings.Replace(davItem(fmt.Sprintf("%05d.wav", position), false), "</d:prop>", `<d:getetag>"v1"</d:getetag></d:prop>`, 1))
	}
	listing.WriteString("</d:multistatus>")
	data := nasTestWAV(1)[:4844]
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	binary.LittleEndian.PutUint32(data[40:], uint32(len(data)-44))
	var reads atomic.Int64
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == "PROPFIND" {
			writer.WriteHeader(207)
			io.WriteString(writer, listing.String())
			return
		}
		reads.Add(1)
		http.ServeContent(writer, request, "track.wav", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	secret := newSecretStore(bench.TempDir(), "nas-bench", "", "nas-bench.dpapi")
	keeper := newKeeper()
	secret.keep = keeper
	application := &App{opts: Options{CacheDir: bench.TempDir()}, nasTransport: server.Client().Transport, nasStore: jsonSecret[nasCredential]{secret}}
	account := NASAccount{server.URL, "test"}
	if err := application.nasStore.Save(nasCredential{Folder: account.Folder, Username: account.Username, Password: "sample"}); err != nil {
		bench.Fatal(err)
	}
	accounts := Accounts{application}
	bench.ResetTimer()
	for pass := 0; pass <= bench.N; pass++ {
		started := time.Now()
		index, err := accounts.ScanNAS(bench.Context(), account)
		if err != nil || len(index.Tracks) != 10000 {
			bench.Fatal("scan failed", err)
		}
		count := reads.Swap(0)
		bench.Logf("pass=%d elapsed=%v GET=%d credential reads=%d", pass, time.Since(started), count, keeper.gets)
		if keeper.gets != 1 {
			bench.Fatal("unexpected credential reads", keeper.gets)
		}
		keeper.gets = 0
		if pass > 0 && count != 0 {
			bench.Fatal("read unchanged files")
		}
		if pass == 0 {
			bench.ResetTimer()
		}
	}
}

// Exercise the native decoder and Range reader together. The server drops
// connections while the network probe reports the simulated outage.
func TestNASResumesAfterNetworkLoss(t *testing.T) {
	data := nasTestWAV(90)
	var offline, dropped atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			dropped.Store(true)
			panic(http.ErrAbortHandler)
		}
		if r.Header.Get("Range") == "" {
			t.Error("expected a Range request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("ETag", `"track"`)
		http.ServeContent(w, r, "track.wav", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	a := newQuietApp(t, func(opts *Options) { opts.SecretKeeper = newKeeper() })
	testProvider(t, a, "nas", "nas")
	a.nasTransport = server.Client().Transport
	account := NASAccount{server.URL + "/music/", "listener"}
	if err := a.nasStore.Save(nasCredential{Folder: account.Folder, Username: account.Username, Password: "sample"}); err != nil {
		t.Fatal(err)
	}
	a.online = online.New(func(context.Context) error {
		if offline.Load() {
			return errors.New("offline")
		}
		return nil
	})
	engine := audio.NewEngine(a.openNative, startSilent, engineEvents{a})
	defer engine.Close()
	p := player.New(playerServices{a}, engine, connectDevice{a}, player.Saved{})
	a.goPlayer.Store(p)
	defer p.Flush()
	defer p.Close()
	track := account.Track("", "track.wav")
	p.PlayTracks([]media.Track{track}, 0)
	waitPlayer(t, p, "initial playback", func(s player.State) bool { return s.Playing && s.Position >= time.Second })
	before := p.State()
	offline.Store(true)
	server.CloseClientConnections()
	a.online.Kick()
	// Wait for the buffered audio to drain and the reader to exhaust its retries.
	deadline := time.Now().Add(20 * time.Second)
	for !p.State().Waiting {
		if time.Now().After(deadline) {
			t.Fatalf("never waited for network: %+v", p.State())
		}
		time.Sleep(20 * time.Millisecond)
	}
	held := p.State()
	if !dropped.Load() || !held.WillPlay || held.Position < before.Position {
		t.Fatalf("lost playback state: %+v", held)
	}
	offline.Store(false)
	a.online.Kick()
	waitPlayer(t, p, "resumed playback", func(s player.State) bool {
		if s.Playing && !s.Buffering && s.Position < held.Position-time.Second {
			t.Fatalf("restarted at %v after waiting at %v", s.Position, held.Position)
		}
		return s.Playing && !s.Waiting && !s.Buffering && s.Position > held.Position
	})
	after := p.State()
	if len(after.Queue) != 1 || after.Index != 0 || after.Queue[0].UID != before.Queue[0].UID || after.Position-held.Position > time.Second {
		t.Fatalf("unexpected resume at %v from %v, queue: %+v", after.Position, held.Position, after.Queue)
	}
}
