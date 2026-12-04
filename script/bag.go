package script

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/weakpixel/engine/goscript"
)

// MarshalJSON writes the bag as a JSON object. It fails on a value that is
// not plain data (a function, a struct, a host value) or a key that is not
// a string, naming the key.
func (b Bag) MarshalJSON() ([]byte, error) {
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
// become ints, other numbers floats, arrays lists, objects dicts.
func (b *Bag) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	if raw == nil {
		*b = NewBag(nil)
		return nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return errors.New("script: a bag must be a JSON object")
	}
	v, err := fromJSON(m)
	if err != nil {
		return err
	}
	d, _ := v.AsDict()
	*b = NewBag(d)
	return nil
}

// fromJSON converts a value decoded with UseNumber to a script value.
// Object keys keep the order encoding/json gives them (sorted), so loading
// is deterministic.
func fromJSON(x any) (goscript.Value, error) {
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
			v, err := fromJSON(it)
			if err != nil {
				return goscript.Nil(), err
			}
			l.Append(v)
		}
		return l.Value(), nil
	case map[string]any:
		d := goscript.NewDict()
		for _, k := range slices.Sorted(maps.Keys(x)) {
			v, err := fromJSON(x[k])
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
		return fmt.Errorf("script: %s: a %s is not plain data", path, v.Kind())
	}
	return nil
}
