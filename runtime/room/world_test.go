package room

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// moments writes down what a director does, with fake world scripts.
type moments struct {
	*env
	log []string
	// ready is what WorldScripts.Ready returns.
	ready bool
	// enter runs in the script of a world that is entered, leave in the one
	// of a world that is left.
	enter, leave func(*game.Scene)
}

func (m *moments) note(format string, args ...any) {
	m.log = append(m.log, fmt.Sprintf(format, args...))
}

func (m *moments) want(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(m.log, want) {
		t.Errorf("moments\n\t%s\nwant\n\t%s", strings.Join(m.log, "\n\t"), strings.Join(want, "\n\t"))
	}
	m.log = nil
}

// withScript is the world file f with a script.
func withScript(f *fstest.MapFile, script string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(strings.Replace(string(f.Data), `"tileSize"`, `"script":"`+script+`","tileSize"`, 1))}
}

// newMoments is the town of directFiles, with a script, and the caves with
// one of their own. No hero exists yet.
func newMoments(t *testing.T, change func(*Config)) *moments {
	t.Helper()
	m := &moments{ready: true}
	files := directFiles()
	files[townKey] = withScript(files[townKey], "town/lib/setup")
	files[cavesKey] = withScript(files[cavesKey], "caves/lib/setup")
	cfg := Config{
		OnLoad:       func(l *game.Room) { m.note("load %s", l.ID()) },
		OnUnload:     func(l *game.Room) { m.note("unload %s", l.ID()) },
		OnEnter:      func(ev Entered) { m.note("enter %s", ev.To) },
		OnLeave:      func(ev Left) { m.note("leave %s to %s", ev.From, ev.To) },
		OnEnterWorld: func(ev WorldEntered) { m.note("enter world %s from %q in %s", ev.To, ev.From, ev.Room) },
		OnLeaveWorld: func(ev WorldLeft) { m.note("leave world %s to %s", ev.From, ev.To) },
	}
	if change != nil {
		change(&cfg)
	}
	m.env = newEnvFiles(t, cfg, files)
	w := m.e.World()
	w.DeleteEntity(m.hero)
	ecs.SetResource(w, &WorldScripts{
		Ready: func(string) bool { return m.ready },
		Enter: func(s *game.Scene, lib string, ev WorldEntered) {
			m.note("script %s enters from %q on %q, base %s", lib, ev.From, ev.Spawn, m.e.WorldLayers().ID(0))
			if m.enter != nil {
				m.enter(s)
			}
		},
		Leave: func(s *game.Scene, lib string, ev WorldLeft) {
			m.note("script %s leaves to %s, %d heroes, base %s", lib, ev.To, count(m.rooms.travelers), m.e.WorldLayers().ID(0))
			if m.leave != nil {
				m.leave(s)
			}
		},
	})
	return m
}

// spawnLater queues an entity with a Transform, as a script does.
func (m *moments) spawnLater(s *game.Scene, values ...any) {
	system.CommandsOf(m.e.World()).Do(func(w *ecs.World) { s.Own(w.NewEntity(append(values, gfx.Transform{})...)) })
}

func (m *moments) goTo(t *testing.T, ok bool) {
	t.Helper()
	if !ok {
		t.Fatal("the director refused")
	}
	m.idle(t)
}

