package goscript

import (
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
)

// Error is a compile error: a problem in the script's source, at a position
// of the original file.
type Error struct {
	Pos token.Position
	Msg string
}

func (e *Error) Error() string { return fmt.Sprintf("%s: goscript: %s", e.Pos, e.Msg) }

// diags collects compile errors so one Compile reports every problem it can
// find, not only the first.
type diags struct {
	fset *token.FileSet
	errs []error
}

// errorf records an error. The same message at the same position is
// recorded once: a construct compiled twice (an implicitly repeated const
// expression, say) would otherwise report twice.
func (d *diags) errorf(pos token.Pos, format string, args ...any) {
	e := &Error{Pos: d.fset.Position(pos), Msg: fmt.Sprintf(format, args...)}
	for _, old := range d.errs {
		if o, ok := old.(*Error); ok && *o == *e {
			return
		}
	}
	d.errs = append(d.errs, e)
}

func (d *diags) err() error { return errors.Join(d.errs...) }

// fromScanner converts go/parser's error list to Errors.
func fromScanner(err error) error {
	var list scanner.ErrorList
	if !errors.As(err, &list) {
		return err
	}
	errs := make([]error, len(list))
	for i, e := range list {
		errs[i] = &Error{Pos: e.Pos, Msg: e.Msg}
	}
	return errors.Join(errs...)
}
