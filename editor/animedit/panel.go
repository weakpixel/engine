package animedit

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/runtime/anim"
	"github.com/weakpixel/engine/formats/animfile"
	"github.com/weakpixel/engine/editor/toolshell"
)

// Panel is the panel of the tool as it is now, without the view section the
// shell adds: the tool puts it in at the place it wants (before the
// problems).
func (s *State) Panel(title string, view toolshell.Group) toolshell.State {
	p := toolshell.State{Title: title}
	if s.Stale != "" {
		p.Status = "document has errors: " + s.Stale
	}
	if s.File != nil && s.Sheet != nil && len(s.Sheet.Tags) > 0 {
		if s.ReadOnly {
			p.Groups = append(p.Groups, s.playbackSection(), s.exportSection())
		} else {
			p.Groups = append(p.Groups, s.playbackSection(), s.fileSection(), s.clipSection(), s.boxListSection())
			if sec, ok := s.boxSection(); ok {
				p.Groups = append(p.Groups, sec)
			}
		}
	}
	p.Groups = append(p.Groups, view)
	p.Problems = s.problems()
	return p
}

// The IDs of the playback group: the well-known controls of the
// preview.playback and anim.timeline capabilities
// (doc/design/tool-protocol.md), and the box list.
const (
	IDPlay  = "playback.play"
	IDTime  = "playback.time"
	IDClip  = "anim.clip"
	IDFrame = "anim.frame"
	IDFlip  = "anim.flip"
	IDTool  = "anim.tool"
	IDBox   = "anim.box"
)

// actions are the IDs of the tool's actions, which [State.Invoke] runs.
var actions = map[string]bool{
	IDPlay: true, "file.clearbody": true, "clip.add": true, "clip.cleardur": true,
	"box.delete": true, "box.copy": true, "box.extend": true,
}

func (s *State) tagNames() []string {
	names := make([]string, len(s.Sheet.Tags))
	for i, t := range s.Sheet.Tags {
		names[i] = t.Name
	}
	return names
}

// clipItems are the clips of the sheet as collection items. The ID is the
// tag name, or "#<index>" for a name that an earlier tag already has.
func (s *State) clipItems() []toolshell.Item {
	items := make([]toolshell.Item, len(s.Sheet.Tags))
	seen := map[string]bool{}
	for i, t := range s.Sheet.Tags {
		id := t.Name
		if seen[id] || id == "" {
			id = "#" + strconv.Itoa(i)
		}
		seen[t.Name] = true
		items[i] = toolshell.Item{ID: id, Label: t.Name}
	}
	return items
}

func fnum(f toolshell.Control) toolshell.Control { return f.WithDigits(0) }

func (s *State) playbackSection() toolshell.Group {
	n := s.NFrames()
	play := "Play"
	if s.Play.Playing {
		play = "Pause"
	}
	frame := fnum(toolshell.Number(IDFrame, "Frame", float64(s.Play.Frame))).Range(0, float64(max(n-1, 0)))
	clips := s.clipItems()
	sel := ""
	if s.Clip >= 0 && s.Clip < len(clips) {
		sel = clips[s.Clip].ID
	}
	fields := []toolshell.Control{
		toolshell.Collection(IDClip, "Clip", sel, clips),
		toolshell.Action(IDPlay, play).WithHint("Enter"),
		frame,
		toolshell.Readout(IDTime, "Time", fmt.Sprintf("%d ms of %d ms", s.Play.Time.Milliseconds(), s.timeline().Total.Milliseconds())),
		toolshell.Boolean(IDFlip, "Flip H", s.Flip),
	}
	if !s.ReadOnly {
		fields = append(fields, toolshell.EnumOf(IDTool, "Tool", int(s.Tool), toolOptions...))
	}
	return toolshell.Group{ID: "playback", Label: "Playback", Controls: fields}
}

// exportSection describes the Aseprite export of a read-only view.
func (s *State) exportSection() toolshell.Group {
	return toolshell.Group{ID: "export", Label: "Aseprite export", Controls: []toolshell.Control{
		toolshell.Readout("export.mode", "Mode", "read-only"),
		toolshell.Readout("export.frames", "Frames", fmt.Sprint(len(s.Sheet.Frames))),
		toolshell.Readout("export.clips", "Clips", fmt.Sprint(len(s.Sheet.Tags))),
	}}
}

