package bridge

// maxScriptErrors bounds the script errors sent between two starts of Play.
// The text names the entity, so a broken script on objects that the game
// keeps spawning would send a new one for each of them.
const maxScriptErrors = 50

// ReportScriptError is [Bridge.ReportError] for an error of the script
// runtime. A broken script fails again on every tick, so the same text is
// sent once until Play starts again, and at most 50 different ones.
func (b *Bridge) ReportScriptError(err error) {
	text := err.Error()
	if b.scriptErrors[text] || len(b.scriptErrors) >= maxScriptErrors {
		return
	}
	if b.scriptErrors == nil {
		b.scriptErrors = map[string]bool{}
	}
	b.scriptErrors[text] = true
	b.ReportError(err)
}
