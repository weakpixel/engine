package goscript

import (
	"fmt"
	"strings"
	"testing"
)

func TestHostConsts(t *testing.T) {
	src := `const dir = "sfx/"
const hit = dir + "hit.wav"

func f(x) {
	host.Echo("jump.wav", x, 2)
	host.Echo(hit)
	host.Echo(x)
	g := host.Echo
	g("unseen")
	print("not a host function")
	if true {
		host := 1
		_ = host
	}
}
`
	prog, err := Compile("t.gs", script("t.gs", src), testEnv)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range prog.HostConsts() {
		got = append(got, fmt.Sprintf("%s %d %q %d:%d", c.Func, c.Arg, c.Value, c.Pos.Line, c.Pos.Column))
	}
	want := []string{`host.Echo 0 "jump.wav" 5:12`, `host.Echo 0 "sfx/hit.wav" 6:12`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("HostConsts:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
