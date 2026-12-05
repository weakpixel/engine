package god

import "strings"

// A key names a component type or an object class in GOD files, level and
// prefab files, the editor protocol and scripts. It is the bare name
// ("Transform") when the type has no group, and "group.Name" when it has
// one ("mylib.Health"). A group is a lower-case word like a Go package name
// ([IsGroup]) and a name starts upper case ([IsName]), so a key has at
// most one '.' and the part before it is always the group.

// ComponentKey returns the key of a component type: name without a group,
// "group.name" with one.
func ComponentKey(group, name string) string {
	if group == "" {
		return name
	}
	return group + "." + name
}

// SplitKey splits a component or object key into its group ("" for none)
// and name. It does not validate the parts; [CheckKey] does.
func SplitKey(key string) (group, name string) {
	if g, n, ok := strings.Cut(key, "."); ok {
		return g, n
	}
	return "", key
}

// IsGroup reports whether s is a valid group: a lower-case letter followed
// by lower-case letters and digits, like a Go package name by convention.
func IsGroup(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// IsName reports whether s is a valid component, resource or object name:
// an ASCII Go identifier that starts with an upper-case letter.
func IsName(s string) bool {
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

// CheckKey reports whether group and name may form a key: group is empty
// or valid ([IsGroup]) and name is valid ([IsName]). The returned text says
// what is wrong, "" when nothing is.
func CheckKey(group, name string) string {
	switch {
	case group != "" && !IsGroup(group):
		return "group " + quote(group) + " must be a lower-case word ([a-z][a-z0-9]*)"
	case !IsName(name):
		return "name " + quote(name) + " must be an identifier that starts upper case"
	}
	return ""
}

func quote(s string) string { return `"` + s + `"` }
