package mcpserver

import (
	"encoding/json"
	"github.com/weakpixel/engine/worldmap/worldfile"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// q quotes s as a JSON string.
func q(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestAssets(t *testing.T) {
	doc := `"path":"` + roomA + `"`

	t.Run("set_asset_field checks the key against the field", func(t *testing.T) {
		dir := copyFixture(t)
		s := newServer(t, dir)
		mustCall(t, s, "add_component", `{`+doc+`,"id":"left","component":"refs.Follow","value":{"Target":null,"Others":[],"Icon":"","Sound":"","Path":[]}}`)
		set := func(field, asset string) string {
			return `{` + doc + `,"id":"left","component":"refs.Follow","field":["` + field + `"],"asset":` + q(asset) + `}`
		}
		mustCall(t, s, "set_asset_field", set("Icon", "global/dot.png"))
		mustContain(t, readAsset(t, dir, worldA), `"Icon": "global/dot.png"`)
		mustCall(t, s, "set_asset_field", set("Icon", "global/dot.png#frame-2"))
		before := readAsset(t, dir, worldA)
		mustContain(t, mustFail(t, s, "set_asset_field", set("Sound", "global/dot.png")), "is a texture, the field takes a sound")
		mustContain(t, mustFail(t, s, "set_asset_field", set("Icon", "global/none.png")), "does not exist")
		mustContain(t, mustFail(t, s, "set_asset_field", set("Icon", "../../go.mod")), "outside")
		mustContain(t, mustFail(t, s, "set_asset_field", set("Target", "global/dot.png")), "not an asset field")
		mustContain(t, mustFail(t, s, "set_asset_field", set("Nope", "global/dot.png")), "no field")
		if readAsset(t, dir, worldA) != before {
			t.Error("a refused edit changed the file")
		}
		mustCall(t, s, "set_asset_field", set("Icon", ""))
		if strings.Contains(readAsset(t, dir, worldA), `"Icon"`) {
			t.Error(`an empty asset key (the default) stayed in the file`)
		}
	})

	t.Run("create_document", func(t *testing.T) {
		dir := copyFixture(t)
		s := newServer(t, dir)
		out := mustCall(t, s, "create_document", `{"path":"levels/b/deep/b.world.json","name":"B"}`)
		if out["text"] != string(worldfile.New("B", worldfile.Point{X: 16, Y: 16})) {
			t.Errorf("text = %q", out["text"])
		}
		if readAsset(t, dir, "levels/b/deep/b.world.json") != out["text"] {
			t.Error("file differs from the result")
		}
		mustCall(t, s, "create_document", `{"path":"levels/c.world.json"}`)
		mustContain(t, mustFail(t, s, "create_document", `{"path":"levels/b/deep/b.world.json"}`), "already exists")
		mustContain(t, mustFail(t, s, "create_document", `{"path":"global/prefabs/p.prefab.json","preset":"demo.Nope"}`), `unknown preset "demo.Nope"`)
		mustContain(t, mustFail(t, s, "create_document", `{"path":"levels/x.world.json","preset":"demo.Crate"}`), "place_object")
		mustContain(t, mustFail(t, s, "create_document", `{"path":"levels/x.png"}`), "not a document")
		mustContain(t, mustFail(t, s, "create_document", `{"path":"levels/x.level.json"}`), "a level is a room of a world")
		mustContain(t, mustFail(t, s, "create_document", `{"path":"../x.world.json"}`), "outside")

		mustCall(t, s, "create_document", `{"path":"global/prefabs/p.prefab.json","preset":"demo.Crate"}`)
		doc := mustCall(t, s, "read_document", `{"path":"global/prefabs/p.prefab.json"}`)
		if doc["valid"] != true || doc["name"] != "p" {
			t.Errorf("prefab = %v", doc)
		}
		// The preset's features and start values: Breakable with HP 5, Sprite.
		obj := doc["objects"].([]any)[0].(map[string]any)
		if got, _ := json.Marshal(obj["components"]); string(got) != `["Sprite","Transform","demo.Health"]` || !strings.Contains(doc["text"].(string), `"HP": 5`) {
			t.Errorf("prefab object = %v\n%s", obj, doc["text"])
		}
		// Without a preset a prefab's object holds only a Transform.
		mustCall(t, s, "create_document", `{"path":"global/prefabs/empty.prefab.json"}`)
		if !strings.Contains(readAsset(t, dir, "global/prefabs/empty.prefab.json"), `"id": "object"`) {
			t.Errorf("empty prefab = %s", readAsset(t, dir, "global/prefabs/empty.prefab.json"))
		}
		// The new prefab can be instantiated.
		mustCall(t, s, "place_object", `{`+doc2(roomA)+`,"prefab":"global/prefabs/p.prefab.json","x":1,"y":1}`)
	})

	t.Run("write_asset_document validates by kind", func(t *testing.T) {
		dir := copyFixture(t)
		s := newServer(t, dir)
		write := func(key, text string) string {
			return `{"path":` + q(key) + `,"text":` + q(text) + `}`
		}
		// Worlds and prefabs go through the offline checks.
		empty := string(worldfile.New("", worldfile.Point{X: 16, Y: 16}))
		named := string(worldfile.New("N", worldfile.Point{X: 16, Y: 16}))
		out := mustCall(t, s, "write_asset_document", write("levels/n.world.json", empty))
		if out["created"] != true || readAsset(t, dir, "levels/n.world.json") != empty {
			t.Errorf("result = %v", out)
		}
		before := readAsset(t, dir, worldA)
		msg := mustFail(t, s, "write_asset_document", write("global/prefabs/crate.prefab.json", `{"objects":[{"id":"x","group":"demo","class":"Crate"}]}`))
		mustContain(t, msg, "nothing was written")
		mustContain(t, msg, "object classes were removed")
		if readAsset(t, dir, worldA) != before {
			t.Error("a refused write changed the file")
		}
		mustContain(t, mustFail(t, s, "write_asset_document", write("levels/x.world.json", "{")), "nothing was written")
		// A stale sha is refused, the current one accepted.
		stale := `{"path":"levels/n.world.json","text":` + q(empty) + `,"expect":"00"}`
		mustContain(t, mustFail(t, s, "write_asset_document", stale), "changed since it was read")
		cur := `{"path":"levels/n.world.json","text":` + q(named) + `,"expect":"` + sha([]byte(empty)) + `"}`
		if out := mustCall(t, s, "write_asset_document", cur); out["changed"] != true || !strings.Contains(out["diff"].(string), `+   "name": "N",`) {
			t.Errorf("result = %v", out)
		}

		// Native worlds: the document checks, then each room's objects.
		world := func(objects string) string {
			return `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},"layers":[{"id":"main","kind":"objects"}],"tilesets":[],` +
				`"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":` + objects + `}]}`
		}
		mustCall(t, s, "write_asset_document", write("levels/w.world.json", world(`[{"id":"c","layer":"main","components":{"Transform":{"Pos":{"X":1,"Y":2}}}}]`)))
		msg = mustFail(t, s, "write_asset_document", write("levels/w.world.json", world(`[{"id":"c","layer":"nope","components":{}}]`)))
		mustContain(t, msg, "rooms[a].objects[c].layer")
		msg = mustFail(t, s, "write_asset_document", write("levels/w.world.json", world(`[{"id":"c","layer":"main","components":{"demo.Nope":{}}}]`)))
		mustContain(t, msg, `rooms[a]: object "c": component demo.Nope is not in the GOD`)

		// Sheets and animation definitions use the engine's decoders.
		mustCall(t, s, "write_asset_document", write("global/s.sheet.json", `{"image":"dot.png","frameW":4,"frameH":4}`))
		mustContain(t, mustFail(t, s, "write_asset_document", write("global/bad.sheet.json", `{"image":"dot.png","frameW":0,"frameH":4}`)), "frameW and frameH must be positive")
		sheet := `{"frames":[{"filename":"a 0","frame":{"x":0,"y":0,"w":4,"h":4},"rotated":false,"trimmed":false,` +
			`"spriteSourceSize":{"x":0,"y":0,"w":4,"h":4},"sourceSize":{"w":4,"h":4},"duration":100}],` +
			`"meta":{"size":{"w":4,"h":4},"frameTags":[{"name":"Idle","from":0,"to":0,"direction":"forward"}]}}`
		if err := os.WriteFile(filepath.Join(dir, "assets", "global", "a.aseprite.json"), []byte(sheet), 0o644); err != nil {
			t.Fatal(err)
		}
		mustCall(t, s, "write_asset_document", write("global/a.anim.json", `{"version":1,"sheet":"a.aseprite.json","clips":{"Idle":{"loop":true,"fps":8}}}`))
		mustContain(t, mustFail(t, s, "write_asset_document", write("global/b.anim.json", `{"version":1,"sheet":"a.aseprite.json","clips":{"Nope":{"fps":8}}}`)), "Nope")
		mustContain(t, mustFail(t, s, "write_asset_document", write("global/c.anim.json", `{"version":1,"sheet":"missing.aseprite.json"}`)), "cannot be read")

		// Particle effects use the engine's decoder and check their sprite and shader keys.
		if err := os.WriteFile(filepath.Join(dir, "assets", "global", "glow.kage"), []byte("//kage:unit pixels\npackage main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		fx := "{\"emitters\":[{\"sprite\":\"global/dot.png\",\"shader\":\"global/glow.kage\",\"rate\":10}]}"
		out = mustCall(t, s, "write_asset_document", write("global/fx/sparks.fx.json", fx))
		if out["created"] != true || out["sha"] != sha([]byte(fx)) || readAsset(t, dir, "global/fx/sparks.fx.json") != fx {
			t.Errorf("result = %v", out)
		}
		fx2 := strings.Replace(fx, `"rate":10`, `"rate":20`, 1)
		mustContain(t, mustFail(t, s, "write_asset_document", `{"path":"global/fx/sparks.fx.json","text":`+q(fx2)+`,"expect":"00"}`), "changed since it was read")
		mustCall(t, s, "write_asset_document", `{"path":"global/fx/sparks.fx.json","text":`+q(fx2)+`,"expect":"`+sha([]byte(fx))+`"}`)
		msg = mustFail(t, s, "write_asset_document", write("global/x.fx.json", `{"emitters":[{"blend":"glow"},{"colour":"#fff"}]}`))
		mustContain(t, msg, "emitters[0].blend")
		mustContain(t, msg, "emitters[1]")
		mustContain(t, msg, "colour")
		mustContain(t, mustFail(t, s, "write_asset_document", write("global/x.fx.json", `{"emitters":[{"sprite":"global/none.png"}]}`)), "emitters[0].sprite: asset \"global/none.png\" does not exist")
		msg = mustFail(t, s, "write_asset_document", write("global/x.fx.json", `{"emitters":[{"sprite":"global/glow.kage","shader":"global/dot.png"}]}`))
		mustContain(t, msg, "emitters[0].sprite: asset \"global/glow.kage\" is a shader")
		mustContain(t, msg, "emitters[0].shader: asset \"global/dot.png\" is a texture")

		// Nothing else is written.
		mustContain(t, mustFail(t, s, "write_asset_document", write("global/x.png", "png")), "cannot be written")
		mustContain(t, mustFail(t, s, "write_asset_document", write("../x.world.json", empty)), "outside")
		mustContain(t, mustFail(t, s, "write_asset_document", write("notes.txt", "x")), "cannot be written")
		for _, f := range []string{"global/x.png", "global/x.fx.json", "global/c.anim.json", "global/bad.sheet.json"} {
			if _, err := os.Stat(filepath.Join(dir, "assets", filepath.FromSlash(f))); err == nil {
				t.Errorf("%s was written", f)
			}
		}
	})
}

// doc2 is the "path" argument for key.
func doc2(key string) string { return `"path":"` + key + `"` }
