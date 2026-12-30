package worldfile

import (
	"strings"
	"testing"
)

func TestScript(t *testing.T) {
	for _, tc := range []struct {
		script string
		ok     bool
	}{
		{"caves/lib/setup", true},
		{"lib/setup", true},
		{"", true},
		{"setup", false},
		{"caves/setup", false},
		{"caves/lib/", false},
		{"/lib/setup", false},
		{"caves/lib/setup/setup.gs", false},
		{"caves/lib/setup.gs", false},
		{"a/caves/lib/setup", false},
	} {
		t.Run(tc.script, func(t *testing.T) {
			f, err := Decode(bordersDoc(`,"script":"`+tc.script+`"`, ""))
			if tc.ok {
				if err != nil || f.Script != tc.script {
					t.Errorf("Script of %+v, error %v", f, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), `script: "`+tc.script+`" is not a script library`) {
				t.Errorf("error %v", err)
			}
		})
	}
}
