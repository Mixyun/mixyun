package audio

import (
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mixyun/mixyun/internal/volume"
)

// Output is a device stream the engine renders into, as output.Stream.
type Output interface {
	// Stop stops the stream; render is not called after it returns.
	Stop()
	// Delay returns how long what render makes now waits to be heard.
	Delay() time.Duration
}

// OutputStarter starts an output that calls render for each period of the
// device, and failed when it stops of itself. channels is what the engine
// asks for: 6 for 5.1 surround, which the output plays where the device has
// six channels, else 2. rate is the sample rate of its frames, in Hz: Rate,
// or a FLAC track's own as SetNative lets it. render gets the channels of
// its frames, interleaved: 2 or 6, which may change as the default device
// does.
type OutputStarter func(channels, rate int, render func(out []float32, channels int), failed func(error)) (Output, error)

// maxChannels is the most channels the engine renders: 5.1 surround's.
const maxChannels = 6

// Events are what the engine tells the player, as the web player's engine
// does. They are called from several goroutines, at times at once.
type Events interface {
	Time(position, duration time.Duration)
	Ended()
	Error(message string)
	Playing(playing bool)
	Buffering(buffering bool)
}

const (
	// pauseFade is how long playing and pausing fade, so as not to click.
	pauseFade = 5 * time.Millisecond
	// idleTime is how long the output plays silence before it stops, so
	// that the computer may sleep.
	idleTime = time.Second
	// tick is how often the engine reports the time while it plays, as an
	// audio element's timeupdate.
	tick = 250 * time.Millisecond
)

// ErrNoOutput is why an engine can't play when the output can't start.
var ErrNoOutput = errors.New("no audio output device")

// ErrOutputRate permits a retry at the engine rate on the selected route.
var ErrOutputRate = errors.New("unsupported output rate")

// ErrInterrupted is why an output stopped when the system took the audio
// for a while, as for a phone call on an iPhone: an output's failure that
// wraps it pauses the engine with no error, and the engine plays again,
// on a new output, once asked.
var ErrInterrupted = errors.New("the system interrupted the audio")

// Engine plays tracks on two decks, so that one can fade into the next,
// each at its speed and turned down to an even loudness when its track is
// loud, through the preamp, equalizer, levelling, volume and analyser of
// the web player: the API of its AudioEngine. Its methods are safe for
// concurrent use.
type Engine struct {
	open   Opener
	start  OutputStarter
	events Events

	// outMu serializes starting and stopping the output, which mu can't
	// cover: the output calls render, which takes mu.
	outMu sync.Mutex

	mu        sync.Mutex
	out       Output
	decks     [2]*deck
	levels    [2]ramp // fade the decks in and out as they play and pause
	active    int
	fading    bool
	mix       *transition
	fadeFor   time.Duration // how long a crossfade lasts
	fadeHeld  bool          // whether it holds, as the track fading in has no audio
	paused    bool
	normalize bool
	loudness  bool
	// follow is the URL of the track preloaded on the idle deck that the
	// active one runs into without a gap as it ends, as Follow told: ""
	// for none. chained is set once it did, until the event loop told the
	// player the track before ended.
	follow  string
	chained bool
	// replayGain is which ReplayGain tags files play by.
	replayGain ReplayGainMode
	// skips are the parts of the tracks the decks pass over, by URL, as
	// SetSkips told (skip.go).
	skips map[string][]Skip
	// surround is whether the output plays six channels where the device
	// has them, for 5.1 surround tracks, rather than two; outChannels is
	// what the output that plays was asked for.
	surround    bool
	outChannels int
	// native is the rates, as SetNative told, a FLAC track decodes and
	// plays at, not converted to Rate; rate is the rate the engine
	// processes and the output plays at: the active deck's, once its
	// headers were read.
	native []int
	rate   int64
	eq     *equalizer
	// peq is the headphone profile after the equalizer, nil when off.
	peq    *peqStage
	comp   *compressor
	master smoother
	// vol is the volume's position, from 0 to 1, and curve the curve it
	// plays on, whose gain at vol is what master glides to.
	vol   float64
	curve volume.Curve
	// The audio thread's buffers: a quantum, the rest of the last one, and
	// each deck's frames. bus is the channels of the quantum, as the output
	// asked for them last.
	quantumBuf [maxChannels * quantum]float32
	pending    []float32
	deckBuf    [2][maxChannels * quantum]float32
	bus        int
	silentFor  int64 // the frames rendered since a deck last played
	// What the audio thread saw, for the event loop.
	underrun   bool
	outFailure error
	// Keep the audible position while paused after a device failure. A seek
	// replaces the ring, so it immediately supersedes this snapshot.
	failedRing     *ring
	failedPosition time.Duration

	an     *analyser
	notify chan struct{}
	closed chan struct{}
	wg     sync.WaitGroup
	// reported is what the event loop told the player last.
	reported struct {
		ended, failed *ring
		buffering     bool
	}
	lastTime atomic.Int64
}

