package wire

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
)

// Kind identifies the proto type of a schema field.
type Kind uint8

const (
	KString Kind = iota + 1
	KBytes
	KBool
	KInt32
	KInt64
	KUint32
	KUint64
	KDouble
	KFloat
	KEnum
	KMessage
	KStruct
	KMapStringString
	KMapStringMessage
	KMapStringInt64
)

// Schema is a table describing the fields of a proto message.
type Schema struct {
	Name   string
	Fields []FieldSpec
}

// FieldSpec describes one field of a proto message.
type FieldSpec struct {
	Num      uint32
	Name     string
	Kind     Kind
	Repeated bool
	Optional bool
	Msg      *Schema
}

// FieldByName returns the field with the given proto name.
func (s *Schema) FieldByName(name string) (FieldSpec, bool) {
	for _, f := range s.Fields {
		if f.Name == name {
			return f, true
		}
	}
	return FieldSpec{}, false
}

// Decode decodes data into a map keyed by proto field name. Unknown field
// numbers and wire-type mismatches for known fields are skipped.
func (s *Schema) Decode(data []byte) (map[string]any, error) {
	out := make(map[string]any)
	byNum := make(map[uint32]*FieldSpec, len(s.Fields))
	for i := range s.Fields {
		fd := &s.Fields[i]
		byNum[fd.Num] = fd
	}
	err := Decode(data, func(f Field) error {
		fd, ok := byNum[f.Num]
		if !ok {
			return nil
		}
		return s.decodeField(out, fd, f)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Schema) decodeField(out map[string]any, fd *FieldSpec, f Field) error {
	switch fd.Kind {
	case KMapStringString:
		if f.WireType != TypeBytes {
			return nil
		}
		key, val, err := decodeMapEntryString(f.Bytes)
		if err != nil {
			return err
		}
		ensureMap(out, fd.Name)[key] = val
		return nil
	case KMapStringMessage:
		if f.WireType != TypeBytes {
			return nil
		}
		if fd.Msg == nil {
			return fmt.Errorf("schema %s field %q: missing message schema", s.Name, fd.Name)
		}
		key, raw, err := decodeMapEntryRaw(f.Bytes)
		if err != nil {
			return err
		}
		val, err := fd.Msg.Decode(raw)
		if err != nil {
			return err
		}
		ensureMap(out, fd.Name)[key] = val
		return nil
	case KMapStringInt64:
		if f.WireType != TypeBytes {
			return nil
		}
		key, val, err := decodeMapEntryInt64(f.Bytes)
		if err != nil {
			return err
		}
		ensureMap(out, fd.Name)[key] = val
		return nil
	}
	if fd.Repeated {
		return s.decodeRepeated(out, fd, f)
	}
	val, ok, err := decodeValue(fd, f)
	if err != nil {
		return err
	}
	if ok {
		out[fd.Name] = val
	}
	return nil
}

func (s *Schema) decodeRepeated(out map[string]any, fd *FieldSpec, f Field) error {
	var arr []any
	if v, ok := out[fd.Name]; ok {
		if a, ok := v.([]any); ok {
			arr = a
		}
	}
	if isPackableKind(fd.Kind) {
		switch f.WireType {
		case TypeBytes:
			vals, err := decodePackedValues(fd.Kind, f.Bytes)
			if err != nil {
				return err
			}
			arr = append(arr, vals...)
		case TypeVarint, TypeI64, TypeI32:
			if f.WireType != expectedWireType(fd.Kind) {
				out[fd.Name] = arr
				return nil
			}
			v, ok, err := decodeValue(fd, f)
			if err != nil {
				return err
			}
			if ok {
				arr = append(arr, v)
			}
		default:
			out[fd.Name] = arr
			return nil
		}
		out[fd.Name] = arr
		return nil
	}
	if f.WireType != TypeBytes {
		return nil
	}
	v, ok, err := decodeValue(fd, f)
	if err != nil {
		return err
	}
	if ok {
		arr = append(arr, v)
	}
	out[fd.Name] = arr
	return nil
}

func decodeValue(fd *FieldSpec, f Field) (any, bool, error) {
	switch fd.Kind {
	case KString:
		if f.WireType != TypeBytes {
			return nil, false, nil
		}
		return string(f.Bytes), true, nil
	case KBytes:
		if f.WireType != TypeBytes {
			return nil, false, nil
		}
		return append([]byte(nil), f.Bytes...), true, nil
	case KBool:
		if f.WireType != TypeVarint {
			return nil, false, nil
		}
		return f.Varint != 0, true, nil
	case KInt32:
		if f.WireType != TypeVarint {
			return nil, false, nil
		}
		return int32(f.Varint), true, nil
	case KInt64:
		if f.WireType != TypeVarint {
			return nil, false, nil
		}
		return int64(f.Varint), true, nil
	case KUint32:
		if f.WireType != TypeVarint {
			return nil, false, nil
		}
		return uint32(f.Varint), true, nil
	case KUint64:
		if f.WireType != TypeVarint {
			return nil, false, nil
		}
		return f.Varint, true, nil
	case KDouble:
		if f.WireType != TypeI64 || len(f.Bytes) != 8 {
			return nil, false, nil
		}
		return math.Float64frombits(binary.LittleEndian.Uint64(f.Bytes)), true, nil
	case KFloat:
		if f.WireType != TypeI32 || len(f.Bytes) != 4 {
			return nil, false, nil
		}
		return math.Float32frombits(binary.LittleEndian.Uint32(f.Bytes)), true, nil
	case KEnum:
		if f.WireType != TypeVarint {
			return nil, false, nil
		}
		return int32(f.Varint), true, nil
	case KMessage:
		if f.WireType != TypeBytes {
			return nil, false, nil
		}
		if fd.Msg == nil {
			return nil, false, fmt.Errorf("field %q: missing message schema", fd.Name)
		}
		m, err := fd.Msg.Decode(f.Bytes)
		if err != nil {
			return nil, false, err
		}
		return m, true, nil
	case KStruct:
		if f.WireType != TypeBytes {
			return nil, false, nil
		}
		m, err := decodeStruct(f.Bytes)
		if err != nil {
			return nil, false, err
		}
		return m, true, nil
	}
	return nil, false, fmt.Errorf("field %q: unknown kind %d", fd.Name, fd.Kind)
}

func expectedWireType(k Kind) uint8 {
	switch k {
	case KDouble:
		return TypeI64
	case KFloat:
		return TypeI32
	default:
		return TypeVarint
	}
}

func isPackableKind(k Kind) bool {
	switch k {
	case KBool, KInt32, KInt64, KUint32, KUint64, KDouble, KFloat, KEnum:
		return true
	}
	return false
}

func isScalarKind(k Kind) bool {
	switch k {
	case KString, KBytes, KBool, KInt32, KInt64, KUint32, KUint64, KDouble, KFloat, KEnum:
		return true
	}
	return false
}

func decodePackedValues(kind Kind, data []byte) ([]any, error) {
	out := []any{}
	switch kind {
	case KDouble:
		if len(data)%8 != 0 {
			return nil, ErrTruncated
		}
		for i := 0; i < len(data); i += 8 {
			out = append(out, math.Float64frombits(binary.LittleEndian.Uint64(data[i:])))
		}
		return out, nil
	case KFloat:
		if len(data)%4 != 0 {
			return nil, ErrTruncated
		}
		for i := 0; i < len(data); i += 4 {
			out = append(out, math.Float32frombits(binary.LittleEndian.Uint32(data[i:])))
		}
		return out, nil
	default:
		pos := 0
		for pos < len(data) {
			v, n := binary.Uvarint(data[pos:])
			if n == 0 {
				return nil, ErrTruncated
			}
			if n < 0 {
				return nil, ErrVarintOverflow
			}
			pos += n
			out = append(out, convertVarint(kind, v))
		}
		return out, nil
	}
}

func convertVarint(kind Kind, v uint64) any {
	switch kind {
	case KBool:
		return v != 0
	case KInt32, KEnum:
		return int32(v)
	case KInt64:
		return int64(v)
	case KUint32:
		return uint32(v)
	case KUint64:
		return v
	}
	return nil
}

func ensureMap(out map[string]any, name string) map[string]any {
	if v, ok := out[name]; ok {
		if m, ok := v.(map[string]any); ok {
			return m
		}
	}
	m := make(map[string]any)
	out[name] = m
	return m
}

func decodeMapEntryString(data []byte) (string, string, error) {
	var key, val string
	err := Decode(data, func(f Field) error {
		switch f.Num {
		case 1:
			if f.WireType == TypeBytes {
				key = string(f.Bytes)
			}
		case 2:
			if f.WireType == TypeBytes {
				val = string(f.Bytes)
			}
		}
		return nil
	})
	return key, val, err
}

func decodeMapEntryInt64(data []byte) (string, int64, error) {
	var key string
	var val int64
	err := Decode(data, func(f Field) error {
		switch f.Num {
		case 1:
			if f.WireType == TypeBytes {
				key = string(f.Bytes)
			}
		case 2:
			if f.WireType == TypeVarint {
				val = int64(f.Varint)
			}
		}
		return nil
	})
	return key, val, err
}

func decodeMapEntryRaw(data []byte) (string, []byte, error) {
	var key string
	var raw []byte
	err := Decode(data, func(f Field) error {
		switch f.Num {
		case 1:
			if f.WireType == TypeBytes {
				key = string(f.Bytes)
			}
		case 2:
			if f.WireType == TypeBytes {
				raw = append([]byte(nil), f.Bytes...)
			}
		}
		return nil
	})
	return key, raw, err
}

func decodeStruct(data []byte) (map[string]any, error) {
	out := make(map[string]any)
	err := Decode(data, func(f Field) error {
		if f.Num != 1 || f.WireType != TypeBytes {
			return nil
		}
		key, raw, err := decodeMapEntryRaw(f.Bytes)
		if err != nil {
			return err
		}
		val, err := decodeStructValue(raw)
		if err != nil {
			return err
		}
		out[key] = val
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func decodeStructValue(data []byte) (any, error) {
	var val any
	err := Decode(data, func(f Field) error {
		switch f.Num {
		case 1:
			if f.WireType == TypeVarint {
				val = nil
			}
		case 2:
			if f.WireType == TypeI64 && len(f.Bytes) == 8 {
				val = math.Float64frombits(binary.LittleEndian.Uint64(f.Bytes))
			}
		case 3:
			if f.WireType == TypeBytes {
				val = string(f.Bytes)
			}
		case 4:
			if f.WireType == TypeVarint {
				val = f.Varint != 0
			}
		case 5:
			if f.WireType == TypeBytes {
				m, err := decodeStruct(f.Bytes)
				if err != nil {
					return err
				}
				val = m
			}
		case 6:
			if f.WireType == TypeBytes {
				l, err := decodeList(f.Bytes)
				if err != nil {
					return err
				}
				val = l
			}
		}
		return nil
	})
	return val, err
}

func decodeList(data []byte) ([]any, error) {
	out := []any{}
	err := Decode(data, func(f Field) error {
		if f.Num != 1 || f.WireType != TypeBytes {
			return nil
		}
		v, err := decodeStructValue(f.Bytes)
		if err != nil {
			return err
		}
		out = append(out, v)
		return nil
	})
	return out, err
}

// Encode encodes values keyed by proto field name into protobuf wire bytes.
func (s *Schema) Encode(values map[string]any) ([]byte, error) {
	known := make(map[string]bool, len(s.Fields))
	for _, fd := range s.Fields {
		known[fd.Name] = true
	}
	for k := range values {
		if !known[k] {
			return nil, fmt.Errorf("schema %s: unknown field %q", s.Name, k)
		}
	}
	fields := append([]FieldSpec(nil), s.Fields...)
	sort.SliceStable(fields, func(i, j int) bool { return fields[i].Num < fields[j].Num })

	var out []byte
	for i := range fields {
		fd := &fields[i]
		v, ok := values[fd.Name]
		if !ok {
			continue
		}
		switch fd.Kind {
		case KMapStringString:
			var err error
			out, err = encodeMapStringString(out, fd.Num, v)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", fd.Name, err)
			}
			continue
		case KMapStringMessage:
			if fd.Msg == nil {
				return nil, fmt.Errorf("field %q: missing message schema", fd.Name)
			}
			var err error
			out, err = encodeMapStringMessage(out, fd.Num, fd.Msg, v)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", fd.Name, err)
			}
			continue
		case KMapStringInt64:
			var err error
			out, err = encodeMapStringInt64(out, fd.Num, v)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", fd.Name, err)
			}
			continue
		}
		if fd.Repeated {
			var err error
			out, err = encodeRepeated(out, fd, v)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", fd.Name, err)
			}
			continue
		}
		if !fd.Optional && isScalarKind(fd.Kind) {
			zero, err := isZero(fd.Kind, v)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", fd.Name, err)
			}
			if zero {
				continue
			}
		}
		var err error
		out, err = encodeScalar(out, fd.Num, fd.Kind, fd.Msg, v)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", fd.Name, err)
		}
	}
	return out, nil
}

