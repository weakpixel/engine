package hostlink

// Version is the protocol version, sent in "ready" by the level editor's
// bridge and by the tool shell. A host refuses a game with a version it does
// not know. The extension's PROTOCOL_VERSION must equal it. Version 2: a
// world's layers have kinds and rooms fill them (brush layers, tiles and
// room resizes name world layers). Version 3: a level is a room of a world:
// the stage "level", "mapLayers" and "mapLayerHidden" are gone.
const Version = 3

// Transport sends one message to the host. It is called on the game
// goroutine.
type Transport interface {
	Send(msg []byte)
}

// Environment variables a native host sets for the game it starts. They are
// read on every platform except the browser, where the page's script is the
// host. They do not overlap the WPIX_SCREENSHOT_* variables of the
// engine.
const (
	// EnvStage is the stage to run, "world" or "prefab" (see [Stage]).
	EnvStage = "WPIX_STAGE"
	// EnvPath is the asset key of the first file (see [Path]).
	EnvPath = "WPIX_PATH"
	// EnvHeadless is "1" to run without a window (see [Headless]).
	EnvHeadless = "WPIX_HEADLESS"
)
