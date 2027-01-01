package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/weakpixel/asset"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/hostlink"
	"github.com/weakpixel/engine/editor/shotproto"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/god"
)

// Transport sends one message to the host. It is called on the game
// goroutine. It is the transport type the tool shell uses too.
type Transport = hostlink.Transport

// Bridge is an editor.Session driven by a host. It is the game.Tool to set
// as game.Config.Tool: it embeds the session, sends "ready" on its first
// tick, and handles the messages queued by [Bridge.Receive] at the start of
// every tick, on the game goroutine.
type Bridge struct {
	*editor.Session
	t Transport

	mu    sync.Mutex
	inbox [][]byte

	// assetsChanged is called before the engine reloads the keys of an
	// assetsChanged message (OnAssetsChanged).
	assetsChanged func(keys []string)
	// postEffects handles the list of a postEffects message
	// (OnPostEffects).
	postEffects func(list []byte) error
	ready       bool
	// transitions is the last "transitions" sent, nil before the first.
	transitions *transitionsMsg
	// collisionCategories is the last "collisionCategories" sent, nil before the first.
	collisionCategories *collisionCategoriesMsg
	// early holds the errors reported before "ready", sent right after it,
	// since a host may ignore messages that come before it.
	early []error
	// ticks counts the ticks since the bridge started, for "status".
	ticks uint64

	// editBg is the background the host set for edit mode in the document
	// stage (settings "background"), nil for the game's own; gameBg is the
	// game's own, kept while editBg replaces it.
	editBg, gameBg color.Color
	playing        bool

	// scripts are the behavior scripts the host asked parameters for, by
	// asset key, loaded into scriptScope (script-params.go).
	scripts     map[string]*watchedScript
	scriptScope *asset.Scope

	// conn is the TCP connection of a bridge made by DialHost: once the host
	// closed it, the next tick quits the engine, since nobody is left to edit.
	conn *hostlink.Conn
	// extraCaps are the capabilities a build adds, see [Bridge.AddCapability].
	extraCaps []string
	// scriptErrors are the texts of the script errors sent since Play last
	// started (script-errors.go).
	scriptErrors map[string]bool
	// warned are the world warnings the last applied document sent.
	warned []string
}

// AddCapability makes "ready" list name besides [Capabilities], for a feature
// of one build (such as [CapGameScript]). Call it before the first tick; the
// list stays sorted and without duplicates.
func (b *Bridge) AddCapability(name string) { b.extraCaps = append(b.extraCaps, name) }

// capabilities returns the sorted list "ready" carries.
func (b *Bridge) capabilities() []string {
	caps := append(slices.Clone(Capabilities), b.extraCaps...)
	slices.Sort(caps)
	return slices.Compact(caps)
}

// New returns a bridge around a new session. cfg.Events is replaced: the
// bridge turns the session's events into messages.
func New(cfg editor.Config, t Transport) *Bridge {
	b := &Bridge{t: t}
	cfg.Events = b.event
	b.Session = editor.New(cfg)
	return b
}

// OnAssetsChanged sets fn, which runs on the game goroutine with the keys of
// each assetsChanged message before the engine reloads them: the page's
// file system forgets its listings of those keys there, so files the host
// created or deleted show up. Call it before the first tick.
func (b *Bridge) OnAssetsChanged(fn func(keys []string)) { b.assetsChanged = fn }

// OnPostEffects sets fn, which runs on the game goroutine with the list of each
// postEffects message, written like "post" of game.json, and makes "ready" list
// [CapPostLive]. The host gets the error of fn. Call it before the first tick.
func (b *Bridge) OnPostEffects(fn func(list []byte) error) {
	b.postEffects = fn
	b.AddCapability(CapPostLive)
}

// setPostEffects handles a postEffects message.
func (b *Bridge) setPostEffects(list []byte) {
	err := errors.New("this build does not read game.json")
	if b.postEffects != nil {
		err = b.postEffects(list)
	}
	if err != nil {
		b.sendError(fmt.Errorf("bridge: postEffects: %w", err))
	}
}

