package app

// The audio engine: MixYun's own player, which plays the stream of each
// track, and the player's view of it.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mixyun/mixyun/internal/audio"
	"github.com/mixyun/mixyun/internal/audio/output"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/internal/stream"
)

// errNoNative is returned where the system has no audio engine.
var errNoNative = errors.New("MixYun's audio engine isn't available on this system")

// errNativeOff is why the engine left a track's own rate: the setting
// that asked for it is off.
var errNativeOff = errors.New("the native rate is off")

// engineEvents passes the engine's events to the player, once there is one.
type engineEvents struct{ a *App }

// to returns the events' destination: the player, or nowhere, as while
// the player plays on a cast device.
func (e engineEvents) to() audio.Events {
	if p := e.a.goPlayer.Load(); p != nil && !e.a.cast.remote.Load() {
		return p
	}
	return noEvents{}
}

func (e engineEvents) Time(position, duration time.Duration) { e.to().Time(position, duration) }
func (e engineEvents) Ended()                                { e.to().Ended() }
func (e engineEvents) Error(message string)                  { e.to().Error(message) }
func (e engineEvents) Playing(playing bool)                  { e.to().Playing(playing) }
func (e engineEvents) Buffering(buffering bool)              { e.to().Buffering(buffering) }

func (e engineEvents) OutputError(message string, position *time.Duration) {
	if p := e.a.goPlayer.Load(); p != nil && !e.a.cast.remote.Load() {
		p.OutputError(message, position)
	}
}

// noEvents are the events of the engine before the player is.
type noEvents struct{}

func (noEvents) Time(time.Duration, time.Duration) {}
func (noEvents) Ended()                            {}
func (noEvents) Error(string)                      {}
func (noEvents) Playing(bool)                      {}
func (noEvents) Buffering(bool)                    {}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func fromMs(v float64) time.Duration {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	return time.Duration(v * float64(time.Millisecond))
}

// nativeEngine returns the native engine, made at its first use, or nil
// where the system has none.
func (a *App) nativeEngine() *audio.Engine {
	if !settings.NativeAudio {
		return nil
	}
	a.nativeOnce.Do(func() {
		start := a.startNative
		if Silent() {
			start = startSilent
		}
		a.native = audio.NewEngine(a.openNative, start, engineEvents{a})
	})
	return a.native
}

// Silent reports whether the engine plays into no device, as
// MIXYUN_SILENT asks: for screenshots of what plays, its visualizer and
// lyrics moving, without a sound.
func Silent() bool { return os.Getenv("MIXYUN_SILENT") != "" }

// startSilent starts an output that plays into no device: it renders at a
// device's pace, in stereo, and drops what it renders.
func startSilent(_, rate int, render func([]float32, int), _ func(error)) (audio.Output, error) {
	log.Print("mixyun: the audio engine plays into no device (MIXYUN_SILENT)")
	o := &silentOutput{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(o.done)
		period := make([]float32, 2*rate/100) // 10 ms, in stereo
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-o.stop:
				return
			case <-tick.C:
				render(period, 2)
			}
		}
	}()
	return o, nil
}

// silentOutput is the output of startSilent.
type silentOutput struct {
	once       sync.Once
	stop, done chan struct{}
}

func (o *silentOutput) Stop() {
	o.once.Do(func() { close(o.stop) })
	<-o.done
}

func (o *silentOutput) Delay() time.Duration { return 0 }

// openNative opens, for the native engine, the audio at a URL PrepareStream
// gave: with its loudness, when MixYun knows it, for the engine to play
// it at an even loudness; or the live stream of a video, which has none;
// or the file of a track on this computer.
func (a *App) openNative(ctx context.Context, rawURL string, interrupted func() bool) (audio.Source, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if videoID, ok := strings.CutPrefix(u.Path, stream.LivePath("")); ok {
		if !stream.ValidVideoID(videoID) {
			return nil, fmt.Errorf("not the live stream of a video: %s", rawURL)
		}
		return a.proxy.OpenLive(ctx, videoID, interrupted)
	}
	if native, ok := strings.CutPrefix(u.Path, "/file/"); ok {
		return a.openFile(native)
	}
	if native, ok := strings.CutPrefix(u.Path, "/nas/"); ok {
		return a.openNAS(ctx, native, interrupted)
	}
	if native, ok := strings.CutPrefix(u.Path, "/jellyfin/"); ok {
		return a.openJellyfinStream(ctx, native, interrupted)
	}
	if token, ok := strings.CutPrefix(u.Path, "/plugin/"); ok {
		return a.openPluginAudio(ctx, token, interrupted)
	}
	videoID, ok := strings.CutPrefix(u.Path, "/yt/")
	videoID, surround := strings.CutSuffix(videoID, stream.SurroundSuffix)
	if !ok || !stream.ValidVideoID(videoID) {
		return nil, fmt.Errorf("not the audio of a video: %s", rawURL)
	}
	open := a.proxy.Open
	if surround {
		open = a.proxy.OpenSurround
	}
	src, err := open(ctx, videoID, interrupted)
	if err != nil {
		return nil, err
	}
	if lkfs, ok := a.loudness.soon(ctx, videoID, loudnessGrace); ok {
		return measured{src, lkfs}, nil
	}
	return src, nil
}

