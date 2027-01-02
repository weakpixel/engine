// Package gameconfig reads and edits game.json, the settings file of a script
// game: the title, the window, the screen, the input and the start room. The
// file is optional and stands next to game.gs, which holds the rest of the
// game's description (package scriptgame puts the two together). The format
// is described in doc/guide/engine/game-config.md.
//
// The package imports the standard library, jsonedit and worldfile only, so editor
// hosts can use it.
package gameconfig

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"
)

// FileName is the name of the settings file.
const FileName = "game.json"

// WorldSuffix is the ending of a world's asset key.
const WorldSuffix = ".world.json"

// MaxPlayers is the largest "input.players" (input.MaxPlayers).
const MaxPlayers = 8

// Config is the content of a game.json. A field the file leaves out is nil,
// so "not set" differs from a zero value.
type Config struct {
	Title         *string
	Window        *Size
	Screen        Screen
	TPS           *int
	StartupScreen *bool
	Input         Input
	Start         *Start
	// Transitions are the room transitions the file defines, and
	// DefaultTransition is the one that exits take without a name. Parse
	// does not check that name: game.gs may define it.
	Transitions       []Transition
	DefaultTransition *string
	// Post are the effects over the finished picture, in their order.
	Post []PostEffect
	// Scripts is "scripts": how scripts run.
	Scripts Scripts

	// pos is where each key stands, as name:line:col.
	pos map[string]string
}

// Scripts is "scripts".
type Scripts struct {
	// Objects is the stage in which the root runs the Script components of
	// the objects (one of ObjectScriptStages), nil for the default,
	// "simulate".
	Objects *string
}

// ObjectScriptStages are the values of "scripts.objects": the stage that
// runs the Script components of a script game's objects, or
// ObjectScriptsNone for none. The names are those of game.Stage.String;
// scriptgame checks that they stay so. This package does not import game.
var ObjectScriptStages = []string{"input", "simulate", "camera", "post", ObjectScriptsNone}

// ObjectScriptsNone is the value of "scripts.objects" that runs no object
// scripts.
const ObjectScriptsNone = "none"

// The values of "screen.pixelSnap": when the camera's view is rounded to
// whole pixels of the screen.
const (
	PixelSnapOff    = "off"
	PixelSnapZoomed = "zoomed" // while the zoom is not a whole number
	PixelSnapAlways = "always"
)

// PixelSnaps are the values of "screen.pixelSnap".
var PixelSnaps = []string{PixelSnapOff, PixelSnapZoomed, PixelSnapAlways}

// CheckPixelSnap returns an error when v is not one of PixelSnaps.
func CheckPixelSnap(v string) error {
	if !slices.Contains(PixelSnaps, v) {
		return fmt.Errorf("%q is not one of %s", v, strings.Join(PixelSnaps, ", "))
	}
	return nil
}

// Size is a width and a height, both greater than 0.
type Size struct{ Width, Height int }

// Screen is "screen": the resolution the game draws at.
type Screen struct {
	Size         *Size
	IntegerScale *bool
	// PixelSnap is one of PixelSnaps.
	PixelSnap  *string
	Zoom       *float64
	Background *color.NRGBA
}

// Input is "input".
type Input struct {
	// Bindings is the asset key of the bindings file.
	Bindings *string
	// Mappings are the input mappings every player starts with.
	Mappings []string
	Players  *int
}

// Start is "start": the room the game opens with.
type Start struct {
	// World is the asset key of the world.
	World string
	// Room is the room's id, "" for the world's default room.
	Room string
	// Spawn is the spawn point the hero arrives on, "" for none.
	Spawn string
}

// Pos returns where the file sets key, as "name:line:col", or "" when it does
// not. A key is a dotted path such as "screen.zoom"; the path of an object
// ("window") is where the object's own key stands.
func (c *Config) Pos(key string) string { return c.pos[key] }

// Has reports whether the file sets key (see [Config.Pos]).
func (c *Config) Has(key string) bool { return c.pos[key] != "" }

// Parse reads the text of a game.json. name names the file in errors, such as
// its path. Every unknown or repeated key, wrong type and bad value is
// reported at once (errors.Join), each as name:line:col: problem.
func Parse(name string, text []byte) (*Config, error) {
	if err := checkSyntax(name, text); err != nil {
		return nil, err
	}
	p := &parser{
		name: name, text: text, dec: json.NewDecoder(bytes.NewReader(text)),
		c:    &Config{pos: map[string]string{}},
		ints: map[string]int{},
	}
	if start := p.next(); text[start] != '{' {
		p.errorf(start, "want an object with the settings of the game")
	} else {
		p.object("")
		p.finish()
	}
	if err := errors.Join(p.errs...); err != nil {
		return nil, err
	}
	return p.c, nil
}

