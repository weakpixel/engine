package api

import (
	"math"
	"math/rand/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/xmath"
)

// The math namespace works on script numbers (float64) and Vec2. Clamp,
// Min, Max and Abs on ints give floats; use the builtins min, max and abs
// to keep ints.

// mathLerp returns a + (b-a)*t.
//
// +script:export:ns=math,name=Lerp
func mathLerp(a, b, t float64) float64 { return a + (b-a)*t }

// mathInvLerp returns where v lies between a and b, 0 at a and 1 at b (0
// when a == b).
//
// +script:export:ns=math,name=InvLerp
func mathInvLerp(a, b, v float64) float64 {
	if a == b {
		return 0
	}
	return (v - a) / (b - a)
}

// mathClamp returns x limited to lo..hi.
//
// +script:export:ns=math,name=Clamp
func mathClamp(x, lo, hi float64) float64 { return max(lo, min(x, hi)) }

// +script:export:ns=math,name=Abs
func mathAbs(x float64) float64 { return math.Abs(x) }

// +script:export:ns=math,name=Min
func mathMin(a, b float64) float64 { return min(a, b) }

// +script:export:ns=math,name=Max
func mathMax(a, b float64) float64 { return max(a, b) }

// +script:export:ns=math,name=Sqrt
func mathSqrt(x float64) float64 { return math.Sqrt(x) }

// +script:export:ns=math,name=Pow
func mathPow(x, y float64) float64 { return math.Pow(x, y) }

// +script:export:ns=math,name=Sin
func mathSin(x float64) float64 { return math.Sin(x) }

// +script:export:ns=math,name=Cos
func mathCos(x float64) float64 { return math.Cos(x) }

// +script:export:ns=math,name=Atan2
func mathAtan2(y, x float64) float64 { return math.Atan2(y, x) }

// +script:export:ns=math,name=Floor
func mathFloor(x float64) float64 { return math.Floor(x) }

// +script:export:ns=math,name=Ceil
func mathCeil(x float64) float64 { return math.Ceil(x) }

// +script:export:ns=math,name=Round
func mathRound(x float64) float64 { return math.Round(x) }

// mathSign returns -1, 0 or 1.
//
// +script:export:ns=math,name=Sign
func mathSign(x float64) float64 {
	switch {
	case x < 0:
		return -1
	case x > 0:
		return 1
	}
	return 0
}

// mathDeg converts radians to degrees.
//
// +script:export:ns=math,name=Deg
func mathDeg(rad float64) float64 { return rad * 180 / math.Pi }

// mathRad converts degrees to radians.
//
// +script:export:ns=math,name=Rad
func mathRad(deg float64) float64 { return deg * math.Pi / 180 }

// mathLerpVec returns a + (b-a)*t for vectors.
//
// +script:export:ns=math,name=LerpVec
func mathLerpVec(a, b xmath.Vec2, t float32) xmath.Vec2 { return a.Lerp(b, t) }

// mathFromAngle returns the unit vector at angle a (radians).
//
// +script:export:ns=math,name=FromAngle
func mathFromAngle(a float32) xmath.Vec2 { return xmath.FromAngle(a) }

// The easing functions map t in 0..1 to 0..1; see xmath.Ease*.

// +script:export:ns=math,name=EaseLinear
func mathEaseLinear(t float32) float32 { return xmath.EaseLinear(t) }

// +script:export:ns=math,name=EaseInQuad
func mathEaseInQuad(t float32) float32 { return xmath.EaseInQuad(t) }

// +script:export:ns=math,name=EaseOutQuad
func mathEaseOutQuad(t float32) float32 { return xmath.EaseOutQuad(t) }

// +script:export:ns=math,name=EaseInOutQuad
func mathEaseInOutQuad(t float32) float32 { return xmath.EaseInOutQuad(t) }

// +script:export:ns=math,name=EaseInCubic
func mathEaseInCubic(t float32) float32 { return xmath.EaseInCubic(t) }

// +script:export:ns=math,name=EaseOutCubic
func mathEaseOutCubic(t float32) float32 { return xmath.EaseOutCubic(t) }

// +script:export:ns=math,name=EaseInOutCubic
func mathEaseInOutCubic(t float32) float32 { return xmath.EaseInOutCubic(t) }

// +script:export:ns=math,name=EaseInSine
func mathEaseInSine(t float32) float32 { return xmath.EaseInSine(t) }

// +script:export:ns=math,name=EaseOutSine
func mathEaseOutSine(t float32) float32 { return xmath.EaseOutSine(t) }

// +script:export:ns=math,name=EaseInOutSine
func mathEaseInOutSine(t float32) float32 { return xmath.EaseInOutSine(t) }

// +script:export:ns=math,name=EaseInExpo
func mathEaseInExpo(t float32) float32 { return xmath.EaseInExpo(t) }

// +script:export:ns=math,name=EaseOutExpo
func mathEaseOutExpo(t float32) float32 { return xmath.EaseOutExpo(t) }

// +script:export:ns=math,name=EaseInOutExpo
func mathEaseInOutExpo(t float32) float32 { return xmath.EaseInOutExpo(t) }

// +script:export:ns=math,name=EaseInBack
func mathEaseInBack(t float32) float32 { return xmath.EaseInBack(t) }

// +script:export:ns=math,name=EaseOutBack
func mathEaseOutBack(t float32) float32 { return xmath.EaseOutBack(t) }

// +script:export:ns=math,name=EaseInOutBack
func mathEaseInOutBack(t float32) float32 { return xmath.EaseInOutBack(t) }

// +script:export:ns=math,name=EaseInElastic
func mathEaseInElastic(t float32) float32 { return xmath.EaseInElastic(t) }

// +script:export:ns=math,name=EaseOutElastic
func mathEaseOutElastic(t float32) float32 { return xmath.EaseOutElastic(t) }

// +script:export:ns=math,name=EaseInBounce
func mathEaseInBounce(t float32) float32 { return xmath.EaseInBounce(t) }

// +script:export:ns=math,name=EaseOutBounce
func mathEaseOutBounce(t float32) float32 { return xmath.EaseOutBounce(t) }

// randSource is the random source of the math namespace: a world
// resource, so each engine has its own, seeded with 1 until math.Seed.
type randSource struct{ r *rand.Rand }

// random returns the world's random source.
func random(w *ecs.World) *rand.Rand {
	s := ecs.GetResourceOrNil[randSource](w)
	if s == nil {
		s = &randSource{rand.New(rand.NewPCG(1, 0))}
		ecs.SetResource(w, s)
	}
	return s.r
}

// mathSeed restarts the random numbers with seed, so a run can repeat.
//
// +script:export:ns=math,name=Seed
func mathSeed(ctx *game.Context, seed int64) {
	ecs.SetResource(ctx.World, &randSource{rand.New(rand.NewPCG(uint64(seed), 0))})
}

// mathRand returns a random float in 0..1 (1 excluded).
//
// +script:export:ns=math,name=Rand
func mathRand(ctx *game.Context) float64 { return random(ctx.World).Float64() }

// mathRandRange returns a random float in lo..hi (hi excluded).
//
// +script:export:ns=math,name=RandRange
func mathRandRange(ctx *game.Context, lo, hi float64) float64 {
	return lo + random(ctx.World).Float64()*(hi-lo)
}

// mathRandInt returns a random int in lo..hi, both included; lo when hi is
// below lo.
//
// +script:export:ns=math,name=RandInt
func mathRandInt(ctx *game.Context, lo, hi int64) int64 {
	if hi <= lo {
		return lo
	}
	return lo + random(ctx.World).Int64N(hi-lo+1)
}