// NewEngine returns an engine that opens tracks with open, plays them
// through outputs that start makes, and tells events what happens.
func NewEngine(open Opener, start OutputStarter, events Events) *Engine {
	e := &Engine{
		open:   open,
		start:  start,
		events: events,
		paused: true,
		eq:     newEqualizer(),
		comp:   newCompressor(),
		master: newSmoother(0.64, glide), // the gain of the volume 0.8 saved
		vol:    volume.Of(0.8),
		an:     newAnalyser(),
		bus:    2,
		rate:   Rate,
		notify: make(chan struct{}, 1),
		closed: make(chan struct{}),
	}
	e.wg.Add(1)
	go e.loop()
	return e
}

// Close stops the engine, its decks and its output.
func (e *Engine) Close() {
	e.Stop()
	close(e.closed)
	e.wg.Wait()
}

func (e *Engine) wake() {
	select {
	case e.notify <- struct{}{}:
	default:
	}
}

// Load plays url on the active deck from cue's Start, at its Speed, or
// holds it there until Play when its Autoplay is false. A track that
// Preload loaded starts at once.
func (e *Engine) Load(url string, cue Cue) error {
	e.mu.Lock()
	e.clearMix()
	e.failedRing = nil
	var stale []*deck
	e.fading = false
	e.follow = ""
	other := 1 - e.active
	if d := e.decks[e.active]; d != nil && d.chained && d.url == url && cue.Start == 0 {
		// The track it ran into without a gap plays on, as it is.
		d.chained = false
		d.speed = clampSpeed(cue.Speed)
		stale := e.decks[other]
		e.decks[other] = nil
		if !cue.Autoplay {
			e.levels[e.active].to(0, pauseFade)
		}
		e.reported.ended, e.reported.failed = nil, nil
		e.paused = true
		e.mu.Unlock()
		closeDecks([]*deck{stale})
		e.wake()
		if cue.Autoplay {
			return e.Play()
		}
		return nil
	}
	if d := e.decks[other]; d != nil && d.url == url && cue.Start == 0 && d.fresh() && d.failure() == nil {
		// The preloaded track: the decks swap.
		stale = append(stale, e.decks[e.active])
		e.decks[e.active] = nil
		e.active = other
	} else {
		stale = append(stale, e.decks[e.active], e.decks[other])
		e.decks[other] = nil
		e.decks[e.active] = e.newDeck(url, cue.Start)
	}
	e.chained = false
	d := e.decks[e.active]
	d.gain = ramp{value: 1, target: 1}
	d.speed = clampSpeed(cue.Speed)
	e.levels[e.active] = ramp{}
	e.levels[1-e.active] = ramp{}
	e.reported.ended, e.reported.failed = nil, nil
	e.paused = true
	e.mu.Unlock()
	closeDecks(stale)
	e.wake()
	if cue.Autoplay {
		return e.Play()
	}
	return nil
}

// Preload starts loading url on the idle deck. An empty URL releases
// only the idle deck, never a track still fading out.
func (e *Engine) Preload(url string) {
	e.mu.Lock()
	other := 1 - e.active
	if e.fading || (e.decks[other] != nil && e.decks[other].url == url && e.decks[other].failure() == nil) {
		e.mu.Unlock()
		return
	}
	if e.mix != nil && !e.mix.started {
		e.clearMix()
	}
	stale := e.decks[other]
	if url == "" {
		e.follow = ""
		e.decks[other] = nil
	} else {
		e.decks[other] = e.newDeck(url, 0)
	}
	e.levels[other] = ramp{}
	e.mu.Unlock()
	closeDecks([]*deck{stale})
}

// Follow has the active deck run into url as it ends, without a gap, once
// Preload loaded url on the idle deck and its first frames are there: the
// two tracks join frame by frame, without silence or a fade between them.
// The engine tells Ended of the track before, and Load(url) takes the one
// that plays on. "" follows nothing, as a track that isn't preloaded.
// Load, Crossfade and Stop forget it.
func (e *Engine) Follow(url string) {
	e.mu.Lock()
	e.follow = url
	e.mu.Unlock()
}

// follower returns the deck the active deck d runs into, and its ring, as
// d read n frames of a quantum from r, its last: one Follow named, fresh,
// of r's channels, with the rest of the quantum, or its whole track,
// there. Else nil: d ends as it would, and a track that isn't ready
// loads as it would. On the audio thread.
func (e *Engine) follower(d *deck, r *ring, n int) (*deck, *ring) {
	nd := e.decks[1-e.active]
	if e.fading || e.follow == "" || n >= quantum || nd == nil || nd.url != e.follow || !nd.fresh() || nd.holdsStill() ||
		!r.done.Load() || r.readable() > 0 || d.pending(r) || d.cut.Load() || d.failure() != nil {
		return nil, nil
	}
	nr := nd.ring.Load()
	if nr.channels != r.channels || nd.hz.Load() != d.hz.Load() || nr.readable() < int64(quantum-n) && !nr.done.Load() {
		return nil, nil
	}
	return nd, nr
}