func encodeScalar(dst []byte, num uint32, kind Kind, msg *Schema, v any) ([]byte, error) {
	switch kind {
	case KString:
		s, err := schemaString(v)
		if err != nil {
			return nil, err
		}
		return AppendOptionalStringField(dst, num, s), nil
	case KBytes:
		b, err := schemaBytes(v)
		if err != nil {
			return nil, err
		}
		return AppendOptionalBytesField(dst, num, b), nil
	case KBool:
		b, err := schemaBool(v)
		if err != nil {
			return nil, err
		}
		return AppendOptionalBoolField(dst, num, b), nil
	case KInt32, KEnum:
		i, err := schemaInt64(v)
		if err != nil {
			return nil, err
		}
		return AppendOptionalInt64Field(dst, num, int64(int32(i))), nil
	case KInt64:
		i, err := schemaInt64(v)
		if err != nil {
			return nil, err
		}
		return AppendOptionalInt64Field(dst, num, i), nil
	case KUint32:
		u, err := schemaUint64(v)
		if err != nil {
			return nil, err
		}
		return AppendOptionalUint64Field(dst, num, uint64(uint32(u))), nil
	case KUint64:
		u, err := schemaUint64(v)
		if err != nil {
			return nil, err
		}
		return AppendOptionalUint64Field(dst, num, u), nil
	case KDouble:
		f, err := schemaFloat64(v)
		if err != nil {
			return nil, err
		}
		return AppendDoubleField(dst, num, f), nil
	case KFloat:
		f, err := schemaFloat64(v)
		if err != nil {
			return nil, err
		}
		dst = AppendTag(dst, num, TypeI32)
		var buf [4]byte
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(float32(f)))
		return append(dst, buf[:]...), nil
	case KMessage:
		m, err := schemaMap(v)
		if err != nil {
			return nil, err
		}
		if msg == nil {
			return nil, fmt.Errorf("missing message schema")
		}
		inner, err := msg.Encode(m)
		if err != nil {
			return nil, err
		}
		return AppendOptionalBytesField(dst, num, inner), nil
	case KStruct:
		m, err := schemaMap(v)
		if err != nil {
			return nil, err
		}
		inner, err := encodeStruct(m)
		if err != nil {
			return nil, err
		}
		return AppendOptionalBytesField(dst, num, inner), nil
	}
	return nil, fmt.Errorf("unsupported kind %d", kind)
}

