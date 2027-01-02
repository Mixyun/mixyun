package engine

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/mixyun/mixyun/internal/audio"
	"github.com/mixyun/mixyun/internal/audio/output"
	"github.com/mixyun/mixyun/internal/settings"
)

// TestEngineFailure has the engine pause with no error for an output the
// system interrupted, as a phone call does, and tell any other failure.
func TestEngineFailure(t *testing.T) {
	interrupted := fmt.Errorf("output: the phone's audio output stopped: %w", output.ErrInterrupted)
	if err := outputFailure(interrupted, false, nil); !errors.Is(err, audio.ErrInterrupted) || !errors.Is(err, output.ErrInterrupted) {
		t.Errorf("outputFailure(%v) = %v, want it to wrap audio.ErrInterrupted", interrupted, err)
	}
	lost := errors.New("the device went away")
	if err := outputFailure(lost, false, nil); !errors.Is(err, lost) {
		t.Errorf("outputFailure(%v) = %v, want the original cause", lost, err)
	}
}

func TestOutputPolicy(t *testing.T) {
	for _, tc := range []struct {
		cause, kind error
		problem     OutputProblem
	}{
		{syscall.EBUSY, audio.ErrNoOutput, OutputBusy},
		{syscall.ENODEV, audio.ErrNoOutput, OutputMissing},
		{syscall.ENXIO, audio.ErrNoOutput, OutputMissing},
		{output.ErrNoDevice, audio.ErrNoOutput, OutputMissing},
		{syscall.ETIMEDOUT, audio.ErrNoOutput, OutputTimeout},
		{output.ErrRate, audio.ErrOutputRate, OutputFormat},
		{syscall.EIO, audio.ErrNoOutput, OutputFailed},
	} {
		var got OutputProblem
		err := outputFailure(fmt.Errorf("DAC: %w", tc.cause), true, func(problem OutputProblem) string { got = problem; return string(problem) })
		if !errors.Is(err, tc.cause) || !errors.Is(err, tc.kind) || got != tc.problem {
			t.Errorf("%v: %v (%v)", tc.cause, err, got)
		}
	}
}

func TestOutputRoute(t *testing.T) {
	var route OutputRoute
	d := settings.OutputDevice{ID: "usb-exclusive:missing", NativeRate: true}
	if !route.Select(d) || route.USB == nil {
		t.Fatal("missing binding")
	}
	before := route.USB
	if out, err := route.Start(output.Options{Rate: 44100}, nil); out != nil || !errors.Is(err, audio.ErrNoOutput) || errors.Is(err, audio.ErrOutputRate) {
		t.Fatalf("missing DAC: %v, %v", out, err)
	}
	d.NativeRate = false
	if !route.Select(d) || route.USB != before {
		t.Fatal("binding changed with native rate")
	}
	if _, err := route.Start(output.Options{Rate: 44100}, nil); !errors.Is(err, audio.ErrOutputRate) {
		t.Fatalf("native off: %v", err)
	}
	if !route.Select(settings.OutputDevice{}) || route.USB != nil {
		t.Fatal("stale USB binding")
	}
}

// Opt in with an idle DAC. Exercise the same route used by both clients.
func TestOutputRouteHardware(t *testing.T) {
	id := os.Getenv("MIXYUN_TEST_USB")
	if !output.IsUSBExclusive(id) {
		t.Skip("set MIXYUN_TEST_USB to a free exclusive endpoint")
	}
	var route OutputRoute
	route.Select(settings.OutputDevice{ID: id, NativeRate: true})
	opts := output.Options{Rate: audio.Rate, Channels: 2, Render: func(buf []float32, _ int) { clear(buf) }}
	first, err := route.Start(opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Stop()
	time.Sleep(100 * time.Millisecond)
	var other OutputRoute
	other.Select(route.Device)
	second, err := other.Start(opts, nil)
	if err == nil {
		second.Stop()
		t.Fatal("second client opened the exclusive endpoint")
	}
	if !errors.Is(err, audio.ErrNoOutput) || !errors.Is(err, syscall.EBUSY) || err.Error() != string(OutputBusy) {
		t.Fatalf("unexpected competition result: %v", err)
	}
	if !route.USB.Stats().Format.Exclusive {
		t.Fatal("first stream lost exclusive access")
	}
	first.Stop()
	retry, err := other.Start(opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	retry.Stop()
	// The reservation outlives Stop briefly for rate changes.
	time.Sleep(time.Second)
}