// chain makes nd, which the active deck ran into, the active one, at the
// level the active one plays at.
func (e *Engine) chain(nd *deck) {
	from := e.active
	e.active = 1 - from
	nd.gain = ramp{value: 1, target: 1}
	nd.chained = true
	e.levels[e.active], e.levels[from] = e.levels[from], ramp{}
	e.follow, e.chained = "", true
}

// Crossfade plays url on the idle deck from its start, at cue's Speed,
// while the active one fades out at its own, over d: the idle deck becomes
// the active one. The fade starts as url's audio comes (followFade), and
// ends as the track fading out faded out or ended.
func (e *Engine) Crossfade(url string, d time.Duration, cue Cue) error {
	e.mu.Lock()
	e.clearMix()
	e.follow, e.chained = "", false
	from, to := e.active, 1-e.active
	var stale []*deck
	if dk := e.decks[to]; dk == nil || dk.url != url || dk.failure() != nil {
		stale = append(stale, dk)
		e.decks[to] = e.newDeck(url, 0)
	} else if !dk.fresh() {
		dk.seek(0)
	}
	if out := e.decks[from]; out != nil {
		out.gain.to(out.gain.value, 0) // until url's audio comes
	}
	e.decks[to].gain = ramp{}
	e.decks[to].speed = clampSpeed(cue.Speed)
	e.levels[to] = ramp{value: 1, target: 1}
	e.fading = true
	e.fadeFor, e.fadeHeld = d, true
	e.active = to
	e.reported.ended, e.reported.failed = nil, nil
	e.paused = true
	e.mu.Unlock()
	closeDecks(stale)
	return e.Play()
}

// Fading reports whether the crossfade that Crossfade started plays on:
// until the track fading out faded out or ended. A pause holds it, as a
// track fading in does while its audio hasn't come.
func (e *Engine) Fading() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fading
}

// followFade holds the crossfade while in, the track fading in, has no
// audio, of which it read n frames into a quantum from r: both tracks keep
// their gains, the one fading out at full volume until in's audio first
// comes. As it comes, in fades in from silence, and both fade over the
// fade, or what is left of the track fading out when that is shorter;
// with under lateFade of it left, in starts at full volume. A track that
// failed, or ended, holds nothing, nor does a fade whose track fading out
// is gone. On the audio thread.
func (e *Engine) followFade(in *deck, r *ring, n int) {
	out := e.decks[1-e.active]
	switch {
	case out.faded():
		e.endHold()
	case n == 0 && !r.done.Load():
		if !e.fadeHeld {
			e.fadeHeld = true
			in.gain = ramp{}
			out.gain.to(out.gain.value, 0)
		}
	case n > 0 && e.fadeHeld:
		e.fadeHeld = false
		span := frames(e.fadeFor)
		left, known := out.left()
		if known && r.loop == nil {
			span = min(span, left)
		}
		out.gain.over(0, span)
		in.gain = ramp{}
		if known && r.loop == nil && left < frames(lateFade) {
			in.gain = ramp{value: 1, target: 1}
		} else {
			in.gain.over(1, span)
		}
	}
}

// endHold has the track fading in play at full volume, if the fade held
// it: the track fading out is gone.
func (e *Engine) endHold() {
	if !e.fadeHeld {
		return
	}
	e.fadeHeld = false
	if in := e.decks[e.active]; in != nil {
		in.gain = ramp{value: 1, target: 1}
	}
}

// lateFade is how much of the track fading out must be left as the track
// fading in has its audio for that one to fade in: with less, it starts at
// full volume, as a fade so short sounds like a jump.
const lateFade = 500 * time.Millisecond

// Play plays the active deck, and the one fading out with it.
func (e *Engine) Play() error {
	e.mu.Lock()
	if e.decks[e.active] == nil {
		e.mu.Unlock()
		return nil
	}
	e.levels[e.active].to(1, pauseFade)
	if e.fading && e.decks[1-e.active] != nil {
		e.levels[1-e.active].to(1, pauseFade)
	}
	wasPaused := e.paused
	e.failedRing = nil
	e.paused = false
	e.mu.Unlock()
	if err := e.ensureOutput(); err != nil {
		e.mu.Lock()
		e.levels = [2]ramp{}
		e.paused = true
		e.mu.Unlock()
		e.events.Playing(false)
		e.reportOutputError(err.Error(), nil)
		return err
	}
	if wasPaused {
		e.events.Playing(true)
	}
	e.wake()
	return nil
}

