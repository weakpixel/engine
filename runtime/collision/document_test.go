package collision_test

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/god"
)

func colliderSchema(t *testing.T) god.ComponentSchema {
	t.Helper()
	for c := range god.Components() {
		if c.Key() == "Collider" {
			return c
		}
	}
	t.Fatal("Collider is not registered")
	return god.ComponentSchema{}
}

// TestColliderFields: files name what a collider is and reacts to. The
// fields and numbers of older games are errors, not a collider that never
// reacts.
func TestColliderFields(t *testing.T) {
	c := colliderSchema(t)
	for _, tt := range []struct{ name, in, want string }{
		{"names", `{"Category":["doc-gem"],"ReactsTo":["doc-hero"]}`, ""},
		{"number", `{"Category":4}`, "$.Category: expected array, got"},
		{"list of numbers", `{"ReactsTo":[1]}`, "$.ReactsTo[0]: expected string"},
		{"old layer", `{"Layer":4}`, `unknown property "Layer"`},
		{"old mask", `{"Mask":2}`, `unknown property "Mask"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := c.Schema.Validate([]byte(tt.in))
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("Validate = %v, want %q", err, tt.want)
			}
		})
	}
	v, err := c.Decode([]byte(`{"Category":["doc-gem"],"ReactsTo":["doc-hero","doc-gem"]}`))
	if err != nil {
		t.Fatal(err)
	}
	gem, _ := collision.CategoryNamed("doc-gem")
	hero, _ := collision.CategoryNamed("doc-hero")
	if col := v.(collision.Collider); col.Category != gem || col.ReactsTo != gem|hero || gem == hero {
		t.Errorf("decoded %+v", col)
	}
}
