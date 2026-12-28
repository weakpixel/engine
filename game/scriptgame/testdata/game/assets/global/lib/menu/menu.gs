package menu

type Pause struct {
	ticks int
}

func (p *Pause) Init() { print("pause opened") }

func (p *Pause) Update(dt) {
	p.ticks++
	print("pause tick", p.ticks)
}
