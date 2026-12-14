package qqmusic

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// lrcSample is self-made LRC text: two lines, timed, as a song's lyrics are.
const lrcSample = "[ti:probe]\n[00:01.20]first line\n[00:03.50]second line\n"

// transSample translates lrcSample line by line, at the same times.
const transSample = "[00:01.20]第一行\n[00:03.50]第二行\n"

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// lyricsServer answers with body, and reports what was asked of it.
func lyricsServer(t *testing.T, body any, calls *int) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		var req struct {
			Req struct {
				Module, Method string
				Param          struct {
					SongMID string `json:"songMID"`
					Crypt   int    `json:"crypt"`
				}
			} `json:"req_0"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if req.Req.Module != "music.musichallSong.PlayLyricInfo" || req.Req.Method != "GetPlayLyricInfo" {
			t.Errorf("asked %q.%q", req.Req.Module, req.Req.Method)
		}
		if req.Req.Param.Crypt != 0 {
			t.Errorf("asked for encrypted lyrics: crypt = %d", req.Req.Param.Crypt)
		}
		if req.Req.Param.SongMID != testMID {
			t.Errorf("asked for %q", req.Req.Param.SongMID)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, HTTP: srv.Client()}
}

// lyricAnswer is the module's envelope around a record.
func lyricAnswer(code int, data map[string]any) map[string]any {
	req := map[string]any{"code": code}
	if data != nil {
		req["data"] = data
	}
	return map[string]any{"code": 0, "req_0": req}
}

func TestLyrics(t *testing.T) {
	tests := []struct {
		name      string
		answer    map[string]any
		wantErr   error  // matched with errors.Is; nil for success
		wantLRC   string // substring the LRC must hold
		wantTrans string // substring the translation must hold
		wantInstr bool
	}{
		{
			name:      "synced lyrics with translation",
			answer:    lyricAnswer(0, map[string]any{"lyric": b64(lrcSample), "trans": b64(transSample)}),
			wantLRC:   "[00:03.50]second line",
			wantTrans: "第二行",
		},
		{
			name:    "lyrics without translation",
			answer:  lyricAnswer(0, map[string]any{"lyric": b64(lrcSample)}),
			wantLRC: "first line",
		},
		{
			name:    "plain lyrics",
			answer:  lyricAnswer(0, map[string]any{"lyric": b64("a line without a time\nanother\n")}),
			wantLRC: "another",
		},
		{
			name:      "instrumental placeholder",
			answer:    lyricAnswer(0, map[string]any{"lyric": b64("[00:00:00]this recording has no lyrics\n")}),
			wantInstr: true,
		},
		{
			name:      "metadata lines only time nothing but the placeholder",
			answer:    lyricAnswer(0, map[string]any{"lyric": b64("[ti:probe]\n[00:00.000]no lyrics\n")}),
			wantInstr: true,
		},
		{
			name:    "html entities are unescaped",
			answer:  lyricAnswer(0, map[string]any{"lyric": b64("[00:01.00]rock &amp; roll &apos;n&apos;\n")}),
			wantLRC: "rock & roll 'n'",
		},
		{
			name:    "crlf made lf",
			answer:  lyricAnswer(0, map[string]any{"lyric": b64("[00:01.00]one\r\n[00:02.00]two\r\n")}),
			wantLRC: "[00:01.00]one\n[00:02.00]two",
		},
		{
			name:    "no lyrics of the song",
			answer:  lyricAnswer(noLyricsCode, nil),
			wantErr: ErrNoLyrics,
		},
		{
			name:    "empty lyrics field",
			answer:  lyricAnswer(0, map[string]any{"lyric": ""}),
			wantErr: ErrNoLyrics,
		},
		{
			name:    "no data",
			answer:  lyricAnswer(0, nil),
			wantErr: ErrNoLyrics,
		},
		{
			name:    "encrypted after all",
			answer:  lyricAnswer(0, map[string]any{"lyric": b64(lrcSample), "crypt": 1}),
			wantErr: errLyricAnswer,
		},
		{
			name:    "not base64",
			answer:  lyricAnswer(0, map[string]any{"lyric": "not base64!"}),
			wantErr: errLyricAnswer,
		},
		{
			name:    "binary, not text",
			answer:  lyricAnswer(0, map[string]any{"lyric": base64.StdEncoding.EncodeToString([]byte{0xff, 0xfe, 0x00, 0x01})}),
			wantErr: errLyricAnswer,
		},
		{
			name:    "too large",
			answer:  lyricAnswer(0, map[string]any{"lyric": strings.Repeat("A", MaxLRC*2+4)}),
			wantErr: errLyricAnswer,
		},
		{
			name:    "module error",
			answer:  lyricAnswer(-1000, nil),
			wantErr: nil, // any error: checked by wantErrAny
		},
		{
			name:    "translation unreadable keeps the lyrics",
			answer:  lyricAnswer(0, map[string]any{"lyric": b64(lrcSample), "trans": "%%%"}),
			wantLRC: "first line",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			c := lyricsServer(t, tt.answer, &calls)
			l, err := c.Lyrics(context.Background(), testMID)
			if calls != 1 {
				t.Errorf("calls = %d; want 1", calls)
			}
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v; want %v", err, tt.wantErr)
				}
				return
			}
			if tt.name == "module error" {
				if err == nil || errors.Is(err, ErrNoLyrics) {
					t.Fatalf("err = %v; want a module error other than ErrNoLyrics", err)
				}
				return
			}
			if tt.wantLRC == "" && tt.wantTrans == "" && !tt.wantInstr {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if l.MID != testMID {
				t.Errorf("MID = %q", l.MID)
			}
			if tt.wantLRC != "" && !strings.Contains(l.LRC, tt.wantLRC) {
				t.Errorf("LRC = %q; want it to hold %q", l.LRC, tt.wantLRC)
			}
			if tt.wantTrans != "" && !strings.Contains(l.Translation, tt.wantTrans) {
				t.Errorf("Translation = %q; want it to hold %q", l.Translation, tt.wantTrans)
			}
			if l.Instrumental != tt.wantInstr {
				t.Errorf("Instrumental = %v; want %v", l.Instrumental, tt.wantInstr)
			}
		})
	}
}

func TestLyricsRejectsBadMID(t *testing.T) {
	calls := 0
	c := lyricsServer(t, lyricAnswer(0, map[string]any{"lyric": b64(lrcSample)}), &calls)
	for _, mid := range []string{"", "short", strings.Repeat("z", 15), "abc-def-ghi-jk"} {
		if _, err := c.Lyrics(context.Background(), mid); err == nil {
			t.Errorf("%q accepted as a MID", mid)
		}
	}
	if calls != 0 {
		t.Errorf("calls = %d for invalid MIDs; want 0", calls)
	}
}

func TestLyricsCanceled(t *testing.T) {
	block := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(block)
		<-release
	}))
	defer func() {
		close(release)
		srv.Close()
	}()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-block
		cancel()
	}()
	if _, err := c.Lyrics(ctx, testMID); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v; want context.Canceled", err)
	}
}

func TestLyricsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	if _, err := c.Lyrics(context.Background(), testMID); err == nil {
		t.Fatal("429 accepted")
	}
}

func TestLyricsMissingCode(t *testing.T) {
	calls := 0
	c := lyricsServer(t, map[string]any{"req_0": map[string]any{"data": map[string]any{"lyric": b64(lrcSample)}}}, &calls)
	_, err := c.Lyrics(context.Background(), testMID)
	if err == nil || errors.Is(err, ErrNoLyrics) {
		t.Fatalf("err = %v; want a missing-code error", err)
	}
}
