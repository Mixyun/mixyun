package settings

import (
	"encoding/json"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestNASSourceOldConfigCompatibility keeps settings from before the NAS
// switch working: NAS defaults on, old source choices stay off, and a
// config naming NAS off is kept once NAS is known.
func TestNASSourceOldConfigCompatibility(t *testing.T) {
	var old Settings
	if err := json.Unmarshal([]byte(`{"sourcesOff":["netease"]}`), &old); err != nil {
		t.Fatal(err)
	}
	got := old.Clean()
	if !got.SourceOn(SourceNAS) || !got.MediaOn(media.SourceNAS) || got.MediaOn(media.SourceNetEase) {
		t.Fatalf("old config: NAS on=%v/%v netease on=%v", got.SourceOn(SourceNAS), got.MediaOn(media.SourceNAS), got.MediaOn(media.SourceNetEase))
	}

	var withNAS Settings
	if err := json.Unmarshal([]byte(`{"sourcesOff":["nas"]}`), &withNAS); err != nil {
		t.Fatal(err)
	}
	got = withNAS.Clean()
	if got.MediaOn(media.SourceNAS) || got.SourceOn(SourceNAS) {
		t.Fatalf("NAS-off config: MediaOn=%v SourceOn=%v", got.MediaOn(media.SourceNAS), got.SourceOn(SourceNAS))
	}

	var oldAll Settings
	if err := json.Unmarshal([]byte(`{"sourcesOff":["netease","spotify","youtubeMusic","youtube","files","podcasts","bilibili","qqmusic"]}`), &oldAll); err != nil {
		t.Fatal(err)
	}
	got = oldAll.Clean()
	if !got.MediaOn(media.SourceNAS) {
		t.Fatal("adding NAS turned it off in an old config")
	}
}
