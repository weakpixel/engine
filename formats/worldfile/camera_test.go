package worldfile

import (
	"reflect"
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestCameraBlocksDecode(t *testing.T) {
	doc := strings.Replace(world, `"tileSize": { "x": 16, "y": 16 },`,
		`"tileSize": { "x": 16, "y": 16 },
  "runtime/camera": { "mode": "smooth", "zoom": { "mode": "fit", "integer": true }, "blend": 0.5 },`, 1)
	doc = strings.Replace(doc, `"id": "loft",`, `"id": "loft", "runtime/camera": { "mode": "static", "axes": "x" },`, 1)
	f, r, err := DecodeRoom([]byte(doc), "loft")
	if err != nil {
		t.Fatal(err)
	}
	wantWorld := &Camera{Mode: "smooth", Zoom: &CameraZoom{Mode: "fit", Integer: true}, Blend: ptr(0.5)}
	if !reflect.DeepEqual(f.Camera, wantWorld) {
		t.Errorf("world camera = %+v, want %+v", f.Camera, wantWorld)
	}
	if want := (&Camera{Mode: "static", Axes: "x"}); !reflect.DeepEqual(r.Camera, want) {
		t.Errorf("room camera = %+v, want %+v", r.Camera, want)
	}
	got := f.Camera.Merge(r.Camera)
	want := Camera{Mode: "static", Axes: "x", Zoom: &CameraZoom{Mode: "fit", Integer: true}, Blend: ptr(0.5)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("merged = %+v, want %+v", got, want)
	}
}

func TestCameraMerge(t *testing.T) {
	world := &Camera{Mode: "smooth", Axes: "y", Zoom: &CameraZoom{Mode: "fixed", Value: 2, Integer: true}, Blend: ptr(1.0)}
	tests := []struct {
		name string
		over *Camera
		want Camera
	}{
		{"nil", nil, *world},
		{"empty", &Camera{}, *world},
		{"mode only", &Camera{Mode: "default"}, Camera{Mode: "default", Axes: "y", Zoom: world.Zoom, Blend: world.Blend}},
		{"zoom replaces as a unit", &Camera{Zoom: &CameraZoom{Mode: "fit"}},
			Camera{Mode: "smooth", Axes: "y", Zoom: &CameraZoom{Mode: "fit"}, Blend: world.Blend}},
		{"blend zero is a value", &Camera{Blend: ptr(0.0)},
			Camera{Mode: "smooth", Axes: "y", Zoom: world.Zoom, Blend: ptr(0.0)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := world.Merge(tc.over)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Merge = %+v, want %+v", got, tc.want)
			}
		})
	}
	var none *Camera
	if got := none.Merge(nil); !got.IsZero() {
		t.Errorf("nil.Merge(nil) = %+v, want zero", got)
	}
	// The result shares nothing with the inputs.
	got := world.Merge(nil)
	got.Zoom.Value = 9
	*got.Blend = 9
	if world.Zoom.Value != 2 || *world.Blend != 1 {
		t.Error("Merge result aliases its input")
	}
}

func TestCameraValidate(t *testing.T) {
	tests := []struct {
		name     string
		old, new string
		want     []string
	}{
		{"world mode", `"tileSize": { "x": 16, "y": 16 },`, `"tileSize": { "x": 16, "y": 16 }, "runtime/camera": { "mode": "orbit" },`,
			[]string{`camera.mode: unknown follow mode "orbit"`}},
		{"room axes", `"id": "loft",`, `"id": "loft", "runtime/camera": { "axes": "z" },`,
			[]string{`rooms[loft].camera.axes: unknown axes "z"`}},
		{"zoom mode", `"id": "loft",`, `"id": "loft", "runtime/camera": { "zoom": { "mode": "stretch" } },`,
			[]string{`rooms[loft].camera.zoom.mode: unknown zoom mode "stretch"`}},
		{"zoom without mode", `"id": "loft",`, `"id": "loft", "runtime/camera": { "zoom": { "integer": true } },`,
			[]string{`rooms[loft].camera.zoom.mode: missing`}},
		{"fixed without value", `"id": "loft",`, `"id": "loft", "runtime/camera": { "zoom": { "mode": "fixed" } },`,
			[]string{`rooms[loft].camera.zoom.value: the fixed zoom needs a positive value`}},
		{"negative blend", `"id": "loft",`, `"id": "loft", "runtime/camera": { "blend": -1 },`,
			[]string{`rooms[loft].camera.blend: must not be negative`}},
		{"all at once", `"id": "loft",`, `"id": "loft", "runtime/camera": { "mode": "x", "axes": "y2", "blend": -2 },`,
			[]string{"camera.mode", "camera.axes", "camera.blend"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := strings.Replace(world, tt.old, tt.new, 1)
			_, _, err := DecodeRoom([]byte(doc), "loft")
			if err == nil {
				err = Validate([]byte(doc))
			}
			if err == nil {
				t.Fatal("no error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q\nmissing %q", err, w)
				}
			}
		})
	}
}

func TestCameraValid(t *testing.T) {
	doc := strings.Replace(world, `"id": "loft",`, `"id": "loft", "runtime/camera": { "mode": "static", "axes": "both", "zoom": { "mode": "fixed", "value": 2 }, "blend": 0 },`, 1)
	if err := Validate([]byte(doc)); err != nil {
		t.Fatal(err)
	}
}

