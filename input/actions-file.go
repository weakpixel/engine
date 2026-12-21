package input

import (
	"errors"
	"fmt"
)

// ActionsFromBindings reads the action declarations in a bindings file and
// returns a frozen table. declared is false when the file has no actions
// field, which identifies a legacy file whose game declares actions
// separately. It validates the complete JSON shape and action declarations;
// mappings are validated later by [ParseBindings].
func ActionsFromBindings(data []byte) (actions *Actions, declared bool, err error) {
	f, err := decodeBindingsFile(data)
	if err != nil {
		return nil, false, err
	}
	if f.Actions == nil {
		return nil, false, nil
	}
	actions, err = actionsFromSpecs(f.Actions)
	return actions, true, err
}

func actionsFromSpecs(specs map[string]ActionSpec) (*Actions, error) {
	if len(specs) > 0xFFFF {
		return nil, fmt.Errorf("$.actions: too many actions, maximum is %d", 0xFFFF)
	}

	var errs []error
	actions := &Actions{}
	for _, name := range sortedKeys(specs) {
		spec := specs[name]
		path := "$.actions." + name
		if name == "" {
			errs = append(errs, fmt.Errorf("$.actions: action name is empty"))
			continue
		}
		var kind Kind
		switch spec.Kind {
		case "button":
			kind = Button
		case "axis":
			kind = Axis
		case "vec2":
			kind = Vec2
		default:
			errs = append(errs, fmt.Errorf("%s.kind: unknown kind %q", path, spec.Kind))
			continue
		}
		if spec.Delta && kind != Vec2 {
			errs = append(errs, fmt.Errorf("%s.delta: only valid for vec2 actions", path))
			continue
		}
		var opts []ActionOption
		if spec.Delta {
			opts = append(opts, Delta())
		}
		if spec.AllowMods {
			opts = append(opts, AllowMods())
		}
		actions.declare(name, spec.Doc, kind, opts)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	actions.Freeze()
	return actions, nil
}

func validateActionTable(specs map[string]ActionSpec, actions *Actions) error {
	if specs == nil {
		return nil
	}
	declared, err := actionsFromSpecs(specs)
	if err != nil {
		return err
	}
	var errs []error
	if actions.Len() != declared.Len() {
		errs = append(errs, fmt.Errorf("$.actions: declares %d actions, got %d from the action table", declared.Len(), actions.Len()))
	}
	for i := 1; i <= declared.Len(); i++ {
		id := Action(i)
		name := declared.Name(id)
		actualID, ok := actions.Lookup(name)
		if !ok {
			errs = append(errs, fmt.Errorf("$.actions.%s: action is missing from the action table", name))
			continue
		}
		if declared.Kind(id) != actions.Kind(actualID) {
			errs = append(errs, fmt.Errorf("$.actions.%s.kind: action table has %s, declaration has %s", name, actions.Kind(actualID), declared.Kind(id)))
		}
		if declared.Doc(id) != actions.Doc(actualID) {
			errs = append(errs, fmt.Errorf("$.actions.%s.doc: does not match the action table", name))
		}
		if declared.IsDelta(id) != actions.IsDelta(actualID) {
			errs = append(errs, fmt.Errorf("$.actions.%s.delta: does not match the action table", name))
		}
		if declared.AllowsMods(id) != actions.AllowsMods(actualID) {
			errs = append(errs, fmt.Errorf("$.actions.%s.allowMods: does not match the action table", name))
		}
	}
	return errors.Join(errs...)
}
