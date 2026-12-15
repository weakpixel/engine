package toolshell

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Kind is the kind of a [Control]: what its value is, never how a host
// draws it. See doc/design/tool-protocol.md#control-kinds.
type Kind string

// The control kinds. A kind exists only once a tool needs it, and then in
// the debug panel in the same change.
const (
	// KindNumber is a number. Its value is a JSON number; with Digits 0 the
	// tool receives an integer.
	KindNumber Kind = "number"
	// KindBoolean is a two-state value. Its value is a JSON boolean.
	KindBoolean Kind = "boolean"
	// KindEnum is a choice of Options. Its value on the wire is the chosen
	// option's ID; [Tool.Set] receives the option's index.
	KindEnum Kind = "enum"
	// KindText is one line of text. Its value is a JSON string.
	KindText Kind = "text"
	// KindRange is two ordered numbers. Its value is the JSON array
	// [lo, hi]; Min, Max, Step and Digits bound and format both.
	KindRange Kind = "range"
	// KindColor is a color with alpha. Its value is "#rrggbbaa".
	KindColor Kind = "color"
	// KindAsset is an asset key, one of Options' IDs or "" for none.
	// AssetKind says what the asset is.
	KindAsset Kind = "asset"
	// KindAction is a command. It has no value; a host invokes it.
	KindAction Kind = "action"
	// KindReadout is read-only text, such as "512 × 256 px" or the mouse
	// position. Its value is a JSON string.
	KindReadout Kind = "readout"
	// KindCollection is an ordered, selectable set of [Item]s. Its value is
	// the selected item's ID, "" for none.
	KindCollection Kind = "collection"
)

// The kinds of an asset control.
const (
	AssetImage  = "image"
	AssetShader = "shader"
)

// The levels of a [Problem].
const (
	LevelError   = "error"
	LevelWarning = "warning"
	LevelInfo    = "info"
)

// State is what a tool shows to its host: its title, a status line, its
// problems and its controls. It is plain data: the shell marshals it for the
// host and the debug panel walks it. It says nothing about layout.
type State struct {
	// Title names the tool's file (a window title, a heading).
	Title string `json:"title"`
	// Status is a line for messages: a dirty document that changed on disk,
	// a failed load. The shell sets it; tools leave it empty.
	Status string `json:"status,omitempty"`
	// Problems are what is wrong with the document, in the order the tool
	// found them.
	Problems []Problem `json:"problems,omitempty"`
	// Groups hold the controls.
	Groups []Group `json:"groups"`
}

// Problem is one thing wrong with the document.
type Problem struct {
	// Level is [LevelError], [LevelWarning] or [LevelInfo].
	Level   string `json:"level"`
	Message string `json:"message"`
}

// Group is a labelled set of controls. Its ID names what the controls are
// about; a host decides where and whether to show it.
type Group struct {
	// ID is unique in the state, shared with the control IDs.
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Controls []Control `json:"controls"`
}

// Control is one value, command or readout of a tool. It describes the
// value and its constraints; it never names a widget or a place.
type Control struct {
	// ID is unique in the state. [Tool.Set] and [Tool.Invoke] receive it.
	ID    string `json:"id"`
	Label string `json:"label"`
	// Kind is what the value is.
	Kind Kind `json:"kind"`
	// Value is the current value (see the Kind constants); none for an
	// action.
	Value json.RawMessage `json:"value,omitempty"`
	// Hint is a tooltip.
	Hint string `json:"hint,omitempty"`
	// Readonly shows the value but does not let the user change it.
	Readonly bool `json:"readonly,omitempty"`
	// Disabled says the action or value cannot be used right now.
	Disabled bool `json:"disabled,omitempty"`
	// Hidden says the control is not relevant right now.
	Hidden bool `json:"hidden,omitempty"`
	// Min, Max and Step bound and step a number or a range. The shell
	// rejects a set outside the bounds that are set.
	Min  *float64 `json:"min,omitempty"`
	Max  *float64 `json:"max,omitempty"`
	Step *float64 `json:"step,omitempty"`
	// Digits is the decimals a number shows; 0 is an integer, and the shell
	// rounds a set to one.
	Digits int `json:"digits,omitempty"`
	// Unit is the unit symbol of a number, range or readout ("s", "px",
	// "%").
	Unit string `json:"unit,omitempty"`
	// Options are the choices of an enum, or the asset keys an asset
	// control may pick.
	Options []Option `json:"options,omitempty"`
	// AssetKind is the kind of an asset control: [AssetImage] or
	// [AssetShader].
	AssetKind string `json:"assetKind,omitempty"`
	// Items are the items of a collection, in order.
	Items []Item `json:"items,omitempty"`
	// ItemFields describe the per-item values of a collection. Each is a
	// control of any kind but action and collection.
	ItemFields []Control `json:"itemFields,omitempty"`
	// ItemCommands are the commands an item of a collection supports,
	// invoked as "<control ID>.<command ID>". [MoveCommand] is offered
	// exactly when Reorderable is set.
	ItemCommands []Option `json:"itemCommands,omitempty"`
	// Reorderable says the items of a collection can be moved.
	Reorderable bool `json:"reorderable,omitempty"`
}

