package editor

// anchored reports whether the object id is the root of a prefab stage: its
// first object. The root's Transform.Pos is the anchor an instance is placed
// at (a document or a Spawn call overwrites it), so moving it in the stage only
// moves the whole group and shifts where an absolute part spawns. Its
// rotation and scale are defaults an instance keeps and stay editable. A
// level has no anchored object.
func (s *Session) anchored(id string) bool {
	return s.cfg.Stage != nil && len(s.order) > 0 && s.order[0] == id
}
