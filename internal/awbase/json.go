package awbase

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

func newReader(data []byte) *bytes.Reader { return bytes.NewReader(data) }

// jsonNumber is json.Number, aliased so ParseNum/Truthy can type-switch on it
// without importing encoding/json everywhere.
type jsonNumber = json.Number

func sprint(v any) string { return fmt.Sprint(v) }

// Be16 reads a big-endian unsigned 16-bit value.
func Be16(b []byte) int { return int(b[0])<<8 | int(b[1]) }

// Le16 writes a little-endian unsigned 16-bit value.
func Le16(b []byte, v int) { b[0] = byte(v); b[1] = byte(v >> 8) }

// KV is one JSON object member, in file order (the config's initial_vars
// order lands in the ROM, so it must not be sorted).
type KV struct {
	K string
	V any
}

// OrderedObject decodes a JSON object into its members, in file order.
func OrderedObject(data []byte) ([]KV, error) {
	dec := json.NewDecoder(newReader(data))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("expected a JSON object")
	}
	var out []KV
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, ok := kt.(string)
		if !ok {
			return nil, fmt.Errorf("object key is not a string")
		}
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out = append(out, KV{k, v})
	}
	return out, nil
}

// Object decodes a JSON object into a map (order not kept; use
// OrderedObject where the order lands in output).
func Object(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(newReader(data))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}

// Str is a config string value, or "".
func Str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// Num is a config number value as a float, or 0.
func Num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case jsonNumber:
		f, err := x.Float64()
		return f, err == nil
	case int:
		return float64(x), true
	}
	return 0, false
}

// FormatInt is strconv.Itoa with the Python %d look about it.
func FormatInt(v int) string { return strconv.Itoa(v) }
