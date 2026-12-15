package control

import (
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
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

// TestRefuseDisabledPlayManualTargets checks the guard against the
// player's real manual Next/Previous targets under repeat one, skipped
// parts, speed and live playback.
func TestRefuseDisabledPlayManualTargets(t *testing.T) {
	svc := Service{Settings: func() settings.Settings {
		return settings.Settings{Customize: settings.Customize{SourcesOff: []string{settings.SourceBilibili}}}
	}}
	bili := biliTrack("202", "2")
	other := media.Track{ID: "nas:a", Source: media.SourceNAS, Title: "Other"}
	item := func(tr media.Track) player.Item { return player.Item{Track: tr} }
	disabled := func(err error) bool { return err != nil && strings.Contains(err.Error(), "source disabled") }

	// Repeat one keeps UpNext on the current entry, but manual Next moves on.
	st := player.State{Queue: []player.Item{item(other), item(bili)}, Index: 0, Repeat: player.RepeatOne}
	if err := refuseDisabledPlay(svc, Request{Command: "next"}, st, nil); !disabled(err) {
		t.Fatalf("repeat-one next onto disabled Bilibili: %v", err)
	}
	st = player.State{Queue: []player.Item{item(bili), item(other)}, Index: 0, Repeat: player.RepeatOne}
	if err := refuseDisabledPlay(svc, Request{Command: "next"}, st, nil); err != nil {
		t.Fatalf("repeat-one next from disabled Bilibili to enabled source: %v", err)
	}
	// A skipped intro leaves 42 s - 40 s = 2 s heard, so Previous goes back
	// to the disabled Bilibili entry.
	st = player.State{Queue: []player.Item{item(bili), item(other)}, Index: 1,
		Position: 42 * time.Second, Duration: 200 * time.Second,
		Parts: []player.Part{{From: 0, To: 40 * time.Second}}, Speed: 1}
	if err := refuseDisabledPlay(svc, Request{Command: "previous"}, st, nil); !disabled(err) {
		t.Fatalf("previous across skipped intro: %v", err)
	}
	// A live track has no restart point: Previous moves to the entry before.
	st = player.State{Queue: []player.Item{item(bili), item(other)}, Index: 1,
		Position: 10 * time.Second, Live: true, Speed: 1}
	if err := refuseDisabledPlay(svc, Request{Command: "previous"}, st, nil); !disabled(err) {
		t.Fatalf("previous of live track: %v", err)
	}
	// Without those parts it has played past the restart point and stays.
	st = player.State{Queue: []player.Item{item(bili), item(other)}, Index: 1,
		Position: 10 * time.Second, Duration: 200 * time.Second, Speed: 1}
	if err := refuseDisabledPlay(svc, Request{Command: "previous"}, st, nil); err != nil {
		t.Fatalf("previous restarting enabled source: %v", err)
	}
}
