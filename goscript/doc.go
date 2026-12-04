// Package goscript is the core of goscript, the scripting language of the
// Weakpixel engine: a small, dynamically typed language with Go syntax,
// compiled to bytecode and run on a register VM.
//
// A script file is valid Go syntax without a package clause and without
// imports. It holds top-level var, const and func declarations; parameters
// and variables need no types:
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
// [Func.Call]. Calls, arithmetic, loops and recursion allocate nothing once
// the VM's register file has grown to the deepest call; that is the point of
// the package, so it can run inside a game tick.
//
// The package depends on the standard library only (go/parser parses the
// source) and knows nothing about the engine; the engine integration lives
// elsewhere. A VM, and every Module and Func loaded into it, is meant for one
// goroutine, like the engine's World.
//
// Design and status: doc/design/goscript.md.
package goscript
