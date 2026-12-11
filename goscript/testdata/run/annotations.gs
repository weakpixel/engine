package t

// Type annotations: checked at function entry, on typed vars and struct
// fields; an int converts to a float slot.
type Enemy struct {
	HP    int
	Speed float
	Tags  list
}

func half(x float) { return x / 2 }

func describe(e *Enemy, name string) { return name + " " + string(e.HP) }

func main() {
	print(half(3), half(3.0))
	var speed float = 2
	print(speed / 4)
	e := Enemy{HP: 10, Speed: 3}
	e.Speed = 1
	print(e.Speed / 2, describe(e, "bat"))
	var tags list
	print(tags == nil)
	var cb func() = func() { return "called" }
	print(cb())
}

// Output:
// 1.5 1.5
// 0.5
// 0.5 bat 10
// true
// called
