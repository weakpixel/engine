package editor

import (
	"bytes"
	"image"
	"iter"
	"slices"
	"strings"
	"testing"
)

// picture draws cells in a w by h grid, a line per row.
func picture(w, h int, cells iter.Seq[image.Point]) string {
	rows := make([][]byte, h)
	for y := range rows {
		rows[y] = []byte(strings.Repeat(".", w))
	}
	for c := range cells {
		rows[c.Y][c.X] = '#'
	}
	return string(bytes.Join(rows, []byte("/")))
}

func TestShapeCells(t *testing.T) {
	clip := image.Rect(0, 0, 6, 5)
	tests := []struct {
		name string
		got  iter.Seq[image.Point]
		want string
	}{
		{"point", lineCells(image.Pt(2, 1), image.Pt(2, 1)), "....../..#.../....../....../......"},
		{"row", lineCells(image.Pt(4, 0), image.Pt(1, 0)), ".####./....../....../....../......"},
		{"diagonal", lineCells(image.Pt(0, 0), image.Pt(4, 4)), "#...../.#..../..#.../...#../....#."},
		{"rectangle, clipped", rectCells(image.Rect(-3, 3, 2, 9), clip), "....../....../....../##..../##...."},
		{"ellipse", ellipseCells(image.Rect(0, 0, 5, 5), clip), ".###../#####./#####./#####./.###.."},
		{"ellipse of 2 by 2", ellipseCells(image.Rect(1, 1, 3, 3), clip), "....../.##.../.##.../....../......"},
		{"ellipse, clipped", ellipseCells(image.Rect(-3, 0, 2, 5), clip), "#...../##..../##..../##..../#....."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := picture(6, 5, tt.got); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestDragRect(t *testing.T) {
	a := image.Pt(5, 5)
	tests := []struct {
		name             string
		to               image.Point
		square, centered bool
		want             image.Rectangle
	}{
		{"right down", image.Pt(7, 6), false, false, image.Rect(5, 5, 8, 7)},
		{"left up", image.Pt(3, 4), false, false, image.Rect(3, 4, 6, 6)},
		{"square", image.Pt(3, 6), true, false, image.Rect(3, 5, 6, 8)},
		{"centered", image.Pt(7, 6), false, true, image.Rect(3, 4, 8, 7)},
		{"both", image.Pt(7, 6), true, true, image.Rect(3, 3, 8, 8)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dragRect(a, tt.to, tt.square, tt.centered); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestConnectedCells(t *testing.T) {
	rows := []string{
		"aab",
		"bab",
		"bba", // the last a touches the others by a corner only
	}
	at := func(c image.Point) byte { return rows[c.Y][c.X] }
	area := func(start image.Point) iter.Seq[image.Point] {
		return slices.Values(connectedCells(start, image.Rect(0, 0, 3, 3), func(c image.Point) bool { return at(c) == at(start) }))
	}
	if got := picture(3, 3, area(image.Pt(0, 0))); got != "##./.#./..." {
		t.Errorf("area of a: %s", got)
	}
	if got := picture(3, 3, area(image.Pt(0, 2))); got != ".../#../##." {
		t.Errorf("area of b: %s", got)
	}
	if got := connectedCells(image.Pt(3, 0), image.Rect(0, 0, 3, 3), func(image.Point) bool { return true }); got != nil {
		t.Errorf("a start outside: %v", got)
	}
}