// TestWorldMoments is the order of every hook, for all the ways to a room.
func TestWorldMoments(t *testing.T) {
	m := newMoments(t, nil)
	cut := Seconds(0, 0)

	m.goTo(t, m.rooms.Start(townKey, "", ""))
	m.want(t, "load square",
		`enter world `+townKey+` from "" in square`, `script town/lib/setup enters from "" on "", base back`,
		"enter square")

	m.goTo(t, m.rooms.GoTo("inn", "door", cut))
	m.want(t, "load inn", "leave square to inn", "unload square", "enter inn")

	m.goTo(t, m.rooms.GoTo("", "bed", cut))
	m.want(t, "enter inn")

	m.goTo(t, m.rooms.GoTo("", "entry", InWorld(cavesKey), cut))
	m.want(t,
		"leave inn to hall", "leave world "+townKey+" to "+cavesKey, "script town/lib/setup leaves to "+cavesKey+", 1 heroes, base back",
		"load hall", "unload inn",
		`enter world `+cavesKey+` from "`+townKey+`" in hall`, `script caves/lib/setup enters from "`+townKey+`" on "entry", base actors`,
		"enter hall")

	m.goTo(t, m.rooms.RestartWorld("", "entry", cut))
	m.want(t,
		"leave hall to hall", "leave world "+cavesKey+" to "+cavesKey, "script caves/lib/setup leaves to "+cavesKey+", 0 heroes, base actors",
		"load hall", "unload hall",
		`enter world `+cavesKey+` from "`+cavesKey+`" in hall`, `script caves/lib/setup enters from "`+cavesKey+`" on "entry", base actors`,
		"enter hall")

	// The search for the hero runs no hook.
	m.goTo(t, m.rooms.GoTo("inn", "door", InWorld(townKey), cut))
	m.want(t,
		"leave hall to inn", "leave world "+cavesKey+" to "+townKey, "script caves/lib/setup leaves to "+townKey+", 0 heroes, base actors",
		"load inn", "unload hall",
		`enter world `+townKey+` from "`+cavesKey+`" in inn`, `script town/lib/setup enters from "`+cavesKey+`" on "door", base back`,
		"enter inn")
	if err := errors.Join(m.errs...); err != nil {
		t.Error(err)
	}

	for _, to := range []Place{{"no/no.world.json", ""}, {cavesKey, "attic"}} {
		m.goTo(t, m.rooms.GoTo(to.Room, "", InWorld(to.World), cut))
		m.want(t)
		if len(m.errs) != 1 || m.rooms.World() != townKey || m.rooms.Room() != "inn" || count(m.rooms.travelers) != 1 {
			t.Errorf("after a failed change: %v, in %s of %s with %d heroes", m.errs, m.rooms.Room(), m.rooms.World(), count(m.rooms.travelers))
		}
		m.errs = nil
	}
}

// TestWorldStartsEmpty goes back and forth between two worlds, whose scripts
// spawn, and counts what is alive.
func TestWorldStartsEmpty(t *testing.T) {
	m := newMoments(t, nil)
	w := m.e.World()
	alive := func() (n int) {
		for range ecs.NewView1[gfx.Transform](w).Each() {
			n++
		}
		return n
	}
	m.enter = func(s *game.Scene) { m.spawnLater(s, Traveler{}) }
	// Too late for the old world, and not for the new one.
	m.leave = func(s *game.Scene) { m.spawnLater(s) }
	var counts [2][]int
	for i := range 20 {
		to := [2]string{townKey, cavesKey}[i%2]
		room := [2]string{"inn", "hall"}[i%2]
		m.goTo(t, m.rooms.GoTo(room, "", InWorld(to), Seconds(0, 0)))
		if n := count(m.rooms.travelers); n != 1 {
			t.Fatalf("change %d: %d heroes", i, n)
		}
		counts[i%2] = append(counts[i%2], alive())
		// What a game makes while it runs: a pet on the hero, and a shot
		// that is still queued when the world ends.
		for hero := range m.rooms.travelers.Each() {
			pet := ecs.NewEntity2(w, gfx.Transform{}, hierarchy.Parent{Entity: hero})
			ecs.NewEntity2(w, gfx.Transform{}, hierarchy.Parent{Entity: pet})
			break
		}
		m.spawnLater(m.e.Root())
	}
	for i, c := range counts {
		if slices.Min(c) != slices.Max(c) {
			t.Errorf("world %d: %v entities", i, c)
		}
	}
	if err := errors.Join(m.errs...); err != nil {
		t.Error(err)
	}
}