func (s *State) fileSection() toolshell.Group {
	def := 0
	opts := append([]string{"(none)"}, s.tagNames()...)
	for i, t := range s.Sheet.Tags {
		if t.Name == s.File.DefaultClip {
			def = i + 1
		}
	}
	px, py := 0.0, 0.0
	if p := s.File.Pivot; p != nil {
		px, py = float64(p.X), float64(p.Y)
	}
	return toolshell.Group{ID: "file", Label: "File", Controls: []toolshell.Control{
		toolshell.Enum("file.default", "Default clip", def, opts...),
		toolshell.Boolean("file.haspivot", "Has pivot", s.File.Pivot != nil),
		fnum(toolshell.Number("file.px", "Pivot X", px)),
		fnum(toolshell.Number("file.py", "Pivot Y", py)),
		toolshell.Readout("file.body", "Body", fmt.Sprintf("%d rects", len(s.File.Body))),
		toolshell.Action("file.clearbody", "Clear body"),
	}}
}

func (s *State) clipSection() toolshell.Group {
	c := clipEntry(s.File, s.ClipName())
	var clip animfile.Clip
	if c != nil {
		clip = *c
	}
	loop := LoopSheet
	if clip.Loop != nil {
		loop = LoopOff
		if *clip.Loop {
			loop = LoopOn
		}
	}
	fps, speed := 0.0, 0.0
	if clip.FPS != nil {
		fps = float64(*clip.FPS)
	}
	if clip.Speed != nil {
		speed = *clip.Speed
	}
	px, py := 0.0, 0.0
	if clip.Pivot != nil {
		px, py = float64(clip.Pivot.X), float64(clip.Pivot.Y)
	}
	var dur float64
	if d := s.FrameDurationsMS(); s.Play.Frame < len(d) {
		dur = float64(d[s.Play.Frame])
	}
	listed := "yes"
	if c == nil {
		listed = "no (keeps the sheet's loop and timing)"
	}
	fields := []toolshell.Control{toolshell.Readout("clip.listed", "Listed in file", listed)}
	if c == nil {
		fields = append(fields, toolshell.Action("clip.add", "Add to file"))
	}
	// Without a pivot of its own the clip shows the definition's pivot, which
	// Set refuses to change here: the fields are read-only until Own pivot.
	pivotX, pivotY := fnum(toolshell.Number("clip.px", "Pivot X", px)), fnum(toolshell.Number("clip.py", "Pivot Y", py))
	if clip.Pivot == nil {
		pivotX, pivotY = pivotX.AsReadonly(), pivotY.AsReadonly()
	}
	fields = append(fields,
		toolshell.Enum("clip.loop", "Loop", loop, "Sheet", "Loop", "Once"),
		fnum(toolshell.Number("clip.fps", "FPS (0 = unset)", fps)),
		toolshell.Number("clip.speed", "Speed (0 = unset)", speed).WithDigits(2).WithStep(0.1),
		toolshell.Boolean("clip.ownpivot", "Own pivot", clip.Pivot != nil),
		pivotX, pivotY,
		fnum(toolshell.Number("clip.dur", "This frame (ms)", dur)),
		toolshell.Action("clip.cleardur", "Clear durations"),
	)
	return toolshell.Group{ID: "clip", Label: "Clip " + s.ClipName(), Controls: fields}
}

// boxLabel is the dropdown entry of a box.
func boxLabel(ref BoxRef, sh *animfile.Shape) string {
	if ref.Body {
		return fmt.Sprintf("body %d", ref.Index)
	}
	id := sh.ID
	if id == "" {
		id = "-"
	}
	frames := "all"
	if fr := sh.Frames; fr != nil {
		frames = fmt.Sprint(fr.From)
		if fr.To != nil {
			frames += ".." + fmt.Sprint(*fr.To)
		}
	}
	return fmt.Sprintf("%s %s %s", sh.Kind, id, frames)
}

// boxRefs lists the boxes of the shown clip in the dropdown's order: the body
// rects, then the shapes.
func (s *State) boxRefs() []BoxRef {
	var refs []BoxRef
	for i := range s.File.Body {
		refs = append(refs, BoxRef{Body: true, Index: i})
	}
	if c := clipEntry(s.File, s.ClipName()); c != nil {
		for i := range c.Shapes {
			refs = append(refs, BoxRef{Index: i})
		}
	}
	return refs
}

