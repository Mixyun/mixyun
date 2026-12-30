package plugins

import (
	"github.com/fzn0x/mixmusic/internal/media"
	"os"
	"testing"
)

func TestQQMusicLiveQRStart(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_QQMUSIC_PLUGIN_DIR")
	if dir == "" || os.Getenv("MIXYUN_LIVE_QR") != "1" {
		t.Skip("requires QQ Music plugin and explicit live QR opt-in")
	}
	manifest, _ := os.ReadFile(dir + "/plugin.json")
	js, _ := os.ReadFile(dir + "/index.js")
	h := newTestHost(t)
	h.install("qqmusic", string(manifest), map[string]string{"index.js": string(js)})
	h.enable("qqmusic")
	src := media.PluginSource("qqmusic", "qqmusic")
	reg := h.a.PluginSources()
	h.wait("source", func() bool { return reg.Has(src) })
	entry, _ := reg.Get(src)
	qr, e := reg.QRStart(t.Context(), src, entry.Generation)
	if e != nil {
		t.Fatal(e)
	}
	if len(qr.Matrix) != 29 {
		t.Fatal("unexpected QR matrix")
	}
	r, e := reg.QRPoll(t.Context(), src, entry.Generation, qr.Key)
	if e != nil || r.Status != "waiting" {
		t.Fatal(e, r.Status)
	}
	t.Log(r.Message)
}
