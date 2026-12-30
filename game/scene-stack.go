package game

import (
	"math"
	"slices"
	"time"

	"github.com/weakpixel/ecs/system"
)

// sceneOp is a queued stack change.
type sceneOp struct {
	kind  sceneOpKind
	scene *Scene
	// layer is the render layer to push scene on, when onLayer.
	layer   int16
	onLayer bool
}

type sceneOpKind uint8

const (
	opPush sceneOpKind = iota
	opPop
	opReplace
	opPopTo
)

// Root returns the root scene: the systems added with [Engine.AddSystem] and
// [Engine.AddRunner]. It is always the bottom of the stack and cannot be
// popped or replaced. A game that never pushes a scene only has the root.
func (e *Engine) Root() *Scene { return e.root }

// Top returns the topmost scene of the stack (the root when nothing was
// pushed).
func (e *Engine) Top() *Scene { return e.stack[len(e.stack)-1] }

// Scenes returns the scene stack, bottom to top, root first. The slice is a
// copy.
func (e *Engine) Scenes() []*Scene { return slices.Clone(e.stack) }

// Push puts s on top of the stack. Push, Pop and Replace only queue the
// change: [Engine.Update] applies the queue in call order at its start,
// before any system runs, so systems never see a half-switched stack. Called
// before the first Update or from a Start hook, they apply before the first
// tick.
//
// Applying a push sends OnCover to the old top, initializes the runners of
// s the first time it is pushed (before the root's own Init on the very first
// tick), then sends OnEnter to s.
//
// Panics with "game: nil scene" for a nil s. Applying it panics with "game:
// scene already on the stack" if s is on the stack.
func (e *Engine) Push(s *Scene) {
	e.queueScene(sceneOp{kind: opPush, scene: s})
}

// PushOnLayer is [Engine.Push] for a scene that draws from the render layer
// on, such as the base of a world layer that is fixed to the screen:
//
//	e.PushOnLayer(pause, e.WorldLayers().Base("menus"))
//
// Without SceneOptions.DrawBelow, nothing on lower layers is drawn while the
// scene is on the stack. [Scene.Layer] returns the layer. The number is of
// the world that is installed now: another world may have other layers.
func (e *Engine) PushOnLayer(s *Scene, layer int16) {
	e.queueScene(sceneOp{kind: opPush, scene: s, layer: layer, onLayer: true})
}

// Pop removes the topmost scene: OnExit, then its rooms are unloaded, its
// owned entities deleted and its scope released, then OnUncover goes to the
// scene below. The scene may be pushed again; its rooms and scope start
// empty and its Init does not run again.
//
// Applying it panics with "game: Pop with only the root scene" when only the
// root is left.
func (e *Engine) Pop() { e.queueScene(sceneOp{kind: opPop}) }

// Replace pops the topmost scene and pushes s in its place, without OnUncover
// and OnCover in between. Replacing with the scene itself reenters it.
//
// Panics like [Engine.Push]; applying it panics like [Engine.Pop] when only
// the root is left.
func (e *Engine) Replace(s *Scene) { e.queueScene(sceneOp{kind: opReplace, scene: s}) }

// ReplaceOnLayer is [Engine.Replace] for a scene that draws from the render
// layer on, as [Engine.PushOnLayer] does.
func (e *Engine) ReplaceOnLayer(s *Scene, layer int16) {
	e.queueScene(sceneOp{kind: opReplace, scene: s, layer: layer, onLayer: true})
}

// PopTo removes every scene above s, each as [Engine.Pop] does it. It is
// queued like Pop, and counts from the stack it then finds: a scene that a Pop
// queued before removes is not popped twice. When s is the topmost scene or
// not on the stack, nothing happens.
//
// Panics with "game: nil scene" for a nil s.
func (e *Engine) PopTo(s *Scene) { e.queueScene(sceneOp{kind: opPopTo, scene: s}) }

// ResetScenes takes the scene stack back to scenes, a copy that
// [Engine.Scenes] returned before. The level editor calls it when Play stops.
//
// Queued changes are dropped. The scenes above the part that both stacks
// share are popped at once, each as [Engine.Pop] does it, and the missing
// ones are pushed at the start of the next Update, on the layer they had,
// starting empty as after any push. With an unchanged stack nothing else happens.
//
// Call it between ticks or from a [Tool]'s Tick, not from a system or hook.
func (e *Engine) ResetScenes(scenes []*Scene) {
	shared := 1 // the root stays
	for shared < min(len(scenes), len(e.stack)) && scenes[shared] == e.stack[shared] {
		shared++
	}
	if len(e.stack) > shared {
		for len(e.stack) > shared {
			e.popScene(true)
		}
		e.rebuildActive()
	}
	// After the pops, whose hooks may have queued changes too.
	clear(e.sceneOps)
	e.sceneOps = e.sceneOps[:0]
	for i := shared; i < len(scenes); i++ {
		sc := scenes[i]
		e.queueScene(sceneOp{kind: opPush, scene: sc, layer: sc.layer, onLayer: sc.onLayer})
	}
}

