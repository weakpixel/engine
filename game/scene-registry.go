package game

// AddScene makes s known by its name, so code that only has a name (a script,
// a level object) can push it: see [Engine.Scene]. Adding does not push s;
// a scene may be added before or after it was first pushed.
//
// Panics with "game: nil scene" for a nil s, "game: AddScene: scene has no
// name" for an empty name and "game: scene <name> added twice" when another
// scene of that name was added.
func (e *Engine) AddScene(s *Scene) {
	if s == nil {
		panicf("nil scene")
	}
	if s.name == "" {
		panicf("AddScene: scene has no name")
	}
	if e.named == nil {
		e.named = make(map[string]*Scene)
	}
	if _, dup := e.named[s.name]; dup {
		panicf("scene " + s.name + " added twice")
	}
	e.named[s.name] = s
}

// Scene returns the scene added with [Engine.AddScene] under name, or nil.
// The root is not in the registry unless it was added.
func (e *Engine) Scene(name string) *Scene { return e.named[name] }
