package diag

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

const performanceLogName = "performance.log"

// Performance records MyGo's slow frames separately from app and network logs.
type Performance struct {
	log     *Log
	context atomic.Value // frameContext
}

type frameContext struct {
	page                 string
	glass                bool
	width, height, scale float32
}

// StartPerformance opens a new session in the rolling performance log.
// Call it before MyGo creates its first window.
func StartPerformance(dir, version string) (*Performance, error) {
	l, err := openLog(dir, performanceLogName)
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(l, "\nMixYun %s on %s/%s, recording started %s\n", version, runtime.GOOS, runtime.GOARCH, time.Now().Format(time.RFC3339)); err != nil {
		l.Close()
		return nil, err
	}
	return &Performance{log: l}, nil
}

func (p *Performance) Close() error { return p.log.Close() }

// Context describes the main frame without recording query text or item IDs.
func (p *Performance) Context(page string, glass bool, width, height, scale float32) {
	next := frameContext{page: page, glass: glass, width: width, height: height, scale: scale}
	if p.context.Load() != next {
		p.context.Store(next)
	}
}

var slowFrame = regexp.MustCompile(`^mygo: frame [0-9]+ took [0-9.]+ ms: (animation|build) `)

// Route diverts MyGo's frame statistics to performance.log and leaves the
// previous logger in charge of all other messages.
func (p *Performance) Route(other io.Writer) io.Writer {
	return performanceWriter{recording: p, other: other}
}

type performanceWriter struct {
	recording *Performance
	other     io.Writer
}

func (w performanceWriter) Write(data []byte) (int, error) {
	if i := bytes.Index(data, []byte("mygo: frame ")); i >= 0 && slowFrame.Match(data[i:]) && bytes.Count(data, []byte("\n")) == 1 {
		c, _ := w.recording.context.Load().(frameContext)
		_, err := fmt.Fprintf(w.recording.log, "%s | page=%s glass=%t size=%.0fx%.0f DIP scale=%.2f\n",
			bytes.TrimRight(data, "\r\n"), c.page, c.glass, c.width, c.height, c.scale)
		return len(data), err
	}
	return w.other.Write(data)
}

// RecentPerformance returns the most recent complete lines of the performance
// log, capped for clipboard sharing.
func RecentPerformance(dir string) (string, error) {
	const limit = 32 << 10
	f, err := os.Open(filepath.Join(dir, performanceLogName))
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	offset := max(0, info.Size()-limit)
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, limit))
	if offset > 0 {
		_, data, _ = bytes.Cut(data, []byte("\n"))
	}
	if last := bytes.LastIndexByte(data, '\n'); last >= 0 {
		data = data[:last]
	} else {
		data = nil
	}
	return strings.TrimSpace(string(data)), err
}
