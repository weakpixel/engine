package game

import (
	"strconv"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/render"
)

// timingTop is how many of the slowest game systems the timing page lists.
const timingTop = 6

// timingNameWidth is the width of the name column of the timing page, in
// characters; longer names are cut.
const timingNameWidth = 24

// timingRow is one line of the timing page: a label, and the average per
// tick (per Draw for the draw row) and the worst sample of the last window.
type timingRow struct {
	stage string // the game stage of a system row
	scene string // the scene of a system row, "" for the root
	name  string
	avg   time.Duration
	max   time.Duration
}

// timingPage holds the numbers of the timing page, gathered from the last
// finished window. It is a value with fixed arrays, so gathering it
// allocates nothing.
type timingPage struct {
	update, draw timingRow
	stages       [numSchedStages]timingRow
	other        timingRow
	// top are the slowest game systems, slowest first; nTop are used.
	top  [timingTop]timingRow
	nTop int
}

// timingPanel draws the timing page.
type timingPanel struct {
	panel render.TextPanel
	page  timingPage
	buf   []byte
}

// drawTimingPage draws the StatsTiming page onto screen.
func (e *Engine) drawTimingPage(screen *ebiten.Image) {
	p := &e.timingText
	e.gatherTiming(&p.page)
	p.buf = appendTiming(p.buf[:0], &p.page)
	p.panel.Draw(screen, p.buf)
}

// gatherTiming fills page from the window before the current one.
func (e *Engine) gatherTiming(page *timingPage) {
	t := &e.timing
	w := max(t.window, 1) - 1 // the last finished window; 0 (none) during the first
	ticks := t.windowLen
	perTick := func(rt *runnerTiming) (avg, mx time.Duration) {
		sum, mx, _ := rt.closed(w)
		if ticks == 0 {
			return 0, mx
		}
		return sum / time.Duration(ticks), mx
	}
	page.update = timingRow{name: "update"}
	page.update.avg, page.update.max = perTick(&t.updateTiming)
	page.draw = timingRow{name: "draw"}
	if sum, mx, n := t.drawTiming.closed(w); n > 0 {
		page.draw.avg, page.draw.max = sum/time.Duration(n), mx
	}
	for i := range numSchedStages {
		page.stages[i] = timingRow{name: schedStages[i]}
		page.stages[i].avg, page.stages[i].max = perTick(&t.stageTiming[i])
	}
	page.other = timingRow{name: "other"}
	page.other.avg, page.other.max = perTick(&t.otherTiming)

	page.nTop = 0
	for st, sr := range e.stageRunners {
		if sr == nil {
			continue
		}
		for _, er := range sr.engine {
			avg, mx := perTick(&er.timing)
			page.offer(timingRow{stage: stageNames[st], name: er.name, avg: avg, max: mx})
		}
	}
	for _, sc := range e.stack {
		scene := sc.name
		if sc == e.root {
			scene = ""
		}
		for st := range numStages {
			for _, r := range sc.runners[st] {
				avg, mx := perTick(&r.timing)
				page.offer(timingRow{stage: stageNames[st], scene: scene, name: r.name, avg: avg, max: mx})
			}
		}
	}
}

// offer puts row into the top list if it is among the slowest by average.
// Rows that took no time are left out.
func (p *timingPage) offer(row timingRow) {
	if row.avg <= 0 && row.max <= 0 {
		return
	}
	i := p.nTop
	for i > 0 && slower(row, p.top[i-1]) {
		i--
	}
	if i >= timingTop {
		return
	}
	if p.nTop < timingTop {
		p.nTop++
	}
	copy(p.top[i+1:p.nTop], p.top[i:p.nTop-1])
	p.top[i] = row
}

// slower orders rows by average, then by worst tick.
func slower(a, b timingRow) bool {
	if a.avg != b.avg {
		return a.avg > b.avg
	}
	return a.max > b.max
}

// appendTiming appends the text of the timing page to buf: about 20 lines
// of at most 50 characters, so it fits a 640x360 screen in the debug font.
// It is separate from drawing so the text is tested without a display.
//
//	ms per tick, last 1s      avg    max
//	update                   2.31   4.10
//	draw                     1.02   3.40
//	assets                   0.05   0.30
//	...
//	slowest systems
//	simulate pause/enemies   0.80   1.20
func appendTiming(buf []byte, p *timingPage) []byte {
	buf = appendTimingCols(buf, "ms per tick, last 1s", "avg", "max")
	buf = appendTimingRow(buf, p.update.name, p.update)
	buf = appendTimingRow(buf, "draw (per frame)", p.draw)
	for _, r := range p.stages {
		buf = appendTimingRow(buf, "  "+r.name, r)
	}
	buf = appendTimingRow(buf, "  "+p.other.name, p.other)
	buf = append(buf, "slowest systems\n"...)
	if p.nTop == 0 {
		buf = append(buf, "  none yet\n"...)
	}
	for _, r := range p.top[:p.nTop] {
		buf = appendTimingRow(buf, systemLabel(r), r)
	}
	return buf[:len(buf)-1] // no newline after the last line
}

// systemLabel is a system row's label: its stage, then scene/name.
func systemLabel(r timingRow) string {
	label := r.name
	if r.scene != "" {
		label = r.scene + "/" + label
	}
	return r.stage + " " + label
}

// appendTimingRow appends one line: label padded or cut to the name column,
// then the average and the maximum in milliseconds, and a newline.
func appendTimingRow(buf []byte, label string, r timingRow) []byte {
	return appendTimingCols(buf, label, msText(r.avg), msText(r.max))
}

// appendTimingCols appends label in the name column, then a and b right
// aligned in columns of 7, and a newline.
func appendTimingCols(buf []byte, label, a, b string) []byte {
	if len(label) > timingNameWidth {
		label = label[:timingNameWidth]
	}
	buf = append(buf, label...)
	buf = appendSpaces(buf, timingNameWidth-len(label))
	buf = appendSpaces(buf, 7-len(a))
	buf = append(buf, a...)
	buf = appendSpaces(buf, 7-len(b))
	buf = append(buf, b...)
	return append(buf, '\n')
}

func appendSpaces(buf []byte, n int) []byte {
	for range n {
		buf = append(buf, ' ')
	}
	return buf
}

// msText formats d in milliseconds with two decimals.
func msText(d time.Duration) string {
	return strconv.FormatFloat(float64(d)/float64(time.Millisecond), 'f', 2, 64)
}