// Option is one choice of an enum, one key of an asset control or one
// command of a collection's items.
type Option struct {
	// ID is the value of an enum or asset control, or the command's name.
	ID string `json:"id"`
	// Label is the readable name; a host shows the ID when it is empty.
	Label string `json:"label,omitempty"`
	// Preview is a PNG data URI of an asset option the host cannot load
	// itself (a built-in sprite).
	Preview string `json:"preview,omitempty"`
}

// Item is one entry of a collection.
type Item struct {
	// ID is stable for the tool session and never a position.
	ID    string `json:"id"`
	Label string `json:"label"`
	// Preview is an asset key the host can load, or a PNG data URI.
	Preview string `json:"preview,omitempty"`
	// Color is the item's own color, "#rrggbbaa", or "".
	Color string `json:"color,omitempty"`
	// Values hold one value per ItemFields entry of its collection; a
	// missing one is the kind's zero value.
	Values map[string]json.RawMessage `json:"values,omitempty"`
}

// MoveCommand is the item command that moves an item of a reorderable
// collection; its arguments are {"item": id, "to": index}.
const MoveCommand = "move"

// ItemValue is the value of a set that changes one item's field of a
// collection.
type ItemValue struct {
	Item  string          `json:"item"`
	Field string          `json:"field"`
	Value json.RawMessage `json:"value"`
}

// ItemArgs are the arguments of an item command.
type ItemArgs struct {
	Item string `json:"item"`
	// To is the new position of [MoveCommand].
	To int `json:"to"`
}

// mustJSON marshals v for a control value.
func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic("toolshell: " + err.Error())
	}
	return b
}

// Number returns a number control with value v and step 1.
func Number(id, label string, v float64) Control {
	step := 1.0
	return Control{ID: id, Label: label, Kind: KindNumber, Value: mustJSON(v), Step: &step}
}

// Range returns c with both bounds set.
func (c Control) Range(lo, hi float64) Control {
	c.Min, c.Max = &lo, &hi
	return c
}

// AtLeast returns c with only a lower bound.
func (c Control) AtLeast(lo float64) Control {
	c.Min, c.Max = &lo, nil
	return c
}

// WithStep returns c with its step set.
func (c Control) WithStep(step float64) Control {
	c.Step = &step
	return c
}

// WithDigits returns c with the number of decimals set.
func (c Control) WithDigits(n int) Control {
	c.Digits = n
	return c
}

// WithUnit returns c with its unit symbol set.
func (c Control) WithUnit(unit string) Control {
	c.Unit = unit
	return c
}

// WithHint returns c with its tooltip set.
func (c Control) WithHint(hint string) Control {
	c.Hint = hint
	return c
}

// AsReadonly returns c with Readonly set.
func (c Control) AsReadonly() Control {
	c.Readonly = true
	return c
}

// AsDisabled returns c with Disabled set.
func (c Control) AsDisabled() Control {
	c.Disabled = true
	return c
}

// AsHidden returns c with Hidden set.
func (c Control) AsHidden() Control {
	c.Hidden = true
	return c
}

// Boolean returns a boolean control.
func Boolean(id, label string, v bool) Control {
	return Control{ID: id, Label: label, Kind: KindBoolean, Value: mustJSON(v)}
}

// Enum returns an enum control of the choices labels with the one at index
// selected. Each option's ID is derived from its label (see [OptionsOf]).
// It panics when index is outside labels.
func Enum(id, label string, index int, labels ...string) Control {
	return EnumOf(id, label, index, OptionsOf(labels...)...)
}

