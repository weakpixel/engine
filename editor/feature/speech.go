package feature

import "github.com/weakpixel/engine/runtime/speech"

// Voice speaks the object's text in a voice while it types out.
// +game:feature:label="Voice",category=Speech
type Voice struct {
	Text
	// +game:component
	Speaker *speech.Speaker
}

// Dialogue plays a dialogue file into the object's text.
// +game:feature:label="Dialogue",category=Speech
type Dialogue struct {
	Text
	// +game:component
	DialogueBox *speech.DialogueBox
}
