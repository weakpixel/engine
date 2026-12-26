package editor

import (
	"image"
	"slices"
	"testing"
)

func TestCellSetCombine(t *testing.T) {
	r := func(x0, y0, x1, y1 int) cellSet {
		return newCellSet(rectCells(image.Rect(x0, y0, x1, y1), image.Rect(x0, y0, x1, y1)))
	}
	a, b := r(0, 0, 3, 1), r(2, 0, 4, 1)
	tests := []struct {
		name string
		op   cellSetOp
		a, b cellSet
		want []image.Point
	}{
		{"replace", cellsReplace, a, b, []image.Point{{X: 2}, {X: 3}}},
		{"add", cellsAdd, a, b, []image.Point{{}, {X: 1}, {X: 2}, {X: 3}}},
		{"remove", cellsRemove, a, b, []image.Point{{}, {X: 1}}},
		{"overlap", cellsOverlap, a, b, []image.Point{{X: 2}}},
		{"add to nothing", cellsAdd, cellSet{}, b, []image.Point{{X: 2}, {X: 3}}},
		{"remove everything", cellsRemove, b, b, nil},
		{"replace with nothing", cellsReplace, a, cellSet{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.a.combine(tt.op, tt.b)
			if cells := slices.Collect(got.all()); !slices.Equal(cells, tt.want) {
				t.Errorf("got %v, want %v", cells, tt.want)
			}
			if !got.equal(newCellSet(slices.Values(tt.want))) {
				t.Errorf("bounds %v do not fit %v", got.bounds, tt.want)
			}
		})
	}
	if m := a.moved(image.Pt(1, 2)); !m.equal(r(1, 2, 4, 3)) || a.equal(m) {
		t.Errorf("moved to %v", m.bounds)
	}
}

func TestRuns(t *testing.T) {
	on := []bool{true, true, false, true, false, false, true}
	var got [][2]int
	for from, to := range runs(0, len(on), func(i int) bool { return on[i] }) {
		got = append(got, [2]int{from, to})
	}
	if want := [][2]int{{0, 2}, {3, 4}, {6, 7}}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
