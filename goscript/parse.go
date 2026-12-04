package goscript

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// parse parses a script with go/parser. A script has no package clause, so
// parse puts one in front, followed by a //line directive that maps the next
// line back to line 1, column 1 of name: positions in the AST, and so in
// every error, point into the file as the author wrote it.
func parse(name string, src []byte) (*token.FileSet, *ast.File, error) {
	if strings.ContainsAny(name, ":\n") {
		// A colon would end the file name in the //line directive.
		name = strings.NewReplacer(":", "_", "\n", "_").Replace(name)
	}
	header := "package script\n//line " + name + ":1:1\n"
	buf := make([]byte, 0, len(header)+len(src))
	buf = append(buf, header...)
	buf = append(buf, src...)
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, buf, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return nil, nil, fromScanner(err)
	}
	return fset, f, nil
}