// Receive queues one message from the host. It is safe to call from any
// goroutine (a JavaScript callback, a reader of stdin); the message is
// handled at the start of the next tick, which comes within a frame:
// Receive wakes the session (editor.Session.Wake).
func (b *Bridge) Receive(msg []byte) {
	b.mu.Lock()
	b.inbox = append(b.inbox, slices.Clone(msg))
	b.mu.Unlock()
	// A slow-ticking (idle or hidden) game handles it within a frame.
	b.Wake()
}

// Tick implements game.Tool: it handles the queued messages, then lets the
// session run the tick.
func (b *Bridge) Tick(e *game.Engine) game.TickMode {
	if b.conn != nil && b.conn.Gone() {
		e.Quit()
	}
	b.ticks++
	if !b.ready {
		b.ready = true
		// The host owns the files: every capture goes to it.
		shotproto.Sink(e, func(a shotproto.Answer) { b.send(a) })
		b.installScripts()
		b.send(readyMsg{
			Type:         "ready",
			Version:      Version,
			Components:   slices.Collect(god.Components()),
			AssetKinds:   AssetKinds,
			FieldFiles:   FieldFiles,
			Features:     nonNil(slices.Collect(god.Features())),
			Presets:      nonNil(slices.Collect(god.Presets())),
			Capabilities: b.capabilities(),
		})
		b.sendTransitions()
		b.sendCollisionCategories()
		for _, err := range b.early {
			b.sendError(err)
		}
		b.early = nil
	}
	b.mu.Lock()
	msgs := b.inbox
	b.inbox = nil
	b.mu.Unlock()
	for _, m := range msgs {
		b.handle(m)
	}
	b.pollScripts()
	return b.Session.Tick(e)
}

// readOnly are the messages that change nothing the game draws, so they
// do not make a paced game draw its next frame (a host may poll them).
var readOnly = map[string]bool{"status": true, "inspect": true, "scriptParams": true, shotproto.Type: true}

// handle applies one host message.
func (b *Bridge) handle(raw []byte) {
	var m inbound
	if err := json.Unmarshal(raw, &m); err != nil {
		b.sendError(fmt.Errorf("bridge: bad message: %w", err))
		return
	}
	if !readOnly[m.Type] {
		// It may change the document or what the session draws over it.
		b.Invalidate()
	}
	switch m.Type {
	case "document":
		b.document([]byte(m.Text))
	case "open":
		b.open(m.Path, []byte(m.Text))
	case "assetsChanged":
		if b.assetsChanged != nil {
			b.assetsChanged(m.Paths)
		}
		b.Engine().Assets().Changed(m.Paths...)
	case "select":
		b.Select(m.IDs...)
		if m.Reveal {
			b.Reveal()
		}
	case "worldLayerHidden":
		if err := b.SetWorldLayerHidden(m.Layer, m.Hidden); err != nil {
			b.sendError(err)
			break
		}
		b.sendWorld()
	case "drop":
		b.drop(m)
	case "create":
		b.create(m)
	case "copy":
		b.copyObjects(m.IDs)
	case "paste":
		b.pasteObjects(m)
	case "duplicate":
		b.duplicateObjects(m.IDs)
	case "pasteRooms":
		b.pasteRooms(m)
	case "duplicateRooms":
		b.sendRoomsCopy("duplicate")(b.DuplicateRooms(m.Rooms...))
	case "assetField":
		b.assetField(m)
	case "play":
		b.Play()
	case "stop":
		b.Stop()
	case "step":
		b.Step()
	case "pause":
		b.Pause(m.Paused)
	case "inspect":
		b.inspect(m)
	case "status":
		b.status()
	case "scriptParams":
		b.scriptParams(m.Path)
	case "input":
		b.input(m)
	case "frame":
		b.Frame()
	case "settings":
		b.settings(m)
	case "postEffects":
		b.setPostEffects(m.Effects)
	case "tileSelection":
		b.tileSelection(m.Command)
	case "previewTransition":
		if err := b.PreviewTransition(m.Name, m.Target); err != nil {
			b.sendError(fmt.Errorf("bridge: previewTransition: %w", err))
		}
	case "visible":
		if m.Visible == nil {
			b.sendError(fmt.Errorf("bridge: visible: no visible field"))
			return
		}
		b.SetVisible(*m.Visible)
	case shotproto.Type:
		var r shotproto.Request
		if err := json.Unmarshal(raw, &r); err != nil {
			b.sendError(fmt.Errorf("bridge: bad screenshot request: %w", err))
			return
		}
		shotproto.Serve(b.Engine(), r, func(a shotproto.Answer) { b.send(a) })
	case "camera":
		b.SetCamera(gfx.Vec2{X: float32(m.X), Y: float32(m.Y)}, m.Zoom)
	default:
		b.sendError(fmt.Errorf("bridge: unknown message type %q", m.Type))
	}
}