// boxItemID is the collection item ID of a box: "body/<i>" or "shape/<i>".
func boxItemID(r BoxRef) string {
	if r.Body {
		return "body/" + strconv.Itoa(r.Index)
	}
	return "shape/" + strconv.Itoa(r.Index)
}

// boxListSection is the group with the list of boxes of the shown clip.
func (s *State) boxListSection() toolshell.Group {
	refs := s.boxRefs()
	items := make([]toolshell.Item, len(refs))
	sel := ""
	c := clipEntry(s.File, s.ClipName())
	for i, r := range refs {
		var sh *animfile.Shape
		if !r.Body {
			sh = &c.Shapes[r.Index]
		}
		items[i] = toolshell.Item{ID: boxItemID(r), Label: boxLabel(r, sh)}
		if s.Sel != nil && *s.Sel == r {
			sel = items[i].ID
		}
	}
	return toolshell.Group{ID: "boxlist", Label: "Boxes", Controls: []toolshell.Control{
		toolshell.Collection(IDBox, "Box", sel, items),
	}}
}

// boxSection is the right section with the fields of the selected box; ok is
// false without a selection.
func (s *State) boxSection() (toolshell.Group, bool) {
	if s.Sel == nil {
		return toolshell.Group{}, false
	}
	fields := s.boxFields(clipEntry(s.File, s.ClipName()))
	if len(fields) == 0 {
		return toolshell.Group{}, false
	}
	return toolshell.Group{ID: "box", Label: "Box", Controls: fields}, true
}

func (s *State) boxFields(c *animfile.Clip) []toolshell.Control {
	r, err := rectOf(s.File, s.ClipName(), *s.Sel)
	if err != nil {
		return nil
	}
	var fields []toolshell.Control
	if !s.Sel.Body {
		sh := c.Shapes[s.Sel.Index]
		kind := 0
		if sh.Kind == KindHurt {
			kind = 1
		}
		all := sh.Frames == nil
		from, to, ranged := 0, 0, false
		if sh.Frames != nil {
			from = sh.Frames.From
			if sh.Frames.To != nil {
				to, ranged = *sh.Frames.To, true
			}
		}
		fields = append(fields,
			toolshell.Enum("box.kind", "Kind", kind, KindHit, KindHurt),
			toolshell.Text("box.id", "ID", sh.ID),
			toolshell.Boolean("box.all", "All frames", all),
			fnum(toolshell.Number("box.from", "From", float64(from))),
			toolshell.Boolean("box.range", "Range (to)", ranged),
			fnum(toolshell.Number("box.to", "To", float64(to))),
		)
	}
	fields = append(fields,
		fnum(toolshell.Number("box.x", "X", float64(r.X))),
		fnum(toolshell.Number("box.y", "Y", float64(r.Y))),
		fnum(toolshell.Number("box.w", "W", float64(r.W))),
		fnum(toolshell.Number("box.h", "H", float64(r.H))),
	)
	if !s.Sel.Body {
		fields = append(fields,
			toolshell.Action("box.copy", "Copy to this frame"),
			toolshell.Action("box.extend", "Extend to this frame"),
		)
	}
	return append(fields, toolshell.Action("box.delete", "Delete box"))
}

// problems lists the errors and warnings of the findings. Info findings
// need no change, so they are not problems and stay out of it.
func (s *State) problems() []toolshell.Problem {
	var out []toolshell.Problem
	for _, f := range s.Findings {
		switch f.Level {
		case animfile.LevelError:
			out = append(out, toolshell.Problem{Level: toolshell.LevelError, Message: f.Msg})
		case animfile.LevelWarn:
			out = append(out, toolshell.Problem{Level: toolshell.LevelWarning, Message: f.Msg})
		}
	}
	return out
}

// Invoke runs one of the tool's actions (see [toolshell.Tool.Invoke]).
func (s *State) Invoke(command string) error {
	if !actions[command] {
		return fmt.Errorf("anim: %w %s", toolshell.ErrUnknownCommand, command)
	}
	return s.apply(command, nil)
}

// Set applies a validated value (see [toolshell.Tool.Set]). It returns an
// error for a value the format refuses; the file is not written then.
func (s *State) Set(id string, v json.RawMessage) error {
	if actions[id] {
		return fmt.Errorf("anim: %s is an action", id)
	}
	return s.apply(id, v)
}

