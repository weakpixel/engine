package toolshell

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
)

// ErrUnknownCommand is wrapped by the error of a command that the tool does
// not provide. A host gets it as the result code "unknown-command" and may
// hide the action.
var ErrUnknownCommand = errors.New("unknown command")

// codeUnknownCommand is the result code of [ErrUnknownCommand].
const codeUnknownCommand = "unknown-command"

// errUnknownControl is the error of a set or initial value whose ID no
// control has.
var errUnknownControl = errors.New("unknown control")

// apply validates v against the control id of the current state and gives
// the normalized value to the view group or the tool. The shell's own
// validation errors start with "toolshell: <id>: "; the tool's errors are
// returned as they are.
func (s *Shell) apply(id string, v json.RawMessage) error {
	nv, err := s.validate(id, v)
	if err != nil {
		return fmt.Errorf("toolshell: %s: %w", id, err)
	}
	return s.applyValid(id, nv)
}

// applyValid gives a validated value to the view group or the tool.
func (s *Shell) applyValid(id string, nv json.RawMessage) error {
	if handled, err := s.SetView(id, nv); handled {
		return err
	}
	return s.cfg.Tool.Set(id, nv)
}

// validate checks a set of control id to v and returns the value the tool
// receives (see [Tool.Set]).
func (s *Shell) validate(id string, v json.RawMessage) (json.RawMessage, error) {
	c, ok := s.fullState().Find(id)
	switch {
	case !ok:
		return nil, errUnknownControl
	case c.Kind == KindAction:
		return nil, errors.New("an action is invoked, not set")
	case c.Kind == KindReadout, c.Readonly:
		return nil, errors.New("read-only")
	case c.Disabled:
		return nil, errors.New("disabled")
	case c.Kind == KindCollection:
		return c.normalizeCollectionSet(v)
	}
	return c.normalize(v, true)
}

// normalizeCollectionSet checks a set of the collection c: an item ID ("" for
// none) selects, an [ItemValue] changes one item's field.
func (c Control) normalizeCollectionSet(v json.RawMessage) (json.RawMessage, error) {
	var sel string
	if json.Unmarshal(v, &sel) == nil {
		if _, ok := c.item(sel); sel != "" && !ok {
			return nil, fmt.Errorf("no item %q", sel)
		}
		return v, nil
	}
	var iv ItemValue
	if err := json.Unmarshal(v, &iv); err != nil {
		return nil, fmt.Errorf("value %s is neither an item id nor {item, field, value}", v)
	}
	if _, ok := c.item(iv.Item); !ok {
		return nil, fmt.Errorf("no item %q", iv.Item)
	}
	f, ok := c.itemField(iv.Field)
	if !ok {
		return nil, fmt.Errorf("no item field %q", iv.Field)
	}
	if f.Readonly || f.Disabled || f.Kind == KindReadout {
		return nil, fmt.Errorf("item field %q is read-only", iv.Field)
	}
	nv, err := f.normalize(iv.Value, true)
	if err != nil {
		return nil, fmt.Errorf("item field %q: %w", iv.Field, err)
	}
	iv.Value = nv
	return mustJSON(iv), nil
}

// ParseCollectionSet splits the validated value of a collection set: an
// item selection (sel, ok false) or an item's field change (iv, ok true).
func ParseCollectionSet(v json.RawMessage) (sel string, iv ItemValue, ok bool, err error) {
	if json.Unmarshal(v, &sel) == nil {
		return sel, ItemValue{}, false, nil
	}
	if err := json.Unmarshal(v, &iv); err != nil {
		return "", ItemValue{}, false, fmt.Errorf("toolshell: bad collection value %s", v)
	}
	return "", iv, true, nil
}

// invoke runs a command after checking that the current state offers it:
// an enabled action, or an item command of a collection with an existing
// item (and, for [MoveCommand], a position inside the items).
func (s *Shell) invoke(command string, args json.RawMessage) (json.RawMessage, error) {
	defer func() { s.afterSet = true }()
	st := s.fullState()
	if c, ok := st.Find(command); ok {
		if c.Kind != KindAction {
			return nil, fmt.Errorf("toolshell: %s is a %s, not an action", command, c.Kind)
		}
		if c.Disabled {
			return nil, fmt.Errorf("toolshell: %s is disabled", command)
		}
		if s.InvokeView(command) {
			return nil, nil
		}
		return s.cfg.Tool.Invoke(command, args)
	}
	if err := checkItemCommand(st, command, args); err != nil {
		return nil, err
	}
	return s.cfg.Tool.Invoke(command, args)
}