// EnumOf returns an enum control of options with the one at index
// selected. It panics when index is outside options (a programmer error).
func EnumOf(id, label string, index int, options ...Option) Control {
	if index < 0 || index >= len(options) {
		panic(fmt.Sprintf("toolshell: enum %s: index %d outside its %d options", id, index, len(options)))
	}
	return Control{ID: id, Label: label, Kind: KindEnum, Value: mustJSON(options[index].ID), Options: options}
}

// OptionsOf returns one option per label, with an ID made from the label:
// lower case, letters, digits and dots kept, every other run of characters
// one "-" ("1:1" is "1-1", "0.25×" is "0.25"). A label that leaves no ID is
// "option"; a repeated ID gets "-2", "-3" and so on.
func OptionsOf(labels ...string) []Option {
	opts := make([]Option, len(labels))
	seen := map[string]int{}
	for i, l := range labels {
		id := slug(l)
		seen[id]++
		if n := seen[id]; n > 1 {
			id += "-" + strconv.Itoa(n)
		}
		opts[i] = Option{ID: id, Label: l}
	}
	return opts
}

// slug makes an option ID from a label.
func slug(label string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(label) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.'):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	if b.Len() == 0 {
		return "option"
	}
	return b.String()
}

// Text returns a text control.
func Text(id, label, v string) Control {
	return Control{ID: id, Label: label, Kind: KindText, Value: mustJSON(v)}
}

// Action returns an action control.
func Action(id, label string) Control {
	return Control{ID: id, Label: label, Kind: KindAction}
}

// Readout returns read-only text.
func Readout(id, label, text string) Control {
	return Control{ID: id, Label: label, Kind: KindReadout, Value: mustJSON(text)}
}

// NumberRange returns a range control with the value [lo, hi] and step 1.
func NumberRange(id, label string, lo, hi float64) Control {
	step := 1.0
	return Control{ID: id, Label: label, Kind: KindRange, Value: mustJSON([2]float64{lo, hi}), Step: &step}
}

// Color returns a color control; hex is "#rrggbbaa".
func Color(id, label, hex string) Control {
	return Control{ID: id, Label: label, Kind: KindColor, Value: mustJSON(hex)}
}

// Asset returns an asset control of kind ([AssetImage] or [AssetShader])
// with key selected, "" for none, and the keys it may pick.
func Asset(id, label, kind, key string, keys []string) Control {
	opts := make([]Option, len(keys))
	for i, k := range keys {
		opts[i] = Option{ID: k}
	}
	return Control{ID: id, Label: label, Kind: KindAsset, AssetKind: kind, Value: mustJSON(key), Options: opts}
}

// WithPreviews returns the asset control c with the previews of its
// options set from a map of asset key to PNG data URI; keys not in the map
// keep none.
func (c Control) WithPreviews(previews map[string]string) Control {
	c.Options = slices.Clone(c.Options)
	for i, o := range c.Options {
		c.Options[i].Preview = previews[o.ID]
	}
	return c
}

// Collection returns a collection of items with the item whose ID is sel
// selected, "" for none.
func Collection(id, label, sel string, items []Item) Control {
	return Control{ID: id, Label: label, Kind: KindCollection, Value: mustJSON(sel), Items: items}
}

// WithItemFields returns the collection c with its per-item fields set.
func (c Control) WithItemFields(fields ...Control) Control {
	c.ItemFields = fields
	return c
}

// WithItemCommands returns the collection c with its item commands set.
// Including [MoveCommand] makes it reorderable.
func (c Control) WithItemCommands(commands ...Option) Control {
	c.ItemCommands = commands
	c.Reorderable = slices.ContainsFunc(commands, func(o Option) bool { return o.ID == MoveCommand })
	return c
}

// Check validates the state and returns every problem, joined: duplicate
// ids (groups and controls share one id space), an unknown kind, a missing
// label, a value of the wrong shape, hints on the wrong kind, a bad
// collection or problem level.
func (st State) Check() error {
	var errs []error
	seen := map[string]bool{}
	use := func(id, what string) {
		switch {
		case id == "":
			errs = append(errs, fmt.Errorf("%s has no id", what))
		case seen[id]:
			errs = append(errs, fmt.Errorf("duplicate id %q", id))
		default:
			seen[id] = true
		}
	}
	for _, g := range st.Groups {
		use(g.ID, fmt.Sprintf("group %q", g.Label))
		if g.Label == "" {
			errs = append(errs, fmt.Errorf("group %q has no label", g.ID))
		}
		for _, c := range g.Controls {
			use(c.ID, fmt.Sprintf("control %q", c.Label))
			errs = append(errs, c.check()...)
		}
	}
	for i, p := range st.Problems {
		if p.Level != LevelError && p.Level != LevelWarning && p.Level != LevelInfo {
			errs = append(errs, fmt.Errorf("problem %d: unknown level %q", i, p.Level))
		}
	}
	return errors.Join(errs...)
}

