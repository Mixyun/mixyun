package lyrics

import (
	"testing"
	"time"
)

func TestQuiets(t *testing.T) {
	second := time.Second
	lines := []Line{
		{TimeMs: 0, Text: "作词 : 林夕"},
		{TimeMs: 2000, Text: "作曲：陈小霞"},
		{TimeMs: 20000, Text: "故事的小黄花", Words: []Word{{EndMs: 25000}}},
		{TimeMs: 26000, Text: "从出生那年就飘着"},
		{TimeMs: 40000, Text: "吹着前奏望着天空"},
	}
	got := Quiets(lines, 60*second, 8*second)
	want := []Quiet{{0, 20 * second}, {32 * second, 40 * second}, {46 * second, 60 * second}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("quiet %d is %v, want %v", index, got[index], want[index])
		}
	}
}

func TestQuietsIgnoresShortGapsAndAllCredits(t *testing.T) {
	lines := []Line{
		{TimeMs: 1000, Text: "作词: 方文山"},
		{TimeMs: 2000, Text: "第一句"},
		{TimeMs: 5000, Text: "第二句"},
	}
	if got := Quiets(lines, 20*time.Second, 8*time.Second); len(got) != 1 || got[0] != (Quiet{11 * time.Second, 20 * time.Second}) {
		t.Fatalf("got %v", got)
	}
	if got := Quiets([]Line{{TimeMs: 1000, Text: "作词: 方文山"}}, 20*time.Second, 8*time.Second); len(got) != 0 {
		t.Fatalf("all credits returned %v", got)
	}
}
