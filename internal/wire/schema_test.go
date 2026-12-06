package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestSchemaScalarAllKinds(t *testing.T) {
	s := &Schema{Name: "All", Fields: []FieldSpec{
		{Num: 1, Name: "s", Kind: KString},
		{Num: 2, Name: "b", Kind: KBytes},
		{Num: 3, Name: "bo", Kind: KBool},
		{Num: 4, Name: "i32", Kind: KInt32},
		{Num: 5, Name: "i64", Kind: KInt64},
		{Num: 6, Name: "u32", Kind: KUint32},
		{Num: 7, Name: "u64", Kind: KUint64},
		{Num: 8, Name: "d", Kind: KDouble},
		{Num: 9, Name: "f", Kind: KFloat},
		{Num: 10, Name: "e", Kind: KEnum},
	}}
	vals := map[string]any{
		"s":   "hi",
		"b":   []byte{0xde, 0xad},
		"bo":  true,
		"i32": int32(1),
		"i64": int64(2),
		"u32": uint32(3),
		"u64": uint64(4),
		"d":   float64(1.5),
		"f":   float32(2.5),
		"e":   int32(7),
	}
	got, err := s.Encode(vals)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	want := []byte{
		0x0a, 0x02, 'h', 'i',
		0x12, 0x02, 0xde, 0xad,
		0x18, 0x01,
		0x20, 0x01,
		0x28, 0x02,
		0x30, 0x03,
		0x38, 0x04,
		0x41, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xf8, 0x3f,
		0x4d, 0x00, 0x00, 0x20, 0x40,
		0x50, 0x07,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Encode bytes = %x, want %x", got, want)
	}
	dec, err := s.Decode(want)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	wantMap := map[string]any{
		"s":   "hi",
		"b":   []byte{0xde, 0xad},
		"bo":  true,
		"i32": int32(1),
		"i64": int64(2),
		"u32": uint32(3),
		"u64": uint64(4),
		"d":   float64(1.5),
		"f":   float32(2.5),
		"e":   int32(7),
	}
	if !reflect.DeepEqual(dec, wantMap) {
		t.Fatalf("Decode = %#v, want %#v", dec, wantMap)
	}
}

func TestSchemaNegativeInt32(t *testing.T) {
	s := &Schema{Name: "Neg", Fields: []FieldSpec{{Num: 1, Name: "n", Kind: KInt32}}}
	var data []byte
	neg := int64(-1)
	data = AppendTag(data, 1, TypeVarint)
	data = AppendVarint(data, uint64(neg))
	dec, err := s.Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if dec["n"] != int32(-1) {
		t.Fatalf("n = %#v, want int32(-1)", dec["n"])
	}
}

func TestSchemaOptionalZeroVsNonOptional(t *testing.T) {
	s := &Schema{Name: "Opt", Fields: []FieldSpec{
		{Num: 1, Name: "a", Kind: KString, Optional: true},
		{Num: 2, Name: "b", Kind: KString},
		{Num: 3, Name: "c", Kind: KInt32, Optional: true},
		{Num: 4, Name: "d", Kind: KInt32},
	}}
	got, err := s.Encode(map[string]any{"a": "", "b": "", "c": 0, "d": 0})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	want := []byte{0x0a, 0x00, 0x18, 0x00}
	if !bytes.Equal(got, want) {
		t.Fatalf("Encode bytes = %x, want %x", got, want)
	}
	dec, err := s.Decode(want)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !reflect.DeepEqual(dec, map[string]any{"a": "", "c": int32(0)}) {
		t.Fatalf("Decode = %#v", dec)
	}
}

