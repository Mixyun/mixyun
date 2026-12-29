package audio

import (
	"context"
	"io"
	"time"

	mp3 "github.com/nicholas-fedor/mp3-decoder"
)

// scanMP3 decodes straight into reusable buffers. The decoder trims the
// tag frame, delay and padding, so CUE offsets refer to audible samples.
// Only open a seekable decoder (which can index the whole file) for a
// range that actually needs a seek. Playback keeps its own decoder.
func scanMP3(ctx context.Context, src io.ReadSeeker, start, end time.Duration) (*FileAnalysis, error) {
	var d *mp3.Decoder
	err := guard(func() error {
		var err error
		if start == 0 {
			d, err = mp3.OpenStream(ctx, src)
		} else {
			d, err = mp3.Open(ctx, src)
		}
		if err != nil || start == 0 {
			return err
		}
		return d.Seek(ctx, framesAt(start, int64(d.Info().SampleRate)))
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	info := d.Info()
	rate := int64(info.SampleRate)
	a := newFileMeter(Format{Container: "MP3", Codec: "MP3", SampleRate: info.SampleRate, Channels: info.Channels})
	limit := framesAt(end, rate) - framesAt(start, rate)
	var pairs [analysisFFT][2]float64
	var pcm [analysisFFT * 2]float32
	for end == 0 || a.Frames < limit {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		block := pairs[:]
		if end != 0 {
			block = block[:min(int64(len(block)), limit-a.Frames)]
		}
		var n int
		err := guard(func() (err error) {
			n, err = d.Read(block)
			return err
		})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil && err != io.EOF {
			return nil, err
		}
		for i, p := range block[:n] {
			pcm[2*i], pcm[2*i+1] = float32(p[0]), float32(p[1])
		}
		a.write(pcm[:2*n], 2)
		if err == io.EOF || n == 0 {
			break
		}
	}
	if a.Frames == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	return a.finish(), nil
}
