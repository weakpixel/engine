package gameconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// MaxScreenLayers is the most "screenLayers" (worldmap.MaxScreenLayers).
const MaxScreenLayers = worldfile.MaxLayers

// errorAt is a problem inside a value, offset bytes behind its start.
type errorAt struct {
	offset int
	err    error
}

func (e *errorAt) Error() string { return e.err.Error() }

// problems splits a joined error; nil gives none.
func problems(err error) []error {
	if err == nil {
		return nil
	}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}

// screenLayers reads the list and reports every problem of it at the entry
// that has it.
func screenLayers(p *parser, raw json.RawMessage) error {
	items, err := decode[[]json.RawMessage](raw)
	if err != nil {
		return err
	}
	if len(items) > MaxScreenLayers {
		return fmt.Errorf("%d layers, at most %d", len(items), MaxScreenLayers)
	}
	p.c.ScreenLayers = make([]ScreenLayer, 0, len(items))
	seen := map[string]bool{}
	offset := 0
	var errs []error
	for i, item := range items {
		offset += bytes.Index(raw[offset:], item)
		at := offset
		add := func(format string, args ...any) {
			errs = append(errs, &errorAt{at, fmt.Errorf(format, args...)})
		}
		offset += len(item)
		var l ScreenLayer
		dec := json.NewDecoder(bytes.NewReader(item))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&l); err != nil {
			add("entry %d: %s", i, entryProblem(item, err))
			continue
		}
		switch {
		case l.ID == "":
			add(`entry %d: "id" is missing`, i)
		case seen[l.ID]:
			add("%q is listed twice", l.ID)
		}
		seen[l.ID] = true
		if l.Effect != nil {
			for _, err := range problems(l.Effect.Check()) {
				add("%q: effect.%v", l.ID, err)
			}
		}
		p.c.ScreenLayers = append(p.c.ScreenLayers, l)
	}
	return errors.Join(errs...)
}

// entryProblem words an error of decoding the entry item for the author of
// the file.
func entryProblem(item json.RawMessage, err error) string {
	wrong, ok := err.(*json.UnmarshalTypeError)
	switch {
	case !ok:
		return strings.TrimPrefix(err.Error(), "json: ")
	case wrong.Field == "":
		return fmt.Sprintf("want an object with an id and an effect, got %s", item)
	case strings.HasPrefix(wrong.Field, "effect.params"):
		return "effect.params: want a list of up to 4 numbers"
	}
	return fmt.Sprintf("%s: a %s does not fit here", wrong.Field, wrong.Value)
}
