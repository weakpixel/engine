package scripttest

import (
	"errors"
	"fmt"
	"go/token"
	"strings"

	"github.com/weakpixel/engine/goscript"
)

// Place is a position in a script or another asset.
type Place struct {
	// Func is the function there, "" when it is not known.
	Func string
	// Key is the file's key in the asset folder; Line and Col count from 1, 0
	// when they are not known.
	Key       string
	Line, Col int
}

// Problem is one reason why a test failed.
type Problem struct {
	// Key, Line and Col are where it happened: the check that failed, or the
	// place in a script of the game. Key is "" for a problem without a place.
	Key       string
	Line, Col int
	Message   string
	// Callers are the calls that led there, innermost first, without the
	// place itself.
	Callers []Place
}

// String returns the problem as one line, "file:line:col: message".
func (p Problem) String() string {
	switch {
	case p.Key == "":
		return p.Message
	case p.Line == 0:
		return p.Key + ": " + p.Message
	}
	return fmt.Sprintf("%s:%d:%d: %s", p.Key, p.Line, p.Col, p.Message)
}

// problemAt returns a problem at pos.
func problemAt(pos token.Position, msg string) Problem {
	return Problem{Key: pos.Filename, Line: pos.Line, Col: pos.Column, Message: msg}
}

// problemsOf returns the problems of err, one for each error joined in it.
func problemsOf(err error) []Problem {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var ps []Problem
		for _, err := range joined.Unwrap() {
			ps = append(ps, problemsOf(err)...)
		}
		return ps
	}
	return []Problem{problemOf(err)}
}

// problemOf takes the position of a script error out of err's text.
func problemOf(err error) Problem {
	var run *goscript.RuntimeError
	var compile *goscript.Error
	switch {
	case errors.As(err, &run):
		p := problemAt(run.Pos, without(err, run))
		p.Callers = callers(run)
		return p
	case errors.As(err, &compile):
		return problemAt(compile.Pos, without(err, compile))
	}
	return Problem{Message: err.Error()}
}

// without returns the text of err with the message of script, the script
// error in it, in place of its full text.
func without(err, script error) string {
	full := script.Error()
	_, msg, _ := strings.Cut(full, ": goscript: ")
	return strings.Replace(err.Error(), full, msg, 1)
}

// callers returns the calls of err's trace except the innermost.
func callers(err *goscript.RuntimeError) []Place {
	var ps []Place
	for i, t := range err.Trace {
		if i > 0 {
			ps = append(ps, Place{Func: t.Func, Key: t.Pos.Filename, Line: t.Pos.Line, Col: t.Pos.Column})
		}
	}
	return ps
}
