package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/worldedit"
)

// checkWorld runs the offline checks on a native world document
// (*.world.json): worldfile.Validate (layers, tilesets, rooms, map layers,
// tiles), then each room's objects as a GOD document, as checkDocument does
// for a prefab. It returns every problem, each naming its JSON path.
func (t *tools) checkWorld(key string, data []byte) []string {
	if err := errors.Join(worldfile.Validate(data), worldfile.CheckCollision(data)); err != nil {
		return strings.Split(err.Error(), "\n")
	}
	f, err := worldfile.Decode(data)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	for _, ref := range f.Rooms {
		r, err := f.Room(ref.ID)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		_, found := t.checkDocument(key, r.Document())
		for _, p := range found {
			problems = append(problems, fmt.Sprintf("rooms[%s]: %s", ref.ID, p))
		}
	}
	return problems
}

// isWorldKey reports whether key names a native world document.
func isWorldKey(key string) bool { return fileformat.KindOf(key) == fileformat.KindWorld }

// worldRoom is one room in read_document's answer for a world.
type worldRoom struct {
	ID      string        `json:"id"`
	Name    string        `json:"name,omitempty"`
	Objects []worldObject `json:"objects"`
}

// worldObject is one object of a room: a document's object plus its layer.
type worldObject struct {
	Index  int    `json:"index"`
	ID     string `json:"id,omitempty"`
	Layer  string `json:"layer,omitempty"`
	Prefab string `json:"prefab,omitempty"`
	// Components are the keys of the object's components, its prefab's
	// merged in.
	Components []string `json:"components"`
}

// readWorld is read_document for a world: the problems of the offline check,
// the world's layers, and each room's objects. Rooms that do not decode are
// left out; their problems say why.
func (t *tools) readWorld(key string, data []byte, includeText bool) map[string]any {
	problems := t.checkWorld(key, data)
	out := map[string]any{"path": key, "kind": "world", "sha": sha(data), "valid": len(problems) == 0, "problems": nonNil(problems)}
	rooms := []worldRoom{}
	if f, err := worldfile.Decode(data); err == nil {
		layers := make([]string, len(f.Layers))
		for i, l := range f.Layers {
			layers[i] = l.ID
		}
		out["name"], out["defaultRoom"], out["layers"] = f.Name, f.DefaultRoom, layers
		for _, ref := range f.Rooms {
			r, err := f.Room(ref.ID)
			if err != nil {
				continue
			}
			wr := worldRoom{ID: r.ID, Name: r.Name, Objects: []worldObject{}}
			doc, _ := parseDocument(r.Document())
			for i, o := range r.Objects {
				wo := worldObject{Index: i, ID: o.ID, Layer: o.Layer, Prefab: o.Prefab, Components: []string{}}
				if doc != nil && i < len(doc.Objects) {
					wo.Components = componentKeys(doc.Objects[i].Components)
					if o.Prefab != "" {
						if exp, err := t.expandObject(doc.Objects[i], nil); err == nil {
							wo.Components = componentKeys(exp.components)
						}
					}
				}
				wr.Objects = append(wr.Objects, wo)
			}
			rooms = append(rooms, wr)
		}
	}
	out["rooms"] = rooms
	if includeText {
		out["text"] = string(data)
	}
	return out
}

// worldSummary is list_documents' name, room and object count of a world.
func worldSummary(data []byte) (name string, rooms, objects int, err error) {
	f, err := worldfile.Decode(data)
	if err != nil {
		return "", 0, 0, err
	}
	for _, ref := range f.Rooms {
		r, err := f.Room(ref.ID)
		if err != nil {
			return f.Name, len(f.Rooms), objects, err
		}
		objects += len(r.Objects)
	}
	return f.Name, len(f.Rooms), objects, nil
}

// readWorldFile reads the world document at key, as readDoc reads a prefab.
func (t *tools) readWorldFile(key string) (clean string, data []byte, err error) {
	abs, clean, err := t.p.AssetPath(key)
	if err != nil {
		return "", nil, err
	}
	data, err = os.ReadFile(abs)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, fmt.Errorf("%s does not exist (list_documents lists the documents)", clean)
	}
	return clean, data, err
}

