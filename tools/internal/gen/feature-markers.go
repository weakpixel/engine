package gen

import (
	"encoding/json"
	"fmt"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/internal/marker"
)

// featureArgs are the arguments of +game:feature on a struct type.
type featureArgs struct {
	Group    string `marker:"group,optional"`
	Name     string `marker:"name,optional"`
	Label    string `marker:"label"`
	Category string `marker:"category,optional"`
	OneOf    string `marker:"oneOf,optional"`
}

// presetArgs are the arguments of +game:preset on a struct type.
type presetArgs struct {
	Group    string `marker:"group,optional"`
	Name     string `marker:"name,optional"`
	Label    string `marker:"label"`
	Category string `marker:"category,optional"`
	Base     string `marker:"base"`
}

// Feature is a +game:feature or +game:preset struct: what an editor turns
// on as one (a feature) or starts a new object from (a preset).
type Feature struct {
	Name    string // Go type name
	Group   string // identity: the marker's group, else the package's
	KeyName string // identity: the marker's name, else the Go type name
	Key     string // KeyName or Group.KeyName
	Pkg     string // import path
	Pos     token.Pos
	Doc     string
	Preset  bool

	Label, Category string
	OneOf           string // features only
	Base            string // presets only

	// Requires are the keys of the embedded features: what a feature needs,
	// or what a preset turns on. A preset's list is flattened: it holds
	// what its features require too, each key once.
	Requires   []string
	Components []FeatureComp
}

// FeatureComp is one component of a feature or preset and the JSON object
// its +game:init lines build, nil without any.
type FeatureComp struct {
	Info *ComponentInfo
	Init json.RawMessage
	Pos  token.Pos
}

// GoType is the feature's Go struct, "importpath.Type".
func (f *Feature) GoType() string { return f.Pkg + "." + f.Name }

// parseFeature reads a +game:feature or +game:preset declaration d.
func (p *parser) parseFeature(d *typeDecl, markers marker.Set) {
	mvFeature, isFeature := markers[markFeature]
	mvPreset, isPreset := markers[markPreset]
	ts := d.spec
	label := p.target.Name + "." + ts.Name.Name
	switch {
	case isFeature && isPreset:
		p.errorf(ts.Name.Pos(), "%s: a type cannot be both +%s and +%s", label, markFeature, markPreset)
		return
	case hasMarker(markers, markObject) || hasMarker(markers, markComponent):
		p.errorf(ts.Name.Pos(), "%s: +%s and +%s cannot be combined with +%s or +%s", label, markFeature, markPreset, markObject, markComponent)
		return
	case d.structType() == nil || ts.Assign.IsValid() || ts.TypeParams != nil:
		p.errorf(ts.Name.Pos(), "%s: +%s and +%s must be applied to a non-generic struct type", label, markFeature, markPreset)
		return
	}
	f := &Feature{Name: ts.Name.Name, Pkg: p.target.PkgPath, Pos: ts.Name.Pos(), Doc: d.docText(), Preset: isPreset}
	var group, name string
	if isFeature {
		args := mvFeature.Value.(featureArgs)
		group, name, f.Label, f.Category, f.OneOf = args.Group, args.Name, args.Label, args.Category, args.OneOf
		p.checkKey(mvFeature.Pos, label, markFeature, "name", group, orName(name, f.Name))
	} else {
		args := mvPreset.Value.(presetArgs)
		group, name, f.Label, f.Category, f.Base = args.Group, args.Name, args.Label, args.Category, args.Base
		p.checkKey(mvPreset.Pos, label, markPreset, "name", group, orName(name, f.Name))
		if g, n := god.SplitKey(f.Base); god.CheckKey(g, n) != "" {
			p.errorf(mvPreset.Pos, "%s: +%s base %q: %s", label, markPreset, f.Base, god.CheckKey(g, n))
		}
	}
	if group == "" {
		group = p.packageGroup(p.target)
	}
	f.Group, f.KeyName = group, orName(name, ts.Name.Name)
	f.Key = god.ComponentKey(group, f.KeyName)
	if strings.TrimSpace(f.Label) == "" {
		p.errorf(ts.Name.Pos(), "%s: label must not be empty", label)
	}
	named := namedType(d)
	if named == nil {
		p.errorf(ts.Name.Pos(), "%s: type does not resolve", label)
		return
	}
	p.featureFields(f, d, named.Underlying().(*types.Struct), label)
	if isFeature && len(f.Components) == 0 {
		p.errorf(ts.Name.Pos(), "%s: a feature needs at least one +game:component field", label)
	}
	if isPreset && len(f.Components) == 0 && len(f.Requires) == 0 {
		p.errorf(ts.Name.Pos(), "%s: a preset needs at least one embedded feature or +game:component field", label)
	}
	if isPreset {
		p.out.Presets = append(p.out.Presets, f)
	} else {
		p.out.Features = append(p.out.Features, f)
	}
}