// settings applies the parts a settings message has. The stage part only
// matters in a prefab stage.
func (b *Bridge) settings(m inbound) {
	if m.Snap != nil {
		b.setSnap(*m.Snap)
	}
	if m.Grid != nil {
		b.setGrid(m.Grid)
	}
	if m.Brush != nil {
		b.setBrush(*m.Brush)
	}
	if m.RoomTool != nil {
		b.setRoomTool(*m.RoomTool)
	}
	if m.RoomMultiSelect != nil {
		b.SetRoomMultiSelect(*m.RoomMultiSelect)
	}
	if m.RoomCamera != nil {
		b.SetRoomCameraDrag(*m.RoomCamera)
	}
	if m.Band != nil {
		if err := b.SetBand(*m.Band); err != nil {
			b.sendError(fmt.Errorf("bridge: settings: %w", err))
		}
	}
	if m.ShowGrid != nil {
		b.SetGridShown(*m.ShowGrid)
	}
	if m.Colliders != nil {
		b.SetColliders(*m.Colliders)
	}
	if m.Animate != nil {
		b.SetAnimate(*m.Animate)
	}
	if m.Scripts != nil {
		b.SetScripts(*m.Scripts)
	}
	if m.Post != nil {
		b.SetPostShown(*m.Post)
	}
	if m.LayerEffects != nil {
		b.SetLayerEffects(*m.LayerEffects)
	}
	if m.Background != nil && !b.InStage() {
		b.setEditBackground(*m.Background)
	}
	if m.Rate != nil {
		b.setRate(*m.Rate)
	}
	if m.GizmoScale != nil {
		b.setGizmoScale(*m.GizmoScale)
	}
	p := m.Stage
	if p == nil || !b.InStage() {
		return
	}
	if p.Background != "" {
		c, err := parseColor(p.Background)
		if err != nil {
			b.sendError(err)
			return
		}
		b.Engine().SetBackground(c)
	}
}

// setBrush sets the tile brush; a bad tool, flip, layer or tile answers an
// error and keeps the brush.
func (b *Bridge) setBrush(p brushSetting) {
	tool, err := editor.ParsePaintTool(p.Tool)
	if err != nil {
		b.sendError(fmt.Errorf("bridge: settings: brush: %w", err))
		return
	}
	stamp, err := p.stamp()
	if err != nil {
		b.sendError(fmt.Errorf("bridge: settings: brush: %w", err))
		return
	}
	if err := b.SetBrush(editor.Brush{Tool: tool, Layer: p.Layer, Stamp: stamp, Random: p.Random}); err != nil {
		b.sendError(fmt.Errorf("bridge: settings: brush: %w", err))
	}
}

