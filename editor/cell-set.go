package editor

import (
	"image"
	"iter"
)

// cellSet is a set of cells. The zero value is empty and can be read; the
// methods that combine sets return a new one, so a set never changes once it
// is made.
type cellSet struct {
	cells map[image.Point]struct{}
	// bounds is the smallest rectangle around the cells.
	bounds image.Rectangle
}

// newCellSet returns the set of cells.
func newCellSet(cells iter.Seq[image.Point]) cellSet {
	s := cellSet{cells: map[image.Point]struct{}{}}
	for c := range cells {
		s.cells[c] = struct{}{}
		s.bounds = s.bounds.Union(image.Rectangle{Min: c, Max: c.Add(image.Pt(1, 1))})
	}
	return s
}

func (s cellSet) len() int { return len(s.cells) }

func (s cellSet) has(c image.Point) bool {
	_, ok := s.cells[c]
	return ok
}

// all yields the cells row by row, so what is made from them does not depend
// on the order of a map.
func (s cellSet) all() iter.Seq[image.Point] {
	return func(yield func(image.Point) bool) {
		for c := range rectCells(s.bounds, s.bounds) {
			if s.has(c) && !yield(c) {
				return
			}
		}
	}
}

// where returns the cells of s for which keep is true.
func (s cellSet) where(keep func(image.Point) bool) cellSet {
	return newCellSet(func(yield func(image.Point) bool) {
		for c := range s.cells {
			if keep(c) && !yield(c) {
				return
			}
		}
	})
}

// moved returns s with every cell moved by d.
func (s cellSet) moved(d image.Point) cellSet {
	return newCellSet(func(yield func(image.Point) bool) {
		for c := range s.cells {
			if !yield(c.Add(d)) {
				return
			}
		}
	})
}

// cellSetOp is how a new selection combines with the one there is.
type cellSetOp uint8

const (
	cellsReplace cellSetOp = iota
	cellsAdd
	cellsRemove
	// cellsOverlap keeps what is in both.
	cellsOverlap
)

// combine returns s combined with o.
func (s cellSet) combine(op cellSetOp, o cellSet) cellSet {
	switch op {
	case cellsAdd:
		return newCellSet(func(yield func(image.Point) bool) {
			for _, set := range [...]cellSet{s, o} {
				for c := range set.cells {
					if !yield(c) {
						return
					}
				}
			}
		})
	case cellsRemove:
		return s.where(func(c image.Point) bool { return !o.has(c) })
	case cellsOverlap:
		return s.where(o.has)
	}
	return o
}

// equal reports whether both sets have the same cells.
func (s cellSet) equal(o cellSet) bool {
	return s.len() == o.len() && s.bounds == o.bounds && s.where(o.has).len() == s.len()
}
