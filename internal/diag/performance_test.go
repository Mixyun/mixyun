package diag

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPerformanceRoutesOnlyFrameLogs(t *testing.T) {
	dir := t.TempDir()
	p, err := StartPerformance(dir, "test-version")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	p.Context("library/history", true, 384, 853, 3.75)
	var general bytes.Buffer
	w := p.Route(&general)
	const ordinary = "mixyun: normal message\n"
	const frame = "2026/12/08 13:00:00 mygo: frame 4 took 21.1 ms: build 0.7, layout 0.3, paint 1.0, present 19.1 (drawn on the GPU)\n"
	const animation = "mygo: frame 5 took 12.3 ms: animation 0.5, layout 0.2, paint 0.6, present 11.0 (GPU)\n"
	for _, line := range []string{ordinary, frame, animation} {
		if n, err := fmt.Fprint(w, line); n != len(line) || err != nil {
			t.Fatalf("write = %d, %v", n, err)
		}
	}
	if general.String() != ordinary {
		t.Fatalf("general log = %q", general.String())
	}
	text, err := RecentPerformance(dir)
	if err != nil || !strings.Contains(text, "MixYun test-version") || !strings.Contains(text, "present 19.1") ||
		!strings.Contains(text, "animation 0.5") || strings.Contains(text, ordinary) ||
		strings.Count(text, "page=library/history glass=true size=384x853 DIP scale=3.75") != 2 {
		t.Fatalf("performance report = %q, %v", text, err)
	}
}

func TestRecentPerformanceStartsAtWholeLine(t *testing.T) {
	dir := t.TempDir()
	const line = "a complete line with 中文\n"
	if err := os.WriteFile(filepath.Join(dir, performanceLogName), []byte(strings.Repeat(line, 3000)+"last frame\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	text, err := RecentPerformance(dir)
	if err != nil || len(text) > 32<<10 || !strings.HasPrefix(text, line) || !strings.HasSuffix(text, "last frame") {
		t.Fatalf("incomplete recent log of %d bytes: %v", len(text), err)
	}
}
