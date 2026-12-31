# The goscript language

goscript is the scripting language of the engine: Go syntax, no required types, and no build step.
This page teaches the language itself.
What scripts can do in a game, such as moving objects, playing sounds and spawning prefabs, is in [scripting](scripting.md), and every built-in function and engine call is listed in the [API reference](goscript-api.md).

You do not need to know Go.
If you do, read [Differences from Go](#differences-from-go) and skim the rest.

- [A file](#a-file)
- [Variables and constants](#variables-and-constants)
- [Numbers and strings](#numbers-and-strings)
- [Conditions and loops](#conditions-and-loops)
- [Functions](#functions)
- [Lists and dicts](#lists-and-dicts)
- [Structs and methods](#structs-and-methods)
- [nil and maybe](#nil-and-maybe)
- [Type annotations](#type-annotations)
- [Errors](#errors)
- [Differences from Go](#differences-from-go)

## A file

A script is a text file that ends in `.gs`.
It starts with a `package` clause, which says what kind of file it is:

| Clause | The file is |
| --- | --- |
| `package main` | `game.gs`, the [description of a script game](script-games.md#gamegs) |
| `package behavior` | A [behavior](scripting.md#behaviors), the script of one object |
| Any other name | Part of a [script library](scripting.md#script-libraries), in a folder of that name below `lib/` |

After it come imports of script libraries, and top-level `var`, `const`, `type` and `func` declarations in any order.
Statements stand only inside functions.
A comment starts with `//`.
`func init()` runs once when the file is loaded.

```go
package demo

var greeting = "hello"

func init() {
	print(greeting, "world")
}
```

```text
hello world
```

`print` writes its values to the terminal, and in the level editor to the console of its web view.
The examples on this page run as they are; each shows its output below it.
`wpix script fmt` formats your files ([tools](../tools.md#script)).

## Variables and constants

`:=` makes a new variable inside a function, `=` changes one, and `var` works everywhere.
A variable keeps the type of its first value.

```go
package demo

const maxLives = 3

var lives = maxLives

func init() {
	speed := 1.5
	speed = speed * 2
	lives--
	lives += 5
	a, b := 1, 2
	a, b = b, a
	print(speed, lives, a, b)
}
```

```text
3 7 2 1
```

A top-level variable lives as long as the file is loaded.
In a behavior, one that starts with a capital letter is a [parameter](scripting.md#parameters) with a value per object, and one in lowercase is shared by every object that uses the script.

## Numbers and strings

There are two kinds of numbers: `int` for whole numbers and `float` for the rest.
Dividing two ints gives an int, so write `7.0 / 2` when you want the fraction.
Mixing an int and a float gives a float.

```go
package demo

func init() {
	print(7/2, 7.0/2, 7%3)
	print(int(3.9), float(3)/2, abs(-4), min(2, 5), max(2, 5))

	name := "gem"
	print("one "+name, len(name), string(42)+"!")
	print(name == "gem" && !(3 > 4) || false)
}
```

```text
3 3.5 1
3 1.5 4 2 5
one gem 3 42!
true
```

`+` joins strings only, so turn other values into text with `string(value)`.
Scripts of the engine also have `Vec2` (`vec2(x, y)`), `Color` (`rgba(r, g, b, a)`) and more, see [values](scripting.md#values).

## Conditions and loops

```go
package demo

func size(n) {
	if n < 10 {
		return "small"
	} else if n < 100 {
		return "medium"
	}
	return "large"
}

func key(name) {
	switch name {
	case "a", "left":
		return "go left"
	case "d", "right":
		return "go right"
	default:
		return "stay"
	}
}

func init() {
	print(size(5), size(50), size(500))
	print(key("left"), key("x"))

	for i := range 3 {
		print("round", i)
	}
	for i := 10; i > 0; i -= 4 {
		if i == 6 {
			continue
		}
		print(i)
	}
	n := 1
	for n < 100 {
		n *= 3
	}
	print(n)
}
```

```text
small medium large
go left stay
round 0
round 1
round 2
10
2
243
```

`for i := range 3` counts 0, 1, 2.
A `for` with only a condition runs while it is true, and `break` leaves a loop.
A loop that never ends stops with an error instead of freezing the game.

## Functions

A function can take and return several values.
Functions are values too: keep them in a variable, pass them on, or write one in place.

```go
package demo

func split(total, parts) {
	return total / parts, total % parts
}

func twice(f) {
	f()
	f()
}

func sum(numbers ...any) {
	total := 0
	for _, n := range numbers {
		total += n.(int)
	}
	return total
}

func init() {
	each, rest := split(17, 5)
	print(each, rest)

	count := 0
	twice(func() { count++ })
	print(count, sum(1, 2, 3))
}
```

```text
3 2
2 6
```

`_` stands for a value you do not need.

## Lists and dicts

A list holds values in order, a dict finds values by a key.
Both can mix kinds of values.

```go
package demo

func init() {
	items := list{"key", "rope"}
	items = append(items, "lamp")
	items[0] = "gold key"
	for i, item := range items {
		print(i, item)
	}
	print(len(items), items[1:])

	scores := dict{"red": 2, "blue": 1}
	scores["red"]++
	scores.green = 5
	delete(scores, "blue")
	for name, points := range scores {
		print(name, points)
	}
	_, found := scores["blue"]
	print(found, scores.red)
}
```

```text
0 gold key
1 rope
2 lamp
3 [rope lamp]
red 3
green 5
false 3
```

A dict remembers the order in which keys were added.
Assigning a list or a dict to another variable does not copy it: both names mean the same one.
More rules are in [lists and dictionaries](scripting.md#lists-and-dictionaries).

## Structs and methods

A struct groups named fields, and a method is a function that belongs to one.

```go
package demo

type Quest struct {
	Name string
	Step int
}

func (q *Quest) Next() {
	q.Step++
}

func init() {
	q := Quest{Name: "find the lamp"}
	q.Next()
	same := q
	same.Next()
	print(q.Name, q.Step)
}
```

```text
find the lamp 2
```

Like lists and dicts, a struct is shared when you assign it, so `same` and `q` are one quest here.
Fields you do not set start empty: 0, `""`, `false` or `nil`.

## nil and maybe

`nil` means "nothing": an object without the component you ask for, a dict key that is missing.
Reading a field of `nil` is an error, so check first, or wrap a longer read in `maybe`:

```go
package demo

func init() {
	save := dict{"hero": dict{"hp": 3}}
	print(save.hero.hp)
	print(maybe(save.pet.hp))
	if save.pet == nil {
		print("no pet")
	}
}
```

```text
3
nil
no pet
```

## Type annotations

You may write a type after a parameter, a result, a field or a variable: `int`, `float`, `bool`, `string`, `list`, `dict`, `any`, a struct of your own, or an engine type such as `Vec2`, `Rect` and `Entity`.
A `list` or `dict` parameter checks that it gets one, not what is inside.
The compiler then finds mistakes before the script runs, and the engine checks the rest while it runs.

```go
package demo

func heal(hp int, by int) int {
	return min(hp+by, 10)
}

func init() {
	print(heal(7, 5))
}
```

```text
10
```

Scripts without annotations are checked too, where the compiler can tell: a misspelled component, a field that a struct does not have, a string assigned to a number.
See [types](scripting.md#types).

## Errors

There are two kinds, and both name the file, the line and the column:

- **Compile errors** appear when the file loads.
  All of them are listed at once, and the last version that worked keeps running.
- **Runtime errors** stop the current call, for example one `Update`, and the script runs again in the next tick.
  The message also shows which functions were called.

`panic("message")` raises a runtime error of your own.
You cannot catch one; check values before you use them.

## Differences from Go

Every script is valid Go syntax, so Go editors and formatters work on it.
What is not supported is reported with a message:

| Go has | In goscript |
| --- | --- |
| Slices, arrays and maps | `list{...}` and `dict{...}` |
| Interfaces, embedding, generics, type aliases | `only struct types can be declared`; any value fits an unannotated parameter |
| Goroutines, channels, `select` | `go statements are not supported: scripts are single-threaded` |
| `defer`, `recover` | `defer is not supported` |
| Type switches | `type switches are not supported`; use `v, ok := x.(int)` |
| `goto`, `fallthrough` | `fallthrough is not supported` |
| The standard library | The [built-in functions and engine namespaces](goscript-api.md); `import` reaches script libraries |
| Structs copied on assignment | Structs are shared, and `&T{}` and `T{}` are the same |
| Typed numbers (`int32`, `uint8`, ...) | `int` is 64 bits and `float` is `float64`; component fields convert by themselves |

Why the language is this way, and how it runs, is in the [design page](../../design/goscript.md).