// apply applies a value or runs an action: one switch for both, since
// many change the same file.
func (s *State) apply(id string, v json.RawMessage) error {
	if !s.Ready() {
		return fmt.Errorf("nothing to edit: %s", s.noDocMessage())
	}
	num := func() (int, error) {
		var f float64
		if err := json.Unmarshal(v, &f); err != nil {
			return 0, fmt.Errorf("%s: %w", id, err)
		}
		return int(f), nil
	}
	flt := func() (float64, error) {
		var f float64
		err := json.Unmarshal(v, &f)
		return f, err
	}
	on := func() (bool, error) {
		var b bool
		err := json.Unmarshal(v, &b)
		return b, err
	}
	clip := s.ClipName()
	switch id {
	case IDClip:
		var sel string
		if err := json.Unmarshal(v, &sel); err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		for i, it := range s.clipItems() {
			if it.ID == sel {
				s.SelectClip(i)
			}
		}
		return nil
	case IDPlay:
		if s.Play.Playing {
			s.Play.Playing = false
		} else {
			s.Play.Playing = true
			if c := s.timeline(); c.Loop == anim.Once && s.Play.Time >= c.Total {
				s.Play.Seek(c, 0) // a finished once clip restarts
			}
		}
		return nil
	case IDFrame:
		n, err := num()
		if err != nil {
			return err
		}
		s.Play.Playing = false
		s.Play.Seek(s.timeline(), n)
		return nil
	case IDFlip:
		b, err := on()
		s.Flip = b
		return err
	case IDTool:
		n, err := num()
		if err != nil {
			return err
		}
		s.Tool = ToolKind(max(0, min(n, len(toolOptions)-1)))
		return nil
	case IDBox:
		var sel string
		if err := json.Unmarshal(v, &sel); err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		s.Sel = nil
		for _, r := range s.boxRefs() {
			if boxItemID(r) == sel {
				s.Sel = &r
			}
		}
		return nil
	}

	// Everything below writes the file.
	if strings.HasPrefix(id, "box.") && s.Sel == nil {
		return nil
	}
	switch id {
	case "file.default":
		n, err := num()
		if err != nil {
			return err
		}
		name := ""
		if n > 0 && n <= len(s.Sheet.Tags) {
			name = s.Sheet.Tags[n-1].Name
		}
		return s.do(func(f *animfile.File) error { return SetDefaultClip(f, name) })
	case "file.haspivot":
		b, err := on()
		if err != nil {
			return err
		}
		var p *animfile.Point
		if b {
			p = &animfile.Point{}
		}
		return s.do(func(f *animfile.File) error { return SetFilePivot(f, p) })
	case "file.px", "file.py":
		n, err := num()
		if err != nil {
			return err
		}
		return s.do(func(f *animfile.File) error {
			if f.Pivot == nil {
				return fmt.Errorf("the file has no pivot: tick Has pivot first")
			}
			p := *f.Pivot
			setCoord(&p, id == "file.px", n)
			return SetFilePivot(f, &p)
		})
	case "file.clearbody":
		return s.do(ClearBody)
	case "clip.add":
		return s.do(func(f *animfile.File) error { return AddClipEntry(f, clip) })
	case "clip.loop":
		n, err := num()
		if err != nil {
			return err
		}
		return s.do(func(f *animfile.File) error { return SetLoop(f, clip, n) })
	case "clip.fps":
		n, err := num()
		if err != nil {
			return err
		}
		return s.do(func(f *animfile.File) error { return SetFPS(f, clip, n) })
	case "clip.speed":
		x, err := flt()
		if err != nil {
			return err
		}
		return s.do(func(f *animfile.File) error { return SetSpeed(f, clip, x) })
	case "clip.ownpivot":
		b, err := on()
		if err != nil {
			return err
		}
		var p *animfile.Point
		if b {
			cur := animfile.Point{}
			if fp := s.File.Pivot; fp != nil {
				cur = *fp
			}
			p = &cur
		}
		return s.do(func(f *animfile.File) error { return SetClipPivot(f, clip, p) })
	case "clip.px", "clip.py":
		n, err := num()
		if err != nil {
			return err
		}
		return s.do(func(f *animfile.File) error {
			c := clipEntry(f, clip)
			if c == nil || c.Pivot == nil {
				return fmt.Errorf("the clip has no pivot of its own: tick Own pivot first")
			}
			p := *c.Pivot
			setCoord(&p, id == "clip.px", n)
			return SetClipPivot(f, clip, &p)
		})
	case "clip.dur":
		n, err := num()
		if err != nil {
			return err
		}
		cur, frame := s.FrameDurationsMS(), s.Play.Frame
		return s.do(func(f *animfile.File) error { return SetFrameDuration(f, clip, cur, frame, n) })
	case "clip.cleardur":
		return s.do(func(f *animfile.File) error { return ClearDurations(f, clip) })
	}
	return s.setBox(id, num, on, v)
}