func hasMarker(set marker.Set, name string) bool {
	_, ok := set[name]
	return ok
}

func orName(name, typeName string) string {
	if name != "" {
		return name
	}
	return typeName
}

// featureFields reads the fields of a feature or preset struct: embedded
// features and +game:component fields with their +game:init lines.
func (p *parser) featureFields(f *Feature, d *typeDecl, st *types.Struct, label string) {
	index := 0
	seen := map[string]bool{}
	for _, field := range d.structType().Fields.List {
		markers, diags := registry.Collect(field.Doc, marker.DescribesField)
		p.diags = append(p.diags, diags...)
		for range max(len(field.Names), 1) {
			if index >= st.NumFields() {
				return
			}
			v := st.Field(index)
			index++
			fl := label + "." + v.Name()
			_, isComp := markers[markComponent]
			_, isEmbed := markers[markEmbed]
			inits := markers.Lines(markInit)
			if mv, ok := markers[markOptional]; ok {
				p.errorf(mv.Pos, "%s: +%s is not valid in a feature or preset", fl, markOptional)
			}
			if mv, ok := markers[markDefault]; ok {
				p.errorf(mv.Pos, "%s: +%s belongs on a component field; use +%s here", fl, markDefault, markInit)
			}
			switch {
			case isComp && isEmbed:
				p.errorf(v.Pos(), "%s: +game:component and +game:embed are mutually exclusive", fl)
			case isEmbed || len(field.Names) == 0 && p.isFeatureType(v.Type()):
				// An embedded feature counts with or without +game:embed.
				if len(inits) > 0 {
					p.errorf(inits[0].Pos, "%s: +%s is only valid on a +game:component field", fl, markInit)
				}
				p.featureEmbed(f, v, fl, len(field.Names) == 0, namedType(d))
			case isComp:
				p.featureComponent(f, v, fl, inits, seen)
			case len(inits) > 0:
				p.errorf(inits[0].Pos, "%s: +%s is only valid on a +game:component field", fl, markInit)
			}
		}
	}
}

// isFeatureType reports whether t (or *t) is a +game:feature struct.
func (p *parser) isFeatureType(t types.Type) bool {
	named, _, ok := embedTarget(t)
	if !ok {
		return false
	}
	decl := p.l.decls[named.Obj().Pos()]
	if decl == nil {
		return false
	}
	markers, _ := decl.typeMarkers()
	return hasMarker(markers, markFeature)
}