// TestHeroOfWorldGoes: a hero placed in a room of a world stays there, also
// after it has walked through other rooms, with what hangs on it.
func TestHeroOfWorldGoes(t *testing.T) {
	m := newMoments(t, nil)
	m.goTo(t, m.rooms.Start(townKey, "square", ""))
	m.goTo(t, m.rooms.GoTo("inn", "door"))
	m.goTo(t, m.rooms.GoTo("well", ""))
	if n := count(m.rooms.travelers); n != 1 {
		t.Fatalf("%d heroes in the well", n)
	}
	m.goTo(t, m.rooms.GoTo("", "", InWorld(cavesKey)))
	if n := count(m.rooms.travelers); n != 0 {
		t.Errorf("%d heroes of the town in the caves", n)
	}
	m.goTo(t, m.rooms.RestartWorld("", ""))
	m.goTo(t, m.rooms.GoTo("well", "", InWorld(townKey)))
	if n := count(m.rooms.travelers); n != 1 {
		t.Errorf("%d heroes back in the town", n)
	}
	m.goTo(t, m.rooms.RestartWorld("square", ""))
	if n := count(m.rooms.travelers); n != 1 {
		t.Errorf("%d heroes after a restart in the hero's room", n)
	}
	for _, c := range m.rooms.travelers.Each() {
		if tr, _ := c.Unpack(); tr.Pos != (gfx.Vec2{X: 20, Y: 20}) {
			t.Errorf("hero at %v, want where the room places it", tr.Pos)
		}
	}
}

// TestScriptHeroArrives: a hero that Enter spawns is placed also without a
// spawn name, and no hero is looked for.
func TestScriptHeroArrives(t *testing.T) {
	m := newMoments(t, nil)
	m.enter = func(s *game.Scene) { m.spawnLater(s, Traveler{}) }
	for spawn, want := range map[string]gfx.Vec2{"": {X: 210, Y: 30}, "bed": {X: 240, Y: 30}} {
		m.goTo(t, m.rooms.GoTo("inn", spawn, InWorld(townKey)))
		n := 0
		for _, c := range m.rooms.travelers.Each() {
			if tr, _ := c.Unpack(); tr.Pos != want {
				t.Errorf("spawn %q: hero at %v, want %v", spawn, tr.Pos, want)
			}
			n++
		}
		if n != 1 {
			t.Errorf("spawn %q: %d heroes", spawn, n)
		}
		m.goTo(t, m.rooms.GoTo("", "", InWorld(cavesKey)))
	}
}

// TestWorldWaitsForScript: the old world stays, complete, until the script of
// the new one is loaded.
func TestWorldWaitsForScript(t *testing.T) {
	m := newMoments(t, nil)
	m.goTo(t, m.rooms.Start(townKey, "", ""))
	m.log, m.ready = nil, false
	m.rooms.GoTo("", "", InWorld(cavesKey), Seconds(0, 0))
	m.update(t, 20)
	m.want(t)
	if m.rooms.World() != townKey || count(m.rooms.travelers) != 1 || m.e.WorldLayers().ID(0) != "back" {
		t.Error("the old world went before the new one could start")
	}
	m.ready = true
	m.idle(t)
	if m.rooms.World() != cavesKey {
		t.Errorf("in %s", m.rooms.World())
	}
}

// TestWorldChangeUnderMenu: a change that a menu starts closes the menu, which
// freezes the director; a change of the room does not, and neither does the
// first world under a title.
func TestWorldChangeUnderMenu(t *testing.T) {
	m := newMoments(t, nil)
	title, pause := game.NewScene("title", game.SceneOptions{UpdateBelow: true}), game.NewScene("pause", game.SceneOptions{})
	m.e.Push(title)
	m.goTo(t, m.rooms.Start(townKey, "", ""))
	if m.e.Top() != title {
		t.Fatal("the first world closed the title")
	}
	m.e.Push(pause)
	m.update(t, 1)
	m.goTo(t, m.rooms.GoTo("", "", InWorld(cavesKey)))
	if m.rooms.World() != cavesKey || m.e.Top() != m.e.Root() {
		t.Errorf("in %s under %s", m.rooms.World(), m.e.Top().Name())
	}
}

// TestRestartResetsLayers: a restarted world draws as its file says.
func TestRestartResetsLayers(t *testing.T) {
	m := newMoments(t, nil)
	if m.rooms.RestartWorld("", "") {
		t.Error("restarted a world before the first one")
	}
	m.goTo(t, m.rooms.Start(townKey, "", ""))
	m.e.SetWorldLayerVisible("back", false)
	m.goTo(t, m.rooms.GoTo("inn", ""))
	if m.e.WorldLayerVisible("back") {
		t.Error("a room change reset the layer")
	}
	m.goTo(t, m.rooms.RestartWorld("", ""))
	if !m.e.WorldLayerVisible("back") {
		t.Error("the layer is hidden after a restart")
	}
}
