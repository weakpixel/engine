package goddoc

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func loadSample(t *testing.T) *document {
	t.Helper()
	doc, err := loadDocument("Sample", []string{filepath.Join("testdata", "sample.god.json")})
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestLoadDocument(t *testing.T) {
	doc := loadSample(t)
	var comps []string
	for _, c := range doc.Components {
		comps = append(comps, c.Key)
	}
	// Marker has no group and sorts first. Transform exists in two groups:
	// the keys tell them apart.
	want := []string{"Marker", "ext.Stamp", "ext.Transform", "game.Companion", "game.Health", "game.Score", "game.Transform", "game.Weapon"}
	if !slices.Equal(comps, want) {
		t.Errorf("components = %v, want %v", comps, want)
	}
	for _, c := range doc.Components {
		wantFeatures := []string(nil)
		if c.Key == "game.Weapon" {
			wantFeatures = []string{"game.Armed"}
		}
		if !slices.Equal(c.Features, wantFeatures) {
			t.Errorf("%s features = %v, want %v", c.Key, c.Features, wantFeatures)
		}
		if c.Internal != (c.Key == "game.Score") {
			t.Errorf("%s internal = %v", c.Key, c.Internal)
		}
	}
}

func TestFieldRows(t *testing.T) {
	doc := loadSample(t)
	var comp *component
	for _, c := range doc.Components {
		if c.Key == "game.Companion" {
			comp = c
		}
	}
	var got []string
	for _, r := range comp.Rows {
		got = append(got, strings.Join([]string{r.Name, r.Type, boolStr(r.Required), boolStr(r.Nullable)}, "/"))
	}
	want := []string{
		"Attachment/object/false/true",
		"Attachment.Name/string/true/false",
		"Name/string/true/false",
		"Owner/reference to another object/false/true",
		"Tags/array of string/false/true",
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func TestLoadDocumentErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	comp := func(schemaType string) string {
		return `{"group":"g","name":"C","goType":"x.C","schema":{"type":"` + schemaType + `"}}`
	}
	badJSON := write("bad.json", "{")
	oldVersion := write("old.json", `{"version":3,"components":[]}`)
	first := write("a.json", `{"version":0,"components":[`+comp("object")+`]}`)
	second := write("b.json", `{"version":0,"components":[`+comp("string")+`]}`)
	missing := filepath.Join(dir, "missing.json")

	_, err := loadDocument("t", []string{badJSON, oldVersion, first, second, missing})
	if err == nil {
		t.Fatal("want error")
	}
	for _, want := range []string{
		"bad.json", "unsupported version 3", "regenerate", "missing.json",
		second + ": component g.C differs from the one in " + first,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
}

func TestLoadDocumentDeterministic(t *testing.T) {
	a, b := loadSample(t), loadSample(t)
	var ta, tb []string
	for _, c := range a.Components {
		ta = append(ta, c.Key)
	}
	for _, c := range b.Components {
		tb = append(tb, c.Key)
	}
	if !slices.Equal(ta, tb) {
		t.Fatalf("%v != %v", ta, tb)
	}
}

func TestTypeString(t *testing.T) {
	doc := loadSample(t)
	for _, c := range doc.Components {
		if c.Key == "ext.Stamp" && c.Type != "time.Time" {
			t.Errorf("Stamp type = %q", c.Type)
		}
	}
}

// TestLoadDocumentMerge checks that identical definitions in several files
// collapse (docs ignored) and that the merged GOD lists each once.
func TestLoadDocumentMerge(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	comp := `{"group":"g","name":"C","goType":"x.C","schema":{"type":"object"}}`
	a := write("a.god.json", `{"version":0,"package":"x/a","components":[`+comp+`]}`)
	// An "objects" array of an old GOD file is ignored.
	b := write("b.god.json", `{"version":0,"package":"x/b","components":[{"group":"g","name":"C","doc":"Other docs.","goType":"x.C","schema":{"type":"object","description":"d"}}]}`)
	doc, err := loadDocument("t", []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	m := doc.merged()
	if len(m.Components) != 1 || m.Generator != generatorName || m.Version != 0 {
		t.Fatalf("merged = %+v", m)
	}
}

// TestLoadDocumentFeatures: features and presets merge by key like
// components (docs ignored), a different definition is an error, and the
// Markdown lists them.
func TestLoadDocumentFeatures(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	feat := func(doc, label string) string {
		return `{"name":"Glow","label":"` + label + `","doc":"` + doc + `","components":[{"component":"C","init":{"A": 1}}]}`
	}
	comp := `{"name":"C","goType":"x.C","schema":{"type":"object"}}`
	a := write("a.god.json", `{"version":0,"components":[`+comp+`],"features":[`+feat("One.", "Glow")+`],"presets":[{"name":"Lamp","label":"Lamp","features":["Glow"]}]}`)
	b := write("b.god.json", `{"version":0,"components":[`+comp+`],"features":[`+feat("Two.", "Glow")+`]}`)
	c := write("c.god.json", `{"version":0,"components":[`+comp+`],"features":[`+feat("", "Shine")+`]}`)

	doc, err := loadDocument("t", []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	m := doc.merged()
	if len(m.Features) != 1 || len(m.Presets) != 1 {
		t.Fatalf("merged features %v, presets %v", m.Features, m.Presets)
	}
	md := renderMarkdown(doc)
	for _, want := range []string{"## Features", "### Glow", "`{\"A\":1}`", "## Presets", "Label: Lamp; features: Glow."} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	if _, err := loadDocument("t", []string{a, c}); err == nil || !strings.Contains(err.Error(), "feature Glow differs") {
		t.Fatalf("error = %v, want a feature conflict", err)
	}
}

// TestResources checks that resources are merged like components, may share a
// key with one, and are in every format.
func TestResources(t *testing.T) {
	dir := t.TempDir()
	write := func(name, field string) string {
		path := filepath.Join(dir, name)
		data := `{"version":0,"generator":"wpix gen","components":[{"name":"Score","schema":{"type":"object"}}],
			"resources":[{"name":"Score","doc":"Points of the run.","schema":{"type":"object","properties":{"` + field + `":{"type":"integer"}}}}]}`
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a, b, other := write("a.god.json", "Total"), write("b.god.json", "Total"), write("c.god.json", "Best")
	doc, err := loadDocument("T", []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if m := doc.merged(); len(m.Components) != 1 || len(m.Resources) != 1 || m.Resources[0].Doc != "Points of the run." {
		t.Fatalf("merged %+v", m)
	}
	var html strings.Builder
	if err := renderHTML(&html, doc); err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{"html": html.String(), "md": renderMarkdown(doc), "split": renderMarkdownSplit(doc)[splitResources]} {
		if !strings.Contains(out, "Resources") || !strings.Contains(out, "Points of the run.") || !strings.Contains(out, "Total") {
			t.Errorf("%s lacks the resource:\n%s", name, out)
		}
	}
	checkLinks(t, map[string]string{"": renderMarkdown(doc)}, "")
	checkLinks(t, renderMarkdownSplit(doc), splitIndex)
	if _, err := loadDocument("T", []string{a, other}); err == nil || !strings.Contains(err.Error(), "resource Score differs from the one in") {
		t.Fatalf("error = %v", err)
	}
}