// checkSyntax reports the first place where text is not JSON.
func checkSyntax(name string, text []byte) error {
	var v any
	err := json.Unmarshal(text, &v)
	if err == nil {
		return nil
	}
	offset := len(text)
	if s := (*json.SyntaxError)(nil); errors.As(err, &s) && s.Offset > 0 {
		offset = int(s.Offset) - 1
	}
	return fmt.Errorf("%s: %w", position(name, text, offset), err)
}

// position is name:line:col of the byte at offset. Columns count bytes, as in
// the errors of game.gs.
func position(name string, text []byte, offset int) string {
	before := text[:min(offset, len(text))]
	line := bytes.Count(before, []byte{'\n'}) + 1
	return fmt.Sprintf("%s:%d:%d", name, line, len(before)-bytes.LastIndexByte(before, '\n'))
}

// parser walks valid JSON text with the decoder and keeps where every key
// stands.
type parser struct {
	name string
	text []byte
	dec  *json.Decoder
	c    *Config
	// value is where the value being read stands, for the fields that keep
	// positions of their own.
	value int
	// ints are the widths and heights, joined to sizes by finish.
	ints map[string]int
	errs []error
}

func (p *parser) errorf(offset int, format string, args ...any) {
	p.errs = append(p.errs, fmt.Errorf("%s: %s", position(p.name, p.text, offset), fmt.Sprintf(format, args...)))
}

// next is the offset of the next key or value: the decoder stands behind the
// last token, in front of white space and one separator.
func (p *parser) next() int {
	i := int(p.dec.InputOffset())
	for i < len(p.text) && strings.IndexByte(" \t\r\n,:", p.text[i]) >= 0 {
		i++
	}
	return i
}

// object reads the object at path ("" is the file itself). The text is
// valid JSON, so the decoder cannot fail.
func (p *parser) object(path string) {
	p.dec.Token() // {
	for p.dec.More() {
		at := p.next()
		tok, err := p.dec.Token()
		if err != nil {
			return
		}
		key := tok.(string)
		if path != "" {
			key = path + "." + key
		}
		p.member(key, at)
	}
	p.dec.Token() // }
}

// member reads the value of key, whose name stands at offset at.
func (p *parser) member(key string, at int) {
	value := p.next()
	repeated := p.c.Has(key)
	p.c.pos[key] = position(p.name, p.text, at)
	_, isObject := objects[key]
	if isObject && !repeated && p.text[value] == '{' {
		p.object(key)
		return
	}
	var raw json.RawMessage
	if err := p.dec.Decode(&raw); err != nil {
		return
	}
	set, known := fields[key]
	switch {
	case !known && !isObject:
		p.errorf(at, "unknown key %q", key)
		delete(p.c.pos, key)
	case repeated:
		p.errorf(at, "%q is set twice", key)
	case isObject:
		p.errorf(value, "%s: want an object", key)
	default:
		p.value = value
		for _, err := range problems(set(p, raw)) {
			at := value
			if e, ok := err.(*errorAt); ok {
				at += e.offset
			}
			p.errorf(at, "%s: %v", key, err)
		}
	}
}

// finish checks what several keys say together.
func (p *parser) finish() {
	p.c.Window = p.size("window")
	p.c.Screen.Size = p.size("screen")
	if at := p.c.Pos("start"); at != "" && !p.c.Has("start.world") {
		p.errs = append(p.errs, fmt.Errorf(`%s: start: "world" is missing`, at))
	}
}

// size joins the width and height of the object at path, nil without both.
func (p *parser) size(path string) *Size {
	w, h := path+".width", path+".height"
	switch hasW, hasH := p.c.Has(w), p.c.Has(h); {
	case hasW && !hasH:
		p.errs = append(p.errs, fmt.Errorf("%s: %s needs %s too", p.c.Pos(w), w, h))
	case hasH && !hasW:
		p.errs = append(p.errs, fmt.Errorf("%s: %s needs %s too", p.c.Pos(h), h, w))
	case hasW:
		return &Size{p.ints[w], p.ints[h]}
	}
	return nil
}

// objects are the keys that hold an object.
var objects = map[string]struct{}{"window": {}, "screen": {}, "input": {}, "start": {}, "scripts": {}}

