package script

import (
	"fmt"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
)

// The constants of the ebiten namespace are values of one host type per
// Ebiten enum, so the compiler rejects ebiten.IsKeyPressed(ebiten.MouseButtonLeft)
// and a string where a key goes, print shows the Ebiten name and == compares
// them. Their bits are the engine's own values (input.Key, input.PadButton,
// game.CursorMode ...), not Ebiten's numbers: scripts never see a number, and
// the engine never imports Ebiten here. The names are Ebiten's, without the
// deprecated aliases (Key0, KeyUp, MouseButton0 ...).

// enum is one Ebiten enum as a script type.
type enum struct {
	t     *goscript.Type
	doc   string            // the doc of each of its constants, for tools
	names map[uint64]string // bits to constant name, for print
}

func newEnum(name, doc string) *enum {
	e := &enum{t: &goscript.Type{Name: name, Inline: true}, doc: doc, names: map[uint64]string{}}
	e.t.String = func(v goscript.Value) string {
		bits, _ := e.t.Bits(v)
		if n, ok := e.names[bits]; ok {
			return n
		}
		return fmt.Sprintf("%s(%d)", name, bits)
	}
	return e
}

// ValueType is the type the compiler checks arguments and results against.
func (e *enum) ValueType() goscript.ValueType { return goscript.HostValueType(e.t) }

// add registers the constant ebiten.<name> with the given bits; syms
// collects it for tools (nil collects nothing).
func (e *enum) add(env *goscript.Env, syms *ebitenSymbols, name string, bits uint64) {
	syms.constant(name, e.t.Name, e.doc)
	e.names[bits] = "ebiten." + name
	env.Global("ebiten."+name, e.t.Make(bits))
}

// arg returns argument i as a value of the enum, or an error naming the
// type the script passed instead.
func (e *enum) arg(c *goscript.Call, i int) (uint64, error) {
	bits, ok := e.t.Bits(c.Arg(i))
	if !ok {
		return 0, fmt.Errorf("argument %d: want %s, got %s", i+1, e.t.Name, kindName(c.Arg(i)))
	}
	return bits, nil
}

var (
	keyEnum      = newEnum("ebiten.Key", "A keyboard key, for IsKeyPressed and the other key calls. KeyShift, KeyControl, KeyAlt and KeyMeta stand for the left or the right key.")
	mouseEnum    = newEnum("ebiten.MouseButton", "A mouse button, for IsMouseButtonPressed and the other mouse button calls.")
	padEnum      = newEnum("ebiten.StandardGamepadButton", "A button of the standard gamepad layout, for IsStandardGamepadButtonPressed and the other gamepad button calls.")
	axisEnum     = newEnum("ebiten.StandardGamepadAxis", "A stick axis of the standard gamepad layout, for StandardGamepadAxisValue.")
	cursorEnum   = newEnum("ebiten.CursorModeType", "How the mouse cursor shows, for SetCursorMode.")
	shapeEnum    = newEnum("ebiten.CursorShapeType", "The shape of the mouse cursor, for SetCursorShape.")
	resizingEnum = newEnum("ebiten.WindowResizingModeType", "Whether the player can resize the window, for SetWindowResizingMode.")
)

// eitherKey is the bit that marks a key as "the left or the right one":
// KeyShift is down while ShiftLeft or ShiftRight is.
const eitherKey = 0x100

// eitherKeys are Ebiten's KeyAlt, KeyControl, KeyShift and KeyMeta, by the
// two input keys each stands for.
var eitherKeys = []struct {
	name        string
	left, right input.Key
}{
	{"KeyAlt", input.KeyAltLeft, input.KeyAltRight},
	{"KeyControl", input.KeyControlLeft, input.KeyControlRight},
	{"KeyShift", input.KeyShiftLeft, input.KeyShiftRight},
	{"KeyMeta", input.KeyMetaLeft, input.KeyMetaRight},
}

