package editor

import (
	"image"
	"math"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/render/extract"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// StageLayer shows the document of a prefab stage as the screen layer it is
// drawn on in the game: through the layer's effect, over a picture that
// stands for what is below. The stage does not know the game, so the host
// brings both. It draws nothing until one is set.
type StageLayer struct {
	e *game.Engine
	// group is the effect over the document's layers, when set is true.
	group render.GroupID
	set   bool
	// backdrop is the picture, the zero id for none.
	backdrop render.CanvasID
}

// NewStageLayer returns the stage layer of e and adds the system that queues
// its picture. Call it before the first Update.
func NewStageLayer(e *game.Engine) *StageLayer {
	l := &StageLayer{e: e}
	e.AddExtract(backdropRunner{l})
	return l
}

// SetEffect draws the document through fx, a checked effect; nil draws it
// plainly.
func (l *StageLayer) SetEffect(fx *worldfile.Effect) {
	groups := l.e.Groups()
	if fx == nil {
		if l.set {
			groups.Remove(l.group)
			l.set = false
		}
		return
	}
	var shader gfx.ShaderHandle
	if fx.Shader != "" {
		shader = render.LoadShader(l.e.Assets().Global(), fx.Shader)
	}
	opts := worldmap.EffectGroup(fx, 0, worldmap.Stride-1, shader)
	if l.set {
		groups.Set(l.group, opts)
		return
	}
	l.group, l.set = groups.Add(opts), true
}

// SetBackdrop shows img behind the document, scaled to fill the view; nil
// takes it away.
func (l *StageLayer) SetBackdrop(img image.Image) {
	l.e.Canvases().Free(l.backdrop)
	l.backdrop = render.CanvasID{}
	if img != nil && !img.Bounds().Empty() {
		l.backdrop = l.e.Canvases().NewFromImage(img)
	}
}

// backdropRunner queues the picture below every layer of the document.
type backdropRunner struct{ l *StageLayer }

func (r backdropRunner) Run(ctx *system.Context) {
	l, w := r.l, ctx.World
	if l.backdrop.IsZero() {
		return
	}
	size, view := l.e.Canvases().Size(l.backdrop), ecs.GetResource[extract.Screen](w).Size
	scale := max(float32(view.X)/float32(size.X), float32(view.Y)/float32(size.Y))
	ecs.GetResource[render.Queue](w).Push(render.Item{
		Kind: render.KindCanvas, Layer: math.MinInt16, Space: render.ScreenSpace, Canvas: l.backdrop,
		Pos:    gfx.Vec2{X: float32(view.X) / 2, Y: float32(view.Y) / 2},
		Origin: gfx.Vec2{X: 0.5, Y: 0.5}, Scale: gfx.Vec2{X: scale, Y: scale},
	})
}