func TestSchemaRepeatedPackedAndUnpacked(t *testing.T) {
	sub := &Schema{Name: "Sub", Fields: []FieldSpec{{Num: 1, Name: "id", Kind: KString}}}
	s := &Schema{Name: "Rep", Fields: []FieldSpec{
		{Num: 1, Name: "nums", Kind: KInt32, Repeated: true},
		{Num: 2, Name: "labels", Kind: KString, Repeated: true},
		{Num: 3, Name: "subs", Kind: KMessage, Repeated: true, Msg: sub},
	}}
	vals := map[string]any{
		"nums":   []int{1, 2, 300},
		"labels": []string{"a", "b"},
		"subs":   []map[string]any{{"id": "x"}, {}},
	}
	got, err := s.Encode(vals)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	want := []byte{
		0x0a, 0x04, 0x01, 0x02, 0xac, 0x02,
		0x12, 0x01, 'a', 0x12, 0x01, 'b',
		0x1a, 0x03, 0x0a, 0x01, 'x',
		0x1a, 0x00,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Encode bytes = %x, want %x", got, want)
	}
	dec, err := s.Decode(want)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	wantMap := map[string]any{
		"nums":   []any{int32(1), int32(2), int32(300)},
		"labels": []any{"a", "b"},
		"subs":   []any{map[string]any{"id": "x"}, map[string]any{}},
	}
	if !reflect.DeepEqual(dec, wantMap) {
		t.Fatalf("Decode = %#v, want %#v", dec, wantMap)
	}

	// Unpacked varints must decode identically.
	var unpacked []byte
	for _, v := range []uint64{1, 2, 300} {
		unpacked = AppendTag(unpacked, 1, TypeVarint)
		unpacked = AppendVarint(unpacked, v)
	}
	dec, err = s.Decode(unpacked)
	if err != nil {
		t.Fatalf("Decode unpacked: %v", err)
	}
	if !reflect.DeepEqual(dec["nums"], []any{int32(1), int32(2), int32(300)}) {
		t.Fatalf("unpacked nums = %#v", dec["nums"])
	}
}

func TestSchemaNestedMessageAndEmptyPresence(t *testing.T) {
	inner := &Schema{Name: "Inner", Fields: []FieldSpec{{Num: 1, Name: "name", Kind: KString}}}
	s := &Schema{Name: "Outer", Fields: []FieldSpec{{Num: 1, Name: "inner", Kind: KMessage, Msg: inner}}}

	got, err := s.Encode(map[string]any{"inner": map[string]any{}})
	if err != nil {
		t.Fatalf("Encode empty: %v", err)
	}
	if !bytes.Equal(got, []byte{0x0a, 0x00}) {
		t.Fatalf("empty message bytes = %x", got)
	}
	dec, err := s.Decode(got)
	if err != nil {
		t.Fatalf("Decode empty: %v", err)
	}
	m, ok := dec["inner"].(map[string]any)
	if !ok || len(m) != 0 {
		t.Fatalf("empty message presence = %#v", dec)
	}

	got, err = s.Encode(map[string]any{"inner": map[string]any{"name": "z"}})
	if err != nil {
		t.Fatalf("Encode nested: %v", err)
	}
	if !bytes.Equal(got, []byte{0x0a, 0x03, 0x0a, 0x01, 'z'}) {
		t.Fatalf("nested bytes = %x", got)
	}
	dec, err = s.Decode(got)
	if err != nil {
		t.Fatalf("Decode nested: %v", err)
	}
	if !reflect.DeepEqual(dec, map[string]any{"inner": map[string]any{"name": "z"}}) {
		t.Fatalf("Decode nested = %#v", dec)
	}
}

func TestSchemaMapStringString(t *testing.T) {
	s := &Schema{Name: "MapSS", Fields: []FieldSpec{{Num: 1, Name: "m", Kind: KMapStringString}}}
	got, err := s.Encode(map[string]any{"m": map[string]any{"b": "2", "a": "1"}})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	want := []byte{
		0x0a, 0x06, 0x0a, 0x01, 'a', 0x12, 0x01, '1',
		0x0a, 0x06, 0x0a, 0x01, 'b', 0x12, 0x01, '2',
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Encode bytes = %x, want %x", got, want)
	}
	dec, err := s.Decode(want)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !reflect.DeepEqual(dec, map[string]any{"m": map[string]any{"a": "1", "b": "2"}}) {
		t.Fatalf("Decode = %#v", dec)
	}
}

