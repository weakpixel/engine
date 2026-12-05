package god

import "testing"

func TestKeys(t *testing.T) {
	tests := []struct {
		group, name, key string
	}{
		{"", "Transform", "Transform"},
		{"mylib", "Health", "mylib.Health"},
	}
	for _, tc := range tests {
		t.Run(tc.key, func(t *testing.T) {
			if got := ComponentKey(tc.group, tc.name); got != tc.key {
				t.Errorf("ComponentKey = %q", got)
			}
			if got := (SchemaMeta{Group: tc.group, Class: tc.name}).Key(); got != tc.key {
				t.Errorf("SchemaMeta.Key = %q", got)
			}
			if g, n := SplitKey(tc.key); g != tc.group || n != tc.name {
				t.Errorf("SplitKey = %q, %q", g, n)
			}
		})
	}
}

func TestCheckKey(t *testing.T) {
	tests := []struct {
		group, name string
		ok          bool
	}{
		{"", "Transform", true},
		{"mylib", "Health", true},
		{"lib2", "Health_2", true},
		{"", "transform", false},
		{"", "", false},
		{"", "Héalth", false},
		{"MyLib", "Health", false},
		{"my_lib", "Health", false},
		{"my.lib", "Health", false},
		{"2lib", "Health", false},
	}
	for _, tc := range tests {
		t.Run(tc.group+"."+tc.name, func(t *testing.T) {
			if got := CheckKey(tc.group, tc.name) == ""; got != tc.ok {
				t.Errorf("CheckKey = %q, want ok %v", CheckKey(tc.group, tc.name), tc.ok)
			}
		})
	}
}

func TestRegisterComponentTwoGoTypes(t *testing.T) {
	RegisterComponent(testComponentSchema[testPos]("", "TwoTypes"))
	other := testComponentSchema[testTag]("", "TwoTypes")
	other.GoType = "example.com/lib.TwoTypes"
	mustPanic(t, `god: component "TwoTypes" is used by two Go types, example.com/t.TwoTypes and example.com/lib.TwoTypes; set a group`, func() { RegisterComponent(other) })
}