// Pause holds the decks where they are.
func (e *Engine) Pause() {
	e.mu.Lock()
	wasPaused := e.paused
	e.paused = true
	for i := range e.levels {
		e.levels[i].to(0, pauseFade)
	}
	e.mu.Unlock()
	if !wasPaused {
		e.events.Playing(false)
	}
	e.wake()
}

// Stop silences both decks and forgets their tracks.
func (e *Engine) Stop() {
	e.mu.Lock()
	e.clearMix()
	e.failedRing = nil
	stale := []*deck{e.decks[0], e.decks[1]}
	e.decks = [2]*deck{}
	e.levels = [2]ramp{}
	e.fading = false
	e.follow, e.chained = "", false
	wasPaused := e.paused
	e.paused = true
	e.mu.Unlock()
	closeDecks(stale)
	e.stopOutput()
	e.an.silence()
	if !wasPaused {
		e.events.Playing(false)
	}
}

// Unload silences the active deck and forgets its track, as the player
// moves to a track it must find first, which may take a while or fail. A
// track that Preload loaded stays, for Load to take.
func (e *Engine) Unload() {
	e.mu.Lock()
	e.clearMix()
	e.failedRing = nil
	stale := []*deck{e.decks[e.active]}
	e.decks[e.active] = nil
	if e.fading {
		// The track fading out goes too.
		other := 1 - e.active
		stale = append(stale, e.decks[other])
		e.decks[other] = nil
		e.fading = false
	}
	e.levels = [2]ramp{}
	e.mu.Unlock()
	closeDecks(stale)
}

// Seek moves the active deck to t. A live stream plays on where it is.
func (e *Engine) Seek(t time.Duration) {
	e.mu.Lock()
	e.clearMix()
	if e.fading {
		other := 1 - e.active
		stale := e.decks[other]
		e.decks[other] = nil
		e.levels[other] = ramp{}
		e.fading, e.fadeHeld = false, false
		e.decks[e.active].gain = ramp{value: 1, target: 1}
		closeDecks([]*deck{stale})
	}
	d := e.decks[e.active]
	if d != nil && d.live.Load() {
		d = nil
	}
	if d != nil {
		e.reported.ended, e.reported.failed = nil, nil
	}
	e.mu.Unlock()
	if d != nil {
		d.seek(t)
		e.lastTime.Store(int64(max(0, t)))
		e.wake()
	}
}

// SetSpeed plays the active deck's track at speed, from MinSpeed to
// MaxSpeed, at its own pitch: 1 is its own speed. A track fading out keeps
// its speed, and a live stream plays at its own.
func (e *Engine) SetSpeed(speed float64) {
	e.mu.Lock()
	if d := e.decks[e.active]; d != nil {
		speed = clampSpeed(speed)
		if m := e.mix; m != nil && m.started && m.plan.Speed != speed {
			// Keep the same beat in the glide and scale the remaining fade.
			scale := m.plan.Speed / speed
			if m.elapsed < m.total {
				m.elapsed = int64(float64(m.elapsed) * scale)
				m.total = int64(float64(m.total) * scale)
				e.fadeFor = duration(m.total - m.elapsed)
				if e.fading && !e.fadeHeld {
					d.gain.over(1, m.total-m.elapsed)
					e.decks[1-e.active].gain.over(0, m.total-m.elapsed)
				}
			}
			m.plan.Speed = speed
		}
		d.speed = speed
	}
	e.mu.Unlock()
}

// SetVolume sets the volume, from 0 to 1, on the curve SetVolumeCurve
// chose: Natural's at first, where each tenth of it is 6 dB.
func (e *Engine) SetVolume(v float64) {
	e.mu.Lock()
	e.vol = v
	e.master.target = e.curve.Gain(v)
	e.mu.Unlock()
}

// SetEqualizer sets the gains of the bands of Bands and the preamp, in dB,
// or makes the equalizer flat when it is off.
func (e *Engine) SetEqualizer(enabled bool, gains [len(Bands)]float64, preamp float64) {
	e.mu.Lock()
	e.eq.set(enabled, gains, preamp)
	e.mu.Unlock()
}

// SetNative lets a FLAC track of one of rates, in Hz, decode and play at
// its own rate, not converted to Rate: the output starts again at it,
// with a short gap, as a track of another rate becomes the active one,
// and plays on for the tracks after it of the same rate. nil plays all at
// Rate, from the next track loaded on. The rates are the device's: one it
// fails to start at falls back to Rate, which NativeRate tells.
func (e *Engine) SetNative(rates []int) {
	e.mu.Lock()
	e.native = rates
	if d := e.decks[e.active]; d != nil {
		d.fallback = nil
	}
	e.mu.Unlock()
}

// NativeRate returns the engine rate and the active deck's fallback reason.
func (e *Engine) NativeRate() (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if d := e.decks[e.active]; d != nil {
		return int(e.rate), d.fallback
	}
	return int(e.rate), nil
}