// editRoom is editDocument for the room room of the world document key: the
// edit runs on the room's JSON through worldedit.EditRoom (so the rest of the
// file keeps every byte), and the whole new world text is checked and
// written.
func (t *tools) editRoom(key, room, expect string, edit editFunc) (map[string]any, error) {
	if !isWorldKey(key) {
		return nil, fmt.Errorf("%s: a room (#%s) names a part of a *.world.json only", key, room)
	}
	clean, data, err := t.readWorldFile(key)
	if err != nil {
		return nil, err
	}
	if err := checkExpect(clean, expect, data); err != nil {
		return nil, err
	}
	doc, err := roomDocument(clean, room, data)
	if err != nil {
		return nil, err
	}
	before := t.checkWorld(clean, data)
	next, err := worldedit.EditRoom(data, room, func(roomText []byte) ([]byte, error) {
		return edit(roomText, doc, docInfo{key: clean, kind: "world"})
	})
	if err != nil {
		return nil, fmt.Errorf("%s: room %s: %w", clean, room, err)
	}
	return t.commit(clean, data, next, before)
}

// roomDocument is the document of the objects of the room room in data, the
// text of the world key.
func roomDocument(key, room string, data []byte) (*document, error) {
	if room == "" {
		return nil, fmt.Errorf(`%s is a world: give "room", the id of one of its rooms (read_document lists them)`, key)
	}
	f, err := worldfile.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s does not decode: %w", key, err)
	}
	if !slices.ContainsFunc(f.Rooms, func(r worldfile.RoomRef) bool { return r.ID == room }) {
		return nil, fmt.Errorf("%s has no room %q (read_document lists its rooms)", key, room)
	}
	r, err := f.Room(room)
	if err != nil {
		return nil, fmt.Errorf("%s: room %s does not decode: %w", key, room, err)
	}
	doc, err := parseDocument(r.Document())
	if err != nil {
		return nil, fmt.Errorf("%s: room %s: %w", key, room, err)
	}
	return doc, nil
}

type objectLayerArgs struct {
	objArgs
	Layer string `json:"layer"`
}

// setObjectLayer writes the "layer" of an object of a world room with
// worldedit.SetObjectLayer.
func (t *tools) setObjectLayer(_ context.Context, a objectLayerArgs) (any, error) {
	if a.Path, a.Room = a.split(); !isWorldKey(a.Path) {
		return nil, fmt.Errorf("%s is not a world: only the objects of world rooms have a layer", a.Path)
	}
	if a.Layer == "" {
		return nil, errors.New(`"layer" is required: a layer id of the world`)
	}
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		id := a.ID
		if id == "" && a.Index != nil {
			// An object is addressed by its id: resolve the index to it.
			_, r, err := worldfile.DecodeRoom(data, a.Room)
			if err != nil {
				return nil, err
			}
			if *a.Index < 0 || *a.Index >= len(r.Objects) || r.Objects[*a.Index].ID == "" {
				return nil, fmt.Errorf("room %s has no object with an id at index %d", a.Room, *a.Index)
			}
			id = r.Objects[*a.Index].ID
		}
		return worldedit.SetObjectLayer(data, a.Room, id, a.Layer)
	})
}

// editWorld runs a whole-world edit (a worldedit function) on the world
// document path: it checks expect, makes the edit on the text, and writes the
// result through the offline check, as editDocument does for an object.
func (t *tools) editWorld(path, expect string, edit func(data []byte) ([]byte, error)) (map[string]any, error) {
	t.docMu.Lock()
	defer t.docMu.Unlock()
	clean, data, err := t.readWorldFile(path)
	if err != nil {
		return nil, err
	}
	if !isWorldKey(clean) {
		return nil, fmt.Errorf("%s is not a world (*.world.json)", clean)
	}
	if err := checkExpect(clean, expect, data); err != nil {
		return nil, err
	}
	before := t.checkWorld(clean, data)
	next, err := edit(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", clean, err)
	}
	return t.commit(clean, data, next, before)
}
