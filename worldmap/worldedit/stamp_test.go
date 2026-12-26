package worldedit

import (
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// ids is a stamp of w cells a row with these tile ids, -1 for empty.
func ids(w int, ids ...int) Stamp {
	st := Stamp{Width: w, Height: len(ids) / w}
	for _, id := range ids {
		if id < 0 {
			st.Cells = append(st.Cells, worldfile.Tile{Empty: true})
			continue
		}
		st.Cells = append(st.Cells, worldfile.Tile{ID: id})
	}
	return st
}

// withFlip gives every tile of st the flips f.
func withFlip(st Stamp, f worldfile.Flip) Stamp {
	for i := range st.Cells {
		if !st.Cells[i].Empty {
			st.Cells[i].Flip = f
		}
	}
	return st
}

func TestStampFlipAndRotate(t *testing.T) {
	st := ids(3, 1, 2, 3, 4, -1, 6)
	tests := []struct {
		name      string
		got, want Stamp
	}{
		{"horizontal", st.FlipHorizontal(), withFlip(ids(3, 3, 2, 1, 6, -1, 4), worldfile.FlipHorizontal)},
		{"vertical", st.FlipVertical(), withFlip(ids(3, 4, -1, 6, 1, 2, 3), worldfile.FlipVertical)},
		{"rotate", st.Rotate(), withFlip(ids(2, 4, 1, -1, 2, 6, 3), worldfile.FlipDiagonal|worldfile.FlipHorizontal)},
		{"four turns", st.Rotate().Rotate().Rotate().Rotate(), st},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !tt.got.Equal(tt.want) {
				t.Errorf("got %+v\nwant %+v", tt.got, tt.want)
			}
		})
	}
}

func TestStampRepeats(t *testing.T) {
	st := ids(2, 1, 2, 3, 4)
	for _, tt := range []struct{ x, y, want int }{{0, 0, 1}, {3, 1, 4}, {-1, 0, 2}, {-2, -1, 3}} {
		if got := st.At(tt.x, tt.y).ID; got != tt.want {
			t.Errorf("at(%d, %d) = %d, want %d", tt.x, tt.y, got, tt.want)
		}
	}
}

func TestRotateFlip(t *testing.T) {
	const h, v, d = worldfile.FlipHorizontal, worldfile.FlipVertical, worldfile.FlipDiagonal
	tests := []struct {
		name     string
		from, cw worldfile.Flip
	}{
		{"none", 0, d | h},
		{"90", d | h, h | v},
		{"180", h | v, d | v},
		{"270", d | v, 0},
		{"mirrored", h, d | h | v},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rotateFlip(tt.from); got != tt.cw {
				t.Errorf("rotateFlip(%v) = %v, want %v", tt.from, got, tt.cw)
			}
		})
	}
	for f := range worldfile.Flip(8) {
		if got := rotateFlip(rotateFlip(rotateFlip(rotateFlip(f)))); got != f {
			t.Errorf("four turns of %v = %v", f, got)
		}
	}
}