func (e *Engine) queueScene(op sceneOp) {
	if op.kind != opPop && op.scene == nil {
		panicf("nil scene")
	}
	e.sceneOps = append(e.sceneOps, op)
}

// applySceneOps applies the queued operations in call order and rebuilds the
// dispatch lists if there were any. Hooks may queue more; they apply in the
// same pass.
func (e *Engine) applySceneOps(dt time.Duration) {
	if len(e.sceneOps) == 0 {
		return
	}
	for i := 0; i < len(e.sceneOps); i++ {
		op := e.sceneOps[i]
		switch op.kind {
		case opPush:
			e.pushScene(op, dt, true)
		case opPop:
			e.popScene(true)
		case opReplace:
			e.popScene(false)
			e.pushScene(op, dt, false)
		case opPopTo:
			if slices.Contains(e.stack, op.scene) {
				for e.Top() != op.scene {
					e.popScene(true)
				}
			}
		}
	}
	clear(e.sceneOps)
	e.sceneOps = e.sceneOps[:0]
	e.rebuildActive()
}

func (e *Engine) pushScene(op sceneOp, dt time.Duration, cover bool) {
	s := op.scene
	if slices.Contains(e.stack, s) {
		panicf("scene already on the stack")
	}
	if old := e.Top(); cover && old.cover != nil {
		old.cover(e, old)
	}
	s.engine = e
	s.layer, s.onLayer = op.layer, op.onLayer
	if !s.pushed {
		s.pushed = true
		e.initScene(s, dt)
	}
	e.stack = append(e.stack, s)
	// Entities owned before the scene was on the stack (by its Init) are
	// recorded now; Own records later ones itself.
	e.own(s, s.owned...)
	if s.enter != nil {
		s.enter(e, s)
	}
}

func (e *Engine) popScene(uncover bool) {
	if len(e.stack) == 1 {
		panicf("Pop with only the root scene")
	}
	s := e.Top()
	if s.exit != nil {
		s.exit(e, s)
	}
	s.cleanup()
	e.stack[len(e.stack)-1] = nil
	e.stack = e.stack[:len(e.stack)-1]
	if top := e.Top(); uncover && top.uncover != nil {
		top.uncover(e, top)
	}
}

// initScene runs Init on the scene's runners, in stage order, outside the
// schedule (which only initializes what it was built with), then applies the
// commands they queued like the schedule does.
func (e *Engine) initScene(s *Scene, dt time.Duration) {
	cmds := system.CommandsOf(e.world)
	sys := system.Context{World: e.world, Time: system.Time{Delta: dt, Tick: e.ticks}, Commands: cmds}
	var ctx Context
	e.fillContext(&ctx, &sys)
	ctx.Scene = s
	for st := range numStages {
		for _, r := range s.runners[st] {
			if in, ok := r.run.(Initializer); ok {
				in.Init(&ctx)
			}
		}
	}
	cmds.Apply(e.world)
}

// rebuildActive recomputes what each stage runner runs, the layer
// floor and the topmost PauseTime scene from the stack. A scene is active
// when every scene above it has UpdateBelow, and runs its input stage when
// also every scene above has InputBelow. It allocates only when the stack
// changed.
func (e *Engine) rebuildActive() {
	for st := range numStages {
		e.active[st] = e.active[st][:0]
		e.editing[st] = e.editing[st][:0]
	}
	n := len(e.stack)
	first, input := n-1, n-1 // lowest active scene, lowest scene reading input
	for first > 0 && e.stack[first].opts.UpdateBelow {
		first--
	}
	for input > first && e.stack[input].opts.InputBelow {
		input--
	}
	e.pauseAt = 0
	for i := n - 1; i > 0; i-- {
		if e.stack[i].opts.PauseTime {
			e.pauseAt = i
			break
		}
	}
	for st := range numStages {
		e.realFrom[st], e.realEditFrom[st] = -1, -1
	}
	for i := first; i < n; i++ {
		for st := range numStages {
			if e.pauseAt > 0 && i >= e.pauseAt && e.realFrom[st] < 0 {
				// The pause scene and the ones above it run on real time.
				e.realFrom[st], e.realEditFrom[st] = len(e.active[st]), len(e.editing[st])
			}
			if st == StageInput && i < input {
				continue
			}
			sc := e.stack[i]
			for _, r := range sc.runners[st] {
				e.active[st] = append(e.active[st], r)
				if er, ok := r.run.(EditRunner); ok && er.RunsWhilePaused() {
					e.editing[st] = append(e.editing[st], r)
				}
			}
		}
	}
	for st := range numStages {
		if e.realFrom[st] < 0 {
			e.realFrom[st], e.realEditFrom[st] = len(e.active[st]), len(e.editing[st])
		}
	}
	e.minLayer = math.MinInt16
	for i := n - 1; i > 0; i-- {
		if s := e.stack[i]; !s.opts.DrawBelow {
			if s.onLayer {
				e.minLayer = s.layer
			}
			break
		}
	}
}
