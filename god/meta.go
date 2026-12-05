package god

// SchemaMeta identifies a game object for external systems.
type SchemaMeta struct {
	// Group is the group to which the object belongs, "" for none.
	Group string `json:"group,omitempty"`

	// Class is the class within the group.
	Class string `json:"class"`
}

// Key returns the registry key: Class, or "Group.Class" (see [ComponentKey]).
func (m SchemaMeta) Key() string { return ComponentKey(m.Group, m.Class) }
