package library

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// TestScanScriptImports checks that an import of a script library is a
// reference to the library's folder: it makes the importing package use the
// library's package, and the package rules and fences apply to it.
func TestScanScriptImports(t *testing.T) {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	golem := "package behavior\n\nimport (\n\t\"global/lib/combat\"\n\t\"temple/lib/rites\"\n)\n"
	fsys := fstest.MapFS{
		"global/lib/combat/combat.gs": f("package combat\n"),
		"temple/lib/rites/rites.gs":   f("package rites\n\nimport \"global/lib/combat\"\n"),
		"temple/altar.png":            f("png"),
		"forest/golem.gs":             f(golem),
		"caves/caves.world.json":      f(`{"script":"temple/lib/rites"}`),
	}
	cat, findings, err := Scan(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Errorf("findings: %v", findings)
	}
	if g, _ := cat.Package("forest"); !slices.Equal(g.Uses, []string{"global", "temple"}) {
		t.Errorf("forest uses %v, want global and temple", g.Uses)
	}
	if g, _ := cat.Package("temple"); !slices.Equal(g.Uses, []string{"global"}) {
		t.Errorf("temple uses %v, want global", g.Uses)
	}

	if g, _ := cat.Package("caves"); !slices.Equal(g.Uses, []string{"temple"}) {
		t.Errorf("caves uses %v, want temple, whose library its world names", g.Uses)
	}

	tests := []struct {
		name string
		fsys fstest.MapFS
		want []string
	}{
		{"no such library", fstest.MapFS{
			"global/x.png":    f("png"),
			"forest/golem.gs": f("package behavior\nimport \"forest/lib/nope\"\n"),
		}, []string{`forest/golem.gs: error: import "forest/lib/nope": no script library forest/lib/nope`}},
		{"a world's script", fstest.MapFS{
			"global/x.png":           f("png"),
			"caves/caves.world.json": f(`{"script":"caves/lib/nope"}`),
		}, []string{`caves/caves.world.json: error: script "caves/lib/nope": no script library caves/lib/nope`}},
		{"not a library folder", fstest.MapFS{
			"global/x.png":     f("png"),
			"global/util/u.gs": f("package util\n"),
			"forest/golem.gs":  f("package behavior\nimport \"global/util\"\n"),
		}, []string{`forest/golem.gs: error: import "global/util": no script library global/util`}},
		{"global imports a package", fstest.MapFS{
			"global/lib/a/a.gs": f("package a\nimport \"forest/lib/b\"\n"),
			"forest/lib/b/b.gs": f("package b\n"),
		}, []string{`global/lib/a/a.gs: error: reference "forest/lib/b": global/ uses package forest`}},
		{"fence", fstest.MapFS{
			"library.json":         f(`{"packages": {"forest": {"uses": ["trees"]}}}`),
			"global/x.png":         f("png"),
			"forest/golem.gs":      f("package behavior\nimport \"rocks/lib/stone\"\n"),
			"rocks/lib/stone/s.gs": f("package stone\n"),
			"trees/t.png":          f("png"),
		}, []string{`forest/golem.gs: error: reference "rocks/lib/stone": package forest uses package rocks, which its uses in library.json do not list`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, findings, err := Scan(tt.fsys)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range findings {
				got = append(got, f.String())
			}
			if len(got) != len(tt.want) {
				t.Fatalf("findings:\n%s\nwant %v", strings.Join(got, "\n"), tt.want)
			}
			for i := range tt.want {
				if !strings.HasPrefix(got[i], tt.want[i]) {
					t.Errorf("finding %d = %q, want prefix %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}