func encodeRepeated(dst []byte, fd *FieldSpec, v any) ([]byte, error) {
	var elems []any
	if fd.Kind == KBytes {
		if b, ok := v.([]byte); ok {
			elems = []any{b}
		}
	}
	if elems == nil {
		var err error
		elems, err = schemaSlice(v)
		if err != nil {
			return nil, err
		}
	}
	if len(elems) == 0 {
		return dst, nil
	}
	if isPackableKind(fd.Kind) {
		var inner []byte
		for _, e := range elems {
			var err error
			inner, err = appendPacked(inner, fd.Kind, e)
			if err != nil {
				return nil, err
			}
		}
		dst = AppendTag(dst, fd.Num, TypeBytes)
		dst = AppendVarint(dst, uint64(len(inner)))
		return append(dst, inner...), nil
	}
	for _, e := range elems {
		var err error
		dst, err = encodeScalar(dst, fd.Num, fd.Kind, fd.Msg, e)
		if err != nil {
			return nil, err
		}
	}
	return dst, nil
}

func appendPacked(dst []byte, kind Kind, v any) ([]byte, error) {
	switch kind {
	case KBool:
		b, err := schemaBool(v)
		if err != nil {
			return nil, err
		}
		if b {
			return append(dst, 1), nil
		}
		return append(dst, 0), nil
	case KInt32, KEnum:
		i, err := schemaInt64(v)
		if err != nil {
			return nil, err
		}
		return AppendVarint(dst, uint64(int64(int32(i)))), nil
	case KInt64:
		i, err := schemaInt64(v)
		if err != nil {
			return nil, err
		}
		return AppendVarint(dst, uint64(i)), nil
	case KUint32:
		u, err := schemaUint64(v)
		if err != nil {
			return nil, err
		}
		return AppendVarint(dst, uint64(uint32(u))), nil
	case KUint64:
		u, err := schemaUint64(v)
		if err != nil {
			return nil, err
		}
		return AppendVarint(dst, u), nil
	case KDouble:
		f, err := schemaFloat64(v)
		if err != nil {
			return nil, err
		}
		var buf [8]byte
		binary.LittleEndian.PutUint64(buf[:], math.Float64bits(f))
		return append(dst, buf[:]...), nil
	case KFloat:
		f, err := schemaFloat64(v)
		if err != nil {
			return nil, err
		}
		var buf [4]byte
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(float32(f)))
		return append(dst, buf[:]...), nil
	}
	return nil, fmt.Errorf("kind %d is not packable", kind)
}

