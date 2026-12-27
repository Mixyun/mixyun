package plugins

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestPluginLikeWriter(t *testing.T) {
	js := strings.Replace(capabilityPluginJS, "library: {", `library: {
      async setLiked(id, liked, expectedAccount) {
        if (id !== two || expectedAccount !== "000123" || typeof liked !== "boolean")
          throw new Error("wrong arguments");
        if (!liked && !globalThis.hasLiked) throw new Error("provider rejected unlike");
        globalThis.hasLiked = liked;
      },`, 1)
	for _, perm := range []string{"missing", "missing reader", "declared"} {
		t.Run(perm, func(t *testing.T) {
			h := newTestHost(t)
			permissions := []string{"network", "playback"}
			script := js
			if perm == "missing reader" {
				script = strings.Replace(js, "liked() {", "other() {", 1)
			}
			if perm != "missing" {
				permissions = append(permissions, "library.likes.write")
			}
			h.install("caps", sourceManifest("caps", permissions...), map[string]string{"index.js": script})
			h.enable("caps")
			reg, ctx := h.a.PluginSources(), t.Context()
			src := media.PluginSource("caps", "demo")
			if perm != "declared" {
				reason := "library.likes.write"
				if perm == "missing reader" {
					reason = "library.liked"
				}
				h.wait("permission failure", func() bool { return h.Failure("caps") != "" })
				if reg.Has(src) || !strings.Contains(h.Failure("caps"), reason) {
					t.Fatal(h.Failure("caps"))
				}
				return
			}
			h.wait("source", func() bool { return reg.Has(src) })
			entry, _ := reg.Get(src)
			if !entry.CanSetLiked {
				t.Fatal("missing writer")
			}
			shown, err := reg.Account(ctx, src)
			if err != nil {
				t.Fatal(err)
			}
			tracks, err := reg.Liked(ctx, src)
			if err != nil || len(tracks) != 1 {
				t.Fatalf("liked: %v %v", tracks, err)
			}
			grant, err := reg.AllowLikes(src, shown)
			if err != nil {
				t.Fatal(err)
			}
			if err = reg.SetLiked(ctx, grant, tracks[0], true); err != nil {
				t.Fatal(err)
			}
			if err = reg.SetLiked(ctx, grant, tracks[0], false); err != nil {
				t.Fatal(err)
			}
			if err = reg.SetLiked(ctx, grant, tracks[0], false); err == nil || !strings.Contains(err.Error(), "provider rejected unlike") {
				t.Fatalf("unlike: %v", err)
			}
		})
	}
}
