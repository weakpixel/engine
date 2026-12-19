package worldmap

import "github.com/weakpixel/asset"

// WorldHandle refers to a [World]. It is 8 bytes, comparable and
// pointer-free; the zero value means "none".
type WorldHandle struct{ asset.Ref }

// LoadWorld returns the handle for a world key ("forest.world.json") and
// adds a hold for sc. It never blocks and panics like [asset.Load].
func LoadWorld(sc *asset.Scope, key string) WorldHandle {
	return WorldHandle{Ref: asset.Load[World](sc, key).Ref()}
}

// LoadWorldSync is LoadWorld followed by loading until the world (and its
// tilesets and effect shaders) is ready or failed, like [asset.LoadSync]. It
// blocks: use it for boot screens, tests and tools.
func LoadWorldSync(sc *asset.Scope, key string) (WorldHandle, error) {
	h, err := asset.LoadSync[World](sc, key)
	return WorldHandle{Ref: h.Ref()}, err
}

// HoldWorld adds sc as an owner of h, like [asset.Hold].
func HoldWorld(sc *asset.Scope, h WorldHandle) {
	asset.Hold(sc, asset.HandleOf[World](h.Ref))
}

// WorldStore resolves [WorldHandle] values. Get one with [WorldStoreOf]. It
// is a small value; copy it freely.
type WorldStore struct{ s *asset.Store[World] }

// WorldStoreOf returns the world store of srv. It panics like
// [asset.StoreOf] if [RegisterLoaders] has not run on srv.
func WorldStoreOf(srv *asset.Server) WorldStore {
	return WorldStore{asset.StoreOf[World](srv)}
}

// Get returns the world, or the placeholder (an empty World); see
// [asset.Store.Get] for the pointer validity rule. It does not allocate.
func (s WorldStore) Get(h WorldHandle) *World { return s.s.Get(asset.HandleOf[World](h.Ref)) }

// Lookup is Get plus the load state; see [asset.Store.Lookup].
func (s WorldStore) Lookup(h WorldHandle) (*World, asset.State) {
	return s.s.Lookup(asset.HandleOf[World](h.Ref))
}

// Version is 0 until the world is loaded, 1 after the first load, and goes
// up by one with every reload that replaced it (new text); see
// [asset.Store.Version].
func (s WorldStore) Version(h WorldHandle) uint32 { return s.s.Version(asset.HandleOf[World](h.Ref)) }

// Ready reports whether h refers to a loaded world.
func (s WorldStore) Ready(h WorldHandle) bool { return s.s.Ready(asset.HandleOf[World](h.Ref)) }

// Err returns why the world failed to load, or nil.
func (s WorldStore) Err(h WorldHandle) error { return s.s.Err(asset.HandleOf[World](h.Ref)) }

// Key returns the key h was loaded from, or the zero Key for a zero or stale
// handle.
func (s WorldStore) Key(h WorldHandle) asset.Key { return s.s.Key(asset.HandleOf[World](h.Ref)) }