func encodeMapStringString(dst []byte, num uint32, v any) ([]byte, error) {
	var m map[string]string
	switch x := v.(type) {
	case map[string]any:
		m = make(map[string]string, len(x))
		for k, val := range x {
			s, err := schemaString(val)
			if err != nil {
				return nil, fmt.Errorf("key %q: %w", k, err)
			}
			m[k] = s
		}
	case map[string]string:
		m = x
	default:
		return nil, fmt.Errorf("want map[string]any, got %T", v)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		var entry []byte
		entry = AppendOptionalStringField(entry, 1, k)
		entry = AppendOptionalStringField(entry, 2, m[k])
		dst = AppendOptionalBytesField(dst, num, entry)
	}
	return dst, nil
}

func encodeMapStringInt64(dst []byte, num uint32, v any) ([]byte, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("want map[string]any, got %T", v)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		val, err := schemaInt64(m[k])
		if err != nil {
			return nil, fmt.Errorf("key %q: %w", k, err)
		}
		var entry []byte
		entry = AppendOptionalStringField(entry, 1, k)
		entry = AppendOptionalInt64Field(entry, 2, val)
		dst = AppendOptionalBytesField(dst, num, entry)
	}
	return dst, nil
}

func encodeMapStringMessage(dst []byte, num uint32, msg *Schema, v any) ([]byte, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("want map[string]any, got %T", v)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		vm, err := schemaMap(m[k])
		if err != nil {
			return nil, fmt.Errorf("key %q: %w", k, err)
		}
		inner, err := msg.Encode(vm)
		if err != nil {
			return nil, fmt.Errorf("key %q: %w", k, err)
		}
		var entry []byte
		entry = AppendOptionalStringField(entry, 1, k)
		entry = AppendOptionalBytesField(entry, 2, inner)
		dst = AppendOptionalBytesField(dst, num, entry)
	}
	return dst, nil
}

