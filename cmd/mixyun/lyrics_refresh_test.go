package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/lyrics"
)

func TestSungWordBoundariesChange(t *testing.T) {
	var line sungLine
	key := sungKey{text: "moonlight", font: ui.Font{Size: 20}, width: 300}
	words := []lyrics.Word{word("moon", 0, 300), word("light", 300, 600)}
	first := line.layout(key, words)
	words[0].EndMs = 250
	if line.layout(key, words) != first {
		t.Error("a timing change reshaped unchanged words")
	}
	words[0].Text, words[1].Text = "moonli", "ght"
	if line.layout(key, words) == first {
		t.Error("kept old boundaries after regrouping the same text")
	}
	if got := line.layout(key, []lyrics.Word{word("moonlight", 0, 600)}); len(got.width) != 1 {
		t.Error("kept cells for words missing from the new timeline")
	}
}

func TestStageDropsOldBall(t *testing.T) {
	s, tt := stageOn(t, ballSong, 4*time.Second, false)
	tt.Frame()
	if !s.stage.ball.has {
		t.Fatal("no ball on the timed line")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	s.toggleStage()
	tt.Frame()
	if s.stage.shown || s.stage.ball.has {
		t.Error("closing with reduced motion kept the stage or its ball")
	}
}
