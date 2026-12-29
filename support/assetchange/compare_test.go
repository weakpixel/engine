package assetchange

import "testing"

const prefabText = `{"name":"crate","objects":[{"id":"root","components":{"Transform":{"Pos":{"X":1}}}}]}`
const animText = `{"version":1,"sheet":"hero.aseprite.json","defaultClip":"idle","body":[{"x":0,"y":0,"w":8,"h":8}],"clips":{"idle":{"loop":true,"fps":8}}}`
const effectText = `{"emitters":[{"name":"spark","sprite":"spark.png","rate":4,"burst":2,"duration":1,"loop":true,"max":16,"shape":"point","life":[1,1]}]}`

func TestCompareText(t *testing.T) {
	tests := []struct {
		name string
		key  string
		old  string
		next string
		want Kind
	}{
		{"prefab content", "crate.prefab.json", prefabText, `{"name":"crate","objects":[{"id":"root","components":{"Transform":{"Pos":{"X":2}}}}]}`, Content},
		{"plain prefab content", "crate.json", prefabText, `{"name":"crate","objects":[{"id":"root","components":{"Transform":{"Pos":{"X":2}}}}]}`, Content},
		{"prefab reference and topology", "crate.prefab.json", prefabText, `{"name":"crate","objects":[{"id":"root","prefab":"base.prefab.json","components":{}}]}`, References | Topology | Content},
		{"animation sheet", "hero.anim.json", animText, `{"version":1,"sheet":"other.aseprite.json","defaultClip":"idle","body":[{"x":0,"y":0,"w":8,"h":8}],"clips":{"idle":{"loop":true,"fps":8}}}`, References},
		{"animation timing", "hero.anim.json", animText, `{"version":1,"sheet":"hero.aseprite.json","defaultClip":"idle","body":[{"x":0,"y":0,"w":8,"h":8}],"clips":{"idle":{"loop":true,"fps":12}}}`, Playback},
		{"effect cycle", "spark.fx.json", effectText, `{"emitters":[{"name":"spark","sprite":"spark.png","rate":4,"burst":3,"duration":1,"loop":true,"max":16,"shape":"point","life":[1,1]}]}`, Restart},
		{"effect simulation", "spark.fx.json", effectText, `{"emitters":[{"name":"spark","sprite":"spark.png","rate":8,"burst":2,"duration":1,"loop":true,"max":16,"shape":"point","life":[1,1]}]}`, Simulation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CompareText(tt.key, []byte(tt.old), []byte(tt.next))
			if err != nil {
				t.Fatal(err)
			}
			if got.Kind != tt.want {
				t.Fatalf("kind = %d, want %d; %+v", got.Kind, tt.want, got)
			}
		})
	}
}

func TestCompareTextFormattingOnly(t *testing.T) {
	got, err := CompareText("hero.anim.json", []byte(animText), []byte(`{
  "version": 1,
  "sheet": "hero.aseprite.json",
  "defaultClip": "idle",
  "body": [{"x":0,"y":0,"w":8,"h":8}],
  "clips": {"idle": {"loop": true, "fps": 8}}
}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Changed() {
		t.Fatalf("formatting changed semantics: %+v", got)
	}
}

func TestCompareTextRejectsInvalid(t *testing.T) {
	if _, err := CompareText("hero.anim.json", []byte(animText), []byte(`{`)); err == nil {
		t.Fatal("accepted invalid animation")
	}
	if _, err := CompareText("hero.txt", []byte("{}"), []byte("{}")); err == nil {
		t.Fatal("accepted unsupported asset")
	}
}
