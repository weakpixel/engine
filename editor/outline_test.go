package editor

import (
	"fmt"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

func TestOutlineObjects(t *testing.T) {
	sprite := []string{"Sprite", "Transform"}
	attached := []string{"Parent", "Sprite", "Transform"}
	tests := []struct {
		name  string
		setup func(t *testing.T) *fixture
		want  []OutlineObject
	}{
		{
			name: "plain objects and a Parent",
			setup: func(t *testing.T) *fixture {
				f := newFixture(t, Config{})
				f.open(doc(visual("a", 0, 0, 0), kid("b", 10, "a", 0)))
				return f
			},
			want: []OutlineObject{
				{ID: "a", Components: sprite},
				{ID: "b", Parent: "a", Components: attached},
			},
		},
		{
			name: "prefab instances and their parts",
			setup: func(t *testing.T) *fixture {
				f := knightFixture(t)
				f.open(doc(knightLevel, `{"id":"k2","runtime/prefab":"knight.prefab.json","children":{"sword":null}}`))
				if err := f.waitApplied(); err != nil {
					t.Fatal(err)
				}
				return f
			},
			want: []OutlineObject{
				{ID: "k1", Prefab: "knight.prefab.json", Components: sprite},
				{ID: "k1/sword", Prefab: "knight.prefab.json", Part: "sword", Parent: "k1", Components: attached},
				{ID: "k2", Prefab: "knight.prefab.json", Components: sprite},
			},
		},
		{
			name: "world room: the record's layer",
			setup: func(t *testing.T) *fixture {
				return worldFixture(t, "w.world.json#start", worldText(startAt, "[0]",
					worldObject("hero", "actors", 10, 0, 2), worldObject("rock", "back", 0, 8, 0), relChild("cape", "hero", 1)))
			},
			want: []OutlineObject{
				{ID: "hero", Layer: "actors", Components: sprite},
				{ID: "rock", Layer: "back", Components: sprite},
				{ID: "cape", Parent: "hero", Components: attached},
			},
		},
		{
			name: "world room: a part has its root's layer",
			setup: func(t *testing.T) *fixture {
				knight := doc(visual("knight", 0, 0, 1), kid("sword", 50, "knight", 2))
				root := `{"id":"k1","layer":"actors","runtime/prefab":"knight.prefab.json","components":{}}`
				f := worldFixtureFiles(t, "w.world.json#start", worldText(startAt, "[0]", root),
					map[string]string{"knight.prefab.json": knight})
				if err := f.waitApplied(); err != nil {
					t.Fatal(err)
				}
				return f
			},
			want: []OutlineObject{
				{ID: "k1", Prefab: "knight.prefab.json", Layer: "actors", Components: sprite},
				{ID: "k1/sword", Prefab: "knight.prefab.json", Part: "sword", Layer: "actors", Parent: "k1", Components: attached},
			},
		},
		{
			name: "a parent that is not a document object",
			setup: func(t *testing.T) *fixture {
				f := newFixture(t, Config{})
				f.open(doc(visual("a", 0, 0, 0), kid("b", 10, "a", 0)))
				w := f.e.World()
				ecs.GetComp[hierarchy.Parent](w, f.entity("b")).Entity = w.NewEntity(gfx.Transform{})
				return f
			},
			want: []OutlineObject{
				{ID: "a", Components: sprite},
				{ID: "b", Components: attached},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.setup(t)
			got := f.s.OutlineObjects()
			if fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("OutlineObjects\n got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestOutlineObjectsNone(t *testing.T) {
	f := newFixture(t, Config{})
	if got := f.s.OutlineObjects(); got != nil {
		t.Errorf("OutlineObjects without a document = %+v, want nil", got)
	}
}