// followRate switches the engine to the rate of the active deck, once its
// headers tell it: the output, while it plays, stops and starts again at
// it, and the equalizer and the levelling take it. A deck of the old rate
// fading out goes. On the event loop.
func (e *Engine) followRate() {
	e.outMu.Lock()
	defer e.outMu.Unlock()
	e.mu.Lock()
	d := e.decks[e.active]
	if d == nil {
		e.mu.Unlock()
		return
	}
	if _, ready := d.info(); !ready || d.hz.Load() == e.rate {
		e.mu.Unlock()
		return
	}
	hz := d.hz.Load()
	var stale *deck
	if other := 1 - e.active; e.decks[other] != nil && e.decks[other].hz.Load() != hz && e.fading {
		stale, e.decks[other] = e.decks[other], nil
		e.levels[other] = ramp{}
		e.fading = false
		e.endHold()
	}
	e.retune(hz)
	// It comes in from silence, as it does from a pause.
	e.levels[e.active].value = 0
	e.levels[e.active].to(e.levels[e.active].target, pauseFade)
	out, channels := e.out, e.outputChannels()
	e.out = nil
	e.mu.Unlock()
	closeDecks([]*deck{stale})
	if out == nil {
		return
	}
	out.Stop()
	next, err := e.startOutput(channels, int(hz))
	if err != nil {
		e.outputFailed(err)
		return
	}
	e.mu.Lock()
	e.out, e.outChannels = next, channels
	e.mu.Unlock()
}

// A missing or busy output cannot be fixed by resampling. Preserve the
// native rate and deck so the same track can resume when the device returns.
func (e *Engine) startOutput(channels, rate int) (Output, error) {
	out, err := e.start(channels, rate, e.render, e.outputFailed)
	if err != nil && rate != Rate && errors.Is(err, ErrOutputRate) {
		return e.fallBack(err, channels)
	}
	return out, err
}

// fallBack reloads only the active deck at Rate. The next track may use
// another native rate supported by the same device. outMu is held.
func (e *Engine) fallBack(why error, channels int) (Output, error) {
	e.mu.Lock()
	if d := e.decks[e.active]; d != nil && d.hz.Load() != Rate {
		nd := newDeckSkipping(d.url, e.position(), e.skips[d.url], nil, e.open, e.wake)
		nd.fallback = why
		nd.speed, nd.gain = d.speed, d.gain
		e.decks[e.active] = nd
		closeDecks([]*deck{d})
	}
	if d := e.decks[1-e.active]; d != nil && d.hz.Load() != Rate {
		e.decks[1-e.active] = nil
		closeDecks([]*deck{d})
	}
	e.retune(Rate)
	e.mu.Unlock()
	return e.start(channels, Rate, e.render, e.outputFailed)
}

// retune has the engine process at rate: the equalizer's filters and the
// levelling take it, and what is left of the last quantum is dropped.
// mu is held.
//
// shortcut: the volume's and the trims' glides, the pause fades and the analyser's bins keep their frames at Rate, a little quicker at higher rates; retune them if anyone hears it.
func (e *Engine) retune(rate int64) {
	e.rate = rate
	e.pending = nil
	e.eq.retune(float64(rate))
	e.comp.rate = float32(rate)
	e.comp.reset()
	if e.peq != nil {
		e.peq = newPEQStage(e.peq.p, e.peq.attenuation, rate)
	}
}

// SetPEQ runs the headphone profile p after the equalizer, turned down by
// attenuation dB more, or none when p is nil.
// shortcut: the change is a step, which may click once; glide the gains if it is heard.
func (e *Engine) SetPEQ(p *PEQ, attenuation float64) {
	e.mu.Lock()
	e.peq = nil
	if p != nil {
		e.peq = newPEQStage(*p, attenuation, e.rate)
	}
	e.mu.Unlock()
}

// SetNormalize turns the levelling of the volume on or off.
func (e *Engine) SetNormalize(on bool) {
	e.mu.Lock()
	if on && !e.normalize {
		e.comp.reset()
	}
	e.normalize = on
	e.mu.Unlock()
}

// SetLoudness turns Even loudness on or off: each track louder than
// loudnessTarget plays turned down to it, as its Measured source tells.
func (e *Engine) SetLoudness(on bool) {
	e.mu.Lock()
	e.loudness = on
	e.mu.Unlock()
}

// SetReplayGain has the files whose source is Gained play by their
// ReplayGain tags of mode: their track's or their album's, or none.
func (e *Engine) SetReplayGain(mode ReplayGainMode) {
	e.mu.Lock()
	e.replayGain = mode
	e.mu.Unlock()
}