// fields sets the value of every other key.
var fields = map[string]func(*parser, json.RawMessage) error{
	"title":               field(func(c *Config, v string) error { c.Title = &v; return nil }),
	"window.width":        sizeField("window.width"),
	"window.height":       sizeField("window.height"),
	"screen.width":        sizeField("screen.width"),
	"screen.height":       sizeField("screen.height"),
	"screen.integerScale": field(func(c *Config, v bool) error { c.Screen.IntegerScale = &v; return nil }),
	"screen.pixelSnap": field(func(c *Config, v string) error {
		c.Screen.PixelSnap = &v
		return CheckPixelSnap(v)
	}),
	"screen.zoom": field(func(c *Config, v float64) error {
		c.Screen.Zoom = &v
		return positive(v)
	}),
	"screen.background": field(func(c *Config, v string) (err error) {
		c.Screen.Background, err = parseColor(v)
		return err
	}),
	"tps":           field(func(c *Config, v int) error { c.TPS = &v; return positive(v) }),
	"startupScreen": field(func(c *Config, v bool) error { c.StartupScreen = &v; return nil }),
	"input.bindings": field(func(c *Config, v string) error {
		c.Input.Bindings = &v
		return notEmpty(v)
	}),
	"input.mappings": field(func(c *Config, v []string) error {
		c.Input.Mappings = v
		if slices.Contains(v, "") {
			return errors.New("a mapping name is empty")
		}
		return nil
	}),
	"input.players": field(func(c *Config, v int) error {
		c.Input.Players = &v
		if v < 1 || v > MaxPlayers {
			return fmt.Errorf("%d is not in 1..%d", v, MaxPlayers)
		}
		return nil
	}),
	"start.world": field(func(c *Config, v string) error {
		c.start().World = v
		if !strings.HasSuffix(strings.ToLower(v), WorldSuffix) {
			return fmt.Errorf("%q is not a *%s file", v, WorldSuffix)
		}
		return nil
	}),
	"transitions": transitions,
	"post":        post,
	"defaultTransition": field(func(c *Config, v string) error {
		c.DefaultTransition = &v
		return notEmpty(v)
	}),
	"scripts.objects": field(func(c *Config, v string) error {
		c.Scripts.Objects = &v
		if !slices.Contains(ObjectScriptStages, v) {
			return fmt.Errorf("%q is not one of %s", v, strings.Join(ObjectScriptStages, ", "))
		}
		return nil
	}),
	"start.room":  field(func(c *Config, v string) error { c.start().Room = v; return nil }),
	"start.spawn": field(func(c *Config, v string) error { c.start().Spawn = v; return nil }),
}

// start returns c.Start, made when it is nil.
func (c *Config) start() *Start {
	if c.Start == nil {
		c.Start = &Start{}
	}
	return c.Start
}

// field decodes a value of type T and hands it to set.
func field[T any](set func(*Config, T) error) func(*parser, json.RawMessage) error {
	return func(p *parser, raw json.RawMessage) error {
		v, err := decode[T](raw)
		if err != nil {
			return err
		}
		return set(p.c, v)
	}
}

// sizeField keeps a width or height for finish.
func sizeField(key string) func(*parser, json.RawMessage) error {
	return func(p *parser, raw json.RawMessage) error {
		v, err := decode[int](raw)
		if err != nil {
			return err
		}
		p.ints[key] = v
		return positive(v)
	}
}

// decode reads raw as a T. null is a wrong type: json would keep the zero
// value without an error.
func decode[T any](raw json.RawMessage) (v T, err error) {
	if string(raw) == "null" || json.Unmarshal(raw, &v) != nil {
		return v, fmt.Errorf("want %s, got %s", typeName(v), raw)
	}
	return v, nil
}

func typeName(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case bool:
		return "true or false"
	case int:
		return "a whole number"
	case float64:
		return "a number"
	case []json.RawMessage:
		return "a list of objects"
	}
	return "a list of strings"
}

func positive[T int | float64](v T) error {
	if v > 0 {
		return nil
	}
	return fmt.Errorf("%v is not greater than 0", v)
}

func notEmpty(v string) error {
	if v == "" {
		return errors.New("the value is empty")
	}
	return nil
}

// parseColor reads #rrggbb or #rrggbbaa.
func parseColor(s string) (*color.NRGBA, error) {
	digits, hasHash := strings.CutPrefix(s, "#")
	b, err := hex.DecodeString(digits)
	if !hasHash || err != nil || len(b) != 3 && len(b) != 4 {
		return nil, fmt.Errorf("%q is not a color such as #14121a or #14121aff", s)
	}
	if len(b) == 3 {
		b = append(b, 0xff)
	}
	return &color.NRGBA{R: b[0], G: b[1], B: b[2], A: b[3]}, nil
}

// FormatColor returns c as "screen.background" takes it: #rrggbb, or
// #rrggbbaa when c is not opaque.
func FormatColor(c color.NRGBA) string {
	if c.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// Keys lists every key that holds a value, sorted, as dotted paths, for tools
// that describe the file, such as `wpix schema`.
func Keys() []string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
