package scriptcheck

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, errors.New("warning output failed") }

func writeScript(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckValidScriptAndDynamicComponentWarning(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "lib/move.gs", `package move
func Update(self) {
	world.Spawn(comp.Transform{Pos: vec2(1, 2)})
	self.Transform.Pos = vec2(3, 4)
	Vec2{X: 1, Y: 2}.Len()
	log.Print(len(list{1, 2}))
}
`)
	t.Chdir(dir)

	var warnings bytes.Buffer
	if err := Check([]string{path}, &warnings); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), "component API is not statically registered") {
		t.Fatalf("warnings = %q, want dynamic component warning", warnings.String())
	}
}

func TestCheckRejectsUnknownEngineAPI(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "bad.gs", `package behavior
func Update(self) { math.NotAFunction() }
`)
	t.Chdir(dir)

	var warnings bytes.Buffer
	err := Check([]string{path}, &warnings)
	if err == nil || !strings.Contains(err.Error(), "undefined: math.NotAFunction") {
		t.Fatalf("Check error = %v, want unknown engine API", err)
	}
}

func TestCheckRejectsUnknownWorldMethod(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "bad.gs", "package behavior\nfunc Update(self) { world.Despwan(self) }\n")
	t.Chdir(dir)

	var warnings bytes.Buffer
	err := Check([]string{path}, &warnings)
	if err == nil || !strings.Contains(err.Error(), "Despwan") {
		t.Fatalf("Check error = %v, want unknown world method", err)
	}
}

func TestCheckRejectsMethodOnWrongEngineType(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "bad.gs", "package behavior\nfunc Update(self) { world.With(comp.Transform) }\n")
	t.Chdir(dir)

	var warnings bytes.Buffer
	err := Check([]string{path}, &warnings)
	if err == nil || !strings.Contains(err.Error(), "With") {
		t.Fatalf("Check error = %v, want invalid World method", err)
	}
}

func TestCheckRejectsUnknownStaticField(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "bad.gs", "package behavior\nfunc Update(self) { Vec2{Nope: 1} }\n")
	t.Chdir(dir)

	var warnings bytes.Buffer
	err := Check([]string{path}, &warnings)
	if err == nil || !strings.Contains(err.Error(), "Nope") {
		t.Fatalf("Check error = %v, want unknown Vec2 field", err)
	}
}

func TestCheckAcceptsExistingEngineAndProjectAPIs(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "lib/api.gs", `package api
func Update(self) { camera.Follow(self); game.Score(3); tween.To(self, comp.Transform.Pos, vec2(0, 0), 1).Ease(tween.Linear) }
`)
	writeScript(t, dir, "game/api.go", `package game
// Adds to the score.
// +script:export:ns=game,name=Score
func score(n int) {}
`)
	t.Chdir(dir)

	var warnings bytes.Buffer
	if err := Check([]string{path}, &warnings); err != nil {
		t.Fatal(err)
	}
}

func TestCheckWarnsForImportedLibrarySymbols(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "main.gs", `package behavior
import "global/lib/utils"
func Update(self) { utils.Clamp(2, 0, 1) }
`)
	t.Chdir(dir)

	var warnings bytes.Buffer
	if err := Check([]string{path}, &warnings); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), `imported script library "global/lib/utils"`) {
		t.Fatalf("warnings = %q, want unresolved import warning", warnings.String())
	}
}

func TestCheckWarnsForCustomRuntimeEnvironment(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "main.gs", "package behavior\nfunc Update(self) { print(1) }\n")
	writeScript(t, dir, "game/main.go", `package game
import "github.com/weakpixel/engine/script"
func install() { script.Install(nil, script.Config{Env: func(env *goscript.Env) {}}) }
`)
	t.Chdir(dir)

	var warnings bytes.Buffer
	if err := Check([]string{path}, &warnings); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), "script.Config.Env can register APIs at run time") {
		t.Fatalf("warnings = %q, want dynamic environment warning", warnings.String())
	}
}

func TestCheckReportsWarningWriteErrors(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "main.gs", "package behavior\nfunc Update(self) { world.Spawn(comp.Transform{}) }\n")
	t.Chdir(dir)

	err := Check([]string{path}, failedWriter{})
	if err == nil || !strings.Contains(err.Error(), "warning output failed") {
		t.Fatalf("Check error = %v, want warning output error", err)
	}
}

func TestCheckReportsSyntaxError(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "bad.gs", "package behavior\nfunc Update( {\n")
	t.Chdir(dir)

	var warnings bytes.Buffer
	err := Check([]string{path}, &warnings)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("Check error = %v, want syntax error naming %q", err, path)
	}
}

func TestCheckCompilesLibraryFilesTogether(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "lib/one.gs", "package lib\nfunc One() { Two() }\n")
	writeScript(t, dir, "lib/two.gs", "package lib\nfunc Two() {}\n")
	t.Chdir(dir)

	var warnings bytes.Buffer
	if err := Check([]string{filepath.Join(dir, "lib")}, &warnings); err != nil {
		t.Fatal(err)
	}
	if warnings.Len() != 0 {
		t.Fatalf("unexpected warnings: %s", warnings.String())
	}
}

func TestCheckRecursesIntoDirectories(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "nested/deeper/main.gs", "package behavior\nfunc Update(self) { print(1) }\n")
	t.Chdir(dir)

	var warnings bytes.Buffer
	if err := Check([]string{dir}, &warnings); err != nil {
		t.Fatal(err)
	}
}

func TestCheckCommandDoesNotModifySource(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "main.gs", "package behavior\nfunc Update(self) { print(1) }\n")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var warnings bytes.Buffer
	if err := Check(nil, &warnings); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("Check modified the script")
	}
}