// tileSelection runs a command on the selected tiles; a bad name, or a
// session without a paint tool, answers an error.
func (b *Bridge) tileSelection(name string) {
	cmd, err := editor.ParseTileCommand(name)
	if err == nil {
		err = b.TileSelection(cmd)
	}
	if err != nil {
		b.sendError(fmt.Errorf("bridge: tileSelection: %w", err))
	}
}

// stamp returns the message's stamp, or the one of its single tile.
func (p brushSetting) stamp() (editor.Stamp, error) {
	if p.Stamp != nil {
		return *p.Stamp, nil
	}
	t := worldfile.Tile{Set: p.Set, ID: p.Tile}
	for _, name := range p.Flip {
		switch name {
		case "horizontal":
			t.Flip |= worldfile.FlipHorizontal
		case "vertical":
			t.Flip |= worldfile.FlipVertical
		case "diagonal":
			t.Flip |= worldfile.FlipDiagonal
		default:
			return editor.Stamp{}, fmt.Errorf("unknown flip %q (want horizontal, vertical or diagonal)", name)
		}
	}
	return editor.TileStamp(t), nil
}

// setRoomTool sets the room tool of a world's overview; a bad name, or a
// session outside the overview, answers an error and keeps the tool.
func (b *Bridge) setRoomTool(name string) {
	tool, err := editor.ParseRoomTool(name)
	if err == nil {
		err = b.SetRoomTool(tool)
	}
	if err != nil {
		b.sendError(fmt.Errorf("bridge: settings: roomTool: %w", err))
	}
}

// setRate applies the parts of a settings "rate" over the session's
// rates; bad rates answer an error and change nothing.
func (b *Bridge) setRate(p rateSetting) {
	r := b.Rates()
	for _, f := range []struct {
		v   *int
		dst *int
	}{{p.Idle, &r.Idle}, {p.Active, &r.Active}, {p.Hidden, &r.Hidden}} {
		if f.v != nil {
			*f.dst = *f.v
		}
	}
	if err := b.SetRates(r); err != nil {
		b.sendError(fmt.Errorf("bridge: settings: %w", err))
	}
}

// setSnap sets the snap mode by name; an unknown one answers an error and
// keeps the mode.
func (b *Bridge) setSnap(name string) {
	mode, err := editor.ParseSnapMode(name)
	if err != nil {
		b.sendError(fmt.Errorf("bridge: settings: snap: %w", err))
		return
	}
	b.SetSnap(mode)
}

// setGrid sets the grid from a number (square cells at the origin) or a
// {"cellSize", "origin"} object; a cell side that is not greater than 0 or
// another value answers an error and keeps the grid.
func (b *Bridge) setGrid(raw json.RawMessage) {
	var g editor.Grid
	var step float32
	if err := json.Unmarshal(raw, &step); err == nil {
		g = editor.SquareGrid(step)
	} else {
		var o struct {
			CellSize *struct{ X, Y float32 } `json:"cellSize"`
			Origin   struct{ X, Y float32 }  `json:"origin"`
		}
		if err := json.Unmarshal(raw, &o); err != nil || o.CellSize == nil {
			b.sendError(fmt.Errorf("bridge: settings: grid %s is not a number or {cellSize, origin}", raw))
			return
		}
		g = editor.Grid{CellSize: gfx.Vec2{X: o.CellSize.X, Y: o.CellSize.Y}, Origin: gfx.Vec2{X: o.Origin.X, Y: o.Origin.Y}}
	}
	if !g.Valid() {
		b.sendError(fmt.Errorf("bridge: settings: grid %s is not greater than 0", raw))
		return
	}
	b.SetGrid(g)
}

// setGizmoScale sets the gizmo scale; one outside 1 to 3 answers an error
// and changes nothing.
func (b *Bridge) setGizmoScale(scale float32) {
	if scale < editor.MinGizmoScale || scale > editor.MaxGizmoScale {
		b.sendError(fmt.Errorf("bridge: settings: gizmoScale %v is not %d to %d", scale, editor.MinGizmoScale, editor.MaxGizmoScale))
		return
	}
	b.SetGizmoScale(scale)
}

