package game

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/asset/library"
)

// bootstrapInputActions reads action declarations before the bindings
// loader and router are created. A legacy explicit action table remains
// authoritative when the file has no actions section.
func (e *Engine) bootstrapInputActions() {
	ic := &e.cfg.Input
	if ic.Bindings == "" {
		return
	}
	if e.cfg.FS == nil {
		e.failInputBootstrap(fmt.Errorf("input: cannot read action declarations from %q: Config.FS is nil", ic.Bindings))
		return
	}
	if lib := e.cfg.Library; lib != nil && !lib.OnDemand() { // loose files need no mount
		pkgName := library.PackageOf(ic.Bindings)
		if pkg, ok := lib.Package(pkgName); ok && pkg.Pack != "" && !slices.Contains(lib.Mounted(), pkgName) {
			if err := lib.MountPackage(e.assets.Global(), pkgName); err != nil {
				e.failInputBootstrap(fmt.Errorf("input: cannot mount package %q for %q: %w", pkgName, ic.Bindings, err))
				return
			}
		}
	}
	data, err := fs.ReadFile(e.cfg.FS, ic.Bindings)
	if err != nil {
		e.failInputBootstrap(fmt.Errorf("input: cannot read action declarations from %q: %w", ic.Bindings, err))
		return
	}
	declared, present, err := input.ActionsFromBindings(data)
	if err != nil {
		if ic.Actions == nil || ic.Actions.Len() == 0 {
			e.failInputBootstrap(fmt.Errorf("input: invalid action declarations in %q: %w", ic.Bindings, err))
		}
		return
	}
	if !present {
		return
	}
	if ic.Actions == nil || ic.Actions.Len() == 0 {
		ic.Actions = declared
		return
	}
	if err := compareInputActions(ic.Actions, declared); err != nil {
		e.disableBindings(fmt.Errorf("input: action declarations in %q conflict with Config.Input.Actions: %w", ic.Bindings, err))
	}
}

func (e *Engine) failInputBootstrap(err error) {
	actions := e.cfg.Input.Actions
	if actions != nil && actions.Len() > 0 {
		// The ordinary bindings loader reports file errors when an explicit
		// action table is available, avoiding duplicate reports here.
		return
	}
	e.disableBindings(err)
}

func (e *Engine) disableBindings(err error) {
	e.bindingsBootstrapFailed = true
	e.reportAssetError(err)
}

func compareInputActions(actual, declared *input.Actions) error {
	var errs []error
	if actual.Len() != declared.Len() {
		errs = append(errs, fmt.Errorf("got %d actions, file declares %d", actual.Len(), declared.Len()))
	}
	for i := 1; i <= actual.Len(); i++ {
		id := input.Action(i)
		name := actual.Name(id)
		fileID, ok := declared.Lookup(name)
		if !ok {
			errs = append(errs, fmt.Errorf("action %q is not declared in the file", name))
			continue
		}
		if actual.Kind(id) != declared.Kind(fileID) {
			errs = append(errs, fmt.Errorf("action %q kind is %s in Config.Input.Actions and %s in the file", name, actual.Kind(id), declared.Kind(fileID)))
		}
		if actual.Doc(id) != declared.Doc(fileID) {
			errs = append(errs, fmt.Errorf("action %q description differs", name))
		}
		if actual.IsDelta(id) != declared.IsDelta(fileID) {
			errs = append(errs, fmt.Errorf("action %q delta option differs", name))
		}
		if actual.AllowsMods(id) != declared.AllowsMods(fileID) {
			errs = append(errs, fmt.Errorf("action %q allowMods option differs", name))
		}
	}
	return errors.Join(errs...)
}