// SetSurround has the output play six channels where the device has them,
// for 5.1 surround tracks, or two: an output that plays starts again with
// them. Surround tracks are mixed down to stereo, as their streams ask, on
// two channels; stereo tracks play on the front left and right of six.
func (e *Engine) SetSurround(on bool) {
	e.mu.Lock()
	changed := e.surround != on
	e.surround = on
	e.mu.Unlock()
	if changed {
		e.restartOutput(false)
	}
}

// outputChannels is the channels the engine asks an output for.
func (e *Engine) outputChannels() int {
	if e.surround {
		return maxChannels
	}
	return 2
}

// trimOf returns the trim of deck d, toward its target: the gain that
// turns its track down to an even loudness, while Even loudness is on and
// the track's loudness is known, else 1. A file played by its ReplayGain
// tags takes the gain they tell in place of it. A deck takes its trim at once with
// its first frames, so a track starts at its level; after, the trim glides
// to a new target, as the volume does. On the audio thread.
func (e *Engine) trimOf(d *deck, frames bool) *smoother {
	target := 1.0
	if lkfs := math.Float64frombits(d.lkfs.Load()); e.loudness && !math.IsNaN(lkfs) {
		target = math.Pow(10, loudnessTrim(lkfs)/20)
	}
	if rg := d.rg.Load(); rg != nil {
		if g, ok := rg.Applied(e.replayGain); ok {
			target = math.Pow(10, g.DB/20)
		}
	}
	switch {
	case d.trimmed:
		d.trim.target = target
		d.trim.settled()
	case frames:
		d.trim = newSmoother(target, glide)
		d.trimmed = true
	}
	return &d.trim
}

// Analyse writes what the analyser gives now into out.
func (e *Engine) Analyse(out *Analysis) {
	e.an.analyse(out)
}

// Position returns the time of the active deck's track that is heard now.
func (e *Engine) Position() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.position()
}

func (e *Engine) position() time.Duration {
	d := e.decks[e.active]
	if d == nil {
		return 0
	}
	if e.paused && e.failedRing != nil && e.failedRing == d.ring.Load() {
		return e.failedPosition
	}
	pos := d.timeOf(d.heard())
	if e.out != nil && !e.paused {
		// What waits to be heard plays the track at the deck's rate.
		pos -= time.Duration(float64(e.out.Delay()) * d.rate())
	}
	return max(0, pos)
}

// newDeck starts a deck of url at start, which passes over what SetSkips
// told of it, and decodes a FLAC track at its own rate where SetNative
// lets it.
func (e *Engine) newDeck(url string, start time.Duration) *deck {
	return newDeckSkipping(url, start, e.skips[url], e.native, e.open, e.wake)
}

func closeDecks(decks []*deck) {
	for _, d := range decks {
		if d != nil {
			go d.close()
		}
	}
}

// ensureOutput starts the output if it doesn't play.
func (e *Engine) ensureOutput() error {
	e.outMu.Lock()
	defer e.outMu.Unlock()
	e.mu.Lock()
	running := e.out != nil
	e.silentFor = 0
	e.outFailure = nil
	e.mu.Unlock()
	if running {
		return nil
	}
	e.mu.Lock()
	channels, rate := e.outputChannels(), e.rate
	e.mu.Unlock()
	out, err := e.startOutput(channels, int(rate))
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.out, e.outChannels = out, channels
	e.mu.Unlock()
	return nil
}

// restartOutput starts the output that plays again, when it was asked for
// other channels than the engine asks for now, or always. One that fails
// to start fails as one that stops of itself does.
func (e *Engine) restartOutput(always bool) {
	e.outMu.Lock()
	defer e.outMu.Unlock()
	e.mu.Lock()
	out, channels := e.out, e.outputChannels()
	if out == nil || !always && e.outChannels == channels {
		e.mu.Unlock()
		return
	}
	e.out = nil
	rate := e.rate
	e.mu.Unlock()
	out.Stop()
	next, err := e.startOutput(channels, int(rate))
	if err != nil {
		e.outputFailed(err)
		return
	}
	e.mu.Lock()
	e.out, e.outChannels = next, channels
	e.mu.Unlock()
}

// stopOutput stops the output, if it plays.
func (e *Engine) stopOutput() {
	e.outMu.Lock()
	defer e.outMu.Unlock()
	e.mu.Lock()
	out := e.out
	e.out = nil
	e.mu.Unlock()
	if out != nil {
		out.Stop()
	}
}

// Output errors concern the device across the whole queue. Clients that
// handle them separately can pause without retrying the source.
func (e *Engine) reportOutputError(message string, position *time.Duration) {
	if events, ok := e.events.(interface{ OutputError(string, *time.Duration) }); ok {
		events.OutputError(message, position)
		return
	}
	e.events.Error(message)
}

// outputFailed is called by an output that stopped of itself.
func (e *Engine) outputFailed(err error) {
	e.mu.Lock()
	e.outFailure = err
	e.mu.Unlock()
	e.wake()
}

