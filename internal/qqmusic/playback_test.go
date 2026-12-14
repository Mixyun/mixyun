package qqmusic

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testMID = "0039MnYb0qxYhV"

func playAnswerJSON(t *testing.T) map[string]any {
	t.Helper()
	return map[string]any{
		"code": 0,
		"req_0": map[string]any{"code": 0, "data": map[string]any{
			"track_info": map[string]any{
				"mid": testMID, "name": "晴天", "interval": 269,
				"singer": []any{map[string]any{"name": "周杰伦"}},
				"album":  map[string]any{"mid": "000MkMni19ClKG", "name": "叶惠美"},
				"pay":    map[string]any{"pay_play": 0},
			},
		}},
		"req_1": map[string]any{"code": 0, "data": map[string]any{
			"midurlinfo": []any{map[string]any{
				"songmid": testMID, "filename": "M500" + testMID + ".mp3",
				"purl": "M500" + testMID + ".mp3?vkey=abc&guid=10000&uin=0", "result": 0,
			}},
			"sip": []string{"http://dl.stream.tc.qq.com/"},
		}},
	}
}

func TestPlayback(t *testing.T) {
	tests := []struct {
		name      string
		mid       string
		mutate    func(map[string]any)
		wantErr   bool
		wantURL   bool
		wantCode  int
		wantPaid  bool
		wantPrev  bool
		wantTitle string
	}{
		{name: "success", mid: testMID, wantURL: true, wantTitle: "晴天"},
		{name: "paid denial", mid: testMID, wantCode: 104003, wantPaid: true, mutate: func(a map[string]any) {
			track := a["req_0"].(map[string]any)["data"].(map[string]any)["track_info"].(map[string]any)
			track["pay"] = map[string]any{"pay_play": 1}
			a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
				map[string]any{"songmid": testMID, "filename": "M500" + testMID + ".mp3", "purl": "", "result": 104003},
			}
		}},
		{name: "preview file", mid: testMID, wantURL: true, wantPrev: true, mutate: func(a map[string]any) {
			a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
				map[string]any{"songmid": testMID, "filename": "RS02" + testMID + ".mp3",
					"purl": "RS02" + testMID + ".mp3?vkey=abc", "result": 0},
			}
		}},
		{name: "track mid mismatch", mid: testMID, wantErr: true, mutate: func(a map[string]any) {
			track := a["req_0"].(map[string]any)["data"].(map[string]any)["track_info"].(map[string]any)
			track["mid"] = "0039MnYb0qxYhW"
		}},
		{name: "songmid mismatch", mid: testMID, wantErr: true, mutate: func(a map[string]any) {
			a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
				map[string]any{"songmid": "0039MnYb0qxYhW", "purl": "x.mp3?vkey=abc", "result": 0},
			}
		}},
		{name: "detail code", mid: testMID, wantErr: true, mutate: func(a map[string]any) {
			a["req_0"].(map[string]any)["code"] = 404
		}},
		{name: "outer code", mid: testMID, wantErr: true, mutate: func(a map[string]any) {
			a["code"] = 1
		}},
		{name: "foreign sip host", mid: testMID, wantErr: true, mutate: func(a map[string]any) {
			a["req_1"].(map[string]any)["data"].(map[string]any)["sip"] = []string{"http://example.com/"}
		}},
		{name: "absolute purl", mid: testMID, wantErr: true, mutate: func(a map[string]any) {
			a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
				map[string]any{"songmid": testMID, "purl": "https://example.com/x.mp3", "result": 0},
			}
		}},
		{name: "sip port", mid: testMID, wantErr: true, mutate: func(a map[string]any) {
			a["req_1"].(map[string]any)["data"].(map[string]any)["sip"] = []string{"http://dl.stream.tc.qq.com:8080/"}
		}},
		{name: "short mid", mid: "abc", wantErr: true},
		{name: "bad mid", mid: "0039MnYb0qxY-V", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if err := json.Unmarshal(body, &got); err != nil {
					t.Errorf("request body: %v", err)
				}
				a := playAnswerJSON(t)
				if tt.mutate != nil {
					tt.mutate(a)
				}
				json.NewEncoder(w).Encode(a)
			}))
			defer srv.Close()

			c := &Client{BaseURL: srv.URL}
			p, err := c.Playback(context.Background(), tt.mid)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Playback = %+v, want an error", p)
				}
				if strings.Contains(err.Error(), "vkey=") {
					t.Errorf("error leaks the address: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.URL == "" != !tt.wantURL {
				t.Errorf("URL = %q, want present %v", p.URL, tt.wantURL)
			}
			if p.URL != "" && !strings.HasPrefix(p.URL, "https://dl.stream.tc.qq.com/") {
				t.Errorf("URL = %q", p.URL)
			}
			if p.Code != tt.wantCode || p.Paid != tt.wantPaid || p.Preview != tt.wantPrev {
				t.Errorf("status = code %d paid %v preview %v, want %d %v %v",
					p.Code, p.Paid, p.Preview, tt.wantCode, tt.wantPaid, tt.wantPrev)
			}
			if tt.wantTitle != "" && (p.Song.Title != tt.wantTitle || p.Song.MID != testMID) {
				t.Errorf("song = %+v", p.Song)
			}
			req := got["req_0"].(map[string]any)
			if req["module"] != "music.pf_song_detail_svr" || req["method"] != "get_song_detail_yqq" {
				t.Errorf("detail req = %v", req)
			}
			if sm, _ := req["param"].(map[string]any)["song_mid"].(string); sm != tt.mid {
				t.Errorf("detail param = %v", req["param"])
			}
			play := got["req_1"].(map[string]any)
			if play["module"] != "vkey.GetVkeyServer" || play["method"] != "CgiGetVkey" {
				t.Errorf("vkey req = %v", play)
			}
			vp := play["param"].(map[string]any)
			if vp["guid"] != "10000" || vp["uin"] != "0" || vp["platform"] != "20" ||
				vp["loginflag"] != float64(0) {
				t.Errorf("vkey param = %v", vp)
			}
			if mids, _ := vp["songmid"].([]any); len(mids) != 1 || mids[0] != tt.mid {
				t.Errorf("vkey songmid = %v", vp["songmid"])
			}
			comm := got["comm"].(map[string]any)
			if comm["uin"] != float64(0) || comm["format"] != "json" {
				t.Errorf("comm = %v", comm)
			}
		})
	}
}
