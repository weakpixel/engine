package mcpserver

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// checkWorld runs the offline checks on a native world document
// (*.world.json): worldfile.Validate (layers, tilesets, rooms, map layers,
// tiles), then each room's objects as a GOD document, as checkDocument does
// for a level. It returns every problem, each naming its JSON path.
func (t *tools) checkWorld(key string, data []byte) []string {
	if err := worldfile.Validate(data); err != nil {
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
func isWorldKey(key string) bool { return strings.HasSuffix(strings.ToLower(key), worldfile.Suffix) }

// worldRoom is one room in read_document's answer for a world.
type worldRoom struct {
	ID      string        `json:"id"`
	Name    string        `json:"name,omitempty"`
	Objects []worldObject `json:"objects"`
}

// worldObject is one object of a room: a level object plus its layer.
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

// readWorldFile reads the world document at key, as readDoc reads a level.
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