func TestSchemaMapStringMessage(t *testing.T) {
	item := &Schema{Name: "Item", Fields: []FieldSpec{{Num: 1, Name: "id", Kind: KString}}}
	s := &Schema{Name: "MapSM", Fields: []FieldSpec{{Num: 1, Name: "m", Kind: KMapStringMessage, Msg: item}}}
	got, err := s.Encode(map[string]any{"m": map[string]any{"k": map[string]any{"id": "v"}}})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	want := []byte{0x0a, 0x08, 0x0a, 0x01, 'k', 0x12, 0x03, 0x0a, 0x01, 'v'}
	if !bytes.Equal(got, want) {
		t.Fatalf("Encode bytes = %x, want %x", got, want)
	}
	dec, err := s.Decode(want)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	wantMap := map[string]any{"m": map[string]any{"k": map[string]any{"id": "v"}}}
	if !reflect.DeepEqual(dec, wantMap) {
		t.Fatalf("Decode = %#v, want %#v", dec, wantMap)
	}
}

func TestSchemaStructRoundTrip(t *testing.T) {
	s := &Schema{Name: "StructHolder", Fields: []FieldSpec{{Num: 1, Name: "st", Kind: KStruct}}}
	val := map[string]any{
		"s":      "hello",
		"b":      true,
		"n":      float64(1.5),
		"nil":    nil,
		"nested": map[string]any{"x": "y"},
		"list":   []any{float64(1), "two", false, nil},
	}
	enc, err := s.Encode(map[string]any{"st": val})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	dec, err := s.Decode(enc)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !reflect.DeepEqual(dec, map[string]any{"st": val}) {
		t.Fatalf("Struct roundtrip = %#v, want %#v", dec, val)
	}
	if math.Float64bits(dec["st"].(map[string]any)["n"].(float64)) != math.Float64bits(1.5) {
		t.Fatalf("number = %v", dec["st"].(map[string]any)["n"])
	}
}

func TestSchemaUnknownFieldsSkipped(t *testing.T) {
	s := &Schema{Name: "Known", Fields: []FieldSpec{{Num: 1, Name: "s", Kind: KString}}}
	var data []byte
	data = AppendStringField(data, 1, "hi")
	data = AppendTag(data, 9, TypeVarint)
	data = AppendVarint(data, 5)
	data = AppendBytesField(data, 10, []byte("zz"))
	dec, err := s.Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !reflect.DeepEqual(dec, map[string]any{"s": "hi"}) {
		t.Fatalf("Decode = %#v", dec)
	}
}

func TestSchemaWireTypeMismatchSkipped(t *testing.T) {
	s := &Schema{Name: "Mismatch", Fields: []FieldSpec{
		{Num: 1, Name: "s", Kind: KString},
		{Num: 2, Name: "n", Kind: KInt32},
	}}
	var data []byte
	data = AppendTag(data, 1, TypeVarint)
	data = AppendVarint(data, 5)
	data = AppendBytesField(data, 2, []byte("x"))
	dec, err := s.Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(dec) != 0 {
		t.Fatalf("Decode = %#v, want empty", dec)
	}
}

func TestSchemaTruncated(t *testing.T) {
	s := &Schema{Name: "Trunc", Fields: []FieldSpec{{Num: 1, Name: "s", Kind: KString}}}
	data := []byte{0x0a, 0x05, 'a'}
	if _, err := s.Decode(data); !errors.Is(err, ErrTruncated) {
		t.Fatalf("Decode err = %v, want ErrTruncated", err)
	}

	packed := &Schema{Name: "Packed", Fields: []FieldSpec{{Num: 1, Name: "n", Kind: KInt32, Repeated: true}}}
	bad := []byte{0x0a, 0x01, 0xac}
	if _, err := packed.Decode(bad); !errors.Is(err, ErrTruncated) {
		t.Fatalf("packed Decode err = %v, want ErrTruncated", err)
	}
}

