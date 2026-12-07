package game

import (
	"strings"
	"testing"
	"time"
)

// TestRunnerTimingWindows: samples sum per window, a new window keeps the
// previous one readable, and an older window reads as zero.
func TestRunnerTimingWindows(t *testing.T) {
	var rt runnerTiming
	ms := time.Millisecond
	rt.add(1*ms, 1)
	rt.add(3*ms, 1)
	tests := []struct {
		name    string
		add     time.Duration
		addWin  uint64
		read    uint64
		sum, mx time.Duration
		n       int
	}{
		{"current window", 0, 0, 1, 4 * ms, 3 * ms, 2},
		{"no window", 0, 0, 0, 0, 0, 0},
		{"previous after a new sample", 2 * ms, 2, 1, 4 * ms, 3 * ms, 2},
		{"new window", 0, 0, 2, 2 * ms, 2 * ms, 1},
		{"skipped window", 5 * ms, 4, 3, 0, 0, 0},
		{"window before the skip", 0, 0, 2, 2 * ms, 2 * ms, 1},
		{"window too old", 0, 0, 1, 0, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.addWin > 0 {
				rt.add(tc.add, tc.addWin)
			}
			sum, mx, n := rt.closed(tc.read)
			if sum != tc.sum || mx != tc.mx || n != tc.n {
				t.Fatalf("closed(%d) = %v, %v, %d, want %v, %v, %d", tc.read, sum, mx, n, tc.sum, tc.mx, tc.n)
			}
		})
	}
}

// TestSchedStagesMatchGameStages: the game stages sit in the schedule's
// list under their own names, in order.
func TestSchedStagesMatchGameStages(t *testing.T) {
	for st := range numStages {
		if got := schedStages[2+int(st)]; got != st.String() {
			t.Errorf("schedStages[%d] = %q, want %q", 2+int(st), got, st.String())
		}
	}
}

// TestTimingPageOrder: offer keeps the slowest systems, slowest first, and
// leaves out systems that took no time.
func TestTimingPageOrder(t *testing.T) {
	var p timingPage
	for i, avg := range []int{3, 0, 9, 1, 7, 5, 2, 8, 4} {
		p.offer(timingRow{name: string(rune('a' + i)), avg: time.Duration(avg)})
	}
	var got []string
	for _, r := range p.top[:p.nTop] {
		got = append(got, r.name)
	}
	if want := "c h e f i a"; strings.Join(got, " ") != want {
		t.Fatalf("top = %v, want %s", got, want)
	}
}

// TestAppendTiming checks the page's text: header, Update and Draw, one
// line per stage and the slowest systems with their scene.
func TestAppendTiming(t *testing.T) {
	ms := time.Millisecond
	var p timingPage
	p.update = timingRow{name: "update", avg: 2310 * time.Microsecond, max: 4100 * time.Microsecond}
	p.draw = timingRow{name: "draw", avg: ms, max: 3 * ms}
	for i := range numSchedStages {
		p.stages[i] = timingRow{name: schedStages[i]}
	}
	p.stages[3].avg, p.stages[3].max = 2*ms, 3*ms
	p.other = timingRow{name: "other"}
	p.offer(timingRow{stage: "simulate", scene: "pause", name: "a very long system name that is cut", avg: ms, max: 2 * ms})
	p.offer(timingRow{stage: "input", name: "player input", avg: ms / 2, max: ms})

	got := string(appendTiming(nil, &p))
	lines := strings.Split(got, "\n")
	if n := 2 + 1 + numSchedStages + 1 + 1 + 2; len(lines) != n {
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), n, got)
	}
	want := map[int]string{
		0:                  "ms per tick, last 1s        avg    max",
		1:                  "update                     2.31   4.10",
		2:                  "draw (per frame)           1.00   3.00",
		6:                  "  simulate                 2.00   3.00",
		3 + numSchedStages: "  other                    0.00   0.00",
		4 + numSchedStages: "slowest systems",
		5 + numSchedStages: "simulate pause/a very lo   1.00   2.00",
		len(lines) - 1:     "input player input         0.50   1.00",
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d = %q, want %q", i, lines[i], w)
		}
	}

	var empty timingPage
	if got := string(appendTiming(nil, &empty)); !strings.HasSuffix(got, "slowest systems\n  none yet") {
		t.Errorf("empty page ends with %q", got[len(got)-30:])
	}
}

