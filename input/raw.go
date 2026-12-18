package input

// Raw reads: the keys, mouse buttons, pad buttons and touches of the
// current tick, their edges against the previous tick and for how many ticks
// they have been held. They read the router's frame, not the device, so a
// tool's input filter, window blur, recordings and replays all apply to
// them, like they do to actions. Gameplay should read actions; these are for
// debug keys, "press any key" prompts, tools and prototypes.
//
// Everything here is 0 allocs: the counters are fixed arrays updated once per
// tick by [Router.Update].

// rawHeld counts, per control, the consecutive ticks it has been down: 0 is
// up, 1 is the tick it went down. Ebiten's inpututil durations count the
// same way, and counting ticks keeps replays exact.
type rawHeld struct {
	keys    [numKeys]uint32
	mouse   [numMouseButtons]uint32
	pads    [MaxPads][PadButtonCount]uint32
	padDev  [MaxPads]DeviceID // the device each pads row counts; a different device resets the row
	touchID [MaxTouches]int32
	touches [MaxTouches]uint32 // consecutive ticks the touch has been down; 0 marks a free slot
}

// update advances the counters with the (blurred) frame f. Pad rows are
// matched by device ID, not by slot, because a disconnect shifts the slots
// of the pads behind it and their counts must not move onto another pad.
func (h *rawHeld) update(f *Frame) {
	for k := Key(1); k < numKeys; k++ {
		if f.Keys.Has(k) {
			h.keys[k]++
		} else {
			h.keys[k] = 0
		}
	}
	for b := range numMouseButtons {
		if f.Mouse.Down(b) {
			h.mouse[b]++
		} else {
			h.mouse[b] = 0
		}
	}
	h.updatePads(f)
	h.updateTouches(f)
}

func (h *rawHeld) updatePads(f *Frame) {
	var rows [MaxPads][PadButtonCount]uint32
	var devs [MaxPads]DeviceID
	for i := range f.Pads[:f.NPads] {
		p := &f.Pads[i]
		devs[i] = p.Device
		old := h.row(p.Device)
		for b := range PadButtonCount {
			if p.Down(b) {
				rows[i][b] = 1
				if old != nil {
					rows[i][b] = old[b] + 1
				}
			}
		}
	}
	h.pads, h.padDev = rows, devs
}

// row returns the counters of the pad with device d, nil when it had none.
func (h *rawHeld) row(d DeviceID) *[PadButtonCount]uint32 {
	for i := range h.padDev {
		if h.padDev[i] == d && d != 0 {
			return &h.pads[i]
		}
	}
	return nil
}

func (h *rawHeld) updateTouches(f *Frame) {
	var ids [MaxTouches]int32
	var ticks [MaxTouches]uint32
	for i := range f.Touches[:f.NTouches] {
		id := f.Touches[i].ID
		ids[i], ticks[i] = id, 1
		for j := range h.touchID {
			if h.touches[j] > 0 && h.touchID[j] == id {
				ticks[i] = h.touches[j] + 1
				break
			}
		}
	}
	h.touchID, h.touches = ids, ticks
}

// padFrame returns the pad with device d in f, nil when it is not there.
func (f *Frame) padFrame(d DeviceID) *PadFrame {
	for i := range f.Pads[:f.NPads] {
		if f.Pads[i].Device == d {
			return &f.Pads[i]
		}
	}
	return nil
}

// touchFrame returns the touch with id in f, nil when it is not there.
func (f *Frame) touchFrame(id int32) *TouchFrame {
	for i := range f.Touches[:f.NTouches] {
		if f.Touches[i].ID == id {
			return &f.Touches[i]
		}
	}
	return nil
}

// Prev returns the raw frame of the previous tick. Before the second Update
// it is the zero frame.
func (r *Router) Prev() *Frame { return &r.prev }

// KeyDown reports whether key k is down this tick. An invalid key is up.
func (r *Router) KeyDown(k Key) bool { return r.frame.Keys.Has(k) }

// KeyJustPressed reports whether k went down this tick.
func (r *Router) KeyJustPressed(k Key) bool { return r.frame.Keys.Has(k) && !r.prev.Keys.Has(k) }

// KeyJustReleased reports whether k went up this tick.
func (r *Router) KeyJustReleased(k Key) bool { return !r.frame.Keys.Has(k) && r.prev.Keys.Has(k) }

// KeyTicks returns for how many ticks k has been down, 0 when it is up.
func (r *Router) KeyTicks(k Key) int {
	if k == 0 || k >= numKeys {
		return 0
	}
	return int(r.held.keys[k])
}

// MouseDown reports whether mouse button b is down this tick.
func (r *Router) MouseDown(b MouseButton) bool { return b < numMouseButtons && r.frame.Mouse.Down(b) }

// MouseJustPressed reports whether b went down this tick.
func (r *Router) MouseJustPressed(b MouseButton) bool {
	return b < numMouseButtons && r.frame.Mouse.Down(b) && !r.prev.Mouse.Down(b)
}

