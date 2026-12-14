package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/qqmusic/diagnostic"
)

const testQQMID = "003OUlho2HcRHC"

func withQQCheck(t *testing.T, fn func(context.Context, string) (diagnostic.CheckResult, error)) {
	t.Helper()
	old := qqCheckSong
	qqCheckSong = fn
	t.Cleanup(func() { qqCheckSong = old })
}

func TestParseQQCheck(t *testing.T) {
	got, err := parseCommand([]string{"check", "--source", "qqmusic", "--id", testQQMID})
	if err != nil || got.Command != "check" || got.Source != qqSourceName || got.ID != testQQMID {
		t.Fatalf("parseCommand = %+v, %v", got, err)
	}
	for _, args := range [][]string{
		{"check", "--id", testQQMID},
		{"check", "--source", "netease", "--id", testQQMID},
		{"check", "--source", "qqmusic"},
		{"check", "--source", "qqmusic", "--id", "short"},
		{"check", "--source", "qqmusic", "--id", "003OUlho2HcRH-"},
		{"check", "--source", "qqmusic", "--id", testQQMID, "--limit", "5"},
		{"check", "--source", "qqmusic", "--id", testQQMID, "--query", "晴天"},
	} {
		if _, err := parseCommand(args); err == nil {
			t.Fatalf("parseCommand(%v) accepted invalid flags", args)
		}
	}
}

func TestQQCheckJSON(t *testing.T) {
	withQQCheck(t, func(_ context.Context, mid string) (diagnostic.CheckResult, error) {
		return diagnostic.CheckResult{MID: mid, State: "full", Code: 0, DurationMS: 213000, AudioMS: 213000}, nil
	})
	var out, errOut bytes.Buffer
	if code := command(context.Background(), []string{"check", "--source", "qqmusic", "--id", testQQMID, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, errOut.String())
	}
	var res struct {
		MID        string `json:"mid"`
		State      string `json:"state"`
		Code       int    `json:"code"`
		DurationMS int64  `json:"duration_ms"`
		AudioMS    int64  `json:"audio_ms"`
		OK         bool   `json:"ok"`
		Error      string `json:"error"`
		Source     string `json:"source"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("json: %v (%s)", err, out.String())
	}
	want := struct {
		MID        string
		State      string
		Code       int
		DurationMS int64
		AudioMS    int64
		OK         bool
		Source     string
	}{testQQMID, "full", 0, 213000, 213000, true, qqSourceName}
	got := struct {
		MID        string
		State      string
		Code       int
		DurationMS int64
		AudioMS    int64
		OK         bool
		Source     string
	}{res.MID, res.State, res.Code, res.DurationMS, res.AudioMS, res.OK, res.Source}
	if got != want || res.Error != "" {
		t.Fatalf("response = %+v, error = %q", got, res.Error)
	}
}

func TestQQCheckTextAndExitCodes(t *testing.T) {
	withQQCheck(t, func(_ context.Context, mid string) (diagnostic.CheckResult, error) {
		return diagnostic.CheckResult{MID: mid, State: "restricted", Code: 104003}, nil
	})
	var out, errOut bytes.Buffer
	if code := command(context.Background(), []string{"check", "--source", "qqmusic", "--id", testQQMID}, &out, &errOut); code != 0 {
		t.Fatalf("restricted check code = %d", code)
	}
	if !strings.Contains(out.String(), "restricted") || !strings.Contains(out.String(), testQQMID) {
		t.Fatalf("text = %q", out.String())
	}

	withQQCheck(t, func(context.Context, string) (diagnostic.CheckResult, error) {
		return diagnostic.CheckResult{}, errors.New("boom")
	})
	out.Reset()
	errOut.Reset()
	if code := command(context.Background(), []string{"check", "--source", "qqmusic", "--id", testQQMID}, &out, &errOut); code != 1 {
		t.Fatalf("failure code = %d", code)
	}
	if !strings.Contains(errOut.String(), "boom") {
		t.Fatalf("stderr = %q", errOut.String())
	}

	out.Reset()
	errOut.Reset()
	code := command(context.Background(), []string{"check", "--source", "qqmusic", "--json"}, &out, &errOut)
	if code != 2 {
		t.Fatalf("usage code = %d", code)
	}
	var res struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || res.OK || res.Error == "" {
		t.Fatalf("usage json = %s, %v", out.String(), err)
	}
}
