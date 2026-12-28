package bridge

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/engine/runtime/script"
)

// A game that installed scripts itself keeps its runtime.
func TestScriptParamsKeepsGameRuntime(t *testing.T) {
	f := newFixtureFiles(t, fstest.MapFS{"a.gs": {Data: []byte("package behavior\nvar A = 1")}})
	rt := script.Install(f.e, script.Config{}) // in the game's setup, before the first tick
	f.recv(`{"type":"scriptParams","path":"a.gs"}`)
	f.recv(`{"type":"status"}`)
	if script.Of(f.e.World()) != rt || len(f.host.take("scriptParams")) != 1 {
		t.Fatal("the game's runtime was replaced or no answer came")
	}
}

func TestScriptParams(t *testing.T) {
	files := fstest.MapFS{
		"bat.gs": {Data: []byte("package behavior\nvar Speed = 40.0 // +script:param min=0 max=200\nvar shared = 1\n")},
		"bad.gs": {Data: []byte("package behavior\nvar = 1")},
		"odd.gs": {Data: []byte("package behavior\nvar Who = nil\nvar Ok = true\n")},
	}
	f := newFixtureFiles(t, files)
	// The game installed no scripts: the bridge did on its first tick.
	f.recv(`{"type":"scriptParams","path":"bat.gs"}`)
	f.recv(`{"type":"status"}`)
	if script.Of(f.e.World()) == nil {
		t.Fatal("no runtime after scriptParams")
	}
	got := f.host.take("scriptParams")
	if len(got) != 1 || got[0]["path"] != "bat.gs" || got[0]["error"] != nil {
		t.Fatalf("answer: %v", got)
	}
	props := got[0]["schema"].(map[string]any)["properties"].(map[string]any)
	speed, ok := props["Speed"].(map[string]any)
	if !ok || speed["default"] != 40.0 || speed["x-editor"].(map[string]any)["max"] != 200.0 || len(props) != 1 {
		t.Fatalf("schema properties: %v", props)
	}

	// Nothing changed: no new answer.
	f.recv(`{"type":"status"}`)
	if got := f.host.take("scriptParams"); len(got) != 0 {
		t.Fatalf("answered again without a change: %v", got)
	}

	// A reload answers by itself.
	files["bat.gs"] = &fstest.MapFile{Data: []byte("package behavior\nvar Speed = 50.0\nvar Name = \"x\"\n"), ModTime: time.Unix(10, 0)}
	f.recv(`{"type":"assetsChanged","paths":["bat.gs"]}`)
	for range 3 {
		f.recv(`{"type":"status"}`)
	}
	got = f.host.take("scriptParams")
	if len(got) != 1 {
		t.Fatalf("after the reload: %v", got)
	}
	props = got[0]["schema"].(map[string]any)["properties"].(map[string]any)
	if props["Speed"].(map[string]any)["default"] != 50.0 || props["Name"] == nil {
		t.Fatalf("reloaded schema: %v", props)
	}

	// Asking again answers again.
	f.recv(`{"type":"scriptParams","path":"bat.gs"}`)
	if got := f.host.take("scriptParams"); len(got) != 1 {
		t.Fatalf("asked again: %v", got)
	}

	// A file that does not compile answers once with its error.
	f.recv(`{"type":"scriptParams","path":"bad.gs"}`)
	f.recv(`{"type":"status"}`)
	got = f.host.take("scriptParams")
	if len(got) != 1 || !strings.Contains(got[0]["error"].(string), "bad.gs:2:") || got[0]["schema"] != nil {
		t.Fatalf("bad script: %v", got)
	}

	// Parameters that cannot be described are an error next to the rest.
	f.recv(`{"type":"scriptParams","path":"odd.gs"}`)
	f.recv(`{"type":"status"}`)
	got = f.host.take("scriptParams")
	if len(got) != 1 || !strings.Contains(got[0]["error"].(string), "parameter Who: needs a type or a default value") {
		t.Fatalf("odd script: %v", got)
	}
	if props := got[0]["schema"].(map[string]any)["properties"].(map[string]any); props["Ok"] == nil || props["Who"] != nil {
		t.Fatalf("odd schema: %v", props)
	}

	f.host.take("error")
	f.recv(`{"type":"scriptParams"}`)
	if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "scriptParams: no path") {
		t.Fatalf("no path: %v", errs)
	}
}

// Entity parameters come in refs; a file dropped on an asset parameter is
// checked against the script's parameter kind.
func TestScriptParamRefsAndAssetField(t *testing.T) {
	src := "package behavior\nvar Pic Sprite\nvar Follow Entity // +script:param label=\"Leader\"\nvar N = 1\n"
	f := newFixtureFiles(t, fstest.MapFS{"w.gs": {Data: []byte(src)}})
	obj := strings.Replace(visual("v", 0, 0), `"Sprite"`, `"Script":{"File":"w.gs"},"Sprite"`, 1)
	f.recv(documentMsg(obj))
	f.recv(`{"type":"scriptParams","path":"w.gs"}`)
	for range 3 {
		f.recv(`{"type":"status"}`)
	}
	got := f.host.take("scriptParams")
	if len(got) != 1 || got[0]["error"] != nil {
		t.Fatalf("answer %v (errors %v)", got, f.host.take("error"))
	}
	refs := got[0]["refs"].(map[string]any)["properties"].(map[string]any)
	if follow, _ := refs["Follow"].(map[string]any); follow["format"] != "entity" || len(refs) != 1 {
		t.Fatalf("refs %v", refs)
	}
	if pic := got[0]["schema"].(map[string]any)["properties"].(map[string]any)["Pic"].(map[string]any); pic["x-asset"] != "sprite" {
		t.Fatalf("Pic %v", pic)
	}

	f.recv(`{"type":"assetField","id":"v","field":["Script","Params","Pic"],"path":"box.png"}`)
	if got := f.host.take("field"); len(got) != 1 || got[0]["value"] != "box.png" {
		t.Fatalf("field = %v (errors %v)", got, f.host.take("error"))
	}
	for _, tc := range []struct{ param, want string }{
		{"N", "not an asset field"},
		{"Nope", "the script has no parameter Nope"},
	} {
		f.recv(`{"type":"assetField","id":"v","field":["Script","Params","` + tc.param + `"],"path":"box.png"}`)
		if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), tc.want) {
			t.Errorf("%s: errors %v, want %q", tc.param, errs, tc.want)
		}
	}
}