// MouseJustReleased reports whether b went up this tick.
func (r *Router) MouseJustReleased(b MouseButton) bool {
	return b < numMouseButtons && !r.frame.Mouse.Down(b) && r.prev.Mouse.Down(b)
}

// MouseTicks returns for how many ticks b has been down, 0 when it is up.
func (r *Router) MouseTicks(b MouseButton) int {
	if b >= numMouseButtons {
		return 0
	}
	return int(r.held.mouse[b])
}

// PadDown reports whether button b of the pad with device d is down. A pad
// that is not connected has every button up.
func (r *Router) PadDown(d DeviceID, b PadButton) bool {
	p := r.frame.padFrame(d)
	return p != nil && b < PadButtonCount && p.Down(b)
}

// PadJustPressed reports whether b went down this tick.
func (r *Router) PadJustPressed(d DeviceID, b PadButton) bool {
	if !r.PadDown(d, b) {
		return false
	}
	p := r.prev.padFrame(d)
	return p == nil || !p.Down(b)
}

// PadJustReleased reports whether b went up this tick, also when the pad
// disconnected while it was held.
func (r *Router) PadJustReleased(d DeviceID, b PadButton) bool {
	if b >= PadButtonCount || r.PadDown(d, b) {
		return false
	}
	p := r.prev.padFrame(d)
	return p != nil && p.Down(b)
}

// PadTicks returns for how many ticks b has been down, 0 when it is up.
func (r *Router) PadTicks(d DeviceID, b PadButton) int {
	if b >= PadButtonCount {
		return 0
	}
	if row := r.held.row(d); row != nil {
		return int(row[b])
	}
	return 0
}

// PadValue returns the analog value of button b of pad d: 0 or 1, and the
// trigger's 0..1 for PadLT and PadRT.
func (r *Router) PadValue(d DeviceID, b PadButton) float32 {
	p := r.frame.padFrame(d)
	if p == nil || b >= PadButtonCount {
		return 0
	}
	switch b {
	case PadLT:
		return p.Triggers[0]
	case PadRT:
		return p.Triggers[1]
	}
	if p.Down(b) {
		return 1
	}
	return 0
}

// PadAxis returns stick axis a of pad d: 0 left X, 1 left Y, 2 right X, 3
// right Y, -1..1 with Y down positive; 0 for a missing pad or axis.
func (r *Router) PadAxis(d DeviceID, a int) float32 {
	p := r.frame.padFrame(d)
	if p == nil || a < 0 || a >= len(p.Axes) {
		return 0
	}
	return p.Axes[a]
}

// PadJustConnected reports whether pad d is in this tick's frame but was
// not in the previous one.
func (r *Router) PadJustConnected(d DeviceID) bool {
	return r.frame.padFrame(d) != nil && r.prev.padFrame(d) == nil
}

// PadJustDisconnected reports whether pad d was in the previous tick's frame
// and is gone.
func (r *Router) PadJustDisconnected(d DeviceID) bool {
	return r.frame.padFrame(d) == nil && r.prev.padFrame(d) != nil
}

// TouchDown reports whether the touch with id is active this tick.
func (r *Router) TouchDown(id int32) bool { return r.frame.touchFrame(id) != nil }

// TouchJustPressed reports whether the touch with id started this tick.
func (r *Router) TouchJustPressed(id int32) bool {
	return r.frame.touchFrame(id) != nil && r.prev.touchFrame(id) == nil
}

// TouchJustReleased reports whether the touch with id ended this tick.
func (r *Router) TouchJustReleased(id int32) bool {
	return r.frame.touchFrame(id) == nil && r.prev.touchFrame(id) != nil
}

// TouchTicks returns for how many ticks the touch with id has been down.
func (r *Router) TouchTicks(id int32) int {
	for j := range r.held.touchID {
		if r.held.touches[j] > 0 && r.held.touchID[j] == id {
			return int(r.held.touches[j])
		}
	}
	return 0
}

// TouchPos returns the position of the touch with id in logical pixels, and
// false when no such touch is active.
func (r *Router) TouchPos(id int32) (x, y float32, ok bool) {
	t := r.frame.touchFrame(id)
	if t == nil {
		return 0, 0, false
	}
	return t.X, t.Y, true
}

// PadStandard reports whether pad d is connected and has the standard
// layout, which the Pad* button and axis reads need.
func (r *Router) PadStandard(d DeviceID) bool {
	p := r.frame.padFrame(d)
	return p != nil && p.Standard
}

// PadWasConnected reports whether pad d was in the previous tick's frame.
func (r *Router) PadWasConnected(d DeviceID) bool { return r.prev.padFrame(d) != nil }

// TouchWasActive reports whether the touch with id was active in the
// previous tick's frame.
func (r *Router) TouchWasActive(id int32) bool { return r.prev.touchFrame(id) != nil }
