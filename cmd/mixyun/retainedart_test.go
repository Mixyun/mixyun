package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPhoneRouteSelection(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 360, 810)
	defer tt.Close()
	for _, x := range []struct {
		path string
		tab  int
	}{{"/stats", 3}, {"/library", 2}, {"/search", 0}} {
		show(s, tt, x.path)
		if s.phone.tab != x.tab {
			t.Errorf("%s: tab %d, want %d", x.path, s.phone.tab, x.tab)
		}
	}
}

func TestRetainedArtwork(t *testing.T) {
	a := newTestArt(&scriptedArt{})
	n := 0
	visible := ui.NewSignal(2)
	tt := ui.NewTester(func() {
		for i := 0; i < 2; i++ {
			ui.Dynamic(func() {
				if visible.Get() > i {
					a.watch("a", 64)
					n++
				}
			})
		}
	}, 120, 80)
	defer tt.Close()
	tt.Frame()
	a.settle(t)
	tt.Frame()
	if n != 4 {
		t.Fatalf("two tracked views ran %d times through completion, want 4", n)
	}
	before := n
	a.get("b", 64)
	a.settle(t)
	tt.Frame()
	if n != before {
		t.Errorf("unrelated completion rebuilt %d covers", n-before)
	}
	for _, want := range []int{2, 1, 0} {
		visible.Set(want)
		tt.Frame()
		a.trim()
		if (a.entry("a") != nil) != (want > 0) {
			t.Fatalf("cache with %d consumers: %v", want, a.entry("a"))
		}
	}
}

func TestArtworkQuietRetry(t *testing.T) {
	a := newTestArt(&scriptedArt{fails: map[string][]error{"a": {errOffline}}})
	a.jitter = func(time.Duration) time.Duration { return 100 * time.Millisecond }
	tt := ui.NewTester(func() { ui.Dynamic(func() { a.watch("a", 64) }) }, 120, 80)
	defer tt.Close()
	tt.Frame()
	a.settle(t)
	tt.Frame()
	a.at = a.at.Add(time.Second)
	select {
	case wake := <-a.updates:
		wake()
	case <-time.After(time.Second):
		t.Fatal("no retry while idle")
	}
	a.settle(t)
	tt.Frame()
	if a.entry("a").bmp == nil {
		t.Fatal("missing bitmap")
	}
}

func TestArtworkCancelPostedRetry(t *testing.T) {
	src := &scriptedArt{fails: map[string][]error{"a": {errOffline}}}
	a := newTestArt(src)
	a.jitter = func(time.Duration) time.Duration { return time.Millisecond }
	tt := ui.NewTester(func() { ui.Dynamic(func() { a.watch("a", 64) }) }, 100, 80)
	tt.Frame()
	a.settle(t)
	tt.Frame()
	select {
	case wake := <-a.updates:
		tt.Close()
		a.at = a.at.Add(time.Hour)
		wake()
		if e := a.entry("a"); e.refs != 0 || e.retry != nil || e.loading || src.count("a") != 1 {
			t.Fatalf("unmounted consumer retried: %+v", e)
		}
	case <-time.After(2 * time.Second):
		tt.Close()
		t.Fatal("missing timer callback")
	}
}

func TestArtworkSharedBuckets(t *testing.T) {
	a := newTestArt(&scriptedArt{})
	var small, large *ui.Bitmap
	tt := ui.NewTester(func() {
		ui.Dynamic(func() { small = a.watch("a", 64) })
		ui.Dynamic(func() { large = a.watch("a", 512) })
	}, 100, 80)
	tt.Frame()
	a.settle(t)
	a.settle(t)
	tt.Frame()
	a.trim()
	if small == nil || small != large || len(a.m) != 1 {
		t.Fatal("concurrent consumers did not converge on the original")
	}
	tt.Close()
	a.trim()
	if len(a.m) != 0 || a.bytes != 0 {
		t.Fatal("shared pixels retained after close")
	}
}