// TestTimingFindsSlowSystem: with the timing page on, a system that sleeps
// is the slowest one on the page, named as added and with its scene, and
// its stage is the slowest stage.
func TestTimingFindsSlowSystem(t *testing.T) {
	e := newCameraEngine(t, Config{StatsOverlay: StatsTiming})
	e.AddSystem(StageInput, "fast", func(*Context) {})
	s := NewScene("level", SceneOptions{UpdateBelow: true, InputBelow: true, DrawBelow: true})
	s.AddSystem(StageSimulate, "slow", func(*Context) { time.Sleep(time.Millisecond) })
	e.Push(s)
	update(t, e, 2*e.tps()+1) // two full windows, so one is closed

	var p timingPage
	e.gatherTiming(&p)
	if p.nTop == 0 || p.top[0].name != "slow" || p.top[0].scene != "level" || p.top[0].stage != "simulate" {
		t.Fatalf("slowest system = %+v, want level/slow in simulate", p.top[0])
	}
	if p.top[0].avg < time.Millisecond {
		t.Errorf("slow system average %v, want at least 1ms", p.top[0].avg)
	}
	slowest := 0
	for i, r := range p.stages {
		if r.avg > p.stages[slowest].avg {
			slowest = i
		}
	}
	if schedStages[slowest] != "simulate" {
		t.Errorf("slowest stage = %s, want simulate", schedStages[slowest])
	}
	if p.update.avg < p.stages[slowest].avg {
		t.Errorf("update average %v below its simulate stage %v", p.update.avg, p.stages[slowest].avg)
	}
}

// TestTimingOffRecordsNothing: without the timing page and the frame log,
// no window starts.
func TestTimingOffRecordsNothing(t *testing.T) {
	e := newCameraEngine(t, Config{StatsOverlay: StatsRender})
	e.AddSystem(StageSimulate, "probe", func(*Context) {})
	update(t, e, 3)
	if e.timing.on || e.timing.ticks != 0 || e.root.runners[StageSimulate][0].timing.n != 0 {
		t.Fatalf("timing recorded while off: on %v, ticks %d", e.timing.on, e.timing.ticks)
	}
	e.SetStatsOverlay(StatsTiming)
	update(t, e, 1)
	if e.timing.ticks != 1 || e.root.runners[StageSimulate][0].timing.n != 1 {
		t.Fatalf("timing not recorded after SetStatsOverlay(StatsTiming): ticks %d", e.timing.ticks)
	}
}

// TestAddSystemNames: a name is required.
func TestAddSystemNames(t *testing.T) {
	e := newCameraEngine(t, Config{})
	mustPanic(t, "game: AddSystem with an empty name", func() { e.AddSystem(StageInput, "", func(*Context) {}) })
	mustPanic(t, "game: AddSystem with an empty name", func() { NewScene("s", SceneOptions{}).AddRunner(StageInput, "", System(func(*Context) {})) })
	e.AddSystem(StageInput, "same", func(*Context) {})
	e.AddSystem(StageInput, "same", func(*Context) {}) // names need not be unique
}

// TestTimingTickNoAllocs: a tick that records timing, with scenes pushed,
// allocates nothing.
func TestTimingTickNoAllocs(t *testing.T) {
	e := newCameraEngine(t, Config{StatsOverlay: StatsTiming})
	e.AddSystem(StageSimulate, "probe", func(*Context) {})
	for _, name := range []string{"a", "b"} {
		s := NewScene(name, SceneOptions{UpdateBelow: true, InputBelow: true, DrawBelow: true})
		s.AddSystem(StageInput, "probe", func(*Context) {})
		s.AddSystem(StageSimulate, "probe", func(*Context) {})
		e.Push(s)
	}
	update(t, e, 3)
	if got := testing.AllocsPerRun(200, func() { e.Update() }); got > 0 {
		t.Fatalf("timed tick allocates %v", got)
	}
}