// featureEmbed records an embedded feature: a requirement of a feature, a
// feature a preset turns on.
func (p *parser) featureEmbed(f *Feature, v *types.Var, label string, anonymous bool, self *types.Named) {
	named, _, ok := embedTarget(v.Type())
	if !ok || !anonymous {
		p.errorf(v.Pos(), "%s: +game:embed in a feature or preset must embed a +%s struct", label, markFeature)
		return
	}
	decl := p.l.decls[named.Obj().Pos()]
	if decl == nil || decl.structType() == nil {
		p.errorf(v.Pos(), "%s: embedded type %s must be a struct declared with +%s", label, named.Obj().Name(), markFeature)
		return
	}
	markers, diags := decl.typeMarkers()
	p.diags = append(p.diags, diags...)
	if _, isFeature := markers[markFeature]; !isFeature {
		p.errorf(v.Pos(), "%s: embedded type %s is not marked +%s", label, named.Obj().Name(), markFeature)
		return
	}
	if !named.Obj().Exported() && named.Obj().Pkg() != p.target.Types {
		p.errorf(v.Pos(), "%s: feature %s.%s is unexported", label, named.Obj().Pkg().Name(), named.Obj().Name())
		return
	}
	keys, cycle := p.featureClosure(named, []*types.TypeName{self.Obj()})
	if cycle != "" {
		p.errorf(v.Pos(), "%s: feature cycle %s", label, cycle)
		return
	}
	if !f.Preset {
		// A feature requires the embedded feature only; that one's own
		// requirements are its business.
		keys = keys[:1]
	}
	for _, k := range keys {
		if !slices.Contains(f.Requires, k) {
			f.Requires = append(f.Requires, k)
		}
	}
}

