package gameconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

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

// addProblem reports a problem at the entry being read.
type addProblem func(format string, args ...any)

// entries decodes each of items, the entries of the list raw, and hands it to
// read with its index and its offset in raw. The error joins every problem,
// each at its entry. want says what an entry is, for one that is no object.
func entries[T any](raw json.RawMessage, items []json.RawMessage, want string, read func(i, offset int, entry T, add addProblem)) error {
	offset := 0
	var errs []error
	for i, item := range items {
		offset += bytes.Index(raw[offset:], item)
		at := offset
		add := func(format string, args ...any) {
			errs = append(errs, &errorAt{at, fmt.Errorf(format, args...)})
		}
		offset += len(item)
		var entry T
		dec := json.NewDecoder(bytes.NewReader(item))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&entry); err != nil {
			add("entry %d: %s", i, entryProblem(item, want, err))
			continue
		}
		read(i, at, entry, add)
	}
	return errors.Join(errs...)
}

// entryProblem words an error of decoding the entry item for the author of
// the file.
func entryProblem(item json.RawMessage, want string, err error) string {
	wrong, ok := err.(*json.UnmarshalTypeError)
	switch {
	case !ok:
		return strings.TrimPrefix(err.Error(), "json: ")
	case wrong.Field == "":
		return fmt.Sprintf("want an object with %s, got %s", want, item)
	case strings.HasPrefix(wrong.Field, "effect.params"):
		return "effect.params: want a list of up to 4 numbers"
	case strings.HasPrefix(wrong.Field, "params"):
		return "params: want a list of up to 4 numbers"
	}
	return fmt.Sprintf("%s: a %s does not fit here", wrong.Field, wrong.Value)
}