func encodeStruct(m map[string]any) ([]byte, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []byte
	for _, k := range keys {
		val, err := encodeStructValue(m[k])
		if err != nil {
			return nil, fmt.Errorf("key %q: %w", k, err)
		}
		var entry []byte
		entry = AppendOptionalStringField(entry, 1, k)
		entry = AppendOptionalBytesField(entry, 2, val)
		out = AppendOptionalBytesField(out, 1, entry)
	}
	return out, nil
}

func encodeStructValue(v any) ([]byte, error) {
	switch x := v.(type) {
	case nil:
		return AppendOptionalInt64Field(nil, 1, 0), nil
	case bool:
		return AppendOptionalBoolField(nil, 4, x), nil
	case string:
		return AppendOptionalStringField(nil, 3, x), nil
	case float64:
		return AppendDoubleField(nil, 2, x), nil
	case float32:
		return AppendDoubleField(nil, 2, float64(x)), nil
	case int:
		return AppendDoubleField(nil, 2, float64(x)), nil
	case int32:
		return AppendDoubleField(nil, 2, float64(x)), nil
	case int64:
		return AppendDoubleField(nil, 2, float64(x)), nil
	case uint32:
		return AppendDoubleField(nil, 2, float64(x)), nil
	case uint64:
		return AppendDoubleField(nil, 2, float64(x)), nil
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return nil, fmt.Errorf("json number %q: %w", x.String(), err)
		}
		return AppendDoubleField(nil, 2, f), nil
	case map[string]any:
		inner, err := encodeStruct(x)
		if err != nil {
			return nil, err
		}
		return AppendOptionalBytesField(nil, 5, inner), nil
	case []any:
		return encodeStructList(x)
	case []string:
		return encodeStructList(stringsToAny(x))
	case []float64:
		return encodeStructList(float64sToAny(x))
	case []int:
		return encodeStructList(intsToAny(x))
	case []int32:
		return encodeStructList(int32sToAny(x))
	case []int64:
		return encodeStructList(int64sToAny(x))
	case []uint32:
		return encodeStructList(uint32sToAny(x))
	case []uint64:
		return encodeStructList(uint64sToAny(x))
	case []bool:
		return encodeStructList(boolsToAny(x))
	case []map[string]any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return encodeStructList(out)
	}
	return nil, fmt.Errorf("unsupported struct value %T", v)
}

