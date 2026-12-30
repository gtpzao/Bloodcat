

// Generic dependency boundary; no Tailcat protocol logic, network or crypto.
package codec

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/fxamacker/cbor/v2"
	"reflect"
	"sort"
	"strconv"
	
	
)

const maxInput = 1 << 20

// The caller supplies explicit types and ordered map fields. The dependency
// performs all actual CBOR encoding. StructOf preserves field order.
func convert(x any, depth int) (any, error) {
	if depth > 32 {
		return nil, fmt.Errorf("depth")
	}
	e, ok := x.([]any)
	if !ok || len(e) != 2 {
		return nil, fmt.Errorf("descriptor")
	}
	k, ok := e[0].(string)
	if !ok {
		return nil, fmt.Errorf("kind")
	}
	v := e[1]
	switch k {
	case "b":
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("bytes")
		}
		return hex.DecodeString(s)
	case "v":
		if n, ok := v.(json.Number); ok {
			return n.Int64()
		}
		switch v.(type) {
		case nil, bool, string:
			return v, nil
		}
		return nil, fmt.Errorf("scalar")
	case "a":
		a, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("array")
		}
		out := make([]any, len(a))
		for i, c := range a {
			z, err := convert(c, depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = z
		}
		return out, nil
	case "m":
		a, ok := v.([]any)
		if !ok || len(a) > 128 {
			return nil, fmt.Errorf("map")
		}
		fields := make([]reflect.StructField, len(a))
		values := make([]any, len(a))
		seen := map[string]bool{}
		for i, c := range a {
			pair, ok := c.([]any)
			if !ok || len(pair) != 2 {
				return nil, fmt.Errorf("pair")
			}
			key, ok := pair[0].(string)
			if !ok || key == "" || seen[key] {
				return nil, fmt.Errorf("key")
			}
			for _, r := range key {
				if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
					return nil, fmt.Errorf("key")
				}
			}
			seen[key] = true
			z, err := convert(pair[1], depth+1)
			if err != nil {
				return nil, err
			}
			values[i] = z
			fields[i] = reflect.StructField{Name: "Field" + strconv.Itoa(i), Type: reflect.TypeFor[any](), Tag: reflect.StructTag("cbor:" + strconv.Quote(key))}
		}
		out := reflect.New(reflect.StructOf(fields)).Elem()
		for i, v := range values {
			if v != nil {
				out.Field(i).Set(reflect.ValueOf(v))
			}
		}
		return out.Interface(), nil
	}
	return nil, fmt.Errorf("kind")
}
func Encode(raw []byte) ([]byte, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	z, err := convert(v, 0)
	if err != nil {
		return nil, err
	}
	return cbor.Marshal(z)
}

// ABI contract: return encoded byte count, -1 invalid input, -2 short
// output buffer. Caller-owned input/output; no unmanaged allocations.
//


// Decode to the same generic typed descriptor. String-key maps are emitted
// as ordered pairs in lexicographic order; no Tailcat-specific semantics.
func describe(x any, depth int) (any, error) {
	if depth > 32 {
		return nil, fmt.Errorf("depth")
	}
	switch v := x.(type) {
	case nil, bool, string, int64, uint64:
		return []any{"v", v}, nil
	case []byte:
		return []any{"b", hex.EncodeToString(v)}, nil
	case []any:
		a := make([]any, len(v))
		for i, c := range v {
			d, e := describe(c, depth+1)
			if e != nil {
				return nil, e
			}
			a[i] = d
		}
		return []any{"a", a}, nil
	case map[any]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			s, ok := k.(string)
			if !ok {
				return nil, fmt.Errorf("non-string map key")
			}
			keys = append(keys, s)
		}
		sort.Strings(keys)
		fields := make([]any, 0, len(keys))
		for _, k := range keys {
			d, e := describe(v[k], depth+1)
			if e != nil {
				return nil, e
			}
			fields = append(fields, []any{k, d})
		}
		return []any{"m", fields}, nil
	default:
		return nil, fmt.Errorf("unsupported CBOR value %T", v)
	}
}
func Decode(raw []byte) ([]byte, error) {
	var v any
	if err := cbor.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	z, e := describe(v, 0)
	if e != nil {
		return nil, e
	}
	return json.Marshal(z)
}


