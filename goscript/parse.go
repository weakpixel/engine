package goscript

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
)

// parse parses a script with go/parser. A script is a complete Go file: it
// starts with a package clause, which says what the file is to the host
// (see [Program.Package]), so positions in the AST, and so in every error,
// are those of the file as the author wrote it. A file without one gets
// its own error instead of go/parser's "expected 'package'".
func parse(fset *token.FileSet, name string, src []byte) (*ast.File, error) {
	if pos, ok := missingPackage(fset, name, src); ok {
		return nil, &Error{Pos: pos, Msg: "a script starts with a package clause (package <name>)"}
	}
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return nil, fromScanner(err)
	}
	return f, nil
}

// parseFiles parses the files of one program into fset and merges them
// into one AST file: the declarations and imports of all, in file order.
// Every file must have the first file's package name.
func parseFiles(fset *token.FileSet, files []SourceFile) (*ast.File, error) {
	var merged *ast.File
	var errs []error
	for _, sf := range files {
		f, err := parse(fset, sf.Name, sf.Src)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if merged == nil {
			merged = &ast.File{Package: f.Package, Name: f.Name}
		} else if f.Name.Name != merged.Name.Name {
			errs = append(errs, &Error{Pos: fset.Position(f.Name.Pos()), Msg: "package " + f.Name.Name + "; expected package " + merged.Name.Name + " (the files of one library share its package clause)"})
			continue
		}
		merged.Decls = append(merged.Decls, f.Decls...)
		merged.Imports = append(merged.Imports, f.Imports...)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return merged, nil
}

// missingPackage reports whether src's first token is not the keyword
// package, and the position of that token (or of the end of an empty
// file). It uses a file set of its own, so fset stays empty for the parse.
func missingPackage(fset *token.FileSet, name string, src []byte) (token.Position, bool) {
	scratch := token.NewFileSet()
	file := scratch.AddFile(name, -1, len(src))
	var s scanner.Scanner
	s.Init(file, src, nil, 0) // comments are skipped
	for {
		pos, tok, _ := s.Scan()
		switch tok {
		case token.PACKAGE:
			return token.Position{}, false
		case token.SEMICOLON:
			continue // an automatic one only follows tokens, but be safe
		case token.ILLEGAL:
			return token.Position{}, false // let the parser report it
		}
		return scratch.Position(pos), true
	}
}
