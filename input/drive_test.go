package input

import (
	"strings"
	"testing"
)

const driveFile = `{"version": 1, "mappings": {
  "play": {"bindings": {
    "move": [{"composite": "dpad", "up": "key:W", "down": "key:S", "left": "key:A", "right": "key:D"}, {"control": "pad:leftstick"}],
    "turn": [{"composite": "axis", "neg": "key:Q", "pos": "key:E"}, {"control": "pad:rightstickX"}],
    "save": [{"control": "key:S", "mods": ["mod:ctrl"]}],
    "fire": [{"control": "key:F", "mods": ["mod:shift"]}, {"control": "key:F"}],
    "aim": [{"control": "pad:lt"}],
    "click": [{"control": "touch:any"}, {"control": "mouse:left"}],
    "up": [{"control": "pad:rightstickY-"}],
    "both": [{"composite": "chord", "controls": ["pad:lb", "pad:rb"]}],
    "zoom": [{"control": "mouse:wheelY"}]
  }},
  "menu": {"block": true, "priority": 5, "bindings": {"fire": [{"control": "key:Enter"}]}}
}}`

func TestControlsFor(t *testing.T) {
	acts := &Actions{}
	move := acts.Vec2("move", "")
	turn, zoom := acts.Axis("turn", ""), acts.Axis("zoom", "")
	buttons := map[string]Action{}
	for _, name := range []string{"save", "fire", "aim", "click", "up", "both", "free"} {
		buttons[name] = acts.Button(name, "")
	}
	acts.Freeze()
	b, err := ParseBindings([]byte(driveFile), acts)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		action   Action
		x, y     float32
		mappings []string
		// controls are those that must move, "" for an error.
		controls string
	}{
		{"keys", move, 0, -1, nil, "key:W"},
		{"at rest", move, 0, 0, nil, "-"},
		{"part of a stick", move, 0.5, -0.25, nil, "pad:leftstickX pad:leftstickY"},
		{"axis", turn, -1, 0, nil, "key:Q"},
		{"part of an axis", turn, -0.5, 0, nil, "pad:rightstickX"},
		{"modifier", buttons["save"], 1, 0, nil, "key:S key:ControlLeft"},
		{"no modifier first", buttons["fire"], 1, 0, nil, "key:F"},
		{"blocking mapping", buttons["fire"], 1, 0, []string{"menu"}, "key:Enter"},
		{"trigger", buttons["aim"], 1, 0, nil, "pad:lt"},
		{"mouse, not touch", buttons["click"], 1, 0, nil, "mouse:left"},
		{"half a stick", buttons["up"], 1, 0, nil, "pad:rightstickY-"},
		{"chord", buttons["both"], 1, 0, nil, "pad:lb pad:rb"},
		{"unbound", buttons["free"], 1, 0, nil, ""},
		{"wheel", zoom, 1, 0, nil, ""},
		{"hidden by a mapping", move, 1, 0, []string{"menu"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := &ManualSource{}
			r := NewRouter(src, Options{Actions: acts, Bindings: b})
			src.Changes.Connected = []DeviceInfo{{ID: FirstPadDevice}}
			src.Frame.Connect(FirstPadDevice)
			p := r.Player(0)
			p.Push("play")
			for _, m := range tt.mappings {
				p.Push(m)
			}
			r.Update()
			cs, err := p.ControlsFor(tt.action, tt.x, tt.y)
			if (err != nil) != (tt.controls == "") {
				t.Fatalf("error = %v", err)
			}
			if err != nil {
				if !strings.Contains(err.Error(), acts.Name(tt.action)) {
					t.Errorf("the error does not name the action: %v", err)
				}
				return
			}
			var names []string
			for _, c := range cs {
				names = append(names, c.Control.String())
				src.Frame.Move(c, FirstPadDevice)
			}
			if got := strings.Join(names, " "); got != strings.Trim(tt.controls, "-") && got != tt.controls {
				t.Errorf("controls = %q, want %q", got, tt.controls)
			}
			r.Update()
			st := p.State()
			var x, y float32
			switch acts.Kind(tt.action) {
			case Button:
				if st.Down(tt.action) {
					x = 1
				}
			case Axis:
				x = st.Axis(tt.action)
			case Vec2:
				x, y = st.Vec2(tt.action)
			}
			if x != tt.x || y != tt.y {
				t.Errorf("the action is (%v, %v), want (%v, %v)", x, y, tt.x, tt.y)
			}
		})
	}
}
