package t

// Script structs: literals, fields with zero values, methods with pointer
// and value receivers, references, nesting.
type Point struct {
	X, Y float
}

type Wave struct {
	Name  string
	Count int
	Delay float
	Spawn list
	Next  *Wave
}

func (p *Point) Move(dx, dy) {
	p.X += dx
	p.Y += dy
}

func (p Point) Moved(dx, dy) {
	p.X += dx
	p.Y += dy
	return p
}

func (p Point) Sum() { return p.X + p.Y }

func (w *Wave) Total() {
	n := 0
	for ; w != nil; w = w.Next {
		n += w.Count
	}
	return n
}

func main() {
	var zero Wave
	print(zero, zero.Count, zero.Next == nil)
	p := Point{1, 2}
	p.Move(1, 1)
	q := p.Moved(10, 10)
	print(p, q, p.Sum(), q.Sum())
	r := &Point{Y: 5}
	same := r
	same.X = 3
	print(r, r == same, r == &Point{X: 3, Y: 5})
	w := &Wave{Name: "first", Count: 3, Next: &Wave{Name: "second", Count: 4}}
	w.Next.Next = &Wave{Count: 5}
	print(w.Total(), w.Next.Name)
	w.Spawn = append(w.Spawn, "bat")
	print(w.Spawn, len(w.Next.Spawn))
	pts := list{Point{1, 1}, Point{2, 2}}
	for _, pt := range pts {
		pt.Move(1, 0)
	}
	print(pts)
	byName := dict{"p": Point{7, 8}}
	print(byName["p"].Sum())
	f := Point{}
	f.X = 2
	print(f.X / 4)
}

// Output:
// Wave{Name: , Count: 0, Delay: 0, Spawn: nil, Next: nil} 0 true
// Point{X: 2, Y: 3} Point{X: 12, Y: 13} 5 25
// Point{X: 3, Y: 5} true false
// 12 second
// [bat] 0
// [Point{X: 2, Y: 1} Point{X: 3, Y: 2}]
// 15
// 0.5
