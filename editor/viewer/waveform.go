package viewer

import (
	"io"
	"math"
	"time"

	"github.com/weakpixel/engine/runtime/sound"
)

// peakBuckets is how many min/max pairs a waveform keeps, whatever the
// length of the clip: enough for a wide window, small enough to copy.
const peakBuckets = 2048

// peakChunk is how many frames step reads at a time, which sets the size of
// the buffer it keeps.
const peakChunk = 4096

// bytesPerFrame is the size of one 16-bit stereo frame of a [sound.PCMStream].
const bytesPerFrame = 4

// peaks is the waveform of a clip: the lowest and highest sample (the two
// channels mixed to mono, in -1..1) of each of peakBuckets equal parts of
// it. It is computed a bounded number of frames at a time by [peaks.step]
// and [peaks.stepFor], so reading a long clip never stalls a frame. The
// stream may have any sample rate: the buckets divide the clip, not time. It is
// used on the game goroutine only.
type peaks struct {
	stream sound.PCMStream
	// frames is the clip's length and read how many of them step has seen.
	frames, read int64
	lo, hi       [peakBuckets]float32
	// seen marks the buckets that hold at least one frame.
	seen [peakBuckets]bool
	buf  []byte
	err  error
}

// newPeaks returns the waveform of stream, with nothing read yet. A stream
// with no frames is done at once.
func newPeaks(stream sound.PCMStream) *peaks {
	return &peaks{stream: stream, frames: stream.Length() / bytesPerFrame}
}

// done reports whether every frame was read, or reading failed.
func (p *peaks) done() bool { return p.err != nil || p.read >= p.frames }

// progress is the part of the clip read so far, 0 to 1.
func (p *peaks) progress() float64 {
	if p.frames == 0 {
		return 1
	}
	return float64(p.read) / float64(p.frames)
}

// step reads up to n more frames and folds them into the buckets. A read
// error ends the waveform: what was read stays and done reports true.
func (p *peaks) step(n int) {
	if p.done() || n <= 0 {
		return
	}
	n = int(min(int64(n), p.frames-p.read))
	if p.buf == nil {
		p.buf = make([]byte, peakChunk*bytesPerFrame)
	}
	for n > 0 {
		chunk := min(n, peakChunk)
		buf := p.buf[:chunk*bytesPerFrame]
		got, err := io.ReadFull(p.stream, buf)
		for i := 0; i+bytesPerFrame <= got; i += bytesPerFrame {
			l := int16(uint16(buf[i]) | uint16(buf[i+1])<<8)
			r := int16(uint16(buf[i+2]) | uint16(buf[i+3])<<8)
			p.add(float32(int(l)+int(r)) / (2 * 32768))
		}
		if err != nil {
			p.err = err
			return
		}
		n -= chunk
	}
}

// stepFor reads chunks of frames until budget of wall time has passed
// (always at least one chunk), so the waveform costs a tick about the same
// time on a fast machine and in a browser, where decoding is several times
// slower. now is time.Now outside tests.
func (p *peaks) stepFor(budget time.Duration, now func() time.Time) {
	start := now()
	for !p.done() {
		p.step(peakChunk)
		if now().Sub(start) >= budget {
			return
		}
	}
}

// add folds the next frame's sample into its bucket.
func (p *peaks) add(v float32) {
	b := int(p.read * peakBuckets / p.frames)
	if !p.seen[b] {
		p.lo[b], p.hi[b], p.seen[b] = v, v, true
	} else {
		p.lo[b], p.hi[b] = min(p.lo[b], v), max(p.hi[b], v)
	}
	p.read++
}

// column returns the lowest and highest sample of column x of a waveform w
// columns wide, and whether the clip was read there yet. A column covers one
// or more buckets.
func (p *peaks) column(x, w int) (lo, hi float32, ok bool) {
	first := x * peakBuckets / w
	last := max((x+1)*peakBuckets/w, first+1)
	for b := first; b < min(last, peakBuckets); b++ {
		if !p.seen[b] {
			continue
		}
		if !ok {
			lo, hi, ok = p.lo[b], p.hi[b], true
			continue
		}
		lo, hi = min(lo, p.lo[b]), max(hi, p.hi[b])
	}
	return lo, hi, ok
}

// loudest is the largest absolute sample seen, at least a small floor so a
// silent clip draws a flat line and not noise scaled up.
func (p *peaks) loudest() float32 {
	var m float32
	for b := range peakBuckets {
		if p.seen[b] {
			m = max(m, float32(math.Abs(float64(p.lo[b]))), float32(math.Abs(float64(p.hi[b]))))
		}
	}
	return max(m, 0.05)
}
