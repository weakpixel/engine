package gameconfig

import "reflect"

// Change says what differs between two configs, see [Compare].
type Change uint8

const (
	// ChangeNone means both say the same.
	ChangeNone Change = iota
	// ChangePost means only the post effects differ. A running level editor
	// can take them (the message "postEffects" of the editor protocol).
	ChangePost
	// ChangeOther means anything else differs, which takes a restart.
	ChangeOther
)

// Compare says what differs between two parsed files. Formatting, the order
// of the keys and where they stand do not count. It decides for "other" when
// in doubt: a key that is empty in one file and absent in the other is a
// difference, except for "post".
func Compare(old, new *Config) Change {
	a, b := *old, *new
	a.pos, b.pos = nil, nil
	a.Post, b.Post = nil, nil
	if !reflect.DeepEqual(a, b) {
		return ChangeOther
	}
	if len(old.Post)+len(new.Post) > 0 && !reflect.DeepEqual(old.Post, new.Post) {
		return ChangePost
	}
	return ChangeNone
}
