package main

import (
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/lyrics"
)

func introLines() []lyrics.Line {
	lines := make([]lyrics.Line, 60)
	for index := range lines {
		lines[index] = lyrics.Line{TimeMs: 10000 + index*1000, Text: "Verse " + count(index)}
	}
	return lines
}

func TestStageRewindToIntro(t *testing.T) {
	shell, window := stageOn(t, introLines(), 45*time.Second, false)
	window.Advance(time.Second)
	view := &shell.lyricsView.stage
	if first, _ := view.list.Visible(); first == 0 || view.scrolled != 35 {
		t.Fatalf("expected mid-song lyrics, first %d, following %d", first, view.scrolled)
	}
	shell.p.Time(0, 200*time.Second)
	shell.settle(t, func(state player.State) bool { return state.Position == 0 })
	window.Frame()
	window.Advance(time.Second)
	if first, _ := view.list.Visible(); first != 0 || !window.HasText("Verse 0") {
		t.Fatalf("rewound into intro, first visible line %d", first)
	}
}

func TestPhoneTrackChangeDuringIntro(t *testing.T) {
	shell, window, at := sheetLyricsAt(t, 60)
	view := &shell.lyricsView.sheet
	if first, _ := view.list.Visible(); first == 0 {
		t.Fatal("previous song did not scroll")
	}
	view.userAt = lyricsNow()
	next := testTracks[1]
	shell.loads["lyrics:"+next.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Lines: introLines()}}
	shell.p.PlayTracks(testTracks, 1)
	shell.settle(t, func(state player.State) bool {
		current, ok := state.Current()
		return ok && current.Track.ID == next.ID && state.Playing && !state.Loading
	})
	at(1)
	window.Advance(time.Second)
	if first, _ := view.list.Visible(); first != 0 || view.scrolled != -1 || !window.HasText("Verse 0") {
		t.Fatalf("intro starts at %d, following %d", first, view.scrolled)
	}
	at(10)
	if view.scrolled != 0 {
		t.Fatalf("first line did not start following: %d", view.scrolled)
	}
}
