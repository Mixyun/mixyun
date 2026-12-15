package media

import (
	"testing"
)

func TestPluginSourceRoundTrip(t *testing.T) {
	source := PluginSource("kugou", "kugou")
	if source != "plugin:kugou/kugou" {
		t.Fatalf("source = %q", source)
	}
	plugin, id, ok := ParsePluginSource(source)
	if !ok || plugin != "kugou" || id != "kugou" {
		t.Fatalf("ParsePluginSource = %q, %q, %v", plugin, id, ok)
	}
	unregister, err := RegisterPluginSource("kugou", "kugou", "Kugou Music")
	if err != nil {
		t.Fatal(err)
	}
	defer unregister()
	if info := source.Info(); info.Prefix != "pl:kugou/kugou" || info.Playback != PluginPlayback || !info.Search {
		t.Fatalf("info = %+v", info)
	}
	trackID := ID(source, "ABCDEF0123456789ABCDEF0123456789")
	if trackID != "pl:kugou/kugou:ABCDEF0123456789ABCDEF0123456789" {
		t.Fatalf("track id = %q", trackID)
	}
	gotSource, native, err := ParseID(trackID)
	if err != nil || gotSource != source || native != "ABCDEF0123456789ABCDEF0123456789" {
		t.Fatalf("ParseID = %q, %q, %v", gotSource, native, err)
	}
	if rec := (Track{ID: trackID}).RecordingSource(); rec != source {
		t.Fatalf("RecordingSource = %q", rec)
	}
	if _, err := RegisterPluginSource("kugou", "kugou", "Kugou Music"); err == nil {
		t.Fatal("duplicate plugin source registered")
	}
	unregister()
	unregister()
	if info := source.Info(); info != (SourceInfo{}) {
		t.Fatalf("after unregister info = %+v", info)
	}
	// The ID shape still parses while the plugin is disabled, so a saved
	// queue entry is never mistaken for a built-in source.
	if gotSource, native, err := ParseID(trackID); err != nil || gotSource != source || native != "ABCDEF0123456789ABCDEF0123456789" {
		t.Fatalf("disabled ParseID = %q, %q, %v", gotSource, native, err)
	}
}

func TestPluginSourceIDsRejectBadShapes(t *testing.T) {
	for _, id := range []string{
		"pl:kugou/kugou:",
		"pl:kugou/kugou:../x",
		"pl:kugou/kugou:a:b",
		"pl:Kugou/kugou:x",
		"pl:kugou/kugou/x",
		"pl:/kugou:x",
		"pl:kugou/:x",
	} {
		if _, _, err := ParseID(id); err == nil {
			t.Errorf("ParseID(%q) accepted", id)
		}
	}
	if _, err := RegisterPluginSource("Bad", "x", "Bad"); err == nil {
		t.Error("bad plugin id registered")
	}
}

func TestBuiltinSourcesStayCompatible(t *testing.T) {
	if _, _, err := ParseID("yt:abcdefghijk"); err != nil {
		t.Fatal(err)
	}
	unregister, err := RegisterPluginSource("kugou", "kugou", "Kugou Music")
	if err != nil {
		t.Fatal(err)
	}
	defer unregister()
	if info := SourceYouTube.Info(); info.Prefix != "yt" || info.Playback != NativeStream {
		t.Fatalf("YouTube info changed: %+v", info)
	}
	if info := SourceSpotify.Info(); info.Prefix != "sp" || info.Playback != SpotifyPlayback {
		t.Fatalf("Spotify info changed: %+v", info)
	}
}