// setEditBackground sets the document's background in edit mode: "#rrggbb",
// or "" for the game's own. Play shows the game's own.
func (b *Bridge) setEditBackground(s string) {
	if s == "" {
		if b.editBg != nil {
			b.editBg = nil
			b.Engine().SetBackground(b.gameBg)
		}
		return
	}
	c, err := parseColor(s)
	if err != nil {
		b.sendError(err)
		return
	}
	if b.editBg == nil {
		b.gameBg = b.Engine().Background()
	}
	b.editBg = c
	if !b.playing {
		b.Engine().SetBackground(c)
	}
}

// modeBackground gives the screen the background of the mode: the game's
// own in Play, the host's (when it set one) in edit mode.
func (b *Bridge) modeBackground(play bool) {
	b.playing = play
	if b.editBg == nil {
		return
	}
	if play {
		b.Engine().SetBackground(b.gameBg)
	} else {
		b.Engine().SetBackground(b.editBg)
	}
}

// parseColor reads "#rrggbb".
func parseColor(s string) (color.RGBA, error) {
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if len(s) != 7 || s[0] != '#' || err != nil {
		return color.RGBA{}, fmt.Errorf("bridge: settings: background %q is not #rrggbb", s)
	}
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}, nil
}

// document opens or applies a new version of the document and
// answers with "applied" (and "objects" when it was applied). A document
// that waits for its prefabs is answered by the session's Applied event.
func (b *Bridge) document(text []byte) {
	var err error
	if b.Document() == nil {
		err = b.Open(text)
	} else {
		err = b.Apply(text)
	}
	if err == nil && b.Pending() {
		return
	}
	b.applied(err)
}

// open switches the session to another file (editor.Session.OpenAt) and
// answers like document.
func (b *Bridge) open(path string, text []byte) {
	err := b.OpenAt(path, text)
	if err == nil && b.Pending() {
		return
	}
	b.applied(err)
}

// applied sends "applied" for err, and "objects" when it is nil.
func (b *Bridge) applied(err error) {
	if err != nil {
		b.send(appliedMsg{Type: "applied", Error: err.Error()})
		return
	}
	b.send(appliedMsg{Type: "applied"})
	b.sendObjects()
	b.sendWorld()
	b.sendWarnings()
}

// sendWarnings sends the world's warnings (editor.Session.Warnings) as
// "error" messages, each once while it lasts: a warning the last applied
// document also had is not sent again.
func (b *Bridge) sendWarnings() {
	var now []string
	for _, w := range b.Warnings() {
		now = append(now, w.Error())
	}
	for _, msg := range now {
		if !slices.Contains(b.warned, msg) {
			b.send(errorMsg{Type: "error", Message: msg})
		}
	}
	b.warned = now
}

// sendTransitions sends "transitions" the first time and when the game has
// registered others since.
func (b *Bridge) sendTransitions() {
	t := b.Transitions()
	msg := transitionsMsg{Type: "transitions", Names: nonNil(t.Names), Default: t.Default}
	if b.transitions != nil && b.transitions.Default == msg.Default && slices.Equal(b.transitions.Names, msg.Names) {
		return
	}
	b.transitions = &msg
	b.send(msg)
}

// sendCollisionCategories sends "collisionCategories" the first time and when the game
// has named others since.
func (b *Bridge) sendCollisionCategories() {
	msg := collisionCategoriesMsg{Type: "collisionCategories", Names: nonNil(collision.CategoryNames())}
	if b.collisionCategories != nil && slices.Equal(b.collisionCategories.Names, msg.Names) {
		return
	}
	b.collisionCategories = &msg
	b.send(msg)
}

