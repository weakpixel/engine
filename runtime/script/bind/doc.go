// Package bind is what the script glue that `wpix gen` writes calls: the
// registry of exported Go functions ([Register]) and the argument and
// result conversions between goscript values and Go values ([Args]).
//
// A Go function marked // +script:export gets a glue function in its
// package's zz__script.go that checks and unpacks the script's arguments
// with an [Args], calls the function and packs its results; the file's
// init registers the glue here, and script.Install adds every registered
// function to the script environment. Values that only the running script
// runtime can convert (entities, asset handles and keys, struct values)
// go through the [Host] the VM runs for, so this package needs neither
// reflection per call nor an import of package script.
//
// Nothing in a glue call allocates unless the Go function does, or an
// argument needs a copy (a struct value) or a slice (variadic components).
// The guide is doc/guide/engine/scripting.md#exporting-go-functions.
package bind
