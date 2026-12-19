package editor

// DefaultGrid is the grid step in world units a session has until
// [Session.SetGrid] sets another.
const DefaultGrid = 16

// SetGrid sets the grid step in world units: the multiple [SnapGrid] rounds
// to and the distance between the grid's lines. It works in a level and in a
// prefab [Stage]. It panics when step is not positive; a host checks its
// input first (the bridge answers an error instead).
func (s *Session) SetGrid(step float32) {
	if !(step > 0) {
		panic("editor: grid step must be positive")
	}
	s.grid = step
}

// Grid returns the grid step in world units, [DefaultGrid] until set.
func (s *Session) Grid() float32 {
	if s.grid == 0 {
		return DefaultGrid
	}
	return s.grid
}

// SetGridShown shows or hides the grid's lines. It does not change what
// [SnapGrid] does. Until it is called the grid shows in a prefab [Stage]
// and not in a level.
func (s *Session) SetGridShown(shown bool) {
	s.gridShownSet, s.gridShown = true, shown
}

// gridDrawn reports whether DrawFinal draws the grid now: when it is shown,
// except that a level's grid belongs to edit mode and a prefab stage keeps
// its grid in Play.
func (s *Session) gridDrawn() bool {
	return s.GridShown() && (s.cfg.Stage != nil || !s.play)
}

// GridShown reports whether the grid's lines are drawn: a level draws them
// in edit mode only, a prefab stage also in Play.
func (s *Session) GridShown() bool {
	if s.gridShownSet {
		return s.gridShown
	}
	return s.cfg.Stage != nil
}