func setCoord(p *animfile.Point, x bool, n int) {
	if x {
		p.X = int32(n)
	} else {
		p.Y = int32(n)
	}
}

func (s *State) noDocMessage() string {
	switch {
	case s.File == nil:
		return "no document"
	case s.Sheet == nil:
		return "no sheet"
	}
	return "the sheet has no tags"
}

// setBox handles the controls of the selected box.
func (s *State) setBox(id string, num func() (int, error), on func() (bool, error), v json.RawMessage) error {
	if !strings.HasPrefix(id, "box.") {
		return fmt.Errorf("unknown control %q", id)
	}
	ref, clip, frame := *s.Sel, s.ClipName(), s.Play.Frame
	rect := func(set func(r *animfile.Rect, n int32)) error {
		n, err := num()
		if err != nil {
			return err
		}
		p, err := rectOf(s.File, clip, ref)
		if err != nil {
			return err
		}
		r := *p
		set(&r, int32(n))
		return s.do(func(f *animfile.File) error { return SetBoxRect(f, clip, ref, r) })
	}
	frames := func(mod func(all *bool, from *int, to **int)) error {
		sh, err := shapeOf(s.File, clip, ref)
		if err != nil {
			return err
		}
		all, from, to := sh.Frames == nil, 0, (*int)(nil)
		if sh.Frames != nil {
			from = sh.Frames.From
			if sh.Frames.To != nil {
				t := *sh.Frames.To
				to = &t
			}
		}
		mod(&all, &from, &to)
		return s.do(func(f *animfile.File) error { return SetShapeFrames(f, clip, ref, all, from, to) })
	}
	switch id {
	case "box.x":
		return rect(func(r *animfile.Rect, n int32) { r.X = n })
	case "box.y":
		return rect(func(r *animfile.Rect, n int32) { r.Y = n })
	case "box.w":
		return rect(func(r *animfile.Rect, n int32) { r.W = n })
	case "box.h":
		return rect(func(r *animfile.Rect, n int32) { r.H = n })
	case "box.delete":
		return s.DeleteSelected()
	case "box.kind":
		n, err := num()
		if err != nil {
			return err
		}
		kind := KindHit
		if n == 1 {
			kind = KindHurt
		}
		return s.do(func(f *animfile.File) error { return SetShapeKind(f, clip, ref, kind) })
	case "box.id":
		var text string
		if err := json.Unmarshal(v, &text); err != nil {
			return err
		}
		return s.do(func(f *animfile.File) error { return SetShapeID(f, clip, ref, text) })
	case "box.all":
		b, err := on()
		if err != nil {
			return err
		}
		return frames(func(all *bool, from *int, _ **int) {
			*all = b
			if !b && *from == 0 {
				*from = frame
			}
		})
	case "box.from":
		n, err := num()
		if err != nil {
			return err
		}
		return frames(func(all *bool, from *int, _ **int) { *all, *from = false, n })
	case "box.range":
		b, err := on()
		if err != nil {
			return err
		}
		return frames(func(all *bool, from *int, to **int) {
			*all = false
			if !b {
				*to = nil
			} else if *to == nil {
				t := *from
				*to = &t
			}
		})
	case "box.to":
		n, err := num()
		if err != nil {
			return err
		}
		return frames(func(all *bool, _ *int, to **int) { *all = false; *to = &n })
	case "box.copy":
		var made BoxRef
		err := s.do(func(f *animfile.File) (err error) {
			made, err = CopyToFrame(f, clip, ref, frame)
			return err
		})
		if err == nil {
			s.Sel = &made
		}
		return err
	case "box.extend":
		return s.do(func(f *animfile.File) error { return ExtendToFrame(f, clip, ref, frame) })
	}
	return fmt.Errorf("unknown control %q", id)
}
