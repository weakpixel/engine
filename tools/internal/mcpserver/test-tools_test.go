package mcpserver

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/weakpixel/engine/support/release"
)

// TestRunTestsTool reads the report of a runtime that is a shell script.
func TestRunTestsTool(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake runtime is a shell script")
	}
	tests := []struct{ name, output, want, err string }{
		{"failures", `{"event":"start","package":"tests","test":"TestA"}
{"event":"fail","package":"tests","test":"TestA","problems":[{"key":"tests/a_test.gs","line":4,"col":2,"message":"no"}],"log":"hi"}
{"event":"end","failed":1,"passed":2}`,
			`{"failed":1,"failures":[{"log":"hi","package":"tests","problems":[{"col":2,"key":"tests/a_test.gs","line":4,"message":"no"}],"test":"TestA"}],"passed":2,"skipped":0}`, ""},
		{"passed", `{"event":"end","passed":2}`, `{"failed":0,"failures":[],"passed":2,"skipped":0}`, ""},
		{"no tests", `{"event":"end","message":"no tests: write one"}`, "", "no tests: write one"},
		{"broke off", `{"event":"start","test":"TestA"}`, "", "broke off"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			rt := filepath.Join(t.TempDir(), "rt.sh")
			for path, text := range map[string]string{
				filepath.Join(dir, "game.gs"):         "package main\n\nfunc main() {}\n",
				filepath.Join(dir, ".weakpixel.json"): `{"assets": {"root": "assets"}}`,
				filepath.Join(dir, "assets", "a.txt"): "a",
				rt:                                    "#!/bin/sh\ncat <<'END'\n" + tt.output + "\nEND\nexit 1\n",
			} {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv(release.EnvRuntime, rt)
			s := newServer(t, dir)
			if tt.err != "" {
				if _, errText := callTool(t, s, "run_tests", `{}`); !strings.Contains(errText, tt.err) {
					t.Errorf("error = %q, want %q", errText, tt.err)
				}
				return
			}
			if got, _ := json.Marshal(mustCall(t, s, "run_tests", `{"run":"A"}`)); string(got) != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestRunTestsShots(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake runtime is a shell script")
	}
	t.Setenv("DISPLAY", ":99")
	dir, rt := t.TempDir(), filepath.Join(t.TempDir(), "rt.sh")
	// The arguments are --test --shots <folder> --json <dir>.
	script := `#!/bin/sh
list=""
for i in 1 2 3 4 5 6 7 8 9; do
  printf "png$i" > "$3/$i.png"
  list="$list,\"$3/$i.png\""
done
echo "{\"event\":\"pass\",\"package\":\"tests\",\"test\":\"TestA\",\"shots\":[${list#,}]}"
echo '{"event":"end","passed":1}'
`
	if err := errors.Join(
		os.WriteFile(filepath.Join(dir, "game.gs"), []byte("package main\n\nfunc main() {}\n"), 0o644),
		os.WriteFile(filepath.Join(dir, ".weakpixel.json"), []byte(`{"assets": {"root": "assets"}}`), 0o644),
		os.Mkdir(filepath.Join(dir, "assets"), 0o755),
		os.WriteFile(rt, []byte(script), 0o755),
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv(release.EnvRuntime, rt)
	res, err := callRaw(t, newServer(t, dir), "run_tests", `{"shots":true}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || len(res.Content) != 1+maxTestShots || res.Content[1].Type != "image" {
		t.Fatalf("result %+v", res)
	}
	if text := res.Content[0].Text; !strings.Contains(text, "9.png") || !strings.Contains(text, `"passed": 1`) {
		t.Errorf("answer %s", text)
	}
}
