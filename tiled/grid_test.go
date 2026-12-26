package tiled

import (
	"strings"
	"testing"
)

func TestGridCount(t *testing.T) {
	for _, tt := range []struct {
		name       string
		grid       Grid
		w, h       int
		cols, rows int
		err        string
	}{
		{"exact", Grid{16, 16, 0, 0}, 64, 32, 4, 2, ""},
		{"left over", Grid{16, 16, 0, 0}, 79, 47, 4, 2, ""},
		{"spacing", Grid{16, 8, 0, 1}, 67, 17, 4, 2, ""},
		{"margin and spacing", Grid{16, 16, 2, 1}, 71, 37, 4, 2, ""},
		{"margin left and top only", Grid{16, 16, 2, 0}, 66, 34, 4, 2, ""},
		{"too large", Grid{65, 16, 0, 0}, 64, 32, 0, 0, "no tile of 65x16 fits in the image of 64x32"},
		{"margin past the image", Grid{16, 16, 100, 0}, 64, 32, 0, 0, "margin 100"},
		{"no size", Grid{0, 16, 0, 0}, 64, 32, 0, 0, "must be positive, got 0x16"},
		{"negative", Grid{16, 16, 0, -1}, 64, 32, 0, 0, "must not be negative, got 0 and -1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cols, rows, err := tt.grid.Count(tt.w, tt.h)
			if cols != tt.cols || rows != tt.rows || (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("%d columns, %d rows, %v", cols, rows, err)
			}
		})
	}
}
