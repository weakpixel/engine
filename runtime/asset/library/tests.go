package library

import (
	"path"
	"strings"
)

// TestPackage is the top folder that holds the tests of a game and the assets
// made for them, such as small worlds. It is not part of the game.
const TestPackage = "tests"

// TestSuffix ends the name of a file with tests written in goscript,
// "global/lib/combat/damage_test.gs". Such a file is not part of the game,
// wherever it is.
const TestSuffix = "_test.gs"

// testsRule names the rule that keeps tests out, where a message names the
// line of an [IgnoreFile].
const testsRule = "the rule for tests (" + TestPackage + "/ and *" + TestSuffix + " are not part of the game)"

// TestFile reports whether key belongs to the game's tests: it is in
// [TestPackage], is that folder, or ends in [TestSuffix]. Libraries leave
// such files out, like ignored ones, unless they are opened [WithTests].
func TestFile(key string) bool {
	return IsTestScript(key) || key == TestPackage || strings.HasPrefix(key, TestPackage+"/")
}

// IsTestScript reports whether key names a file of goscript tests.
func IsTestScript(key string) bool { return strings.HasSuffix(path.Base(key), TestSuffix) }

// Option changes which files of a folder belong to a library.
type Option func(*options)

type options struct{ tests bool }

// WithTests keeps the files of the game's tests ([TestFile]) in the library:
// for the program that runs them and for editors. A library with a catalog
// has what the catalog lists.
func WithTests() Option { return func(o *options) { o.tests = true } }

// newIgnore returns the rules that hold before any [IgnoreFile] is read.
func newIgnore(opts []Option) *Ignore {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return &Ignore{tests: !o.tests}
}
