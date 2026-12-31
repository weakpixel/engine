package worldmap

import (
	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/internal/worlddocs"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// World is a loaded world document ("forest.world.json"). It holds its
// tilesets and effect shaders as dependencies, so a scope that holds the
// World keeps them loaded for every room of the world. Rooms stay raw JSON
// in File; a room's map is the asset "<key>#<room>" (a tilemap.Map) and its
// objects are decoded with File.Room when the room loads.
//
// A World is read-only. Pointers into it follow the rule of
// asset.Store.Get: valid until the next asset.Server.Update.
type World struct {
	// File is the decoded document, checked except for its rooms' contents.
	// It is read-only: the engine shares it with every reader of the text.
	File *worldfile.File
	// Layers is the table of the world's layer ids.
	Layers LayerTable
	// Tilesets are the world's tilesets, parallel to File.Tilesets.
	Tilesets []tilemap.TilesetHandle
	// Effects are the shaders of the layers' effects, parallel to
	// File.Layers; zero for a layer without an effect or shader.
	Effects []gfx.ShaderHandle
	// RoomShaders are the shaders of the rooms' own effects by their key in
	// the document; a missing or empty one is absent. They load with the
	// world, so a room shows its effect from its first frame.
	RoomShaders map[string]gfx.ShaderHandle
}

// worldSpec is Decode's result.
type worldSpec struct {
	file     *worldfile.File
	tilesets []asset.DepRef[tilemap.Tileset]
	shaders  []asset.DepRef[render.Shader] // zero DepRef: none
	rooms    map[string]asset.DepRef[render.Shader]
}

type worldLoader struct{}

func (worldLoader) Decode(ctx *asset.DecodeContext, data []byte) (worldSpec, error) {
	f, err := worlddocs.Decode(data) // shared: World.File is only read
	if err != nil {
		return worldSpec{}, err
	}
	if err := worldfile.CheckCollision(data); err != nil {
		return worldSpec{}, err
	}
	spec := worldSpec{file: f, tilesets: make([]asset.DepRef[tilemap.Tileset], len(f.Tilesets)),
		shaders: make([]asset.DepRef[render.Shader], len(f.Layers)), rooms: map[string]asset.DepRef[render.Shader]{}}
	for i, ts := range f.Tilesets {
		spec.tilesets[i] = asset.OptionalDep[tilemap.Tileset](ctx, worldfile.DepPath(ctx.Key.Path, ts.Source))
	}
	for i, l := range f.Layers {
		if l.Effect != nil && l.Effect.Shader != "" {
			spec.shaders[i] = asset.OptionalDep[render.Shader](ctx, worldfile.DepPath(ctx.Key.Path, l.Effect.Shader))
		}
	}
	for _, r := range f.Rooms {
		for _, fx := range r.Effects {
			if fx.Shader == nil || *fx.Shader == "" {
				continue
			}
			if _, ok := spec.rooms[*fx.Shader]; !ok {
				spec.rooms[*fx.Shader] = asset.OptionalDep[render.Shader](ctx, worldfile.DepPath(ctx.Key.Path, *fx.Shader))
			}
		}
	}
	return spec, nil
}

func (worldLoader) Finish(ctx *asset.FinishContext, spec worldSpec) (World, error) {
	w := World{
		File: spec.file, Layers: TableOf(spec.file),
		Tilesets: make([]tilemap.TilesetHandle, len(spec.tilesets)),
		Effects:  make([]gfx.ShaderHandle, len(spec.shaders)),

		RoomShaders: make(map[string]gfx.ShaderHandle, len(spec.rooms)),
	}
	for i, d := range spec.tilesets {
		w.Tilesets[i] = tilemap.TilesetHandle{Ref: asset.Resolve(ctx, d).Ref()}
	}
	for i, d := range spec.shaders {
		if d != (asset.DepRef[render.Shader]{}) && asset.DepErr(ctx, d) == nil { // a missing effect shader draws the group plain
			w.Effects[i] = gfx.ShaderHandle{Ref: asset.Resolve(ctx, d).Ref()}
		}
	}
	for key, d := range spec.rooms {
		if asset.DepErr(ctx, d) == nil {
			w.RoomShaders[key] = gfx.ShaderHandle{Ref: asset.Resolve(ctx, d).Ref()}
		}
	}
	return w, nil
}

func (worldLoader) Unload(*World) {}

// RegisterLoaders registers [World] (*.world.json) on srv. Run
// tilemap.RegisterLoaders first; it panics like [asset.Register] if World is
// already registered.
func RegisterLoaders(srv *asset.Server) {
	tilemap.TilesetStoreOf(srv) // panics if the tilemap loaders are missing
	asset.Register[World, worldSpec](srv, worldLoader{}, World{})
}
