package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestSchemaMapStringInt64ExactBytes(t *testing.T) {
	s := &Schema{Name: "MapSI", Fields: []FieldSpec{{Num: 3, Name: "m", Kind: KMapStringInt64}}}
	got, err := s.Encode(map[string]any{"m": map[string]any{"b": int64(2), "a": int64(1)}})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	want := []byte{
		0x1a, 0x05, 0x0a, 0x01, 'a', 0x10, 0x01,
		0x1a, 0x05, 0x0a, 0x01, 'b', 0x10, 0x02,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Encode bytes = %x, want %x", got, want)
	}
	wantHex := "1a050a016110011a050a01621002"
	if gotHex := hexString(got); gotHex != wantHex {
		t.Fatalf("Encode hex = %s, want %s", gotHex, wantHex)
	}

	dec, err := s.Decode(want)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	wantMap := map[string]any{"m": map[string]any{"a": int64(1), "b": int64(2)}}
	if !reflect.DeepEqual(dec, wantMap) {
		t.Fatalf("Decode = %#v, want %#v", dec, wantMap)
	}
}

func TestSchemaMapStringInt64MissingValue(t *testing.T) {
	s := &Schema{Name: "MapSI", Fields: []FieldSpec{{Num: 1, Name: "m", Kind: KMapStringInt64}}}
	data := []byte{0x0a, 0x03, 0x0a, 0x01, 'a'}
	dec, err := s.Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := map[string]any{"m": map[string]any{"a": int64(0)}}
	if !reflect.DeepEqual(dec, want) {
		t.Fatalf("Decode = %#v, want %#v", dec, want)
	}
}

func TestSchemaMapStringInt64RoundTrip(t *testing.T) {
	s := &Schema{Name: "MapSI", Fields: []FieldSpec{{Num: 1, Name: "m", Kind: KMapStringInt64}}}
	vals := map[string]any{"m": map[string]any{
		"int":       int(5),
		"int32":     int32(6),
		"int64":     int64(7),
		"float64":   float64(8),
		"jsonNum":   json.Number("9"),
		"negative":  int64(-10),
		"zeroValue": int64(0),
	}}
	enc, err := s.Encode(vals)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	dec, err := s.Decode(enc)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := map[string]any{"m": map[string]any{
		"int":       int64(5),
		"int32":     int64(6),
		"int64":     int64(7),
		"float64":   int64(8),
		"jsonNum":   int64(9),
		"negative":  int64(-10),
		"zeroValue": int64(0),
	}}
	if !reflect.DeepEqual(dec, want) {
		t.Fatalf("Decode = %#v, want %#v", dec, want)
	}
}

func TestSchemaMapStringInt64InvalidValue(t *testing.T) {
	s := &Schema{Name: "MapSI", Fields: []FieldSpec{{Num: 1, Name: "m", Kind: KMapStringInt64}}}
	for _, bad := range []any{"nope", true, 1.5, []int{1}} {
		if _, err := s.Encode(map[string]any{"m": map[string]any{"a": bad}}); err == nil {
			t.Fatalf("Encode value %#v expected error", bad)
		}
	}
}

func TestSchemaMapStringInt64Truncated(t *testing.T) {
	s := &Schema{Name: "MapSI", Fields: []FieldSpec{{Num: 1, Name: "m", Kind: KMapStringInt64}}}
	cases := [][]byte{
		{0x0a, 0x05, 0x0a, 0x01, 'a'},
		{0x0a, 0x05, 0x0a, 0x01, 'a', 0x10},
		{0x0a, 0x05, 0x0a, 0x01, 'a', 0x10, 0x80},
	}
	for _, data := range cases {
		if _, err := s.Decode(data); !errors.Is(err, ErrTruncated) {
			t.Fatalf("Decode(%x) err = %v, want ErrTruncated", data, err)
		}
	}
}

func hexString(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&0x0f])
	}
	return string(out)
}
