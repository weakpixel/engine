package host

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
	"testing"
)

// TestStageLayer: a prefab with a layer opens in the stage, which does not
// know the game's layers, and the host shows the layer's effect and a picture.
func TestStageLayer(t *testing.T) {
	const doc = `{"layer": "menus", "objects": [
		{"id": "a", "components": {"Transform": {}, "Label": {"Text": "a", "Layer": 1}}},
		{"id": "b", "runtime/prefab": "global/part.prefab.json", "components": {"Parent": {"Entity": "a"}}}]}`
	e, _, rec := openPrefabFiles(t, PrefabGame(), "", doc, map[string]string{
		"global/part.prefab.json": `{"layer": "other", "objects": [{"components": {"Transform": {}, "Label": {"Text": "b"}}}]}`,
	})
	send := func(layer string) string {
		rec.msgs = nil
		rec.br.Receive([]byte(`{"type": "settings", "stage": {"layer": ` + layer + `}}`))
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		if m := firstOfType(rec.msgs, "error"); m != nil {
			return m["message"].(string)
		}
		return ""
	}
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	backdrop := base64.StdEncoding.EncodeToString(pic.Bytes())
	tests := []struct {
		layer, wantErr   string
		groups, canvases int
	}{
		{`{"effect": {"params": [3]}, "backdrop": "` + backdrop + `"}`, "", 1, 1},
		{`{"effect": {"params": [4]}, "backdrop": "same"}`, "", 1, 1},
		{`{"effect": {"blend": "x"}}`, "unknown blend", 1, 1},
		{`{"backdrop": "AAAA"}`, "backdrop: ", 1, 1},
		{`{}`, "", 0, 0},
	}
	for _, tt := range tests {
		if got := send(tt.layer); !strings.Contains(got, tt.wantErr) || (got == "") != (tt.wantErr == "") {
			t.Errorf("%s: error %q, want %q", tt.layer, got, tt.wantErr)
		}
		if g, c := e.Groups().Len(), e.Canvases().Len(); g != tt.groups || c != tt.canvases {
			t.Errorf("%s: %d groups and %d canvases, want %d and %d", tt.layer, g, c, tt.groups, tt.canvases)
		}
	}
}