func TestCameraMergeStages(t *testing.T) {
	world := &Camera{
		Spring:    &CameraSpring{Frequency: ptr(3.0), Damping: ptr(1.0)},
		DeadZone:  &CameraDeadZone{On: ptr(true), Size: &CameraSize{X: 64, Y: 48}},
		LookAhead: &CameraLookAhead{On: ptr(true), Distance: ptr(40.0)},
		Smooth:    &CameraSmooth{Time: ptr(0.2)},
		Teleport:  ptr(200.0),
	}
	room := &Camera{
		Spring:    &CameraSpring{Damping: ptr(0.5)},
		DeadZone:  &CameraDeadZone{On: ptr(false)},
		LookAhead: &CameraLookAhead{MinSpeed: ptr(0.0)},
		Teleport:  ptr(0.0),
	}
	got := world.Merge(room)
	want := Camera{
		Spring:    &CameraSpring{Frequency: ptr(3.0), Damping: ptr(0.5)},
		DeadZone:  &CameraDeadZone{On: ptr(false), Size: &CameraSize{X: 64, Y: 48}},
		LookAhead: &CameraLookAhead{On: ptr(true), Distance: ptr(40.0), MinSpeed: ptr(0.0)},
		Smooth:    &CameraSmooth{Time: ptr(0.2)},
		Teleport:  ptr(0.0),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Merge = %+v, want %+v", got, want)
	}
	// A size replaces as a unit.
	got = world.Merge(&Camera{DeadZone: &CameraDeadZone{Size: &CameraSize{X: 8}}})
	if *got.DeadZone.Size != (CameraSize{X: 8}) || !*got.DeadZone.On {
		t.Errorf("dead zone = %+v %+v", got.DeadZone, got.DeadZone.Size)
	}
	// An empty stage object sets nothing and stays nil.
	got = (&Camera{}).Merge(&Camera{Spring: &CameraSpring{}})
	if got.Spring != nil || !got.IsZero() {
		t.Errorf("empty stage merged to %+v", got.Spring)
	}
	// The result shares nothing with the inputs.
	got = world.Merge(nil)
	*got.Spring.Frequency = 9
	got.DeadZone.Size.X = 9
	*got.Teleport = 9
	if *world.Spring.Frequency != 3 || world.DeadZone.Size.X != 64 || *world.Teleport != 200 {
		t.Error("Merge result aliases its input")
	}
}

func TestCameraStagesDecode(t *testing.T) {
	doc := strings.Replace(world, `"id": "loft",`, `"id": "loft", "runtime/camera": {
		"mode": "spring", "smooth": { "time": 0.2 },
		"deadZone": { "on": true, "size": { "x": 64, "y": 48 } },
		"spring": { "frequency": 3, "damping": 0.7 },
		"lookAhead": { "on": true, "distance": 40, "time": 0.3, "minSpeed": 5 },
		"teleport": 200 },`, 1)
	_, r, err := DecodeRoom([]byte(doc), "loft")
	if err != nil {
		t.Fatal(err)
	}
	want := &Camera{
		Mode:      "spring",
		Smooth:    &CameraSmooth{Time: ptr(0.2)},
		DeadZone:  &CameraDeadZone{On: ptr(true), Size: &CameraSize{X: 64, Y: 48}},
		Spring:    &CameraSpring{Frequency: ptr(3.0), Damping: ptr(0.7)},
		LookAhead: &CameraLookAhead{On: ptr(true), Distance: ptr(40.0), Time: ptr(0.3), MinSpeed: ptr(5.0)},
		Teleport:  ptr(200.0),
	}
	if !reflect.DeepEqual(r.Camera, want) {
		t.Errorf("camera = %+v, want %+v", r.Camera, want)
	}
	if (&Camera{Spring: &CameraSpring{}}).IsZero() != true || want.IsZero() {
		t.Error("IsZero: an empty stage must be zero and a set block not")
	}
}

func TestCameraValidateStages(t *testing.T) {
	for field, block := range map[string]string{
		"teleport":           `"teleport": -1`,
		"smooth.time":        `"smooth": { "time": -1 }`,
		"deadZone.size":      `"deadZone": { "size": { "x": 8, "y": -1 } }`,
		"spring.frequency":   `"spring": { "frequency": -1 }`,
		"spring.damping":     `"spring": { "damping": -1 }`,
		"lookAhead.distance": `"lookAhead": { "distance": -1 }`,
		"lookAhead.time":     `"lookAhead": { "time": -1 }`,
		"lookAhead.minSpeed": `"lookAhead": { "minSpeed": -1 }`,
	} {
		t.Run(field, func(t *testing.T) {
			doc := strings.Replace(world, `"id": "loft",`, `"id": "loft", "runtime/camera": { `+block+` },`, 1)
			err := Validate([]byte(doc))
			if err == nil || !strings.Contains(err.Error(), "rooms[loft].camera."+field+": must not be negative") {
				t.Errorf("error %v, want rooms[loft].camera.%s: must not be negative", err, field)
			}
		})
	}
}