// checkItemCommand checks an item command "<collection>.<command>" and its
// arguments. A command no collection offers wraps [ErrUnknownCommand].
func checkItemCommand(st State, command string, args json.RawMessage) error {
	unknown := fmt.Errorf("toolshell: %w %s", ErrUnknownCommand, command)
	dot := strings.LastIndexByte(command, '.')
	if dot < 0 {
		return unknown
	}
	c, ok := st.Find(command[:dot])
	name := command[dot+1:]
	if !ok || c.Kind != KindCollection || !slices.ContainsFunc(c.ItemCommands, func(o Option) bool { return o.ID == name }) {
		return unknown
	}
	var a ItemArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return fmt.Errorf("toolshell: %s: arguments %s are not {item, to}", command, args)
	}
	if _, ok := c.item(a.Item); !ok {
		return fmt.Errorf("toolshell: %s: no item %q", command, a.Item)
	}
	if name == MoveCommand && (a.To < 0 || a.To >= len(c.Items)) {
		return fmt.Errorf("toolshell: %s: position %d is outside the %d items", command, a.To, len(c.Items))
	}
	return nil
}

// invokeHost runs a host's invoke and answers it with one result. A
// failure is in the result only; the status line shows it unless the
// command is unknown (a host may probe for commands).
func (s *Shell) invokeHost(id, command string, args json.RawMessage) {
	v, err := s.invoke(command, args)
	if err == nil {
		s.errMsg = ""
		send(s.cfg.Transport, resultMsg{Type: "result", ID: id, Status: "succeeded", Value: v})
		return
	}
	r := resultMsg{Type: "result", ID: id, Status: "failed", Error: err.Error()}
	if errors.Is(err, ErrUnknownCommand) {
		r.Code = codeUnknownCommand
	} else {
		s.errMsg = err.Error()
		log.Print(err)
	}
	send(s.cfg.Transport, r)
}

// invokeLocal runs a command of the debug panel: a failure goes to the
// status line.
func (s *Shell) invokeLocal(command string, args json.RawMessage) {
	if _, err := s.invoke(command, args); err != nil {
		s.errMsg = err.Error()
		log.Print(err)
		return
	}
	s.errMsg = ""
}

// applyInitial applies [Config.Initial] in key order through the same
// validation as set. An unknown ID, an action or a rejected value is
// reported once to the host and skipped; the others are still applied.
func (s *Shell) applyInitial() {
	ids := make([]string, 0, len(s.cfg.Initial))
	for id := range s.cfg.Initial {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		nv, err := s.validate(id, s.cfg.Initial[id])
		if err == nil {
			err = s.applyValid(id, nv)
		}
		if err != nil {
			// Reported to the host, not kept in the status line: an older
			// engine skipping a newer host's preference is not the user's
			// problem.
			err = fmt.Errorf("toolshell: initial value %s: %w", id, err)
			log.Print(err)
			send(s.cfg.Transport, errorMsg{Type: "error", Message: err.Error()})
		}
	}
}

// Capabilities returns what ready advertises: the shell's own capabilities
// (with [CapDocumentOpen] when the tool can switch files, as
// [Shell.reopen] needs) and the tool's (a [Capable]), sorted, each once.
func (s *Shell) Capabilities() []string {
	caps := []string{CapViewGrid, CapViewBackground, CapViewFit, CapViewZoomOne, CapViewGizmoScale, CapScreenshot}
	if _, ok := s.cfg.Tool.(Closer); ok && s.cfg.Document == nil {
		caps = append(caps, CapDocumentOpen)
	}
	if c, ok := s.cfg.Tool.(Capable); ok {
		caps = append(caps, c.Capabilities()...)
	}
	slices.Sort(caps)
	return slices.Compact(caps)
}
