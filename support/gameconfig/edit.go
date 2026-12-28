package gameconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/weakpixel/engine/support/jsonedit"
)

// Set returns the text of a game.json with key (one of [Keys]) set to value,
// a Go value that encodes to the JSON the key takes. The rest of the text
// stays as it is; an empty text becomes a new file. An unknown key or a value
// the key does not take is an error.
//
// Set does not check what several keys say together: set a width and its
// height one after the other, then [Parse] the result.
func Set(text []byte, key string, value any) ([]byte, error) {
	check, ok := fields[key]
	if !ok {
		return nil, fmt.Errorf("gameconfig: unknown key %q", key)
	}
	raw, err := encode(value)
	if err != nil {
		return nil, fmt.Errorf("gameconfig: %s: %w", key, err)
	}
	if err := check(&parser{c: &Config{pos: map[string]string{}}, ints: map[string]int{}}, raw); err != nil {
		return nil, fmt.Errorf("gameconfig: %s: %w", key, err)
	}
	if len(bytes.TrimSpace(text)) == 0 {
		text = []byte("{\n}\n")
	}
	return jsonedit.Set(text, raw, path(key)...)
}

// Unset returns the text without key (one of [Keys]), and without the object
// that held it when nothing else is in there. A key the text does not have
// changes nothing.
func Unset(text []byte, key string) ([]byte, error) {
	if _, ok := fields[key]; !ok {
		return nil, fmt.Errorf("gameconfig: unknown key %q", key)
	}
	if len(bytes.TrimSpace(text)) == 0 {
		return text, nil
	}
	out, err := jsonedit.Delete(text, path(key)...)
	if errors.Is(err, jsonedit.ErrNotFound) {
		return text, nil
	}
	if err != nil {
		return nil, err
	}
	object, _, nested := strings.Cut(key, ".")
	if !nested {
		return out, nil
	}
	span, err := jsonedit.Find(out, object)
	if err != nil {
		return nil, err
	}
	var rest map[string]json.RawMessage
	if err := json.Unmarshal(out[span.Start:span.End], &rest); err != nil || len(rest) > 0 {
		return out, err
	}
	return jsonedit.Delete(out, object)
}

// encode returns value as JSON that keeps characters such as & readable.
func encode(value any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(value)
	return bytes.TrimSpace(b.Bytes()), err
}

// path is key as the steps jsonedit takes.
func path(key string) []any {
	var steps []any
	for step := range strings.SplitSeq(key, ".") {
		steps = append(steps, step)
	}
	return steps
}
