package netease

import (
	"context"
	"crypto/aes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// decodeEAPI undoes eapi's AES-ECB sealing, returning the path and the JSON
// params the desktop client sent.
func decodeEAPI(t *testing.T, form url.Values) (string, map[string]any) {
	t.Helper()
	raw, err := hex.DecodeString(form.Get("params"))
	if err != nil {
		t.Fatalf("params: %v", err)
	}
	block, err := aes.NewCipher([]byte(eapiKey))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, len(raw))
	for i := 0; i < len(raw); i += aes.BlockSize {
		block.Decrypt(out[i:i+aes.BlockSize], raw[i:i+aes.BlockSize])
	}
	pad := int(out[len(out)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(out) {
		t.Fatalf("bad padding %d", pad)
	}
	out = out[:len(out)-pad]
	parts := strings.Split(string(out), "-36cd479b6b5-")
	if len(parts) != 3 {
		t.Fatalf("sealed request = %q", out)
	}
	var params map[string]any
	if err := json.Unmarshal([]byte(parts[1]), &params); err != nil {
		t.Fatalf("sealed params: %v (%s)", err, parts[1])
	}
	return parts[0], params
}

func TestSongAudioUsesDesktopEAPIAndSession(t *testing.T) {
	const songID = "186016"
	var (
		gotPath   string
		gotParams map[string]any
		gotCookie string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		gotCookie = r.Header.Get("Cookie")
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("form: %v", err)
		}
		gotPath, gotParams = decodeEAPI(t, form)
		fmt.Fprint(w, `{"code":200,"data":[{"id":186016,"url":"https://m7.music.126.net/a.flac",
			"size":12345678,"type":"flac","br":1411200,"expi":600,"level":"hires"}]}`)
	}))
	defer srv.Close()

	c := New()
	c.eapiURL = srv.URL
	c.SetSession("SECRET-U")
	a, err := c.SongAudio(context.Background(), songID, "hires")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/song/enhance/player/url/v1" {
		t.Errorf("path = %q", gotPath)
	}
	if gotParams["ids"] != "["+songID+"]" || gotParams["level"] != "hires" || gotParams["encodeType"] != "flac" {
		t.Errorf("params = %v", gotParams)
	}
	if !strings.Contains(gotCookie, CookieName+"=SECRET-U") || !strings.Contains(gotCookie, "deviceId=") {
		t.Errorf("Cookie = %q", gotCookie)
	}
	if a.URL != "https://m7.music.126.net/a.flac" || a.Size != 12345678 || a.Type != "flac" ||
		a.Bitrate != 1411200 || a.Level != "hires" {
		t.Errorf("audio = %+v", a)
	}
	if left := time.Until(a.Expires); left < 9*time.Minute || left > 11*time.Minute {
		t.Errorf("expires in %v, want 10m", left)
	}
}

func TestSongAudioReadsAnswer(t *testing.T) {
	tests := []struct {
		name     string
		answer   string
		wantErr  error
		wantAny  bool
		wantType string
		wantLvl  string
	}{
		{
			name:     "inferred level and type",
			answer:   `{"code":200,"data":[{"id":1,"url":"https://x/a.mp3","size":5,"br":128000,"encodeType":"mp3"}]}`,
			wantType: "mp3", wantLvl: "standard",
		},
		{
			name:    "preview is unavailable",
			answer:  `{"code":200,"data":[{"id":1,"url":"https://x/a.mp3","freeTrialInfo":{"start":0}}]}`,
			wantErr: ErrUnavailable,
		},
		{
			name:    "no audio is unavailable",
			answer:  `{"code":200,"data":[{"id":1,"url":"","code":0}]}`,
			wantErr: ErrUnavailable,
		},
		{
			name:    "empty data is unavailable",
			answer:  `{"code":200,"data":[]}`,
			wantErr: ErrUnavailable,
		},
		{
			name:    "refused quality",
			answer:  `{"code":200,"data":[{"id":1,"code":-110}]}`,
			wantErr: ErrRefused,
		},
		{
			name:    "another recording",
			answer:  `{"code":200,"data":[{"id":2,"url":"https://x/a.mp3","type":"mp3","br":128000}]}`,
			wantErr: ErrOtherRecording,
		},
		{
			name:    "unknown format",
			answer:  `{"code":200,"data":[{"id":1,"url":"https://x/a.wav","type":"wav","br":128000}]}`,
			wantAny: true,
		},
		{
			name:    "unknown level",
			answer:  `{"code":200,"data":[{"id":1,"url":"https://x/a.mp3","type":"mp3","br":128000,"level":"ultra"}]}`,
			wantAny: true,
		},
		{
			name:    "lossless without flac",
			answer:  `{"code":200,"data":[{"id":1,"url":"https://x/a.mp3","type":"mp3","br":320000,"level":"lossless"}]}`,
			wantErr: ErrUnavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, tt.answer)
			}))
			defer srv.Close()
			c := New()
			c.eapiURL = srv.URL
			a, err := c.SongAudio(context.Background(), "1", "standard")
			switch {
			case tt.wantAny:
				if err == nil {
					t.Fatalf("SongAudio = %+v, want an error", a)
				}
				return
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				if a != (Audio{}) {
					t.Errorf("audio on error = %+v, want zero", a)
				}
				return
			case err != nil:
				t.Fatal(err)
			}
			if a.Type != tt.wantType || a.Level != tt.wantLvl {
				t.Errorf("audio = %+v, want type %s level %s", a, tt.wantType, tt.wantLvl)
			}
		})
	}
}

func TestSongAudioDoesNotUseWeapi(t *testing.T) {
	weapiCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/weapi/") {
			weapiCalls++
		}
		fmt.Fprint(w, `{"code":200,"data":[{"id":1,"url":"https://x/a.mp3","type":"mp3","br":128000}]}`)
	}))
	defer srv.Close()
	c := New()
	c.BaseURL, c.eapiURL = srv.URL, srv.URL
	if _, err := c.SongAudio(context.Background(), "1", "standard"); err != nil {
		t.Fatal(err)
	}
	if weapiCalls != 0 {
		t.Fatalf("SongAudio asked the web player's weapi %d times", weapiCalls)
	}
}

func TestSongAudioBadJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `not json`)
	}))
	defer srv.Close()
	c := New()
	c.eapiURL = srv.URL
	if _, err := c.SongAudio(context.Background(), "1", "standard"); err == nil {
		t.Fatal("SongAudio accepted a non-JSON answer")
	}
}
