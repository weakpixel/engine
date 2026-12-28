package feature_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/weakpixel/engine/runtime/god"
)

func TestTweenMotionFeature(t *testing.T) {
	catalog := god.RegisteredFeatures()

	// Turning it on adds a TweenMotion that already moves the object: the
	// component's defaults give a 2 second ping pong with an ease.
	ch, err := catalog.Toggle(map[string]json.RawMessage{"Transform": json.RawMessage(`{}`)}, "TweenMotion", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ch.Add["TweenMotion"]; !ok || len(ch.Add) != 1 || len(ch.Remove) != 0 {
		t.Fatalf("toggle on: add %v, remove %v, want only TweenMotion added", ch.Add, ch.Remove)
	}

	// With the component present the feature reads as on, and off removes it.
	comps := map[string]json.RawMessage{"Transform": json.RawMessage(`{}`), "TweenMotion": ch.Add["TweenMotion"]}
	on := false
	for _, s := range catalog.States(comps) {
		if s.Key == "TweenMotion" {
			on = s.On
		}
	}
	if !on {
		t.Error("TweenMotion reads as off with its component present")
	}
	ch, err = catalog.Toggle(comps, "TweenMotion", false)
	if err != nil || !slices.Equal(ch.Remove, []string{"TweenMotion"}) {
		t.Fatalf("toggle off: remove %v, err %v", ch.Remove, err)
	}
}

func TestMovingPlatformPreset(t *testing.T) {
	for p := range god.Presets() {
		if p.Key() != "MovingPlatform" {
			continue
		}
		for _, want := range []string{"Sprite", "DrivenByTweens", "TweenMotion"} {
			if !slices.Contains(p.Features, want) {
				t.Errorf("Moving platform features = %v, missing %s", p.Features, want)
			}
		}
		return
	}
	t.Fatal("no Moving platform preset")
}
