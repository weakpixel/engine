package game

import "testing"

func TestAddScene(t *testing.T) {
	e := newCameraEngine(t, Config{})
	pause := NewScene("pause", SceneOptions{})
	e.AddScene(pause)
	if got := e.Scene("pause"); got != pause {
		t.Fatalf("Scene(pause) = %v, want the added scene", got)
	}
	if got := e.Scene("title"); got != nil {
		t.Fatalf("Scene(title) = %v, want nil", got)
	}
	e.Push(e.Scene("pause"))
	update(t, e, 1)
	if e.Top() != pause {
		t.Fatalf("top = %q, want pause", e.Top().Name())
	}
}

func TestAddScenePanics(t *testing.T) {
	tests := []struct {
		name, want string
		add        func(e *Engine)
	}{
		{"nil", "game: nil scene", func(e *Engine) { e.AddScene(nil) }},
		{"no name", "game: AddScene: scene has no name", func(e *Engine) { e.AddScene(NewScene("", SceneOptions{})) }},
		{"twice", "game: scene pause added twice", func(e *Engine) {
			e.AddScene(NewScene("pause", SceneOptions{}))
			e.AddScene(NewScene("pause", SceneOptions{}))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newCameraEngine(t, Config{})
			mustPanic(t, tt.want, func() { tt.add(e) })
		})
	}
}