// Schema describes language-independent structs, primitives, pointers,
// and slices. Reflective types delegate type checks and unknown-field
// handling to the pinned CBOR implementation.
func schemaType(s any, depth int) (reflect.Type, error) {
	if depth > 16 {
		return nil, fmt.Errorf("schema depth")
	}
	if k, ok := s.(string); ok {
		switch k {
		case "str":
			return reflect.TypeFor[string](), nil
		case "int":
			return reflect.TypeFor[int64](), nil
		case "bool":
			return reflect.TypeFor[bool](), nil
		case "bytes":
			return reflect.TypeFor[[]byte](), nil
		}
	}
	a, ok := s.([]any)
	if !ok || len(a) != 2 {
		return nil, fmt.Errorf("schema")
	}
	switch a[0] {
	case "ptr":
		t, e := schemaType(a[1], depth+1)
		if e != nil {
			return nil, e
		}
		return reflect.PointerTo(t), nil
	case "slice":
		t, e := schemaType(a[1], depth+1)
		if e != nil {
			return nil, e
		}
		return reflect.SliceOf(t), nil
	case "struct":
		fs, ok := a[1].([]any)
		if !ok || len(fs) > 128 {
			return nil, fmt.Errorf("schema struct")
		}
		fields := make([]reflect.StructField, len(fs))
		seen := map[string]bool{}
		for i, f := range fs {
			pair, ok := f.([]any)
			if !ok || len(pair) != 2 {
				return nil, fmt.Errorf("schema field")
			}
			key, ok := pair[0].(string)
			if !ok || key == "" || seen[key] {
				return nil, fmt.Errorf("schema key")
			}
			for _, r := range key {
				if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
					return nil, fmt.Errorf("schema key")
				}
			}
			seen[key] = true
			t, e := schemaType(pair[1], depth+1)
			if e != nil {
				return nil, e
			}
			fields[i] = reflect.StructField{Name: "Field" + strconv.Itoa(i), Type: t, Tag: reflect.StructTag("cbor:" + strconv.Quote(key))}
		}
		return reflect.StructOf(fields), nil
	}
	return nil, fmt.Errorf("schema kind")
}
func describeTyped(v reflect.Value, depth int) (any, error) {
	if depth > 32 {
		return nil, fmt.Errorf("depth")
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return []any{"v", nil}, nil
		}
		return describeTyped(v.Elem(), depth+1)
	case reflect.Struct:
		fields := make([]any, v.NumField())
		for i := 0; i < v.NumField(); i++ {
			d, e := describeTyped(v.Field(i), depth+1)
			if e != nil {
				return nil, e
			}
			fields[i] = []any{v.Type().Field(i).Tag.Get("cbor"), d}
		}
		return []any{"m", fields}, nil
	case reflect.Slice:
		if v.IsNil() {
			return []any{"v", nil}, nil
		}
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return []any{"b", hex.EncodeToString(v.Bytes())}, nil
		}
		items := make([]any, v.Len())
		for i := range items {
			d, e := describeTyped(v.Index(i), depth+1)
			if e != nil {
				return nil, e
			}
			items[i] = d
		}
		return []any{"a", items}, nil
	case reflect.String:
		return []any{"v", v.String()}, nil
	case reflect.Int64:
		return []any{"v", v.Int()}, nil
	case reflect.Bool:
		return []any{"v", v.Bool()}, nil
	}
	return nil, fmt.Errorf("typed kind")
}
func DecodeTyped(raw []byte) ([]byte, error) {
	var req []any
	if e := json.Unmarshal(raw, &req); e != nil || len(req) != 2 {
		return nil, fmt.Errorf("typed request")
	}
	schema, e := schemaType(req[0], 0)
	if e != nil {
		return nil, e
	}
	s, ok := req[1].(string)
	if !ok {
		return nil, fmt.Errorf("typed data")
	}
	data, e := hex.DecodeString(s)
	if e != nil {
		return nil, e
	}
	v := reflect.New(schema)
	if e = cbor.Unmarshal(data, v.Interface()); e != nil {
		return nil, e
	}
	d, e := describeTyped(v.Elem(), 0)
	if e != nil {
		return nil, e
	}
	return json.Marshal(d)
}


