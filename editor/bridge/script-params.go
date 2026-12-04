package bridge

import (
	"fmt"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/script"
)

// scriptParamsMsg is the game's "scriptParams": the parameter schema of a
// behavior script (script.ParamSchema), for the inspector's
// script:Behavior.Params. Error is set when the script failed to load or
// compile, or some parameters could not be
// described; Schema then holds those that could, or is nil.
type scriptParamsMsg struct {
	Type   string          `json:"type"`
	Path   string          `json:"path"`
	Schema *god.TypeSchema `json:"schema,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// watchedScript is a script the host asked parameters for: the bridge
// answers once it compiled, and again after every reload.
type watchedScript struct {
	h    gfx.ScriptHandle
	sent uint32 // the version last answered; 0: none
	// failed is set once a failure was answered, so it is sent once.
	failed bool
}

// installScripts gives a game that did not install scripts by its first
// tick (a prefab stage runs no game setup) a runtime, built from the
// components the game registered: documents with a script:Behavior then
// load (their script asset kind needs it) and the host can read the
// scripts' parameters. A game that installs scripts must do it in its
// setup, before the first tick.
func (b *Bridge) installScripts() {
	if script.Of(b.Engine().World()) == nil {
		script.Install(b.Engine(), script.Config{OnError: b.ReportError})
	}
}

// scriptParams starts watching the script at path (an asset key) and
// answers when it is compiled.
func (b *Bridge) scriptParams(path string) {
	if path == "" {
		b.sendError(fmt.Errorf("bridge: scriptParams: no path"))
		return
	}
	if w, ok := b.scripts[path]; ok {
		// Asked again: answer again with what is loaded.
		w.sent, w.failed = 0, false
		return
	}
	if b.scriptScope == nil {
		b.scriptScope = b.Engine().Assets().NewScope("editor/scripts")
	}
	if b.scripts == nil {
		b.scripts = map[string]*watchedScript{}
	}
	b.scripts[path] = &watchedScript{h: script.Load(b.scriptScope, path)}
}

// pollScripts answers for the watched scripts that compiled, reloaded or
// failed since the last answer. It runs every tick and allocates only
// when it answers.
func (b *Bridge) pollScripts() {
	if len(b.scripts) == 0 {
		return
	}
	rt := script.Of(b.Engine().World())
	store := script.StoreOf(b.Engine().Assets())
	for path, w := range b.scripts {
		s, state := store.Lookup(w.h)
		switch {
		case state == asset.Ready && store.Version(w.h) != w.sent:
			w.sent, w.failed = store.Version(w.h), false
			b.sendScriptParams(rt, path, s)
		case state == asset.Failed && !w.failed:
			w.failed = true
			b.send(scriptParamsMsg{Type: "scriptParams", Path: path, Error: store.Err(w.h).Error()})
		}
	}
}

func (b *Bridge) sendScriptParams(rt *script.Runtime, path string, s *script.Script) {
	msg := scriptParamsMsg{Type: "scriptParams", Path: path}
	params, err := rt.ParamsOf(s.Program)
	if params != nil {
		msg.Schema = script.ParamSchema(params)
	}
	if err != nil {
		msg.Error = err.Error()
	}
	b.send(msg)
}