// check returns the problems of one control.
func (c Control) check() []error {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("control %q: %s", c.ID, fmt.Sprintf(format, a...)))
	}
	if c.Label == "" {
		bad("no label")
	}
	if c.Unit != "" && c.Kind != KindNumber && c.Kind != KindRange && c.Kind != KindReadout {
		bad("unit on a %s", c.Kind)
	}
	if c.Kind != KindCollection && (len(c.Items) > 0 || len(c.ItemFields) > 0 || len(c.ItemCommands) > 0 || c.Reorderable) {
		bad("items on a %s", c.Kind)
	}
	if c.Kind != KindAsset && slices.ContainsFunc(c.Options, func(o Option) bool { return o.Preview != "" }) {
		bad("option previews on a %s", c.Kind)
	}
	if c.Min != nil && c.Max != nil && *c.Min > *c.Max {
		bad("Min %v is above Max %v", *c.Min, *c.Max)
	}
	if c.Kind == KindAction {
		if c.Value != nil {
			bad("an action has no value")
		}
		return errs
	}
	if c.Kind == KindCollection {
		return append(errs, c.checkCollection()...)
	}
	if _, err := c.normalize(c.Value, false); err != nil {
		bad("%v", err)
	}
	switch c.Kind {
	case KindEnum:
		if len(c.Options) == 0 {
			bad("enum has no options")
		}
		ids := map[string]bool{}
		for _, o := range c.Options {
			if o.ID == "" || ids[o.ID] {
				bad("option id %q is empty or repeated", o.ID)
			}
			ids[o.ID] = true
		}
	case KindAsset:
		if c.AssetKind != AssetImage && c.AssetKind != AssetShader {
			bad("asset kind %q is not image or shader", c.AssetKind)
		}
	}
	return errs
}

// checkCollection returns the problems of a collection: its items, item
// fields and commands.
func (c Control) checkCollection() []error {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("collection %q: %s", c.ID, fmt.Sprintf(format, a...)))
	}
	var sel string
	if err := json.Unmarshal(c.Value, &sel); err != nil {
		bad("value is not an item id: %v", err)
	}
	ids := map[string]bool{}
	for _, it := range c.Items {
		if it.ID == "" || ids[it.ID] {
			bad("item id %q is empty or repeated", it.ID)
		}
		ids[it.ID] = true
		if it.Color != "" && !validHexColor(it.Color) {
			bad("item %q: color %q is not #rrggbbaa", it.ID, it.Color)
		}
		for name, v := range it.Values {
			f, ok := c.itemField(name)
			if !ok {
				bad("item %q: no field %q", it.ID, name)
				continue
			}
			if _, err := f.normalize(v, false); err != nil {
				bad("item %q: %v", it.ID, err)
			}
		}
	}
	if sel != "" && !ids[sel] {
		bad("selected item %q is not one of its items", sel)
	}
	for _, f := range c.ItemFields {
		if f.Kind == KindAction || f.Kind == KindCollection {
			bad("item field %q is a %s", f.ID, f.Kind)
			continue
		}
		for _, err := range f.check() {
			bad("item field: %v", err)
		}
	}
	move := false
	for _, cmd := range c.ItemCommands {
		if cmd.ID == "" || cmd.Label == "" {
			bad("item command %q has no id or label", cmd.ID)
		}
		move = move || cmd.ID == MoveCommand
	}
	if move != c.Reorderable {
		bad("%q is offered exactly when the collection is reorderable", MoveCommand)
	}
	return errs
}

// itemField returns the item field named name.
func (c Control) itemField(name string) (Control, bool) {
	i := slices.IndexFunc(c.ItemFields, func(f Control) bool { return f.ID == name })
	if i < 0 {
		return Control{}, false
	}
	return c.ItemFields[i], true
}

