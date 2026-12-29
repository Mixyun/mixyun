package output

import (
	"context"
	"os"
	"time"
)

// ActivityMonitor optionally excludes the app's own web view processes.
type ActivityMonitor struct {
	OwnProcess func(pid uint32) bool
}

func (m ActivityMonitor) own(pid uint32) bool {
	return pid == 0 || pid == uint32(os.Getpid()) || m.OwnProcess != nil && m.OwnProcess(pid)
}

// Watch reports changes in other applications' playback streams.
// Only stream metadata is inspected. A failed observation is unknown, which
// prevents a disconnect from resuming music in the middle of a call.
func (m ActivityMonitor) Watch(ctx context.Context, changed func(active, known bool)) {
	var last, valid bool
	report := func(active, known bool) {
		if valid != known || last != active {
			last, valid = active, known
			changed(active, known)
		}
	}
	m.watchActivity(ctx, report)
}

func pollActivity(ctx context.Context, report func(bool, bool), query func() (bool, bool)) {
	for ctx.Err() == nil {
		active, known := query()
		report(active, known)
		delay := 400 * time.Millisecond
		if !known {
			delay = 3 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
