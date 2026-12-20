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
  "camera": { "mode": "smooth", "zoom": { "mode": "fit", "integer": true }, "blend": 0.5 },`, 1)
	doc = strings.Replace(doc, `"id": "loft",`, `"id": "loft", "camera": { "mode": "static", "axes": "x" },`, 1)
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
		{"world mode", `"tileSize": { "x": 16, "y": 16 },`, `"tileSize": { "x": 16, "y": 16 }, "camera": { "mode": "orbit" },`,
			[]string{`camera.mode: unknown follow mode "orbit"`}},
		{"room axes", `"id": "loft",`, `"id": "loft", "camera": { "axes": "z" },`,
			[]string{`rooms[loft].camera.axes: unknown axes "z"`}},
		{"zoom mode", `"id": "loft",`, `"id": "loft", "camera": { "zoom": { "mode": "stretch" } },`,
			[]string{`rooms[loft].camera.zoom.mode: unknown zoom mode "stretch"`}},
		{"zoom without mode", `"id": "loft",`, `"id": "loft", "camera": { "zoom": { "integer": true } },`,
			[]string{`rooms[loft].camera.zoom.mode: missing`}},
		{"fixed without value", `"id": "loft",`, `"id": "loft", "camera": { "zoom": { "mode": "fixed" } },`,
			[]string{`rooms[loft].camera.zoom.value: the fixed zoom needs a positive value`}},
		{"negative blend", `"id": "loft",`, `"id": "loft", "camera": { "blend": -1 },`,
			[]string{`rooms[loft].camera.blend: must not be negative`}},
		{"all at once", `"id": "loft",`, `"id": "loft", "camera": { "mode": "x", "axes": "y2", "blend": -2 },`,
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
	doc := strings.Replace(world, `"id": "loft",`, `"id": "loft", "camera": { "mode": "static", "axes": "both", "zoom": { "mode": "fixed", "value": 2 }, "blend": 0 },`, 1)
	if err := Validate([]byte(doc)); err != nil {
		t.Fatal(err)
	}
}
