package engine

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"

	"github.com/mixyun/mixyun/internal/audio"
	"github.com/mixyun/mixyun/internal/audio/output"
	"github.com/mixyun/mixyun/internal/settings"
)

// OutputRoute is copied under the client's settings lock before starting
// playback. Keep the DAC binding across rate changes on the same endpoint.
type OutputRoute struct {
	Device settings.OutputDevice
	USB    *output.USBSelection
}

// Select reports whether the engine needs to refresh its native rates.
func (r *OutputRoute) Select(d settings.OutputDevice) bool {
	changed := r.Device.ID != d.ID
	refresh := changed || r.Device.NativeRate != d.NativeRate
	if changed {
		r.USB = nil
		if output.IsUSBExclusive(d.ID) {
			r.USB = &output.USBSelection{}
		}
	}
	r.Device = d
	return refresh
}

// Apply runs outside the client's lock. Reopening calls back into Start.
func (r OutputRoute) Apply(e *audio.Engine) {
	var rates []int
	if r.Device.ID != "" && r.Device.NativeRate {
		if caps, err := output.Capabilities(r.Device.ID); err == nil {
			rates = caps.NativeRates
		}
	}
	e.SetNative(rates)
	e.ReopenOutput()
}

// Start applies the same rate and failure policy to desktop and standalone
// playback. Clients may translate exclusive errors for their interface.
func (r OutputRoute) Start(o output.Options, describe func(OutputProblem) string) (audio.Output, error) {
	o.Device, o.USB = r.Device.ID, r.USB
	exclusive := output.IsUSBExclusive(o.Device)
	if exclusive && (runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64")) {
		return nil, outputFailure(output.ErrNoDevice, true, describe)
	}
	if o.Device == "" || !r.Device.NativeRate {
		if o.Rate != audio.Rate {
			return nil, fmt.Errorf("%w: native rate is off", audio.ErrOutputRate)
		}
		o.Rate = 0 // Core Audio can convert the engine's 48 kHz at the device rate.
	}
	if failed := o.Failed; failed != nil {
		o.Failed = func(err error) { failed(outputFailure(err, exclusive, describe)) }
	}
	stream, err := output.Open(o)
	if err != nil {
		return nil, outputFailure(err, exclusive, describe)
	}
	return stream, nil
}

func outputFailure(err error, exclusive bool, describe func(OutputProblem) string) error {
	if errors.Is(err, output.ErrInterrupted) {
		return fmt.Errorf("%w: %w", audio.ErrInterrupted, err)
	}
	if !exclusive && errors.Is(err, output.ErrNoDevice) {
		return audio.ErrNoOutput
	}
	kind := audio.ErrNoOutput
	if errors.Is(err, output.ErrRate) {
		kind = audio.ErrOutputRate
	}
	message := fmt.Sprintf("audio output failed (%v)", err)
	if exclusive {
		problem := exclusiveProblem(err)
		message = string(problem)
		if describe != nil {
			message = describe(problem)
		}
		if problem == OutputFailed {
			message = fmt.Sprintf("%s (%v)", message, err)
		}
	}
	return &routeError{message, kind, err}
}

type routeError struct {
	message     string
	kind, cause error
}

func (e *routeError) Error() string        { return e.message }
func (e *routeError) Unwrap() error        { return e.cause }
func (e *routeError) Is(target error) bool { return target == e.kind }

// OutputProblem also supplies the standalone client's default message.
type OutputProblem string

const (
	OutputBusy    OutputProblem = "USB audio device busy. Release it in the other app and retry."
	OutputMissing OutputProblem = "USB audio device unavailable. Reconnect it and retry."
	OutputTimeout OutputProblem = "USB audio device timed out. Check the connection and retry."
	OutputFormat  OutputProblem = "The USB audio device does not support this playback format."
	OutputFailed  OutputProblem = "USB audio output failed"
)

func exclusiveProblem(err error) OutputProblem {
	switch {
	case errors.Is(err, syscall.EBUSY):
		return OutputBusy
	case errors.Is(err, output.ErrNoDevice), errors.Is(err, syscall.ENODEV), errors.Is(err, syscall.ENXIO):
		return OutputMissing
	case errors.Is(err, syscall.ETIMEDOUT):
		return OutputTimeout
	case errors.Is(err, output.ErrRate):
		return OutputFormat
	default:
		return OutputFailed
	}
}
