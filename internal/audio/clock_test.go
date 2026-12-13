package audio

import (
	"context"
	"encoding/binary"
	"io"
	"testing"
	"time"
)

type silentWAV []byte

func (header silentWAV) ReadAt(dst []byte, offset int64) (int, error) {
	clear(dst)
	if offset < int64(len(header)) {
		copy(dst, header[offset:])
	}
	return len(dst), nil
}

type clockSource struct{ *io.SectionReader }

func (clockSource) Wake()        {}
func (clockSource) Close() error { return nil }

func TestPlaybackClockLongWAV(t *testing.T) {
	const dataSize = 3700 * Rate * 2
	header := silentWAV(wavOf(Rate, 1, nil))
	binary.LittleEndian.PutUint32(header[4:], dataSize+36)
	binary.LittleEndian.PutUint32(header[40:], dataSize)
	open := func(context.Context, string, func() bool) (Source, error) {
		return clockSource{io.NewSectionReader(header, 0, dataSize+44)}, nil
	}
	device := &fakeDevice{}
	engine := NewEngine(open, device.start, newRecorder())
	defer engine.Close()
	device.e = engine
	const start = 20 * time.Minute
	if err := engine.Load("long.wav", Cue{Start: start, Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	check := func(want time.Duration) {
		t.Helper()
		if got := engine.Position(); got != want {
			t.Fatalf("position %v, want %v", got, want)
		}
	}
	const period = Rate / 100
	buffer := make([]float32, 2*period)
	for second := range 300 {
		if second == 150 {
			engine.ReopenOutput()
			check(start + 150*time.Second)
		}
		device.waitDecks(t, Rate)
		for range 100 {
			device.render(buffer, 2)
		}
		check(start + time.Duration(second+1)*time.Second)
	}
	const target = 2010631604166 * time.Nanosecond
	engine.Seek(target)
	check(target)
	device.play(t, Rate)
	check(target + time.Second)
}