// sendWorld sends "rooms" and "layers" when a world is open.
func (b *Bridge) sendWorld() {
	if !b.InWorld() {
		return
	}
	b.sendTransitions()
	b.sendCollisionCategories()
	rooms := b.Rooms()
	ri := make([]roomInfo, len(rooms))
	for i, r := range rooms {
		ri[i] = roomInfo{ID: r.ID, Name: r.Name, Position: vec{r.Position.X, r.Position.Y}, Size: vec{r.Size.X, r.Size.Y}}
	}
	b.send(roomsMsg{Type: "rooms", Room: b.OpenRoom(), Rooms: ri})
	b.sendLayers()
}

// sendLayers sends "layers", the open world's.
func (b *Bridge) sendLayers() {
	layers := b.WorldLayerList()
	li := make([]layerInfo, len(layers))
	for i, l := range layers {
		li[i] = layerInfo{ID: l.ID, Name: l.Name, Kind: l.Kind, Tilesets: nonNil(l.Tilesets), YSort: l.YSort, Screen: l.Screen, Effect: l.Effect, Visible: l.Visible, Hidden: l.Hidden, PerTile: l.PerTile}
	}
	b.send(layersMsg{Type: "layers", Layers: li})
}

// sendCreate asks the host to append obj to the document, in a world to
// the open room's objects. Without an open room (a world's overview) it
// answers an error instead.
func (b *Bridge) sendCreate(what string, obj json.RawMessage) {
	if b.InWorld() && b.OpenRoom() == "" {
		b.sendError(fmt.Errorf("%s: the world overview has no objects: open a room", what))
		return
	}
	if band := b.DefaultBand(); band != "" {
		var err error
		if obj, err = setField(obj, "layer", json.RawMessage(strconv.Quote(band))); err != nil {
			b.sendError(fmt.Errorf("%s: %w", what, err))
			return
		}
	}
	b.send(createMsg{Type: "create", Room: b.OpenRoom(), Object: obj})
}

// Open opens the document like editor.Session.Open and tells the host the
// object list, so a document the game opened itself shows in the outline.
func (b *Bridge) Open(text []byte) error {
	if err := b.Session.Open(text); err != nil {
		return err
	}
	b.sendObjects()
	b.sendWorld()
	return nil
}

func (b *Bridge) sendObjects() {
	outline := b.OutlineObjects()
	objs := make([]ObjectInfo, 0, len(outline))
	for _, o := range outline {
		objs = append(objs, ObjectInfo{ID: o.ID, Prefab: o.Prefab, Part: o.Part, Layer: o.Layer, Parent: o.Parent, Components: o.Components})
	}
	b.send(objectsMsg{Type: "objects", Objects: objs})
}

