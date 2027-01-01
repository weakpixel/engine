package hostedit

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/worldedit"
)

// Apply applies one game → host world message to the world text and returns
// the new text. msg is the message's JSON as the game sent it. handled is
// false, with no text and no error, for a message this package does not
// write: another type, and an "edit", "create", "createAll" or "field" without a "room"
// (those edit a prefab). On an error the text is not changed and no text is
// returned; the host reports it and keeps its document.
//
// The messages handled are roomMove, roomsMove, roomsCopy, roomCreate, roomResize, roomCamera, tiles,
// tileLayerResize, and edit, create, createAll and field with a room. Each is one
// call of worldmap/worldedit, so it is one change and one undo step.
func Apply(text, msg []byte) (next []byte, handled bool, err error) {
	var head struct {
		Type string `json:"type"`
		Room string `json:"room"`
	}
	if err := json.Unmarshal(msg, &head); err != nil {
		return nil, false, fmt.Errorf("hostedit: %w", err)
	}
	switch head.Type {
	case "roomMove", "roomsMove", "roomsCopy", "roomCreate", "roomResize", "roomCamera", "tiles", "tileLayerResize":
	case "edit", "create", "createAll", "field":
		if head.Room == "" {
			return nil, false, nil
		}
	default:
		return nil, false, nil
	}
	next, err = apply(head.Type, text, msg)
	if err != nil {
		return nil, true, err
	}
	return next, true, nil
}

type vec = worldfile.Vec

func apply(typ string, text, msg []byte) ([]byte, error) {
	switch typ {
	case "roomMove":
		var m struct {
			Room string  `json:"room"`
			X    float64 `json:"x"`
			Y    float64 `json:"y"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: roomMove: %w", err)
		}
		return worldedit.MoveRoom(text, m.Room, vec{X: m.X, Y: m.Y})
	case "roomsMove":
		var m struct {
			Moves []struct {
				Room string  `json:"room"`
				X    float64 `json:"x"`
				Y    float64 `json:"y"`
			} `json:"moves"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: roomsMove: %w", err)
		}
		moves := make([]worldedit.RoomPosition, len(m.Moves))
		for i, r := range m.Moves {
			moves[i] = worldedit.RoomPosition{Room: r.Room, Position: vec{X: r.X, Y: r.Y}}
		}
		return worldedit.MoveRooms(text, moves)
	case "roomsCopy":
		var m struct {
			Copies []struct {
				Room     string `json:"room"`
				ID       string `json:"id"`
				Position vec    `json:"position"`
			} `json:"copies"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: roomsCopy: %w", err)
		}
		copies := make([]worldedit.RoomCopy, len(m.Copies))
		for i, c := range m.Copies {
			copies[i] = worldedit.RoomCopy{Room: c.Room, ID: c.ID, Position: c.Position}
		}
		return worldedit.DuplicateRooms(text, copies)
	case "roomCreate":
		var m struct {
			Room     string `json:"room"`
			Position vec    `json:"position"`
			Size     vec    `json:"size"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: roomCreate: %w", err)
		}
		return worldedit.CreateRoom(text, m.Room, m.Position, m.Size)
	case "roomResize":
		var m struct {
			Room     string            `json:"room"`
			Position vec               `json:"position"`
			Size     vec               `json:"size"`
			Layers   []layerShift      `json:"layers"`
			Edits    []worldObjectEdit `json:"edits"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: roomResize: %w", err)
		}
		layers := make([]worldedit.LayerShift, len(m.Layers))
		for i, l := range m.Layers {
			layers[i] = worldedit.LayerShift{Layer: l.Layer, CellOrigin: l.CellOrigin}
		}
		edits := make([]worldedit.ObjectEdit, len(m.Edits))
		for i, e := range m.Edits {
			edits[i] = e.edit()
		}
		return worldedit.ResizeRoom(text, m.Room, m.Position, m.Size, layers, edits)
	case "roomCamera":
		var m struct {
			Room string  `json:"room"`
			X    float64 `json:"x"`
			Y    float64 `json:"y"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: roomCamera: %w", err)
		}
		return worldedit.SetRoomCameraAnchor(text, m.Room, &vec{X: m.X, Y: m.Y})
	case "tiles":
		var m struct {
			Room  string               `json:"room"`
			Layer string               `json:"layer"`
			Cells [][2]json.RawMessage `json:"cells"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: tiles: %w", err)
		}
		cells := make([]worldedit.TileCell, len(m.Cells))
		for i, c := range m.Cells {
			if err := json.Unmarshal(c[0], &cells[i].Index); err != nil {
				return nil, fmt.Errorf("hostedit: tiles: cell %d: %w", i, err)
			}
			if err := json.Unmarshal(c[1], &cells[i].Tile); err != nil {
				return nil, fmt.Errorf("hostedit: tiles: cell %d: %w", i, err)
			}
		}
		return worldedit.SetTiles(text, m.Room, m.Layer, cells)
	case "tileLayerResize":
		var m struct {
			Room       string           `json:"room"`
			Layer      string           `json:"layer"`
			CellOrigin worldfile.Point  `json:"cellOrigin"`
			Width      int              `json:"width"`
			Height     int              `json:"height"`
			Tiles      []worldfile.Tile `json:"tiles"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: tileLayerResize: %w", err)
		}
		return worldedit.ResizeTileLayer(text, m.Room, m.Layer, m.CellOrigin, m.Width, m.Height, m.Tiles)
	case "edit":
		var m struct {
			Room string `json:"room"`
			worldObjectEdit
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: edit: %w", err)
		}
		return worldedit.SetObjectComponent(text, m.Room, m.edit())
	case "create":
		var m struct {
			Room   string          `json:"room"`
			Object json.RawMessage `json:"object"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: create: %w", err)
		}
		if len(m.Object) == 0 {
			return nil, errors.New("hostedit: create: no object")
		}
		return worldedit.AddObject(text, m.Room, m.Object)
	case "createAll":
		var m struct {
			Room    string            `json:"room"`
			Objects []json.RawMessage `json:"objects"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: createAll: %w", err)
		}
		if len(m.Objects) == 0 {
			return nil, errors.New("hostedit: createAll: no objects")
		}
		return worldedit.AddObjects(text, m.Room, m.Objects)
	case "field":
		var m struct {
			Room  string   `json:"room"`
			ID    string   `json:"id"`
			Field []string `json:"field"`
			Value string   `json:"value"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			return nil, fmt.Errorf("hostedit: field: %w", err)
		}
		return worldedit.SetObjectField(text, m.Room, m.ID, m.Field, m.Value)
	}
	return nil, fmt.Errorf("hostedit: unhandled message %q", typ)
}

// layerShift is a layer of a roomResize message.
type layerShift struct {
	Layer      string          `json:"layer"`
	CellOrigin worldfile.Point `json:"cellOrigin"`
}

// worldObjectEdit is the edit of an "edit" message and an entry of a
// roomResize's "edits", which have the same fields.
type worldObjectEdit struct {
	ID        string          `json:"id"`
	Part      string          `json:"part"`
	Component string          `json:"component"`
	JSON      json.RawMessage `json:"json"`
	Override  bool            `json:"override"`
}

func (e worldObjectEdit) edit() worldedit.ObjectEdit {
	return worldedit.ObjectEdit{ID: e.ID, Part: e.Part, Component: e.Component, JSON: e.JSON, Override: e.Override}
}
