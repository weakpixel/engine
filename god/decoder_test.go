package god

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
)

type dcLink struct{ To ecs.Entity }

func registerDecoderComponents() {
	registerDocComponents()
	if _, ok := LookupComponent("", "DcLink"); !ok {
		RegisterComponent(ComponentSchema{
			Name: "DcLink", RuntimeID: ecs.RegisterComp[dcLink](), Decode: DecodeFunc[dcLink](),
			Schema: &TypeSchema{Type: "object", Properties: map[string]*TypeSchema{"To": refSchema()}},
		})
	}
}

func newTestDecoder(t *testing.T, w *ecs.World, doc string) *Decoder {
	t.Helper()
	d, err := NewDecoder(w, strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestDecoderSteps: nothing exists before Spawn, and Spawn does what Next
// has not done yet.
func TestDecoderSteps(t *testing.T) {
	registerDecoderComponents()
	const doc = `{"objects":[{"id":"a","components":{"DcLink":{"To":"b"}}},{"id":"b","components":{}}]}`
	for steps := range 6 {
		w := ecs.NewWorld()
		d := newTestDecoder(t, w, doc)
		more := true
		for range steps {
			more = d.Next()
		}
		if want := steps < 4; more != want {
			t.Errorf("%d steps: more work %v, want %v", steps, more, want)
		}
		if n := countEntities(w); n != 0 {
			t.Fatalf("%d steps: %d entities before Spawn", steps, n)
		}
		objs, err := d.Spawn(nil, nil)
		if err != nil || len(objs) != 2 {
			t.Fatalf("%d steps: %v, %v", steps, objs, err)
		}
		if to := ecs.GetComp[dcLink](w, objs[0].Entity).To; to != objs[1].Entity {
			t.Errorf("%d steps: the reference is %v, want %v", steps, to, objs[1].Entity)
		}
		mustPanic(t, "god: Decoder.Spawn called twice", func() { _, _ = d.Spawn(nil, nil) })
	}
}

// TestDecoderSkip: a skipped entry does not spawn, and a reference to it
// resolves to the entity that exists.
func TestDecoderSkip(t *testing.T) {
	registerDecoderComponents()
	w := ecs.NewWorld()
	b := w.NewEntity()
	if countEntities(w) != 1 {
		t.Fatal("countEntities does not count an entity without components")
	}
	d := newTestDecoder(t, w, `{"objects":[{"id":"b","components":{}},{"id":"a","components":{"DcLink":{"To":"b"}}}]}`)
	objs, err := d.Spawn(func(i int) bool { return i == 0 }, map[string]ecs.Entity{"b": b})
	if err != nil || len(objs) != 1 || objs[0].ID != "a" {
		t.Fatalf("objects %v, %v", objs, err)
	}
	if to := ecs.GetComp[dcLink](w, objs[0].Entity).To; to != b {
		t.Errorf("the reference is %v, want %v", to, b)
	}
}

// TestDecoderErrors: a bad object ends the work early, and Spawn reports
// every problem and creates nothing.
func TestDecoderErrors(t *testing.T) {
	registerDecoderComponents()
	if _, err := NewDecoder(ecs.NewWorld(), strings.NewReader(`[]`)); err == nil {
		t.Error("a document that is not one: no error")
	}
	tests := []struct {
		name, objects string
		want          []string
	}{
		{"bad objects", `{"id":"a","components":{"Nope":{}}},{"id":"a/b","components":{}},{"id":"a","components":{}}`,
			[]string{"objects[1]:", "component Nope is not registered", `duplicate id "a"`}},
		{"unknown reference", `{"id":"a","components":{"DcLink":{"To":"gone"}}}`, []string{`component DcLink:`, `unknown object id "gone"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := ecs.NewWorld()
			_, err := newTestDecoder(t, w, `{"objects":[`+tt.objects+`]}`).Spawn(nil, nil)
			if err == nil {
				t.Fatal("no error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %v lacks %q", err, want)
				}
			}
			if n := countEntities(w); n != 0 {
				t.Errorf("%d entities left", n)
			}
		})
	}
}