// featureClosure returns the key of feature named followed by the keys of
// everything it requires, depth first, and a cycle as "A -> B -> A" when
// there is one.
func (p *parser) featureClosure(named *types.Named, stack []*types.TypeName) ([]string, string) {
	obj := named.Obj()
	if slices.Contains(stack, obj) {
		names := make([]string, 0, len(stack)+1)
		for _, tn := range stack {
			names = append(names, tn.Name())
		}
		return nil, strings.Join(append(names, obj.Name()), " -> ")
	}
	decl := p.l.decls[obj.Pos()]
	if decl == nil || decl.structType() == nil {
		return nil, ""
	}
	markers, _ := decl.typeMarkers()
	mv, ok := markers[markFeature]
	if !ok {
		return nil, ""
	}
	args := mv.Value.(featureArgs)
	group := args.Group
	if group == "" {
		group = p.packageGroup(decl.pkg)
	}
	keys := []string{god.ComponentKey(group, orName(args.Name, obj.Name()))}
	stack = append(slices.Clone(stack), obj)
	st, _ := named.Underlying().(*types.Struct)
	if st == nil {
		return keys, ""
	}
	for i := range st.NumFields() {
		fv := st.Field(i)
		if !fv.Anonymous() {
			continue
		}
		inner, _, ok := embedTarget(fv.Type())
		if !ok {
			continue
		}
		sub, cycle := p.featureClosure(inner, stack)
		if cycle != "" {
			return nil, cycle
		}
		for _, k := range sub {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	return keys, ""
}

// featureComponent records a +game:component field of a feature or preset
// with the JSON its +game:init lines build.
func (p *parser) featureComponent(f *Feature, v *types.Var, label string, inits []marker.Marker, seen map[string]bool) {
	fi := fieldInfo{label: label, v: v}
	named, _, ok := p.componentType(fi)
	if !ok {
		return
	}
	info := p.componentInfo(named)
	if seen[info.Key()] {
		p.errorf(v.Pos(), "%s: component %s is listed twice", label, info.Key())
		return
	}
	seen[info.Key()] = true
	comp := FeatureComp{Info: info, Pos: v.Pos()}
	if len(inits) > 0 {
		comp.Init = p.initValue(v, named, info.Schema, label, inits)
	}
	f.Components = append(f.Components, comp)
}

// initValue builds the JSON object of the +game:init lines on field v of a
// feature or preset, evaluating each value as a Go constant in the scope of
// the field and checking it against the component's schema.
func (p *parser) initValue(v *types.Var, comp *types.Named, schema *god.TypeSchema, label string, lines []marker.Marker) json.RawMessage {
	s := &schemaBuilder{l: p.l, pkg: v.Pkg(), pos: v.Pos()}
	settings, issues := marker.PathSettings(lines)
	for _, is := range issues {
		switch is.Kind {
		case marker.PathDuplicate:
			p.errorf(is.Pos, "%s: +%s sets %s more than once", label, markInit, describePath(is.Path))
		case marker.PathMixedForms:
			p.errorf(is.Pos, "%s: +%s mixes the field form (=value) with the path form (:path=value)", label, markInit)
		}
	}
	root := map[string]any{}
	for _, d := range settings {
		fail := func(format string, args ...any) {
			p.errorf(d.Pos, "%s: +%s%s: %s", label, markInit, pathSuffix(d.Path), fmt.Sprintf(format, args...))
		}
		if d.Path == "" {
			fail("set fields by path (+%s:Field=value)", markInit)
			continue
		}
		t, sch := types.Type(comp), schema
		node := root
		segs := strings.Split(d.Path, ".")
		for i, seg := range segs {
			st, ok := t.Underlying().(*types.Struct)
			if !ok {
				fail("cannot select %s in %s", seg, kindName(t))
				node = nil
				break
			}
			fv, name, hidden := findJSONField(st, seg)
			child := sch.Properties[name]
			switch {
			case fv == nil:
				fail("%s has no field %s", types.TypeString(t, func(p *types.Package) string { return p.Name() }), seg)
			case hidden || child == nil:
				fail("field %s is not part of the schema", seg)
			case notDescribed(child) != "":
				fail("not allowed on %s", notDescribed(child))
			}
			if fv == nil || hidden || child == nil || notDescribed(child) != "" {
				node = nil
				break
			}
			t, sch = unwrapPointer(fv.Type()), child
			if i == len(segs)-1 {
				ds := defaultSetting{pos: d.Pos, path: d.Path, value: d.Value}
				raw, ok := s.initScalar(ds, label, t, sch)
				if ok {
					node[name] = raw
				}
				break
			}
			next, _ := node[name].(map[string]any)
			if next == nil {
				next = map[string]any{}
				node[name] = next
			}
			node = next
		}
	}
	p.diags = append(p.diags, s.diags...)
	if len(root) == 0 {
		return nil
	}
	out, err := json.Marshal(root)
	if err != nil {
		panic(err) // maps of RawMessage always marshal
	}
	return out
}

// initScalar evaluates one +game:init value like a +game:default leaf, with
// +game:init in its diagnostics.
func (s *schemaBuilder) initScalar(d defaultSetting, label string, t types.Type, sch *god.TypeSchema) (json.RawMessage, bool) {
	d.mark = markInit
	return s.defaultValue(d, label, t, sch, d.value)
}

// validateFeatureKeys reports two features (or two presets) of the package
// with one key.
func (p *parser) validateFeatureKeys(list []*Feature, what string) {
	byKey := map[string]*Feature{}
	for _, f := range list {
		if prev, ok := byKey[f.Key]; ok {
			p.errorf(f.Pos, "%s.%s: %s key %s is already used by %s", p.target.Name, f.Name, what, f.Key, prev.Name)
			continue
		}
		byKey[f.Key] = f
	}
}

// godFeature is f as god registers it and the GOD file lists it; withDoc
// keeps the documentation (the file), else it is left out (the program).
func godFeature(f *Feature, withDoc bool) god.Feature {
	out := god.Feature{Group: f.Group, Name: f.KeyName, Label: f.Label, Category: f.Category, OneOf: f.OneOf, Requires: f.Requires, Components: godFeatureComps(f)}
	if withDoc {
		out.Doc, out.GoType = f.Doc, f.GoType()
	}
	return out
}

// godPreset is f, a preset, as god registers it; see godFeature.
func godPreset(f *Feature, withDoc bool) god.Preset {
	out := god.Preset{Group: f.Group, Name: f.KeyName, Label: f.Label, Category: f.Category, Base: f.Base, Features: f.Requires, Components: godFeatureComps(f)}
	if out.Features == nil {
		out.Features = []string{}
	}
	if withDoc {
		out.Doc, out.GoType = f.Doc, f.GoType()
	}
	return out
}

func godFeatureComps(f *Feature) []god.FeatureComponent {
	out := make([]god.FeatureComponent, 0, len(f.Components))
	for _, c := range f.Components {
		out = append(out, god.FeatureComponent{Component: c.Info.Key(), Init: c.Init})
	}
	return out
}