func encodeStructList(elems []any) ([]byte, error) {
	var inner []byte
	for _, e := range elems {
		val, err := encodeStructValue(e)
		if err != nil {
			return nil, err
		}
		inner = AppendOptionalBytesField(inner, 1, val)
	}
	return AppendOptionalBytesField(nil, 6, inner), nil
}

func isZero(k Kind, v any) (bool, error) {
	switch k {
	case KString:
		s, err := schemaString(v)
		return s == "", err
	case KBytes:
		b, err := schemaBytes(v)
		return len(b) == 0, err
	case KBool:
		b, err := schemaBool(v)
		return !b, err
	case KInt32, KInt64, KEnum:
		i, err := schemaInt64(v)
		return i == 0, err
	case KUint32, KUint64:
		u, err := schemaUint64(v)
		return u == 0, err
	case KDouble, KFloat:
		f, err := schemaFloat64(v)
		return f == 0, err
	}
	return false, nil
}

func schemaString(v any) (string, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	return "", fmt.Errorf("want string, got %T", v)
}

func schemaBool(v any) (bool, error) {
	if b, ok := v.(bool); ok {
		return b, nil
	}
	return false, fmt.Errorf("want bool, got %T", v)
}

func schemaBytes(v any) ([]byte, error) {
	switch x := v.(type) {
	case []byte:
		return x, nil
	case string:
		b, err := base64.StdEncoding.DecodeString(x)
		if err != nil {
			return nil, fmt.Errorf("invalid base64 bytes: %w", err)
		}
		return b, nil
	}
	return nil, fmt.Errorf("want []byte or base64 string, got %T", v)
}

func schemaMap(v any) (map[string]any, error) {
	if m, ok := v.(map[string]any); ok {
		return m, nil
	}
	return nil, fmt.Errorf("want map[string]any, got %T", v)
}

func schemaInt64(v any) (int64, error) {
	switch x := v.(type) {
	case int:
		return int64(x), nil
	case int8:
		return int64(x), nil
	case int16:
		return int64(x), nil
	case int32:
		return int64(x), nil
	case int64:
		return x, nil
	case uint:
		return int64(x), nil
	case uint8:
		return int64(x), nil
	case uint16:
		return int64(x), nil
	case uint32:
		return int64(x), nil
	case uint64:
		return int64(x), nil
	case float32:
		return floatToInt64(float64(x))
	case float64:
		return floatToInt64(x)
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return 0, fmt.Errorf("want integer, got %q", x.String())
		}
		return n, nil
	}
	return 0, fmt.Errorf("want integer, got %T", v)
}

