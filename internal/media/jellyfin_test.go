package media

import "testing"

// TestJellyfinSource keeps Jellyfin a read-only streaming source with its
// own switch, prefix and native file playback route.
func TestJellyfinSource(t *testing.T) {
	info := SourceJellyfin.Info()
	if info.Prefix != "jf" || info.Setting != JellyfinSetting || info.Playback != JellyfinFile || !info.Search || !info.Playlists {
		t.Fatalf("Jellyfin capabilities = %+v", info)
	}
	if info.SelectQuality || info.SyncLikes || info.Suggestions || info.Radio {
		t.Fatalf("Jellyfin has capabilities it doesn't implement: %+v", info)
	}
	if id := ID(SourceJellyfin, "srv-a.lib-shared.song1"); id != "jf:srv-a.lib-shared.song1" {
		t.Fatalf("Jellyfin ID = %q", id)
	}
	source, native, err := ParseID("jf:srv-a.lib-shared.song1")
	if err != nil || source != SourceJellyfin || native != "srv-a.lib-shared.song1" {
		t.Fatalf("ParseID = %q, %q, %v", source, native, err)
	}
}
