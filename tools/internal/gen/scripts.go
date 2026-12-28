package gen

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/script/decl"
	"github.com/weakpixel/engine/support/project"
)

// scriptsPackage is the "package" of the GOD file of script libraries, and
// its file name in the specs folder (scripts.god.json).
const scriptsPackage = "scripts"

// RunScripts writes <specs>/scripts.god.json with the components that the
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
	data, err := scriptsGOD(settings.AssetsRoot)
	if err != nil {
		return err
	}
	if data == nil {
		return removeSpecs(specs, scriptsPackage, "")
	}
	return writeSpecs(specs, output{PkgPath: scriptsPackage, Group: scriptsPackage, JSON: data})
}

// scriptsGOD returns the GOD file of the libraries under root, or nil when
// they declare no component.
func scriptsGOD(root string) ([]byte, error) {
	var files []string
	for _, pattern := range []string{"lib/*/*.gs", "*/lib/*/*.gs"} {
		found, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			return nil, err
		}
		files = append(files, found...)
	}
	slices.Sort(files)
	var errs []error
	byKey := map[string]string{} // key -> file that declared it
	var comps []god.ComponentSchema
	for _, path := range files {
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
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
		for _, c := range f.Components {
			key := c.Schema.Key()
			if prev, dup := byKey[key]; dup {
				errs = append(errs, fmt.Errorf("%s: component %s is also declared in %s", rel, key, prev))
				continue
			}
			byKey[key] = rel
			comps = append(comps, c.Schema)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if len(comps) == 0 {
		return nil, nil
	}
	slices.SortFunc(comps, func(a, b god.ComponentSchema) int { return strings.Compare(a.Key(), b.Key()) })
	file := godFile{Version: godVersion, Generator: godGenerator, Package: scriptsPackage, Components: comps}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
