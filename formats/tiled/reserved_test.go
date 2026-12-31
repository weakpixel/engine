package tiled

import (
	"strings"
	"testing"
)

func TestCollisionCategory(t *testing.T) {
	const head = `{"type":"tileset","name":"t","image":"t.png","imagewidth":16,"imageheight":16,"tilewidth":16,"tileheight":16,"columns":1,"tilecount":1,"tiles":[{"id":0,"properties":[`
	for _, tt := range []struct{ name, file, text, want, err string }{
		{"none", "t.tsj", head + `{"name":"speed","type":"float","value":1}]}]}`, "", ""},
		{"json", "t.tsj", head + `{"name":"collisionCategory","type":"string","value":"hazard"}]}]}`, "hazard", ""},
		{"xml", "t.tsx", `<tileset name="t" tilewidth="16" tileheight="16" tilecount="1" columns="1"><image source="t.png" width="16" height="16"/><tile id="0"><properties><property name="collisionCategory" value="hazard"/></properties></tile></tileset>`, "hazard", ""},
		{"empty", "t.tsj", head + `{"name":"collisionCategory","type":"string","value":" "}]}]}`, "", "want a name"},
		{"wrong type", "t.tsj", head + `{"name":"collisionCategory","type":"int","value":3}]}]}`, "", "want type string, not int"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ts, err := DecodeTileset([]byte(tt.text))
			if err != nil {
				t.Fatal(err)
			}
			tile, _ := ts.Tile(0)
			got, err := tile.Props.CollisionCategory()
			if got != tt.want || (tt.err == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("CollisionCategory = %q, %v; want %q, %q", got, err, tt.want, tt.err)
			}
		})
	}
	if !IsReservedTileProperty(CollisionCategoryProp) || IsReservedTileProperty("speed") {
		t.Error("IsReservedTileProperty")
	}
}
