package viewer

import (
	"testing"
	"time"

	"github.com/weakpixel/engine/runtime/sound"
)

// pcmOf is the PCM stream of a generated WAV.
func pcmOf(t *testing.T, frames int, sample func(i int) float64) sound.PCMStream {
	t.Helper()
	m := &sound.Music{Data: testWAV(frames, sample), Format: sound.FormatWAV, SampleRate: 48000}
	s, err := m.Open()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPeaksSineAndSilence(t *testing.T) {
	tests := []struct {
		name         string
		sample       func(int) float64
		wantHi       float32 // the highest column peak, with a tolerance
		wantLoudest  float32
		wantNonEmpty bool
	}{
		{"sine", sine, 0.5, 0.5, true},
		{"silence", func(int) float64 { return 0 }, 0, 0.05, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPeaks(pcmOf(t, 48000, tt.sample))
			if p.done() || p.progress() != 0 {
				t.Fatal("peaks are done before any step")
			}
			p.step(1 << 20)
			if !p.done() || p.progress() != 1 {
				t.Fatalf("after a full step: done %v, progress %v", p.done(), p.progress())
			}
			var hi float32
			for x := range 100 {
				lo, h, ok := p.column(x, 100)
				if ok != tt.wantNonEmpty || lo > h {
					t.Fatalf("column %d = %v, %v, %v", x, lo, h, ok)
				}
				hi = max(hi, h)
			}
			if d := hi - tt.wantHi; d < -0.01 || d > 0.01 {
				t.Errorf("highest peak = %v, want about %v", hi, tt.wantHi)
			}
			if got := p.loudest(); got < tt.wantLoudest-0.01 || got > tt.wantLoudest+0.01 {
				t.Errorf("loudest = %v, want about %v", got, tt.wantLoudest)
			}
		})
	}
}

// A long clip is read a bounded number of frames per step, and the columns
// that were not read yet are empty, so the waveform fills in from the left.
func TestPeaksFillInFromLeft(t *testing.T) {
	const frames = 48000 * 10
	p := newPeaks(pcmOf(t, frames, func(int) float64 { return 0.25 }))
	p.step(frames / 4)
	if p.done() || p.progress() < 0.24 || p.progress() > 0.26 {
		t.Fatalf("after a quarter: done %v, progress %v", p.done(), p.progress())
	}
	if _, _, ok := p.column(10, 100); !ok {
		t.Error("a column in the read quarter is empty")
	}
	if _, _, ok := p.column(60, 100); ok {
		t.Error("a column in the unread part has data")
	}
	for range 4 {
		p.step(frames / 4)
	}
	if !p.done() {
		t.Error("not done after reading everything")
	}
	p.step(100) // reading past the end does nothing
	if p.read != p.frames {
		t.Errorf("read %d of %d frames", p.read, p.frames)
	}
}

// The first half is quiet and the second loud: the columns tell them apart,
// which is what makes the waveform show where the sound is.
func TestPeaksShowLoudParts(t *testing.T) {
	p := newPeaks(pcmOf(t, 48000, func(i int) float64 {
		if i < 24000 {
			return 0.1
		}
		return 0.9
	}))
	p.step(1 << 20)
	_, left, _ := p.column(10, 100)
	_, right, _ := p.column(90, 100)
	if left > 0.15 || right < 0.85 {
		t.Errorf("left peak %v, right peak %v", left, right)
	}
}

func TestPeaksEmpty(t *testing.T) {
	p := newPeaks(pcmOf(t, 0, sine))
	if !p.done() || p.progress() != 1 {
		t.Errorf("an empty clip: done %v, progress %v", p.done(), p.progress())
	}
	p.step(100)
	if _, _, ok := p.column(0, 10); ok {
		t.Error("an empty clip has a column")
	}
}

// A column narrower than a bucket still reads one bucket; a window wider
// than the buckets repeats them.
func TestPeaksColumnWidths(t *testing.T) {
	p := newPeaks(pcmOf(t, 48000, sine))
	p.step(1 << 20)
	for _, w := range []int{1, 7, peakBuckets, 5000} {
		for _, x := range []int{0, w / 2, w - 1} {
			if _, _, ok := p.column(x, w); !ok {
				t.Errorf("column %d of %d is empty", x, w)
			}
		}
	}
}

// stepFor stops once its budget of wall time has passed, after at least one
// chunk, and reads on to the end when it has time.
func TestPeaksStepFor(t *testing.T) {
	p := newPeaks(pcmOf(t, 48000*10, sine))
	now := time.Unix(0, 0)
	clock := func() time.Time { now = now.Add(time.Millisecond); return now } // each call is 1 ms later
	p.stepFor(3*time.Millisecond, clock)
	if p.read == 0 || p.read > 4*peakChunk {
		t.Errorf("read %d frames in a 3 ms budget of 1 ms chunks, want a few chunks", p.read)
	}
	p.stepFor(time.Hour, clock)
	if !p.done() {
		t.Error("not done with time to spare")
	}
}
