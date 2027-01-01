package gen

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/script/decl"
	"github.com/weakpixel/engine/support/project"
)

// scriptsPackage is the "package" of the GOD file of script libraries, and
// its file name in the specs folder (scripts.god.json).
const scriptsPackage = "scripts"

// RunScripts writes <specs>/scripts.god.json with the components and resources that the
// script libraries under the project's asset root declare
// (<package>/lib/<name>/*.gs and lib/<name>/*.gs), or removes the file when
// they declare none. dir is the directory the project settings are found
// from. Every problem of every file is reported.
func RunScripts(dir string) error {
	settings, _, err := project.Load(dir)
	if err != nil {
		return err
	}
	if settings == nil || settings.AssetsRoot == "" {
		return errors.New("wpix gen --scripts needs the asset root: set assets.root in .weakpixel.json")
	}
	specs := project.DefaultSpecs(dir)
	if settings.GODSpecs != "" {
		specs = settings.GODSpecs
	}
	data, err := ScriptsGOD(settings.AssetsRoot)
	if err != nil {
		return err
	}
	if data == nil {
		return removeSpecs(specs, scriptsPackage, "")
	}
	return writeSpecs(specs, output{PkgPath: scriptsPackage, Group: scriptsPackage, JSON: data})
}

// ScriptFiles lists the files of the script libraries under root, sorted.
func ScriptFiles(root string) ([]string, error) {
	var files []string
	for _, pattern := range []string{"lib/*/*.gs", "*/lib/*/*.gs"} {
		found, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			return nil, err
		}
		files = append(files, found...)
	}
	slices.Sort(files)
	return files, nil
}

// ScriptsGOD returns the GOD file of the script libraries under the asset root
// root, or nil when they declare no component and no resource.
func ScriptsGOD(root string) ([]byte, error) {
	files, err := ScriptFiles(root)
	if err != nil {
		return nil, err
	}
	var errs []error
	comps, resources := newSchemaSet("component"), newSchemaSet("resource")
	for _, path := range files {
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if library.IsTestScript(rel) {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		f, err := decl.Parse(rel, src)
		if err != nil {
			errs = append(errs, err)
		}
		if f == nil {
			continue
		}
		if lib := filepath.Base(filepath.Dir(path)); f.Package != lib {
			errs = append(errs, fmt.Errorf("%s: package %s: a file of library %s starts with package %s", rel, f.Package, lib, lib))
			continue
		}
		errs = append(errs, comps.add(rel, f.Components)...)
		errs = append(errs, resources.add(rel, f.Resources)...)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if len(comps.list) == 0 && len(resources.list) == 0 {
		return nil, nil
	}
	file := godFile{Version: godVersion, Generator: godGenerator, Package: scriptsPackage, Components: comps.sorted(), Resources: resources.sorted()}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// schemaSet collects the declarations of one kind over all libraries, whose
// keys are game-wide.
type schemaSet struct {
	kind   string            // "component" or "resource", for messages
	fileOf map[string]string // key -> file that declared it
	list   []god.ComponentSchema
}

func newSchemaSet(kind string) *schemaSet {
	return &schemaSet{kind: kind, fileOf: map[string]string{}, list: []god.ComponentSchema{}}
}

// add adds the declarations of file and returns an error for each key
// another file declared.
func (s *schemaSet) add(file string, decls []decl.Component) []error {
	var errs []error
	for _, d := range decls {
		key := d.Schema.Key()
		if prev, dup := s.fileOf[key]; dup {
			errs = append(errs, fmt.Errorf("%s: %s %s is also declared in %s", file, s.kind, key, prev))
			continue
		}
		s.fileOf[key] = file
		s.list = append(s.list, d.Schema)
	}
	return errs
}

// sorted returns the schemas sorted by key.
func (s *schemaSet) sorted() []god.ComponentSchema {
	slices.SortFunc(s.list, func(a, b god.ComponentSchema) int { return strings.Compare(a.Key(), b.Key()) })
	return s.list
}
