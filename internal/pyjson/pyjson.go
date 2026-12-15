// Package pyjson writes JSON the way Python's json.dumps(..., ensure_ascii=False) does: objects in their own key order
// (Obj), ", " and ": " between items when compact, and HTML characters left as they are. The pages put it into
// JSON-LD and code samples, where the exact form shows.
package pyjson

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// KV is one key of an Obj.
type KV struct {
	K string
	V any
}

// Obj is a JSON object that keeps its keys in order.
type Obj []KV

// Set adds or replaces a key.
func (o Obj) Set(k string, v any) Obj {
	for i := range o {
		if o[i].K == k {
			o[i].V = v
			return o
		}
	}
	return append(o, KV{k, v})
}

// MarshalJSON lets encoding/json write an Obj too (in order).
func (o Obj) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, kv := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(Quote(kv.K))
		b.WriteByte(':')
		v, err := Marshal(kv.V)
		if err != nil {
			return nil, err
		}
		b.Write(v)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

// Marshal is encoding/json without the HTML escapes.
func Marshal(v any) ([]byte, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return []byte(strings.TrimSuffix(b.String(), "\n")), nil
}

// Dumps is json.dumps(v, ensure_ascii=False).
func Dumps(v any) string {
	var b strings.Builder
	write(&b, v, -1, 0)
	return b.String()
}

// DumpsIndent is json.dumps(v, ensure_ascii=False, indent=n).
func DumpsIndent(v any, n int) string {
	var b strings.Builder
	write(&b, v, n, 0)
	return b.String()
}

// Quote is a JSON string as Python writes it with ensure_ascii=False.
func Quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 || r == utf8.RuneError {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func newline(b *strings.Builder, indent, depth int) {
	if indent >= 0 {
		b.WriteByte('\n')
		b.WriteString(strings.Repeat(" ", indent*depth))
	}
}

func write(b *strings.Builder, v any, indent, depth int) {
	sep, colon := ", ", ": "
	if indent >= 0 {
		sep = ","
	}
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case int:
		b.WriteString(strconv.Itoa(x))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e16 {
			b.WriteString(strconv.FormatFloat(x, 'f', 1, 64))
		} else {
			b.WriteString(strconv.FormatFloat(x, 'g', -1, 64))
		}
	case string:
		b.WriteString(Quote(x))
	case *string:
		if x == nil {
			b.WriteString("null")
		} else {
			b.WriteString(Quote(*x))
		}
	case Obj:
		if len(x) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteByte('{')
		for i, kv := range x {
			if i > 0 {
				b.WriteString(sep)
			}
			newline(b, indent, depth+1)
			b.WriteString(Quote(kv.K))
			b.WriteString(colon)
			write(b, kv.V, indent, depth+1)
		}
		newline(b, indent, depth)
		b.WriteByte('}')
	case map[string]string:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		o := Obj{}
		for _, k := range keys {
			o = append(o, KV{k, x[k]})
		}
		write(b, o, indent, depth)
	case []string:
		list := make([]any, len(x))
		for i := range x {
			list[i] = x[i]
		}
		write(b, list, indent, depth)
	case []any:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				b.WriteString(sep)
			}
			newline(b, indent, depth+1)
			write(b, item, indent, depth+1)
		}
		newline(b, indent, depth)
		b.WriteByte(']')
	default:
		// anything else: through encoding/json, then again through this writer for the layout
		raw, err := Marshal(x)
		if err != nil {
			b.WriteString("null")
			return
		}
		var generic any
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.UseNumber()
		if dec.Decode(&generic) != nil {
			b.Write(raw)
			return
		}
		write(b, ordered(raw, generic), indent, depth)
	}
}

// ordered turns a decoded value back into Obj/[]any, taking the key order from the raw JSON.
func ordered(raw []byte, generic any) any {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	v, err := readValue(dec)
	if err != nil {
		return generic
	}
	return v
}

func readValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := Obj{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := readValue(dec)
				if err != nil {
					return nil, err
				}
				o = append(o, KV{kt.(string), v})
			}
			_, err := dec.Token()
			return o, err
		case '[':
			list := []any{}
			for dec.More() {
				v, err := readValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, err := dec.Token()
			return list, err
		}
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i, nil
		}
		f, _ := t.Float64()
		return f, nil
	}
	return tok, nil
}

// Loads is json.loads: objects come back as Obj (in their key order), arrays as []any, numbers as json.Number.
func Loads(raw []byte) (any, error) {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	v, err := readValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("extra data after the JSON value")
	}
	return v, nil
}

// Get is a key's value, nil for none.
func (o Obj) Get(k string) any {
	for _, kv := range o {
		if kv.K == k {
			return kv.V
		}
	}
	return nil
}
