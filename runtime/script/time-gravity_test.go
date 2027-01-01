package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/xmath"
)

func TestScriptGravity(t *testing.T) {
	te := newTestEngine(t, nil)
	m := te.load(t, `
func Get() { return physics.Gravity() }
func Set() { physics.SetGravity(physics.Gravity() * 0.5) }
func SetNone() { physics.SetGravity(vec2(0, 0)) }
`)
	for _, fn := range []string{"Get", "SetNone"} {
		if _, err := te.call(t, m, fn); err == nil || !strings.Contains(err.Error(), "the game has no physics") {
			t.Errorf("%s without physics: %v", fn, err)
		}
	}
	sys := physics.NewSystem(te.w, physics.Config{Gravity: xmath.V(0, 980)})
	if _, err := te.call(t, m, "Set"); err != nil {
		t.Fatal(err)
	}
	if got := sys.Gravity(); got != xmath.V(0, 490) {
		t.Errorf("gravity %v, want (0, 490)", got)
	}
	if res, err := te.call(t, m, "Get"); err != nil || format(res) != "Vec2(0, 490)" {
		t.Errorf("Gravity = %s, %v", format(res), err)
	}
}

func TestScriptTime(t *testing.T) {
	te := newTestEngine(t, nil)
	m := te.load(t, `
func Slow() { time.SetScale(0.5); return time.Scale() }
func Freeze() { time.Freeze(0.05) }
func Dt() { return time.UnscaledDt() > 0.016 && time.UnscaledDt() < 0.017 }
func BadScale() { time.SetScale(-1) }
func BadFreeze() { time.Freeze(-1) }
`)
	call := func(fn, want string) {
		t.Helper()
		if res, err := te.call(t, m, fn); err != nil || format(res) != want {
			t.Errorf("%s = %q, %v; want %q", fn, format(res), err, want)
		}
	}
	call("Slow", "0.5")
	call("Freeze", "")
	for i, want := range []float32{0, 0, 0, 0.5} {
		gametest.Step(t, te.e, 1)
		if got := te.e.Time().Scale; got != want {
			t.Errorf("tick %d runs at scale %v, want %v", i, got, want)
		}
		call("Dt", "true")
	}
	for fn, want := range map[string]string{"BadScale": "time.SetScale: negative time scale", "BadFreeze": "time.Freeze: negative time"} {
		if _, err := te.call(t, m, fn); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", fn, err, want)
		}
	}
}
