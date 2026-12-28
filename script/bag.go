package script

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/goscript"
)

// MarshalJSON writes the bag as a JSON object, an entity as
// {"$entity": {"ID": id, "Generation": gen}} (god maps it to an object id).
// It fails on a value that is not plain data or an entity (a function, a
// struct, another host value) or a key that is not a string, naming the
// key.
func (b Data) MarshalJSON() ([]byte, error) {
	if b.dict == nil {
		return []byte("{}"), nil
	}
	var buf bytes.Buffer
	if err := writeJSON(&buf, b.dict.Value(), "bag"); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// UnmarshalJSON reads a JSON object into a fresh dict: integral numbers
// become ints, other numbers floats, arrays lists, objects dicts, and
// {"$entity": {"ID": id, "Generation": gen}} entities, which become script
// values when a script first reads the bag.
func (b *Data) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	if raw == nil {
		*b = NewData(nil)
		return nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return errors.New("script: a bag must be a JSON object")
	}
	var refs bool
	v, err := fromJSON(m, &refs)
	if err != nil {
		return err
	}
	d, _ := v.AsDict()
	*b = NewData(d)
	b.refs = refs
	return nil
}

// fromJSON converts a value decoded with UseNumber to a script value.
// Object keys keep the order encoding/json gives them (sorted), so loading
// is deterministic.
// An entity becomes a placeholder and sets *refs.
func fromJSON(x any, refs *bool) (goscript.Value, error) {
	switch x := x.(type) {
	case nil:
		return goscript.Nil(), nil
	case bool:
		return goscript.Bool(x), nil
	case string:
		return goscript.String(x), nil
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return goscript.Int(i), nil
		}
		f, err := x.Float64()
		if err != nil {
			return goscript.Nil(), err
		}
		return goscript.Float(f), nil
	case float64:
		return goscript.Float(x), nil
	case []any:
		l := goscript.NewList()
		for _, it := range x {
			v, err := fromJSON(it, refs)
			if err != nil {
				return goscript.Nil(), err
			}
			l.Append(v)
		}
		return l.Value(), nil
	case map[string]any:
		if ref, ok := x[god.EntityRefKey]; ok && len(x) == 1 {
			e, err := bagEntity(ref)
			if err != nil {
				return goscript.Nil(), err
			}
			if e == (ecs.Entity{}) {
				return goscript.Nil(), nil
			}
			*refs = true
			return placeholderType.Make(entityBits(e)), nil
		}
		d := goscript.NewDict()
		for _, k := range slices.Sorted(maps.Keys(x)) {
			v, err := fromJSON(x[k], refs)
			if err != nil {
				return goscript.Nil(), err
			}
			d.Set(goscript.String(k), v)
		}
		return d.Value(), nil
	}
	return goscript.Nil(), fmt.Errorf("script: %T is not plain data", x)
}

// writeJSON writes v as JSON; path names it in errors ("bag.brain.state").
func writeJSON(buf *bytes.Buffer, v goscript.Value, path string) error {
	switch v.Kind() {
	case goscript.KindNil:
		buf.WriteString("null")
	case goscript.KindBool:
		b, _ := v.AsBool()
		buf.WriteString(strconv.FormatBool(b))
	case goscript.KindInt:
		i, _ := v.AsInt()
		buf.WriteString(strconv.FormatInt(i, 10))
	case goscript.KindFloat:
		f, _ := v.AsFloat()
		out, err := json.Marshal(f)
		if err != nil {
			return fmt.Errorf("script: %s: %w", path, err)
		}
		buf.Write(out)
	case goscript.KindString:
		s, _ := v.AsString()
		out, _ := json.Marshal(s)
		buf.Write(out)
	case goscript.KindList:
		l, _ := v.AsList()
		buf.WriteByte('[')
		for i, it := range l.All() {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeJSON(buf, it, path+"["+strconv.Itoa(i)+"]"); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case goscript.KindDict:
		d, _ := v.AsDict()
		buf.WriteByte('{')
		first := true
		for k, it := range d.All() {
			ks, ok := k.AsString()
			if !ok {
				return fmt.Errorf("script: %s: key %s is not a string", path, k)
			}
			if !first {
				buf.WriteByte(',')
			}
			first = false
			out, _ := json.Marshal(ks)
			buf.Write(out)
			buf.WriteByte(':')
			if err := writeJSON(buf, it, path+"."+ks); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		bits, ok := bagEntityBits(v)
		if !ok {
			return fmt.Errorf("script: %s: a %s is not plain data", path, kindName(v))
		}
		e := ecs.Entity{ID: ecs.EntityID(uint32(bits)), Generation: uint32(bits >> 32)}
		fmt.Fprintf(buf, `{"%s":{"ID":%d,"Generation":%d}}`, god.EntityRefKey, e.ID, e.Generation)
	}
	return nil
}

// placeholderType holds an entity a decoded bag read, until the runtime
// that reads the bag swaps in its own Entity value (resolveBagRefs). It is
// registered once, process-wide, through an environment that is thrown
// away: no script names it.
var placeholderType = &goscript.Type{Name: "script.bagEntity", Inline: true}

func init() { goscript.NewEnv().FieldType(placeholderType) }

func entityBits(e ecs.Entity) uint64 { return uint64(e.ID) | uint64(e.Generation)<<32 }

// bagEntityBits returns the bits of an entity in a bag: a runtime's Entity
// value (every runtime's Entity type is an inline type named Entity) or a
// placeholder.
func bagEntityBits(v goscript.Value) (uint64, bool) {
	t, ok := goscript.HostTypeOf(v)
	if !ok || !t.Inline || (t.Name != "Entity" && t != placeholderType) {
		return 0, false
	}
	return t.Bits(v)
}

// bagEntity reads the ref of {"$entity": ref} as Data.MarshalJSON writes it.
func bagEntity(ref any) (ecs.Entity, error) {
	if ref == nil {
		return ecs.Entity{}, nil
	}
	m, ok := ref.(map[string]any)
	id, okID := m["ID"].(json.Number)
	gen, okGen := m["Generation"].(json.Number)
	if !ok || !okID || !okGen || len(m) != 2 {
		return ecs.Entity{}, fmt.Errorf("script: a bag entity must be {\"ID\": n, \"Generation\": g} (inside a document, an object id)")
	}
	i, err1 := strconv.ParseUint(string(id), 10, 32)
	g, err2 := strconv.ParseUint(string(gen), 10, 32)
	if err1 != nil || err2 != nil {
		return ecs.Entity{}, fmt.Errorf("script: bag entity %s:%s is out of range", id, gen)
	}
	return ecs.Entity{ID: ecs.EntityID(i), Generation: uint32(g)}, nil
}

// resolveBagRefs replaces the placeholders in d, at any depth, with
// entities of the runtime's Entity type.
func (rt *Runtime) resolveBagRefs(v goscript.Value) goscript.Value {
	if bits, ok := placeholderType.Bits(v); ok {
		return rt.entityType.Make(bits)
	}
	if l, ok := v.AsList(); ok {
		for i := range l.Len() {
			l.Set(i, rt.resolveBagRefs(l.At(i)))
		}
	}
	if d, ok := v.AsDict(); ok {
		var keys []goscript.Value
		for k := range d.All() {
			keys = append(keys, k)
		}
		for _, k := range keys {
			it, _ := d.Get(k)
			d.Set(k, rt.resolveBagRefs(it))
		}
	}
	return v
}
