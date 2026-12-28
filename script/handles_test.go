package script

import (
	"testing"

	"github.com/weakpixel/engine/runtime/assetkind"
	"github.com/weakpixel/engine/gfx"
)

func TestScriptHandles(t *testing.T) {
	te := newTestEngine(t, map[string]string{"a.gs": "package behavior\nvar X = 1", "bad.gs": "package behavior\nvar = 1"})
	sc := te.e.Assets().NewScope("test")
	h, err := LoadSync(sc, "a.gs")
	if err != nil {
		t.Fatal(err)
	}
	st := StoreOf(te.e.Assets())
	if !st.Ready(h) || st.Get(h).Program == nil || st.Key(h).Path != "a.gs" || st.Version(h) == 0 {
		t.Fatalf("store: ready %v, key %v, version %d", st.Ready(h), st.Key(h), st.Version(h))
	}
	if p, _ := st.Lookup(h); p != st.Get(h) || st.Generic() == nil || st.Err(h) != nil {
		t.Fatal("Lookup, Generic or Err disagree with Get")
	}
	if _, err := LoadSync(sc, "bad.gs"); err == nil {
		t.Fatal("a script that fails to compile loaded")
	}

	k, ok := assetkind.Lookup(AssetKindScript)
	if !ok {
		t.Fatal("asset kind script is not registered")
	}
	kh, ok := k.Load(sc, "a.gs").(gfx.ScriptHandle)
	if !ok || kh != h {
		t.Fatalf("kind Load = %v, want %v", kh, h)
	}
	if key, ok := k.Key(te.e.Assets(), h); !ok || key.Path != "a.gs" {
		t.Fatalf("kind Key = %v, %v", key, ok)
	}
	if h2 := Load(sc, "a.gs"); h2 != h {
		t.Fatal("Load returned another handle")
	}
}
