package app

import (
	"bytes"
	"encoding/binary"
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
)

func nasTestWAV() []byte {
	data := make([]byte, 44+96000)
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
	binary.LittleEndian.PutUint32(data[40:], 96000)
	return data
}

func TestNASAudioFormats(t *testing.T) {
	files := map[string][]byte{"file.wav": nasTestWAV(), "file.flac": flacTagged(t, "TITLE=demo")}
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
	data := nasTestWAV()[:4844]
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