// startNative starts the output of the native engine, of channels: 2, or
// 6 for 5.1 surround where the device has it, on the output device chosen,
// or on the system's default device while that one isn't there.
func (a *App) startNative(channels, rate int, render func([]float32, int), failed func(error)) (audio.Output, error) {
	a.output.mu.Lock()
	chosen, usb := a.output.chosen, a.output.usb
	a.output.mu.Unlock()
	if chosen.ID == "" || !chosen.NativeRate {
		if rate != audio.Rate {
			// Native rate went off while a track played at its own: the
			// engine falls back to 48 kHz on this.
			return nil, errNativeOff
		}
		rate = 0 // the device's own rate: macOS converts the engine's 48 kHz
	}
	s, err := output.Open(output.Options{
		Rate:     rate,
		Channels: channels,
		Render:   render,
		Failed:   func(err error) { failed(engineFailure(err)) },
		Device:   chosen.ID,
		USB:      usb,
		Moved:    func(fallback bool) { a.outputMoved(chosen, fallback) },
	})
	switch {
	case errors.Is(err, output.ErrNoDevice):
		return nil, audio.ErrNoOutput
	case err != nil && output.IsUSBExclusive(chosen.ID) && !errors.Is(err, output.ErrRate):
		return nil, fmt.Errorf("%w (%w)", audio.ErrNoOutput, err)
	case err != nil:
		return nil, fmt.Errorf("the audio device couldn't start (%w)", err)
	}
	return s, nil
}

// engineFailure is why an output failed, as the native engine takes it:
// one the system interrupted, as a phone call does, wraps
// audio.ErrInterrupted, for the engine to pause with no error.
func engineFailure(err error) error {
	if errors.Is(err, output.ErrInterrupted) {
		return fmt.Errorf("%w: %w", audio.ErrInterrupted, err)
	}
	return err
}

// NativeAnalysis is what the native engine's analyser gives, as an
// AnalyserNode of fftSize 256: Bytes as getByteFrequencyData; Decibels, when
// asked, as getFloatFrequencyData, with -1000 for -Infinity; Waveform, when
// asked, as getFloatTimeDomainData.
type NativeAnalysis struct {
	Bytes    []int     `json:"bytes"`
	Decibels []float64 `json:"decibels"`
	Waveform []float64 `json:"waveform"`
}

// ReadAnalysis fills a caller-owned buffer for native visualizers. It uses
// the listener tap when playback is outside the engine.
func (p *Player) ReadAnalysis(out *audio.Analysis) bool {
	return p.readAnalysis(out, true)
}

// ReadBackdropAnalysis samples what is already playing without starting
// or extending external capture (which can require system permission).
func (p *Player) ReadBackdropAnalysis(out *audio.Analysis) bool {
	return p.readAnalysis(out, false)
}

func (p *Player) readAnalysis(out *audio.Analysis, requestCapture bool) bool {
	if l := p.a.listen.Load(); l != nil && l.outside.Load() {
		switch {
		case requestCapture:
			l.analyse(out)
		case l.reading():
			l.tap.Analyse(out)
		default:
			return false
		}
	} else if e := p.a.nativeEngine(); e != nil {
		e.Analyse(out)
	} else {
		return false
	}
	return true
}

// NativeAnalyser returns what the analyser gives now: the native engine's,
// or, while the track plays outside the engine, the listener's, which hears
// Spotify where MixYun can, while the analyser is read.
func (p *Player) NativeAnalyser(decibels, waveform bool) NativeAnalysis {
	var a audio.Analysis
	if !p.ReadAnalysis(&a) {
		return NativeAnalysis{}
	}
	out := NativeAnalysis{Bytes: make([]int, len(a.Bytes))}
	for i, b := range a.Bytes {
		out.Bytes[i] = int(b)
	}
	if decibels {
		out.Decibels = make([]float64, len(a.Decibels))
		for i, db := range a.Decibels {
			out.Decibels[i] = max(float64(db), -1000)
		}
	}
	if waveform {
		out.Waveform = make([]float64, len(a.Waveform))
		for i, v := range a.Waveform {
			out.Waveform[i] = float64(v)
		}
	}
	return out
}
