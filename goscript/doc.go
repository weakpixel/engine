// Package goscript is the core of goscript, the scripting language of the
// Weakpixel engine: a small, dynamically typed language with Go syntax,
// compiled to bytecode and run on a register VM.
//
// A script file is a valid Go file. Its package clause names the file for
// the host ([Program.Package]); goscript gives the name no meaning. Imports
// reach script libraries only, which the host provides ([Env.SetImporter],
// [Library]). It holds top-level var, const, struct type and func
// declarations; parameters and variables need no types. The compiler
// checks every type it knows (annotations, literals, the types a variable
// starts with, typed host members, see [ValueType]) and the VM checks the
// rest at run time. Lists and dicts are written list{1, 2}
// and dict{"k": v}:
//
//	package demo
//
//	const limit = 100
//
//	var calls = 0
//
//	func fib(n) {
//		calls++
//		if n < 2 {
//			return n
//		}
//		return fib(n-1) + fib(n-2)
//	}
//
// Use it in three steps: [Compile] turns source into an immutable [Program],
// [VM.Load] instantiates a [Module] (its globals) and runs the top-level
// initializers, and [Module.Func] looks up a function to call with
// [Func.Call]. Calls, arithmetic, loops, recursion and access to existing
// lists, dicts and structs allocate nothing once the VM's register file has
// grown to the deepest call; that is the point of the package, so it can run
// inside a game tick. [Options.Budget] stops a runaway script.
//
// The host decides what scripts can reach: it registers functions
// ([Env.Func], called with a [Call] that aliases the VM's registers) and
// value types ([Env.Type]: inline types such as a vector kept in 64 bits, or
// heap types wrapping a Go pointer) in an [Env] passed to [Compile]. Host
// functions may call script functions back. See the package example.
//
// The package depends on the standard library only (go/parser parses the
// source) and knows nothing about the engine; the engine integration lives
// elsewhere. A VM, and every Module and Func loaded into it, is meant for one
// goroutine, like the engine's World.
//
// The language built-ins are documented in the generated script API
// reference with the engine functions available to .gs files.
//
// Design and status: doc/design/goscript.md.
//
//go:generate go run github.com/weakpixel/engine/tools/internal/scriptdoc -o ../doc/guide/engine/goscript-api.md
package goscript