// item returns the item with id.
func (c Control) item(id string) (Item, bool) {
	i := slices.IndexFunc(c.Items, func(it Item) bool { return it.ID == id })
	if i < 0 {
		return Item{}, false
	}
	return c.Items[i], true
}

// normalize checks v against c's kind and constraints and returns the value
// a tool receives: an integer for a number with Digits 0, the option index
// for an enum. With bounds false it only checks the shape, for the values a
// tool itself sends (a tool may show a value outside the bounds a user may
// set).
func (c Control) normalize(v json.RawMessage, bounds bool) (json.RawMessage, error) {
	shape := func(into any, what string) error {
		if err := json.Unmarshal(v, into); err != nil {
			return fmt.Errorf("value %s is not %s", v, what)
		}
		return nil
	}
	inBounds := func(f float64) error {
		if !bounds {
			return nil
		}
		if c.Min != nil && f < *c.Min {
			return fmt.Errorf("%v is below the minimum %v", f, *c.Min)
		}
		if c.Max != nil && f > *c.Max {
			return fmt.Errorf("%v is above the maximum %v", f, *c.Max)
		}
		return nil
	}
	switch c.Kind {
	case KindNumber:
		var f float64
		if err := shape(&f, "a number"); err != nil {
			return nil, err
		}
		if c.Digits == 0 && bounds {
			f = roundHalfAway(f)
		}
		if err := inBounds(f); err != nil {
			return nil, err
		}
		if c.Digits == 0 && bounds {
			return mustJSON(int64(f)), nil
		}
		return v, nil
	case KindBoolean:
		var b bool
		return v, shape(&b, "a boolean")
	case KindText, KindReadout:
		var s string
		return v, shape(&s, "a string")
	case KindEnum:
		var id string
		if err := shape(&id, "an option id"); err != nil {
			return nil, err
		}
		i := slices.IndexFunc(c.Options, func(o Option) bool { return o.ID == id })
		if i < 0 {
			return nil, fmt.Errorf("%q is not one of its options", id)
		}
		return mustJSON(i), nil
	case KindRange:
		var r []float64
		if err := shape(&r, "[lo, hi]"); err != nil {
			return nil, err
		}
		if len(r) != 2 {
			return nil, fmt.Errorf("range value has %d numbers, want 2", len(r))
		}
		if r[0] > r[1] {
			return nil, fmt.Errorf("range value %v is above %v", r[0], r[1])
		}
		for _, f := range r {
			if err := inBounds(f); err != nil {
				return nil, err
			}
		}
		if c.Digits == 0 && bounds {
			return mustJSON([2]int64{int64(roundHalfAway(r[0])), int64(roundHalfAway(r[1]))}), nil
		}
		return v, nil
	case KindColor:
		var s string
		if err := shape(&s, "a color"); err != nil {
			return nil, err
		}
		if !validHexColor(s) {
			return nil, fmt.Errorf("color %q is not #rrggbbaa", s)
		}
		return v, nil
	case KindAsset:
		var key string
		if err := shape(&key, "an asset key"); err != nil {
			return nil, err
		}
		if key != "" && !slices.ContainsFunc(c.Options, func(o Option) bool { return o.ID == key }) {
			return nil, fmt.Errorf("asset %q is not one of its options", key)
		}
		return v, nil
	}
	return nil, fmt.Errorf("unknown kind %q", c.Kind)
}

// roundHalfAway rounds f to the nearest integer, halves away from zero.
func roundHalfAway(f float64) float64 {
	if f < 0 {
		return -float64(int64(-f + 0.5))
	}
	return float64(int64(f + 0.5))
}

// validHexColor reports whether s is "#rrggbbaa".
func validHexColor(s string) bool {
	if len(s) != 9 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// Find returns the control with id.
func (st State) Find(id string) (Control, bool) {
	for _, g := range st.Groups {
		for _, c := range g.Controls {
			if c.ID == id {
				return c, true
			}
		}
	}
	return Control{}, false
}

// Index returns the option index of the enum control's current value, -1
// when it has none.
func (c Control) Index() int {
	var id string
	_ = json.Unmarshal(c.Value, &id)
	return slices.IndexFunc(c.Options, func(o Option) bool { return o.ID == id })
}

// OptionIDs returns the IDs of the control's options, in order.
func (c Control) OptionIDs() []string {
	ids := make([]string, len(c.Options))
	for i, o := range c.Options {
		ids[i] = o.ID
	}
	return ids
}
