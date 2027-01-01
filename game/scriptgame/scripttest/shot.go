package scripttest

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/weakpixel/engine/goscript"
)

// shot saves the picture of the last tick, when the run wants pictures. The
// name is checked in every run, so a test that passes without pictures does
// not fail with them for its name.
func shot(t hand, c *goscript.Call) error {
	name, err := c.String(1)
	if err != nil {
		return err
	}
	m := t.m
	file, err := shotPath(m.pkg, t.res.Test, name)
	if err != nil {
		return err
	}
	if m.shots[file] {
		return fmt.Errorf("the test has taken a picture %q already: give this one another name", name)
	}
	if m.ticks == 0 {
		return errors.New("no tick has run yet, so there is nothing to see: call t.Start or t.Step first")
	}
	if m.shots == nil {
		m.shots = map[string]bool{}
	}
	m.shots[file] = true
	if m.r.o.Shots == "" {
		return nil
	}
	data, err := m.engine.Capture()
	if err != nil {
		return err
	}
	file = filepath.Join(m.r.o.Shots, filepath.FromSlash(file))
	if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, data, 0o644)); err != nil {
		return err
	}
	t.res.Shots = append(t.res.Shots, file)
	return nil
}

// shotPath is where the picture name of a test goes in the folder of a run:
// "tests/TestShop/shop-open.png".
func shotPath(pkg, test, name string) (string, error) {
	file := slug(name)
	if file == "" {
		return "", fmt.Errorf("%q has no letter or digit for a file name", name)
	}
	parts := strings.Split(test, "/")
	for i, p := range parts {
		parts[i] = slug(p)
	}
	return path.Join(pkg, path.Join(parts...), file+".png"), nil
}

// slug writes name with letters, digits, _ and - only, which every file system
// takes: other characters become one "-".
func slug(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-'
	})
	return strings.Join(words, "-")
}
