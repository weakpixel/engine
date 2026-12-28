package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/weakpixel/engine/tools/internal/mcp"
	"github.com/weakpixel/engine/support/worldedit"
	"github.com/weakpixel/engine/formats/worldfile"
)

// propArgs are the arguments of set_world_property.
type propArgs struct {
	Path   string `json:"path"`
	Expect string `json:"expect"`
	// Room or Layer is whose property it is; neither is the world's.
	Room  string `json:"runtime/room"`
	Layer string `json:"layer"`
	Name  string `json:"name"`
	// Value is the new value; null removes the property.
	Value json.RawMessage `json:"value"`
	// NewName renames the property.
	NewName string `json:"newName"`
}

func (t *tools) setWorldProperty(_ context.Context, a propArgs) (any, error) {
	if len(a.Value) == 0 && a.NewName == "" {
		return nil, errors.New(`"value" is required (null removes the property), or "newName" to rename it`)
	}
	at := worldedit.PropTarget{Room: a.Room, Layer: a.Layer}
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		var err error
		name := a.Name
		if a.NewName != "" {
			if data, err = worldedit.RenameProp(data, at, name, a.NewName); err != nil {
				return nil, err
			}
			name = a.NewName
		}
		if len(a.Value) == 0 {
			return data, nil
		}
		var value any
		if string(a.Value) != "null" {
			if value, err = worldfile.ParsePropValue(a.Value); err != nil {
				return nil, fmt.Errorf("value: %w", err)
			}
		}
		return worldedit.SetProp(data, at, name, value)
	})
}

// propTools are the tools for the custom properties of a world, its rooms and
// its layers.
func (t *tools) propTools() []*mcp.Tool {
	return []*mcp.Tool{
		tool("set_world_property", "Set a custom property of a world, room or layer",
			"Sets, renames or removes a custom property (props) of a world, or of one of its rooms (room) or layers (layer). "+
				"A game reads them with Room.Props, Room.LayerProps and in scripts room.Prop, room.WorldProp and room.LayerProp. "+
				"A room inherits the world's properties and overrides them by name; removing a room's shows the world's again. Writes the world's file.",
			mcp.Object(map[string]*mcp.Schema{
				"path":    mcp.String("asset key of the world (e.g. forest/forest.world.json)"),
				"runtime/room":    mcp.String("room id, for a property of that room"),
				"layer":   mcp.String("layer id, for a property of that layer (the same in every room)"),
				"name":    mcp.String("the property's name"),
				"value":   mcp.Any(`a string, number or bool; null removes the property. Colors are "#rrggbb[aa]" strings, files asset keys`),
				"newName": mcp.String("renames the property; it keeps its place, and its value unless value is given"),
				"expect":  mcp.String("sha from read_document; the edit is refused if the file changed since"),
			}, "path", "name"),
			editable, t.setWorldProperty),
	}
}
