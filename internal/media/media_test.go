package media

import (
	"errors"
	"testing"
)

func TestIDRoundTrip(t *testing.T) {
	for _, source := range []Source{SourceYouTube, SourceSpotify, SourceLocal} {
		id := ID(source, "abc:def")
		got, native, err := ParseID(id)
		if err != nil {
			t.Fatalf("ParseID(%q): %v", id, err)
		}
		if got != source || native != "abc:def" {
			t.Errorf("ParseID(%q) = %q, %q", id, got, native)
		}
	}
}

func TestParseIDRejectsUnknown(t *testing.T) {
	for _, id := range []string{"", "yt:", "zz:abc", "abc"} {
		if _, _, err := ParseID(id); !errors.Is(err, ErrBadID) {
			t.Errorf("ParseID(%q) error = %v, want ErrBadID", id, err)
		}
	}
}

func TestArtistNames(t *testing.T) {
	tr := Track{Artists: []Ref{{Name: "A"}, {Name: "B"}}}
	if got := tr.ArtistNames(); got != "A, B" {
		t.Errorf("ArtistNames() = %q", got)
	}
}

// TestMusicVideo shows the picture of official music videos and of those
// someone uploaded only: never of a song, nor of a podcast's episode. A
// video kept before its kind was read counts as one.
func TestMusicVideo(t *testing.T) {
	for _, tc := range []struct {
		name string
		t    Track
		want bool
	}{
		{"song", Track{}, false},
		{"official", Track{Video: true, VideoType: VideoOfficial}, true},
		{"upload", Track{Video: true, VideoType: VideoUser}, true},
		{"podcast", Track{Video: true, VideoType: "MUSIC_VIDEO_TYPE_PODCAST_EPISODE"}, false},
		{"official source", Track{Video: true, VideoType: "MUSIC_VIDEO_TYPE_OFFICIAL_SOURCE_MUSIC"}, false},
		{"kept before", Track{Video: true}, true},
	} {
		if got := tc.t.MusicVideo(); got != tc.want {
			t.Errorf("%s: MusicVideo() = %v", tc.name, got)
		}
	}
}

func TestSourceCapabilities(t *testing.T) {
	for source, prefix := range map[Source]string{SourceYouTube: "yt", SourceNetEase: "ne", SourceSpotify: "sp", SourceNavidrome: "nd", SourceNAS: "nas", SourceFile: "file", SourceLocal: "mx"} {
		if id := ID(source, "a:b"); id != prefix+":a:b" {
			t.Fatalf("%s changed ID to %s", source, id)
		}
		tr := Track{ID: prefix + ":a:b"}
		if tr.RecordingSource() != source {
			t.Fatalf("lost source of %s", tr.ID)
		}
		wantRadio := source == SourceYouTube || source == SourceNetEase || source == SourceSpotify
		if tr.CanStartRadio() != wantRadio {
			t.Errorf("radio capability of %s", source)
		}
		info := source.Info()
		if info.SelectQuality && info.Playback != NativeStream {
			t.Errorf("%s has no selectable native stream", source)
		}
	}
	if Source("unsupported").Info() != (SourceInfo{}) {
		t.Error("unregistered service has capabilities")
	}
}

// TestQQMusicSource keeps QQ Music a standalone streaming source: search,
// native playback and lyrics, without quality selection, playlists or an
// account.
func TestQQMusicSource(t *testing.T) {
	info := SourceQQMusic.Info()
	if info.Prefix != "qq" || info.Setting != QQMusicSetting || info.Playback != NativeStream || !info.Search || !info.NativeLyrics {
		t.Errorf("QQ Music capabilities = %+v", info)
	}
	if info.SelectQuality || info.Playlists || info.Suggestions || info.Radio {
		t.Errorf("QQ Music has capabilities it doesn't implement: %+v", info)
	}
	if id := ID(SourceQQMusic, "0039MnYb0qxYhV"); id != "qq:0039MnYb0qxYhV" {
		t.Errorf("QQ Music ID = %q", id)
	}
}

// TestKugouSource keeps Kugou a standalone streaming source: search and
// native playback, without playlists, account sync, radio or lyrics.
func TestKugouSource(t *testing.T) {
	info := SourceKugou.Info()
	if info.Prefix != "kg" || info.Setting != KugouSetting || info.Playback != NativeStream || !info.Search {
		t.Errorf("Kugou capabilities = %+v", info)
	}
	if info.NativeLyrics || info.SelectQuality || info.Suggestions || info.Playlists || info.SyncLikes || info.Radio {
		t.Errorf("Kugou has capabilities it doesn't implement: %+v", info)
	}
	if id := ID(SourceKugou, "0123456789abcdef0123456789abcdef"); id != "kg:0123456789abcdef0123456789abcdef" {
		t.Errorf("Kugou ID = %q", id)
	}
}
