package control

import (
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func biliTrack(cid, page string) media.Track {
	return media.Track{
		ID: "bv:BV1Yiz3YxEJM." + cid, Source: media.SourceBilibili, Title: "P" + page,
		URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=" + page,
	}
}

func TestPartStart(t *testing.T) {
	tracks := []media.Track{biliTrack("101", "1"), biliTrack("202", "2"), biliTrack("303", "3")}
	const bv = "BV1Yiz3YxEJM"
	for part, want := range map[int]int{0: 0, 1: 0, 2: 1, 3: 2} {
		start, err := partStart(tracks, bv, part)
		if err != nil || start != want {
			t.Fatalf("part %d: %d %v", part, start, err)
		}
	}
	start, err := partStart(tracks, bv+".303", 0)
	if err != nil || start != 2 {
		t.Fatalf("CID start: %d %v", start, err)
	}
	if _, err := partStart(tracks, bv, 4); err == nil || !strings.Contains(err.Error(), "part 4") {
		t.Fatal(err)
	}
	if _, err := partStart(tracks, bv+".999", 0); err == nil {
		t.Fatal("unknown CID accepted")
	}
}

func TestBilibiliRequestValidation(t *testing.T) {
	valid := Request{Command: "bilibili-queue", ID: "bv:BV1Yiz3YxEJM"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []Request{
		{Command: "bilibili-parts"},
		{Command: "bilibili-parts", ID: "ne:42"},
		{Command: "bilibili-parts", ID: "bv:BV1Yiz3YxEJM", Query: "x"},
		{Command: "bilibili-queue", ID: "bv:BV1Yiz3YxEJM", Part: 2},
		{Command: "bilibili-play", ID: "bv:BV1Yiz3YxEJM", Part: -1},
	}
	for _, r := range bad {
		if err := r.Validate(); err == nil {
			t.Fatalf("accepted %+v", r)
		}
	}
	if err := (Request{Command: "bilibili-play", ID: "bv:BV1Yiz3YxEJM", Part: 2}).Validate(); err != nil {
		t.Fatal(err)
	}
}

// TestBilibiliControlManualTargets checks the control guard against the
// player's real manual Next target under repeat one, in both directions.
func TestBilibiliControlManualTargets(t *testing.T) {
	prefs := settings.Default()
	prefs.SourcesOff = []string{settings.SourceBilibili}
	svcSettings := func() settings.Settings { return prefs }
	bili := biliTrack("202", "2")
	other := media.Track{ID: "nas:a", Source: media.SourceNAS, Title: "Other"}
	newSvc := func(saved player.Saved) (Service, *player.Player) {
		p := player.New(playertest.Services{}, playertest.Stream{}, playertest.Device{}, saved)
		t.Cleanup(p.Close)
		return Service{Player: p, Settings: svcSettings}, p
	}

	svc, p := newSvc(player.Saved{Tracks: []media.Track{other, bili}, Index: 0, Repeat: player.RepeatOne})
	if _, err := svc.execute(t.Context(), Request{Command: "next"}); err == nil || err.Error() != "source disabled" {
		t.Fatalf("repeat-one next onto disabled Bilibili: %v", err)
	}
	if st := p.State(); st.Index != 0 || len(st.Queue) != 2 || st.Queue[0].Track.ID != other.ID {
		t.Fatalf("refused next changed the queue: %+v", st)
	}

	svc2, p2 := newSvc(player.Saved{Tracks: []media.Track{bili, other}, Index: 0, Repeat: player.RepeatOne})
	if _, err := svc2.execute(t.Context(), Request{Command: "next"}); err != nil {
		t.Fatalf("repeat-one next from disabled Bilibili to enabled source: %v", err)
	}
	if st := p2.State(); st.Index != 1 || len(st.Queue) != 2 || st.Queue[1].Track.ID != other.ID {
		t.Fatalf("next did not switch from disabled Bilibili: %+v", st)
	}
}
