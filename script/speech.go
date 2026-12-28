package script

import (
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/speech"
)

// speechKinds are the speech.EventKind constants scripts compare the kind
// of a behavior's Speech(self, kind, line) with.
var speechKinds = []struct {
	name string
	kind speech.EventKind
}{
	{"Started", speech.Started},
	{"Completed", speech.Completed},
	{"Skipped", speech.Skipped},
	{"Stopped", speech.Stopped},
	{"LineStarted", speech.LineStarted},
	{"LineDone", speech.LineDone},
	{"DialogueFinished", speech.DialogueFinished},
}

// addSpeech registers the constants speech.Started to
// speech.DialogueFinished; the speech functions are exported from
// script/api.
func addSpeech(env *goscript.Env) {
	for _, k := range speechKinds {
		env.Global("speech."+k.name, goscript.Int(int64(k.kind)))
	}
}
