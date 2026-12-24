package pluginsources

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPluginAudioStall(t *testing.T) {
	for _, headers := range []bool{false, true} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if headers {
				w.Header().Set("Content-Type", "audio/mpeg")
				w.Header().Set("Content-Range", "bytes 0-11/128")
				w.WriteHeader(http.StatusPartialContent)
				w.Write([]byte("ID3"))
				w.(http.Flusher).Flush()
			}
			<-r.Context().Done()
		}))
		client := srv.Client()
		client.Timeout = 3 * time.Second
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		r := pluginAudio{client: client, request: req, stall: 100 * time.Millisecond}
		_, _, err = r.readBlock(t.Context(), 0, 12)
		srv.Close()
		if err != errPluginStall {
			t.Fatalf("headers %v: %v", headers, err)
		}
	}
}

func TestPluginAudioDialAddress(t *testing.T) {
	hosts := []string{"*.music.126.net"}
	for _, tt := range []struct {
		name, host, port, resolved string
		wantError                  string
	}{
		{"public", "m701.music.126.net", "443", "8.8.8.8:443", ""},
		{"Fake-IP", "m701.music.126.net", "443", "198.18.0.82:443", ""},
		{"mapped Fake-IP", "m801.music.126.net", "443", "[::ffff:198.19.255.254]:443", ""},
		{"literal Fake-IP", "198.18.0.82", "443", "198.18.0.82:443", "refusing Fake-IP"},
		{"undeclared host", "other.example", "443", "198.18.0.82:443", "refusing Fake-IP"},
		{"other port", "m701.music.126.net", "80", "198.18.0.82:80", "refusing Fake-IP"},
		{"loopback", "m701.music.126.net", "443", "127.0.0.1:443", "refusing local or private IP address 127.0.0.1"},
		{"private IPv4", "m701.music.126.net", "443", "192.168.1.1:443", "refusing local or private IP address 192.168.1.1"},
		{"private IPv6", "m701.music.126.net", "443", "[fd00::1]:443", "refusing local or private IP address fd00::1"},
		{"link-local", "m701.music.126.net", "443", "169.254.1.1:443", "refusing local or private IP address 169.254.1.1"},
		{"CGNAT", "m701.music.126.net", "443", "100.64.0.1:443", "refusing local or private IP address 100.64.0.1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := checkAudioDialAddress(tt.host, tt.port, tt.resolved, hosts)
			if tt.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("dial error = %v, want %q", err, tt.wantError)
			}
		})
	}
}

func TestPluginAudioReportsBlockedAddressWithoutURL(t *testing.T) {
	client := DefaultAudioClient([]string{"audio.example.com"})
	transport := client.Transport.(*http.Transport)
	transport.Proxy = nil
	dial := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dial(ctx, network, "127.0.0.1:443")
	}
	req, err := http.NewRequest(http.MethodGet, "https://audio.example.com/song?sign=placeholder", nil)
	if err != nil {
		t.Fatal(err)
	}
	r := pluginAudio{client: client}
	_, _, err = r.fetch(req, 0, 20)
	const want = "plugin audio: refusing local or private IP address 127.0.0.1"
	if err == nil || err.Error() != want {
		t.Fatalf("fetch error = %v, want %q", err, want)
	}
}

func TestPluginDASHContainerType(t *testing.T) {
	for _, tc := range []struct {
		declared, served, header string
		wantOK                   bool
	}{
		{"audio/mp4", "video/mp4", "\x00\x00\x00\x18ftypisom", true},
		{"audio/mpeg", "video/mp4", "\x00\x00\x00\x18ftypisom", false},
		{"audio/mp4", "video/mp4", "ID3notanmp4!", false},
		{"audio/mp4", "video/webm", "\x00\x00\x00\x18ftypisom", false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", tc.served)
			w.Header().Set("Content-Range", "bytes 0-11/128")
			w.WriteHeader(http.StatusPartialContent)
			w.Write([]byte(tc.header))
		}))
		reader := pluginAudio{client: server.Client(), mimeType: tc.declared}
		req, err := http.NewRequest(http.MethodGet, server.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = reader.fetch(req, 0, 12)
		server.Close()
		if (err == nil) != tc.wantOK {
			t.Errorf("declared %s, served %s, header %q: %v", tc.declared, tc.served, tc.header, err)
		}
	}
}