// render fills out, of frames of channels interleaved, 2 or 6, with what
// the decks play: the output's callback, on the audio thread.
func (e *Engine) render(out []float32, channels int) {
	if channels != maxChannels {
		channels = 2
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if channels != e.bus {
		// The device changed: the rest of the last quantum, of the other
		// channels, is dropped, and the filters forget the channels it
		// had beyond those both have.
		e.pending = nil
		e.eq.forget(min(e.bus, channels))
		if e.peq != nil {
			e.peq.forget(min(e.bus, channels))
		}
		e.comp.forget(min(e.bus, channels))
		e.bus = channels
	}
	for len(out) > 0 {
		if len(e.pending) == 0 {
			e.renderQuantum()
			e.pending = e.quantumBuf[:channels*quantum]
		}
		n := copy(out, e.pending)
		out = out[n:]
		e.pending = e.pending[n:]
	}
}

// renderQuantum renders a quantum of the bus's channels into quantumBuf:
// the decks mixed, each at its loudness, through the equalizer, the
// compressor, the volume, and into the analyser. A stereo deck plays on
// the front left and right of six channels; a surround deck is mixed down
// to two as its stream asks.
func (e *Engine) renderQuantum() {
	if e.mix != nil {
		e.mixQuantum()
	}
	ch := e.bus
	buf := e.quantumBuf[:ch*quantum]
	clear(buf)
	sounding := false
	// Each deck that plays reads its frames, the active one first: a
	// crossfade into it holds while it has none, before either deck plays.
	// They mix in their own order, by which a fused multiply-add rounds
	// their sum.
	var rings [2]*ring
	var read [2]int
	var next *deck
	for _, i := range [2]int{e.active, 1 - e.active} {
		d, level := e.decks[i], e.levels[i]
		if d == nil || (level.value == 0 && level.target == 0) {
			continue
		}
		// A part the deck passes over isn't heard: it holds silent until
		// the loop moves it past.
		if d.holdsStill() {
			e.wake()
			continue
		}
		// A deck of another rate holds silent until the loop switches the
		// engine to it (followRate), or drops it.
		if d.hz.Load() != e.rate {
			e.wake()
			continue
		}
		// At the deck's speed, of its ring's channels: what follows, the
		// equalizer and the analyser too, takes what is heard.
		r := d.ring.Load()
		rings[i], read[i] = r, e.readMix(i, d, r, e.deckBuf[i][:r.channels*quantum])
		if i == e.active && e.fading {
			e.followFade(d, r, read[i])
		}
		// The track it runs into follows its last frame in the same
		// quantum, mixed as its own: the trim of the track before holds
		// for those few frames.
		if i == e.active {
			if nd, nr := e.follower(d, r, read[i]); nd != nil {
				nd.speed = d.speed
				read[i] += nd.read(nr, e.deckBuf[i][r.channels*read[i]:r.channels*quantum])
				next = nd
			}
		}
	}
	for i, d := range e.decks {
		r, n := rings[i], read[i]
		if r == nil {
			continue
		}
		sounding = true
		level := &e.levels[i]
		dch := r.channels
		trim := e.trimOf(d, n > 0)
		var m *[2][6]float32
		if dch > ch {
			if m = d.downmix.Load(); m == nil {
				m = &defaultDownmix
			}
		}
		for f := range quantum {
			g := float32(d.gain.next() * level.next() * trim.next())
			if f >= n {
				continue
			}
			src, dst := e.deckBuf[i][dch*f:dch*f+dch], buf[ch*f:ch*f+ch]
			switch {
			case dch == ch:
				for c, v := range src {
					dst[c] += v * g
				}
			case m != nil:
				var l, r float32
				for c, v := range src {
					l += m[0][c] * v
					r += m[1][c] * v
				}
				dst[0] += l * g
				dst[1] += r * g
			default:
				dst[0] += src[0] * g
				dst[1] += src[1] * g
			}
		}
		if i == e.active {
			e.underrun = n < quantum && !r.done.Load() && level.target > 0
			if n < quantum && r.done.Load() {
				e.wake() // the end, or a failure
			}
		}
	}
	if next != nil {
		e.chain(next)
		e.wake()
	}
	if sounding {
		e.silentFor = 0
	} else {
		e.silentFor += quantum
	}
	e.eq.process(buf, ch)
	if e.peq != nil {
		e.peq.process(buf, ch)
	}
	if e.normalize {
		e.comp.process(buf, ch, levelThreshold, levelKnee, levelRatio, levelAttack, levelRelease)
	}
	for i := 0; i < len(buf); i += ch {
		g := float32(e.master.next())
		for c := range ch {
			buf[i+c] *= g
		}
	}
	e.an.writeInput(buf, ch)
}

// defaultDownmix mixes 5.1 down to stereo as the standard does at its
// default levels, the center and surrounds at -3 dB, scaled down so that
// neither side can overload: for a surround deck whose stream told no
// downmix yet.
var defaultDownmix = func() [2][6]float32 {
	const c = 0.70710677
	const scale = 1 / (1 + 2*c)
	return [2][6]float32{
		{scale, 0, c * scale, 0, c * scale, 0},
		{0, scale, c * scale, 0, 0, c * scale},
	}
}()

// loop reports the engine's state to events, and stops the output when it
// has played silence for idleTime.
func (e *Engine) loop() {
	defer e.wg.Done()
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-e.closed:
			return
		case <-t.C:
		case <-e.notify:
		}
		e.report()
	}
}