// event turns a session event into a message.
func (b *Bridge) event(ev editor.Event) {
	switch ev := ev.(type) {
	case editor.Edit:
		b.send(editMsg{Type: "edit", Room: b.OpenRoom(), ID: ev.ID, Part: ev.Part, Component: ev.Component, JSON: ev.JSON, Override: ev.Override})
	case editor.WorldLayersChanged:
		b.sendLayers()
	case editor.Applied:
		b.applied(ev.Err)
	case editor.Selection:
		ids := ev.IDs
		if ids == nil {
			ids = []string{}
		}
		b.send(selectionMsg{Type: "selection", IDs: ids})
	case editor.RoomMove:
		b.send(roomMoveMsg{Type: "roomMove", Room: ev.Room, X: ev.X, Y: ev.Y})
	case editor.RoomCamera:
		b.send(roomCameraMsg{Type: "roomCamera", Room: ev.Room, X: ev.At.X, Y: ev.At.Y})
	case editor.RoomsMove:
		msg := roomsMoveMsg{Type: "roomsMove", Moves: make([]roomPosition, len(ev.Moves))}
		for i, m := range ev.Moves {
			msg.Moves[i] = roomPosition{Room: m.Room, X: m.X, Y: m.Y}
		}
		b.send(msg)
	case editor.RoomOpen:
		b.send(roomOpenMsg{Type: "roomOpen", Room: ev.Room})
	case editor.RoomSelection:
		b.send(roomSelectionMsg{Type: "roomSelection", Room: ev.Room, Rooms: append([]string{}, ev.Rooms...)})
	case editor.RoomCreate:
		b.send(roomCreateMsg{Type: "roomCreate", Room: ev.Room, Position: vec{ev.Position.X, ev.Position.Y}, Size: vec{ev.Size.X, ev.Size.Y}})
	case editor.RoomResize:
		msg := roomResizeMsg{Type: "roomResize", Room: ev.Room, Position: vec{ev.Position.X, ev.Position.Y}, Size: vec{ev.Size.X, ev.Size.Y},
			Layers: make([]layerShift, len(ev.Layers)), Edits: make([]resizeEdit, len(ev.Edits))}
		for i, l := range ev.Layers {
			msg.Layers[i] = layerShift{Layer: l.Layer, CellOrigin: vecInt{l.CellOrigin.X, l.CellOrigin.Y}}
		}
		for i, e := range ev.Edits {
			msg.Edits[i] = resizeEdit{ID: e.ID, Component: e.Component, JSON: e.JSON, Override: e.Override}
		}
		b.send(msg)
	case editor.ContextMenu:
		b.send(contextMenuMsg{Type: "contextMenu", X: ev.X, Y: ev.Y})
	case editor.RoomToolChange:
		b.send(roomToolMsg{Type: "roomTool", Tool: ev.Tool.String()})
	case editor.BrushChange:
		st := ev.Brush.Stamp
		b.send(brushMsg{Type: "brush", Tool: ev.Brush.Tool.String(), Layer: ev.Brush.Layer, Random: ev.Brush.Random, Copied: ev.Copied,
			Stamp: editor.Stamp{Width: st.Width, Height: st.Height, Cells: append([]worldfile.Tile{}, st.Cells...)}})
	case editor.TileSelectionChange:
		b.send(tileSelectionMsg{Type: "tileSelection", Cells: ev.Cells})
	case editor.Tiles:
		cells := make([][2]any, len(ev.Cells))
		for i, c := range ev.Cells {
			cells[i] = [2]any{c.Index, c.Tile}
		}
		b.send(tilesMsg{Type: "tiles", Room: ev.Room, Layer: ev.Layer, Cells: cells})
	case editor.TileLayerResize:
		b.send(tileLayerResizeMsg{Type: "tileLayerResize", Room: ev.Room, Layer: ev.Layer,
			CellOrigin: vecInt{ev.CellOrigin.X, ev.CellOrigin.Y}, Width: ev.Width, Height: ev.Height, Tiles: ev.Tiles})
	case editor.Camera:
		b.send(cameraMsg{Type: "camera", X: ev.X, Y: ev.Y, Zoom: ev.Zoom})
	case editor.Mode:
		if ev.Play && !b.playing {
			clear(b.scriptErrors)
		}
		b.modeBackground(ev.Play)
		b.send(modeMsg{Type: "mode", Play: ev.Play, Paused: ev.Paused})
	}
}

// ReportError sends err to the editor host as an "error" message, which it
// shows to the developer. The host uses it for asset load and reload
// failures (a .kage that no longer compiles) and for GOD files the prefab
// stage cannot read, which would otherwise only reach the webview console.
// An error reported before the first tick is held and sent right after
// "ready". Call it on the game goroutine, or before the game runs.
func (b *Bridge) ReportError(err error) {
	if !b.ready {
		b.early = append(b.early, err)
		return
	}
	b.sendError(err)
}

func (b *Bridge) sendError(err error) { b.send(errorMsg{Type: "error", Message: err.Error()}) }

func (b *Bridge) send(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		panic("bridge: " + err.Error()) // every message type marshals
	}
	b.t.Send(data)
}

// nonNil returns s, or an empty slice for nil, so "ready" always carries
// a JSON array.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
