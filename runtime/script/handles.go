package script

import (
	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/assetkind"
)

// This file is the game-facing API of script assets: Load helpers that
// return gfx.ScriptHandle (the handle components hold) and a store that
// takes it. It is the one place that converts between gfx.ScriptHandle and
// asset.Handle.

// AssetKindScript is the asset kind of a [Script] (a *.gs file): the name a
// component field carries in its +game:asset:kind=... marker, as
// [Behavior.Script] does.
const AssetKindScript = "runtime/script"

func init() {
	assetkind.Register(AssetKindScript, assetkind.Of(Load,
		func(srv *asset.Server, h gfx.ScriptHandle) asset.Key { return StoreOf(srv).Key(h) }))
}

// Load returns the handle for a script key ("enemies/bat.gs") and adds a
// hold for sc. It never blocks; the script compiles on an asset worker. It
// panics like [asset.Load], also when [Install] has not run for the
// Engine that owns sc's server.
func Load(sc *asset.Scope, key string) gfx.ScriptHandle {
	return gfx.ScriptHandle{Ref: asset.Load[Script](sc, key).Ref()}
}

// LoadSync is Load followed by loading until the script is compiled or
// failed, like [asset.LoadSync]. It blocks: use it for setup, tests and
// tools.
func LoadSync(sc *asset.Scope, key string) (gfx.ScriptHandle, error) {
	h, err := asset.LoadSync[Script](sc, key)
	return gfx.ScriptHandle{Ref: h.Ref()}, err
}

// Store resolves [gfx.ScriptHandle] values. Get one with [StoreOf]. It is a
// small value; copy it freely.
type Store struct{ s *asset.Store[Script] }

// StoreOf returns the script store of srv. It panics like [asset.StoreOf]
// if [Install] has not run for the Engine that owns srv.
func StoreOf(srv *asset.Server) Store { return Store{asset.StoreOf[Script](srv)} }

// Get returns the script, or the placeholder (a nil Program); see
// [asset.Store.Get] for the pointer validity rule. It does not allocate.
func (s Store) Get(h gfx.ScriptHandle) *Script { return s.s.Get(handleOf(h)) }

// Lookup is Get plus the load state; see [asset.Store.Lookup].
func (s Store) Lookup(h gfx.ScriptHandle) (*Script, asset.State) { return s.s.Lookup(handleOf(h)) }

// Ready reports whether h refers to a compiled script.
func (s Store) Ready(h gfx.ScriptHandle) bool { return s.s.Ready(handleOf(h)) }

// Err returns why the script failed to load or compile, or nil.
func (s Store) Err(h gfx.ScriptHandle) error { return s.s.Err(handleOf(h)) }

// Version returns the script's version, which a hot reload increments; see
// [asset.Store.Version].
func (s Store) Version(h gfx.ScriptHandle) uint32 { return s.s.Version(handleOf(h)) }

// Key returns the key h was loaded from, or the zero Key for a zero or stale
// handle.
func (s Store) Key(h gfx.ScriptHandle) asset.Key { return s.s.Key(handleOf(h)) }

// Generic returns the underlying generic store.
func (s Store) Generic() *asset.Store[Script] { return s.s }

func handleOf(h gfx.ScriptHandle) asset.Handle[Script] { return asset.HandleOf[Script](h.Ref) }