func (e *Engine) report() {
	e.followRate()
	// A deck that reached a part it passes over goes past it, outside mu:
	// the audio thread doesn't wait for the seek.
	e.mu.Lock()
	decks := e.decks
	e.mu.Unlock()
	for _, d := range decks {
		if d != nil {
			d.passOver()
		}
	}
	e.mu.Lock()
	var stale *deck
	// A crossfade ends as the track fading out faded out or ended, which a
	// pause holds, as followFade does a track fading in that has no audio.
	if other := 1 - e.active; e.fading && e.decks[other].faded() {
		e.fading = false
		stale, e.decks[other] = e.decks[other], nil
		e.levels[other] = ramp{}
		e.endHold()
	}
	// The track the active deck ran into plays on: the one before ended.
	chainedEnd := e.chained
	if chainedEnd {
		e.chained = false
		other := 1 - e.active
		stale, e.decks[other] = e.decks[other], nil
		e.reported.ended = nil
	}
	d := e.decks[e.active]
	var (
		position, total time.Duration
		ended, failed   bool
		failure         error
		passes          []Skip
		outFailure      = e.outFailure
		buffering       = e.underrun && !e.paused
		idle            = e.out != nil && e.silentFor >= framesAt(idleTime, e.rate) && !e.fading
		playing         = !e.paused
	)
	e.outFailure = nil
	if d != nil {
		position = e.position()
		total, _ = d.info()
		passes = d.passed()
		r := d.ring.Load()
		// A stretch plays what it holds after the ring ran out; a deck cut
		// at a part that ends its track ends there.
		if cut := d.cut.Load(); cut || r.ended() && r.readable() == 0 && !d.pending(r) {
			if failure = d.failure(); failure != nil && !cut {
				failed = e.reported.failed != r
				e.reported.failed = r
			} else {
				ended = e.reported.ended != r && !e.fading
				if ended {
					e.reported.ended = r
				}
			}
		}
	}
	reportBuffering := buffering != e.reported.buffering
	e.reported.buffering = buffering
	if outFailure != nil && playing && d != nil && !errors.Is(outFailure, ErrInterrupted) {
		r := d.ring.Load()
		position = max(position, d.timeOf(r.start))
		e.failedRing, e.failedPosition = r, position
		e.pending = nil
	}
	if ended || failed || outFailure != nil {
		e.paused = true
		e.levels = [2]ramp{}
	}
	var mixed func()
	if m := e.mix; m != nil && m.started {
		mixed, m.notify = m.notify, nil
	}
	e.mu.Unlock()
	closeDecks([]*deck{stale})
	if mixed != nil {
		mixed()
	}

	if outFailure != nil {
		e.stopOutput()
		e.events.Playing(false)
		if !errors.Is(outFailure, ErrInterrupted) {
			// Send the last audible time with the pause. A separate Time
			// event could start a crossfade or arrive after a user retry.
			var at *time.Duration
			if playing && d != nil {
				e.lastTime.Store(int64(position))
				at = new(position)
			}
			message := ErrNoOutput.Error()
			if errors.Is(outFailure, ErrNoOutput) || errors.Is(outFailure, ErrOutputRate) {
				message = outFailure.Error()
			}
			e.reportOutputError(message, at)
		}
		return
	}
	if d != nil && (playing || ended || time.Duration(e.lastTime.Load()) != position) {
		e.lastTime.Store(int64(position))
		e.events.Time(position, total)
	}
	if reportBuffering {
		e.events.Buffering(buffering)
	}
	if s, ok := e.events.(SkipEvents); ok {
		for _, p := range passes {
			s.Skipped(d.url, p.From, p.To)
		}
	}
	switch {
	case failed:
		e.events.Playing(false)
		e.events.Error(failure.Error())
	case ended:
		e.events.Playing(false)
		e.events.Ended()
	case chainedEnd:
		e.events.Ended()
	}
	if idle {
		e.outMu.Lock()
		e.mu.Lock()
		still := e.out != nil && e.silentFor >= framesAt(idleTime, e.rate) && !e.fading
		out := e.out
		if still {
			e.out = nil
		}
		e.mu.Unlock()
		if still {
			out.Stop()
		}
		e.outMu.Unlock()
	}
}
