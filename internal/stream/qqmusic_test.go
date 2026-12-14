package stream

import "testing"

func TestQQMusicKey(t *testing.T) {
	const mid = "0123456789abcd"
	key := QQMusicKey(mid)
	if !ValidVideoID(key) {
		t.Fatalf("%q isn't a valid key", key)
	}
	if !IsQQMusicKey(key) {
		t.Fatalf("QQMusicKey(%q) isn't a QQ Music key", mid)
	}
	for _, bad := range []string{"qq.", "qq:abc", "qq." + mid + "x", "qq." + mid + "-"} {
		if ValidVideoID(bad) {
			t.Errorf("accepted invalid QQ Music key %q", bad)
		}
	}
	if IsQQMusicKey("bv."+mid) || IsQQMusicKey(mid) {
		t.Error("a non-QQ Music key read as one")
	}
}

func TestQQMusicMime(t *testing.T) {
	for link, want := range map[string]string{
		"https://isure.stream.qqmusic.qq.com/M8000039MnYb0qxYhV.mp3?guid=1": "audio/mpeg",
		"https://isure.stream.qqmusic.qq.com/C4000039MnYb0qxYhV.m4a":        "audio/mp4",
		"https://isure.stream.qqmusic.qq.com/F0000039MnYb0qxYhV.flac":       "audio/flac",
		"https://isure.stream.qqmusic.qq.com/other":                         "audio/mp4",
	} {
		if got := qqAudioMime(link); got != want {
			t.Errorf("qqAudioMime(%q) = %q, want %q", link, got, want)
		}
	}
}