func floatToInt64(f float64) (int64, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
		return 0, fmt.Errorf("want integral number, got %v", f)
	}
	return int64(f), nil
}

func schemaUint64(v any) (uint64, error) {
	switch x := v.(type) {
	case uint:
		return uint64(x), nil
	case uint8:
		return uint64(x), nil
	case uint16:
		return uint64(x), nil
	case uint32:
		return uint64(x), nil
	case uint64:
		return x, nil
	case float32:
		return floatToUint64(float64(x))
	case float64:
		return floatToUint64(x)
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return 0, fmt.Errorf("want integer, got %q", x.String())
		}
		if n < 0 {
			return 0, fmt.Errorf("want non-negative integer, got %d", n)
		}
		return uint64(n), nil
	case int, int8, int16, int32, int64:
		i, err := schemaInt64(v)
		if err != nil {
			return 0, err
		}
		if i < 0 {
			return 0, fmt.Errorf("want non-negative integer, got %d", i)
		}
		return uint64(i), nil
	}
	return 0, fmt.Errorf("want integer, got %T", v)
}

func floatToUint64(f float64) (uint64, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 0 {
		return 0, fmt.Errorf("want non-negative integral number, got %v", f)
	}
	return uint64(f), nil
}

func schemaFloat64(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int:
		return float64(x), nil
	case int8:
		return float64(x), nil
	case int16:
		return float64(x), nil
	case int32:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case uint:
		return float64(x), nil
	case uint8:
		return float64(x), nil
	case uint16:
		return float64(x), nil
	case uint32:
		return float64(x), nil
	case uint64:
		return float64(x), nil
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return 0, fmt.Errorf("want number, got %q", x.String())
		}
		return f, nil
	}
	return 0, fmt.Errorf("want number, got %T", v)
}

func schemaSlice(v any) ([]any, error) {
	switch x := v.(type) {
	case []any:
		return x, nil
	case []string:
		return stringsToAny(x), nil
	case []map[string]any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, nil
	case []int:
		return intsToAny(x), nil
	case []int8:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, nil
	case []int16:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, nil
	case []int32:
		return int32sToAny(x), nil
	case []int64:
		return int64sToAny(x), nil
	case []uint:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, nil
	case []uint16:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, nil
	case []uint32:
		return uint32sToAny(x), nil
	case []uint64:
		return uint64sToAny(x), nil
	case []float32:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, nil
	case []float64:
		return float64sToAny(x), nil
	case []bool:
		return boolsToAny(x), nil
	case [][]byte:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, nil
	}
	return nil, fmt.Errorf("want list, got %T", v)
}

func stringsToAny(x []string) []any {
	out := make([]any, len(x))
	for i := range x {
		out[i] = x[i]
	}
	return out
}

func intsToAny(x []int) []any {
	out := make([]any, len(x))
	for i := range x {
		out[i] = x[i]
	}
	return out
}

func int32sToAny(x []int32) []any {
	out := make([]any, len(x))
	for i := range x {
		out[i] = x[i]
	}
	return out
}

func int64sToAny(x []int64) []any {
	out := make([]any, len(x))
	for i := range x {
		out[i] = x[i]
	}
	return out
}

func uint32sToAny(x []uint32) []any {
	out := make([]any, len(x))
	for i := range x {
		out[i] = x[i]
	}
	return out
}

func uint64sToAny(x []uint64) []any {
	out := make([]any, len(x))
	for i := range x {
		out[i] = x[i]
	}
	return out
}

func float64sToAny(x []float64) []any {
	out := make([]any, len(x))
	for i := range x {
		out[i] = x[i]
	}
	return out
}

func boolsToAny(x []bool) []any {
	out := make([]any, len(x))
	for i := range x {
		out[i] = x[i]
	}
	return out
}

// EncodeJSON decodes a JSON object (numbers kept as json.Number) and encodes it
// with Encode. Trailing data after the object is rejected.
func (s *Schema) EncodeJSON(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("decode json: %w", err)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("json request must be an object, got %T", v)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("json request has trailing data")
		}
		return nil, fmt.Errorf("json request has trailing data: %w", err)
	}
	return s.Encode(obj)
}
