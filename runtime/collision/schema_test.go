package collision

import (
	"testing"

	"github.com/weakpixel/engine/runtime/god"
)

func TestColliderShapeSchemaIsOpenEnum(t *testing.T) {
	c, ok := god.LookupComponent("", "Collider")
	if !ok {
		t.Fatal("Collider schema is not registered")
	}
	shape := c.Schema.Properties["Shape"]
	if shape == nil || !shape.XEnumOpen {
		t.Fatalf("Shape schema = %+v, want an open enum", shape)
	}
	if len(shape.XEnum) != 3 || shape.XEnum[0].Name != "ShapeRect" || shape.XEnum[1].Name != "ShapeCircle" || shape.XEnum[2].Name != "ShapeAnimBody" {
		t.Fatalf("Shape enum = %+v, want the three built-in shapes", shape.XEnum)
	}
	if err := c.Schema.Validate([]byte(`{"Shape":200}`)); err != nil {
		t.Fatalf("custom shape rejected: %v", err)
	}
}