func TestSchemaEncodeUnknownKey(t *testing.T) {
	s := &Schema{Name: "U", Fields: []FieldSpec{{Num: 1, Name: "s", Kind: KString}}}
	_, err := s.Encode(map[string]any{"nope": "x"})
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("Encode err = %v, want unknown key error naming nope", err)
	}
}

func TestSchemaEncodeTypeMismatch(t *testing.T) {
	s := &Schema{Name: "T", Fields: []FieldSpec{{Num: 1, Name: "n", Kind: KInt32}}}
	for _, v := range []any{"42", true, 1.5} {
		_, err := s.Encode(map[string]any{"n": v})
		if err == nil || !strings.Contains(err.Error(), "n") {
			t.Fatalf("Encode(%#v) err = %v, want error naming field n", v, err)
		}
	}
}

func TestSchemaIntegerInputs(t *testing.T) {
	s := &Schema{Name: "Ints", Fields: []FieldSpec{
		{Num: 1, Name: "n", Kind: KInt32},
		{Num: 2, Name: "k", Kind: KInt64},
		{Num: 3, Name: "d", Kind: KDouble},
	}}
	enc, err := s.Encode(map[string]any{
		"n": json.Number("42"),
		"k": float64(7),
		"d": json.Number("1.5"),
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	dec, err := s.Decode(enc)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := map[string]any{"n": int32(42), "k": int64(7), "d": float64(1.5)}
	if !reflect.DeepEqual(dec, want) {
		t.Fatalf("Decode = %#v, want %#v", dec, want)
	}
	if _, err := s.Encode(map[string]any{"n": 1.5}); err == nil {
		t.Fatal("expected non-integral float to be rejected")
	}
	if _, err := s.Encode(map[string]any{"n": "42"}); err == nil {
		t.Fatal("expected string-of-digits to be rejected")
	}
}

func TestSchemaDeterministic(t *testing.T) {
	s := &Schema{Name: "Det", Fields: []FieldSpec{
		{Num: 2, Name: "m", Kind: KMapStringString},
		{Num: 1, Name: "s", Kind: KString},
		{Num: 3, Name: "r", Kind: KInt32, Repeated: true},
	}}
	vals := map[string]any{
		"s": "x",
		"m": map[string]any{"z": "1", "a": "2"},
		"r": []int{3, 1, 2},
	}
	a, err := s.Encode(vals)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	b, err := s.Encode(vals)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("non-deterministic encode: %x != %x", a, b)
	}
}

func TestSchemaEncodeJSON(t *testing.T) {
	s := &Schema{Name: "JSON", Fields: []FieldSpec{
		{Num: 1, Name: "a", Kind: KString},
		{Num: 2, Name: "n", Kind: KInt32},
		{Num: 3, Name: "m", Kind: KMapStringString},
	}}
	raw := []byte(`{"a":"x","n":1,"m":{"b":"2","a":"1"}}`)
	got, err := s.EncodeJSON(raw)
	if err != nil {
		t.Fatalf("EncodeJSON: %v", err)
	}
	want, err := s.Encode(map[string]any{
		"a": "x",
		"n": 1,
		"m": map[string]any{"a": "1", "b": "2"},
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("EncodeJSON = %x, want %x", got, want)
	}
	for _, bad := range []string{`{"a":"x"} garbage`, `{"a":"x"}{"a":"y"}`} {
		if _, err := s.EncodeJSON([]byte(bad)); err == nil {
			t.Fatalf("EncodeJSON(%q) expected trailing-data error", bad)
		}
	}
}

func TestSchemaFieldByName(t *testing.T) {
	s := &Schema{Name: "F", Fields: []FieldSpec{{Num: 1, Name: "alpha", Kind: KString}}}
	f, ok := s.FieldByName("alpha")
	if !ok || f.Num != 1 || f.Kind != KString {
		t.Fatalf("FieldByName = %#v, %v", f, ok)
	}
	if _, ok := s.FieldByName("missing"); ok {
		t.Fatal("FieldByName found missing field")
	}
}