// padButtons are the standard gamepad buttons by Ebiten's name suffix, in
// the order of input.PadButton (Ebiten's StandardGamepadButton has the same
// order).
var padButtons = [input.PadButtonCount]string{
	input.PadSouth: "RightBottom", input.PadEast: "RightRight", input.PadWest: "RightLeft",
	input.PadNorth: "RightTop", input.PadLB: "FrontTopLeft", input.PadRB: "FrontTopRight",
	input.PadLT: "FrontBottomLeft", input.PadRT: "FrontBottomRight",
	input.PadSelect: "CenterLeft", input.PadStart: "CenterRight",
	input.PadLS: "LeftStick", input.PadRS: "RightStick",
	input.PadUp: "LeftTop", input.PadDown: "LeftBottom", input.PadLeft: "LeftLeft", input.PadRight: "LeftRight",
	input.PadHome: "CenterCenter",
}

var axisNames = [...]string{"LeftStickHorizontal", "LeftStickVertical", "RightStickHorizontal", "RightStickVertical"}

// mouseButtons are the buttons Ebiten names; back and forward have no
// Ebiten name (only the deprecated MouseButton3 and 4).
var mouseButtons = []struct {
	name string
	b    input.MouseButton
}{{"MouseButtonLeft", input.MouseLeft}, {"MouseButtonMiddle", input.MouseMiddle}, {"MouseButtonRight", input.MouseRight}}

var cursorModes = []struct {
	name string
	m    game.CursorMode
}{{"CursorModeVisible", game.CursorVisible}, {"CursorModeHidden", game.CursorHidden}, {"CursorModeCaptured", game.CursorCaptured}}

var cursorShapes = []struct {
	name string
	s    game.CursorShape
}{
	{"CursorShapeDefault", game.CursorShapeDefault}, {"CursorShapeText", game.CursorShapeText},
	{"CursorShapeCrosshair", game.CursorShapeCrosshair}, {"CursorShapePointer", game.CursorShapePointer},
	{"CursorShapeEWResize", game.CursorShapeEWResize}, {"CursorShapeNSResize", game.CursorShapeNSResize},
	{"CursorShapeNESWResize", game.CursorShapeNESWResize}, {"CursorShapeNWSEResize", game.CursorShapeNWSEResize},
	{"CursorShapeMove", game.CursorShapeMove}, {"CursorShapeNotAllowed", game.CursorShapeNotAllowed},
}

var resizingModes = []struct {
	name string
	m    game.ResizingMode
}{
	{"WindowResizingModeDisabled", game.ResizingDisabled},
	{"WindowResizingModeOnlyFullscreenEnabled", game.ResizingOnlyFullscreen},
	{"WindowResizingModeEnabled", game.ResizingEnabled},
}

// addEbitenConsts registers the enum types and every constant of the
// ebiten namespace. game.gs's environment calls it too (through
// [AddEbitenSetup]), so main can name a cursor mode.
func addEbitenConsts(env *goscript.Env, syms *ebitenSymbols) {
	for _, e := range []*enum{keyEnum, mouseEnum, padEnum, axisEnum, cursorEnum, shapeEnum, resizingEnum} {
		env.Type(e.t)
	}
	// Key names are input's: Ebiten's names without the "Key" prefix.
	for k := input.Key(1); int(k) <= input.KeyCount; k++ {
		keyEnum.add(env, syms, "Key"+k.String(), uint64(k))
	}
	for i, k := range eitherKeys {
		keyEnum.add(env, syms, k.name, eitherKey+uint64(i))
	}
	for _, m := range mouseButtons {
		mouseEnum.add(env, syms, m.name, uint64(m.b))
	}
	for b, name := range padButtons {
		padEnum.add(env, syms, "StandardGamepadButton"+name, uint64(b))
	}
	for a, name := range axisNames {
		axisEnum.add(env, syms, "StandardGamepadAxis"+name, uint64(a))
	}
	for _, m := range cursorModes {
		cursorEnum.add(env, syms, m.name, uint64(m.m))
	}
	for _, s := range cursorShapes {
		shapeEnum.add(env, syms, s.name, uint64(s.s))
	}
	for _, m := range resizingModes {
		resizingEnum.add(env, syms, m.name, uint64(m.m))
	}
}

// keyArg returns argument i as an input key: a plain key, or false and the
// two keys of an either-side constant.
func keyArg(c *goscript.Call, i int) (k input.Key, either [2]input.Key, isEither bool, err error) {
	bits, err := keyEnum.arg(c, i)
	if err != nil {
		return 0, either, false, err
	}
	if bits >= eitherKey {
		e := eitherKeys[bits-eitherKey]
		return 0, [2]input.Key{e.left, e.right}, true, nil
	}
	return input.Key(bits), either, false, nil
}
