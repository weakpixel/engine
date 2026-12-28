package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/goscript"
)

// TestTypeChecks covers the types the runtime gives the compiler:
// component, resource and value fields, behavior hooks, the world's and a
// query's methods, and range loops over queries.
func TestTypeChecks(t *testing.T) {
	te := newTestEngine(t, nil)
	errs := []struct {
		name, src, want string
	}{
		{"hook self", "package behavior\nfunc Update(self, dt) { self.test.Healht.HP = 1 }", "Entity has no field test.Healht"},
		{"hook dt", "package behavior\nfunc Update(self, dt) { dt = \"a\" }", "cannot use string as float in assignment"},
		{"component field", "package behavior\nfunc Update(self, dt) { self.test.Health.Hp = 1 }", "comp.test.Health has no field Hp"},
		{"component field type", "package behavior\nfunc Spawn(self) { self.test.Health.HP = \"x\" }", "cannot use string as int in assignment"},
		{"nested field", "package behavior\nfunc Spawn(self) { self.test.Health.Box.Min.Z = 1 }", "Vec2 has no field Z"},
		{"vec2 field", "package behavior\nfunc Update(self, dt) { self.test.Vel.V.X += \"a\" }", "operator + not defined on float and string"},
		{"color field", "package behavior\nfunc Spawn(self) { self.test.Health.Tint.R = 1.5 }", "cannot use float as int in assignment"},
		{"runtime/collision", "package behavior\nfunc Enter(self, other) { other.test.Vell = nil }", "Entity has no field test.Vell"},
		{"resource", "func f() { res.Settings.Sped = 1 }", "res.Settings has no field Sped"},
		{"resource field type", `func f() { res.Settings.Level = "a" }`, "cannot use string as int in assignment"},
		{"bag is a dict", "package behavior\nfunc Spawn(self) { self.ScriptData = 1 }", "cannot use int as dict in assignment"},
		{"query loop", "func f() { for e := range world.Query(comp.test.Vel) { e.test.Vel.Spni = 1 } }", "comp.test.Vel has no field Spni"},
		{"query chain", "func f() { for e := range world.Query(comp.test.Vel).Without(comp.test.Tag) { e.Nope = 1 } }", "Entity has no field Nope"},
		{"spawn result", "func f() { e := world.Spawn(comp.test.Tag{}); e.Nope = 1 }", "Entity has no field Nope"},
		{"alive result", "func f(e) { n := 1; n = world.Alive(e) }", "cannot use bool as int in assignment"},
		{"despawn arg", "func f() { world.Despawn(3) }", "cannot use int as Entity in argument to World.Despawn"},
		{"vec2 ctor", `func f() { v := vec2(1, "a") }`, "cannot use string as float in argument to vec2"},
		{"vec2 result", "func f() { v := vec2(1, 2); v.Z = 1 }", "Vec2 has no field Z"},
		{"rgba", "func f() { c := rgba(1, 2, 3, 4); c.X = 1 }", "Color has no field X"},
		{"export count", "func f() { camera.AddTrauma() }", "camera.AddTrauma takes 1 arguments, got 0"},
		{"export arg", `func f() { camera.AddTrauma("a") }`, "cannot use string as float in argument to camera.AddTrauma"},
		{"export result", "func f() { p := camera.Pos(); p.Z = 1 }", "Vec2 has no field Z"},
		{"component literal", `func f() { _ = comp.test.Health{HP: "x"} }`, "cannot use string as int in field comp.test.Health.HP"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			_, err := goscript.Compile("t.gs", testScript("t.gs", tt.src), te.rt.Env())
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v\nwant it to contain %q", err, tt.want)
			}
		})
	}
	accepts := []struct{ name, src string }{
		{"behavior", "package behavior\nvar Speed = 40.0\nfunc Update(self, dt) { self.test.Vel.V.X += Speed * dt; self.test.Vel.Spin = 2; self.ScriptData[\"n\"] = 1 }"},
		{"optional component", "package behavior\nfunc Enter(self, other) { if other.test.Health != nil { other.test.Health.HP -= 1 } }"},
		{"entity fields stay open", "package behavior\nfunc Spawn(self) { self.test.Health.Target = self; self.test.Health.Target = nil }"},
		{"alive nil", "func f() { return world.Alive(nil) }"},
		{"int into float field", "func f(e) { e.test.Vel.Spin = 1 }"},
		{"other package", "package lib\nfunc Update(self, dt) { self.HP = dt }"},
	}
	for _, tt := range accepts {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := goscript.Compile("t.gs", testScript("t.gs", tt.src), te.rt.Env()); err != nil {
				t.Fatalf("error = %v, want none", err)
			}
		})
	}
}
