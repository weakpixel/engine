package toolshell

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStateJSON(t *testing.T) {
	st := State{Title: "Image", Problems: []Problem{{Level: LevelWarning, Message: "w"}}, Groups: []Group{{
		ID: "main", Label: "Main", Controls: []Control{
			Number("n", "Cell", 16).Range(1, 64).WithStep(1).WithUnit("px"),
			Boolean("c", "Grid", true),
			Enum("d", "Background", 1, "Dark", "Light"),
			Text("t", "Name", "x"),
			Action("b", "Fit").AsDisabled(),
			Readout("l", "Size", "512 × 256 px").AsHidden(),
		},
	}}}
	if err := st.Check(); err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"title":"Image","problems":[{"level":"warning","message":"w"}],"groups":[{"id":"main","label":"Main","controls":[` +
		`{"id":"n","label":"Cell","kind":"number","value":16,"min":1,"max":64,"step":1,"unit":"px"},` +
		`{"id":"c","label":"Grid","kind":"boolean","value":true},` +
		`{"id":"d","label":"Background","kind":"enum","value":"light","options":[{"id":"dark","label":"Dark"},{"id":"light","label":"Light"}]},` +
		`{"id":"t","label":"Name","kind":"text","value":"x"},` +
		`{"id":"b","label":"Fit","kind":"action","disabled":true},` +
		`{"id":"l","label":"Size","kind":"readout","value":"512 × 256 px","hidden":true}]}]}`
	if string(got) != want {
		t.Errorf("JSON =\n%s\nwant\n%s", got, want)
	}
}

func TestStateJSONValueKinds(t *testing.T) {
	st := State{Title: "Fx", Groups: []Group{{
		ID: "look", Label: "Look", Controls: []Control{
			NumberRange("life", "Life", 0.5, 1.5).Range(0, 10).WithStep(0.1).WithDigits(1),
			Color("color", "Color", "#ffcc0080"),
			Asset("image", "Image", AssetImage, "fx-builtin/dot.png", []string{"fx-builtin/dot.png", "a.png"}).
				WithPreviews(map[string]string{"fx-builtin/dot.png": "data:image/png;base64,AA=="}).WithHint("The sprite"),
			Asset("shader", "Shader", AssetShader, "", []string{"fx/glow.kage"}),
		},
	}}}
	if err := st.Check(); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(st)
	const want = `{"title":"Fx","groups":[{"id":"look","label":"Look","controls":[` +
		`{"id":"life","label":"Life","kind":"range","value":[0.5,1.5],"min":0,"max":10,"step":0.1,"digits":1},` +
		`{"id":"color","label":"Color","kind":"color","value":"#ffcc0080"},` +
		`{"id":"image","label":"Image","kind":"asset","value":"fx-builtin/dot.png","hint":"The sprite",` +
		`"options":[{"id":"fx-builtin/dot.png","preview":"data:image/png;base64,AA=="},{"id":"a.png"}],"assetKind":"image"},` +
		`{"id":"shader","label":"Shader","kind":"asset","value":"","options":[{"id":"fx/glow.kage"}],"assetKind":"shader"}]}]}`
	if string(got) != want {
		t.Errorf("JSON =\n%s\nwant\n%s", got, want)
	}
}

func TestCollectionJSON(t *testing.T) {
	c := Collection("list", "Emitters", "e1", []Item{
		{ID: "e1", Label: "Core", Preview: "a.png", Color: "#ffd080ff", Values: map[string]json.RawMessage{"muted": json.RawMessage(`false`)}},
		{ID: "e2", Label: "Smoke"},
	}).WithItemFields(Boolean("muted", "Mute", false)).WithItemCommands(Option{ID: "delete", Label: "Delete"}, Option{ID: MoveCommand, Label: "Move"})
	st := State{Groups: []Group{{ID: "g", Label: "G", Controls: []Control{c}}}}
	if err := st.Check(); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(c)
	const want = `{"id":"list","label":"Emitters","kind":"collection","value":"e1",` +
		`"items":[{"id":"e1","label":"Core","preview":"a.png","color":"#ffd080ff","values":{"muted":false}},{"id":"e2","label":"Smoke"}],` +
		`"itemFields":[{"id":"muted","label":"Mute","kind":"boolean","value":false}],` +
		`"itemCommands":[{"id":"delete","label":"Delete"},{"id":"move","label":"Move"}],"reorderable":true}`
	if string(got) != want {
		t.Errorf("JSON =\n%s\nwant\n%s", got, want)
	}
}

func TestOptionsOf(t *testing.T) {
	got := OptionsOf("Dark", "1:1", "0.25×", "Dark", "", "Hit box")
	want := []string{"dark", "1-1", "0.25", "dark-2", "option", "hit-box"}
	for i, o := range got {
		if o.ID != want[i] {
			t.Errorf("option %d id = %q, want %q", i, o.ID, want[i])
		}
	}
}

func TestEnumIndexOutsidePanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "toolshell: enum a: index 2 outside its 1 options") {
			t.Errorf("panic = %v", r)
		}
	}()
	Enum("a", "A", 2, "x")
}

func TestStateCheck(t *testing.T) {
	one := func(c Control) State {
		return State{Groups: []Group{{ID: "s", Label: "S", Controls: []Control{c}}}}
	}
	lo, hi := 5.0, 1.0
	tests := []struct {
		name string
		st   State
		want []string
	}{
		{"duplicate control id", State{Groups: []Group{{ID: "s", Label: "S", Controls: []Control{Boolean("a", "A", true), Boolean("a", "B", true)}}}}, []string{`duplicate id "a"`}},
		{"group id reused by a control", one(Boolean("s", "A", true)), []string{`duplicate id "s"`}},
		{"missing control id", one(Boolean("", "A", true)), []string{"has no id"}},
		{"missing label", one(Boolean("a", "", true)), []string{`control "a": no label`}},
		{"missing group label", State{Groups: []Group{{ID: "s"}}}, []string{`group "s" has no label`}},
		{"unknown kind", one(Control{ID: "a", Label: "A", Kind: "knob", Value: json.RawMessage(`1`)}), []string{`unknown kind "knob"`}},
		{"enum value not an option", one(Control{ID: "a", Label: "A", Kind: KindEnum, Value: json.RawMessage(`"z"`), Options: OptionsOf("x")}), []string{`"z" is not one of its options`}},
		{"enum without options", one(Control{ID: "a", Label: "A", Kind: KindEnum, Value: json.RawMessage(`""`)}), []string{"no options"}},
		{"repeated option ids", one(Control{ID: "a", Label: "A", Kind: KindEnum, Value: json.RawMessage(`"x"`), Options: []Option{{ID: "x"}, {ID: "x"}}}), []string{`option id "x" is empty or repeated`}},
		{"wrong value kind", one(Control{ID: "a", Label: "A", Kind: KindBoolean, Value: json.RawMessage(`3`)}), []string{"is not a boolean"}},
		{"inverted bounds", one(Control{ID: "a", Label: "A", Kind: KindNumber, Value: json.RawMessage(`1`), Min: &lo, Max: &hi}), []string{"Min 5 is above Max 1"}},
		{"range of three", one(Control{ID: "a", Label: "A", Kind: KindRange, Value: json.RawMessage(`[1,2,3]`)}), []string{"range value has 3 numbers"}},
		{"crossed range", one(Control{ID: "a", Label: "A", Kind: KindRange, Value: json.RawMessage(`[2,1]`)}), []string{"range value 2 is above 1"}},
		{"short color", one(Color("a", "A", "#fff")), []string{`color "#fff" is not #rrggbbaa`}},
		{"asset kind", one(Asset("a", "A", "runtime/sound", "", nil)), []string{`asset kind "runtime/sound"`}},
		{"asset not in options", one(Asset("a", "A", AssetImage, "x.png", []string{"y.png"})), []string{`asset "x.png" is not one of its options`}},
		{"unit on a boolean", one(Boolean("a", "A", true).WithUnit("s")), []string{"unit on a boolean"}},
		{"preview on an enum", one(EnumOf("a", "A", 0, Option{ID: "x", Preview: "data:"})), []string{"option previews on a enum"}},
		{"action with a value", one(Control{ID: "a", Label: "A", Kind: KindAction, Value: json.RawMessage(`1`)}), []string{"an action has no value"}},
		{"items on a number", one(Control{ID: "a", Label: "A", Kind: KindNumber, Value: json.RawMessage(`1`), Items: []Item{{ID: "x"}}}), []string{"items on a number"}},
		{"bad problem level", State{Problems: []Problem{{Level: "fatal"}}}, []string{`problem 0: unknown level "fatal"`}},
		{"all errors are reported", State{Groups: []Group{{ID: "s", Label: "S", Controls: []Control{
			Boolean("a", "", true), {ID: "b", Label: "B", Kind: "x"}}}}}, []string{"no label", `unknown kind "x"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.st.Check()
			if err == nil {
				t.Fatal("Check = nil")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("Check = %q, want it to contain %q", err, w)
				}
			}
		})
	}
}

func TestCollectionCheck(t *testing.T) {
	items := []Item{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}
	one := func(c Control) State {
		return State{Groups: []Group{{ID: "s", Label: "S", Controls: []Control{c}}}}
	}
	tests := []struct {
		name string
		c    Control
		want string
	}{
		{"selection not an item", Collection("c", "C", "z", items), `selected item "z" is not one of its items`},
		{"repeated item id", Collection("c", "C", "", []Item{{ID: "a"}, {ID: "a"}}), `item id "a" is empty or repeated`},
		{"bad item color", Collection("c", "C", "", []Item{{ID: "a", Color: "red"}}), `color "red"`},
		{"value of no field", Collection("c", "C", "", []Item{{ID: "a", Values: map[string]json.RawMessage{"x": json.RawMessage(`1`)}}}), `no field "x"`},
		{"value of the wrong kind", Collection("c", "C", "", []Item{{ID: "a", Values: map[string]json.RawMessage{"m": json.RawMessage(`1`)}}}).
			WithItemFields(Boolean("m", "M", false)), "is not a boolean"},
		{"action item field", Collection("c", "C", "", items).WithItemFields(Action("x", "X")), `item field "x" is a action`},
		{"move without reorderable", Control{ID: "c", Label: "C", Kind: KindCollection, Value: json.RawMessage(`""`),
			ItemCommands: []Option{{ID: MoveCommand, Label: "Move"}}}, "exactly when the collection is reorderable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := one(tt.c).Check()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Check = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		c    Control
		v    string
		want string
		err  string
	}{
		{"integer rounds", Number("n", "N", 1).Range(1, 256), `16.6`, `17`, ""},
		{"below the minimum", Number("n", "N", 1).Range(1, 256), `-3`, "", "-3 is below the minimum 1"},
		{"above the maximum", Number("n", "N", 1).Range(1, 256), `300`, "", "300 is above the maximum 256"},
		{"decimals kept", Number("n", "N", 1).WithDigits(2), `0.125`, `0.125`, ""},
		{"enum id to index", Enum("e", "E", 0, "Dark", "Light"), `"light"`, `1`, ""},
		{"enum unknown id", Enum("e", "E", 0, "Dark"), `"pink"`, "", `"pink" is not one of its options`},
		{"enum index is not an id", Enum("e", "E", 0, "Dark"), `0`, "", "is not an option id"},
		{"range rounds", NumberRange("r", "R", 0, 1).Range(0, 10), `[1.4,2.6]`, `[1,3]`, ""},
		{"range out of bounds", NumberRange("r", "R", 0, 1).Range(0, 10), `[1,20]`, "", "20 is above the maximum 10"},
		{"asset none", Asset("a", "A", AssetImage, "", []string{"x.png"}), `""`, `""`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.c.normalize(json.RawMessage(tt.v), true)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("normalize = %s, %v; want error %q", got, err, tt.err)
				}
				return
			}
			if err != nil || string(got) != tt.want {
				t.Errorf("normalize = %s, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func TestEnumIndex(t *testing.T) {
	if i := Enum("e", "E", 1, "a", "b").Index(); i != 1 {
		t.Errorf("Index = %d, want 1", i)
	}
}
