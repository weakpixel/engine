package combat

// MaxArmor is the most armor any entity can have.
const MaxArmor = 100

// Kills counts the entities Damage killed, for every importer.
var Kills int

// Damage applies d to e, armor first, and reports whether e died.
func Damage(e any, d float) bool {
	if a := e.Armor; a != nil {
		d -= a.Value
	}
	if d <= 0 || e.Health == nil {
		return false
	}
	e.Health.Value -= d
	if e.Health.Value > 0 {
		return false
	}
	Kills++
	return true
}
