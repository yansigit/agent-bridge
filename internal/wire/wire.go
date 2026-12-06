// Package wire implements minimal proto3 binary encoding and decoding
// using only the Go standard library.
package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
)

// Protobuf wire types.
const (
	TypeVarint uint8 = 0
	TypeI64    uint8 = 1
	TypeBytes  uint8 = 2
	TypeSGroup uint8 = 3
	TypeEGroup uint8 = 4
	TypeI32    uint8 = 5
)

var (
	ErrTruncated           = errors.New("wire: truncated protobuf message")
	ErrVarintOverflow      = errors.New("wire: varint overflow")
	ErrInvalidTag          = errors.New("wire: invalid field tag")
	ErrUnsupportedWireType = errors.New("wire: unsupported wire type")
)

// AppendVarint appends an unsigned base-128 varint to dst.
func AppendVarint(dst []byte, v uint64) []byte {
	var buf [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(buf[:], v)
	return append(dst, buf[:n]...)
}

// AppendTag appends a protobuf field tag (fieldNum << 3 | wireType).
func AppendTag(dst []byte, fieldNum uint32, wireType uint8) []byte {
	return AppendVarint(dst, (uint64(fieldNum)<<3)|uint64(wireType))
}

// AppendStringField appends a string field if non-empty.
func AppendStringField(dst []byte, fieldNum uint32, s string) []byte {
	if s == "" {
		return dst
	}
	return AppendOptionalStringField(dst, fieldNum, s)
}

// AppendOptionalStringField appends a string field unconditionally (for proto3 optional).
func AppendOptionalStringField(dst []byte, fieldNum uint32, s string) []byte {
	dst = AppendTag(dst, fieldNum, TypeBytes)
	dst = AppendVarint(dst, uint64(len(s)))
	return append(dst, s...)
}

// AppendBytesField appends a bytes or embedded message field if non-empty.
func AppendBytesField(dst []byte, fieldNum uint32, b []byte) []byte {
	if len(b) == 0 {
		return dst
	}
	dst = AppendTag(dst, fieldNum, TypeBytes)
	dst = AppendVarint(dst, uint64(len(b)))
	return append(dst, b...)
}

// AppendBoolField appends a bool field if true.
func AppendBoolField(dst []byte, fieldNum uint32, v bool) []byte {
	if !v {
		return dst
	}
	return AppendOptionalBoolField(dst, fieldNum, v)
}

// AppendOptionalBoolField appends a bool field unconditionally.
func AppendOptionalBoolField(dst []byte, fieldNum uint32, v bool) []byte {
	dst = AppendTag(dst, fieldNum, TypeVarint)
	if v {
		return append(dst, 1)
	}
	return append(dst, 0)
}

// AppendInt64Field appends an int64/enum/uint64 varint field if non-zero.
func AppendInt64Field(dst []byte, fieldNum uint32, v int64) []byte {
	if v == 0 {
		return dst
	}
	dst = AppendTag(dst, fieldNum, TypeVarint)
	return AppendVarint(dst, uint64(v))
}

// AppendUint64Field appends a uint64 varint field if non-zero.
func AppendUint64Field(dst []byte, fieldNum uint32, v uint64) []byte {
	if v == 0 {
		return dst
	}
	return AppendOptionalUint64Field(dst, fieldNum, v)
}

// AppendOptionalUint64Field appends a uint64 varint field unconditionally.
func AppendOptionalUint64Field(dst []byte, fieldNum uint32, v uint64) []byte {
	dst = AppendTag(dst, fieldNum, TypeVarint)
	return AppendVarint(dst, v)
}

// AppendUint32Field appends a uint32 varint field if non-zero.
func AppendUint32Field(dst []byte, fieldNum uint32, v uint32) []byte {
	if v == 0 {
		return dst
	}
	return AppendOptionalUint32Field(dst, fieldNum, v)
}

// AppendOptionalUint32Field appends a uint32 varint field unconditionally.
func AppendOptionalUint32Field(dst []byte, fieldNum uint32, v uint32) []byte {
	dst = AppendTag(dst, fieldNum, TypeVarint)
	return AppendVarint(dst, uint64(v))
}

// Field represents a single decoded protobuf wire field.
type Field struct {
	Num      uint32
	WireType uint8
	Varint   uint64
	Bytes    []byte
}

// Decode iterates over all wire fields in data, passing each to fn.
// Unknown fields are safely skipped because the wire length is always consumed.
func Decode(data []byte, fn func(Field) error) error {
	pos := 0
	for pos < len(data) {
		tag, n := binary.Uvarint(data[pos:])
		if n == 0 {
			return ErrTruncated
		}
		if n < 0 {
			return ErrVarintOverflow
		}
		pos += n

		fieldNum := tag >> 3
		if fieldNum == 0 || fieldNum > math.MaxUint32 {
			return ErrInvalidTag
		}
		wt := uint8(tag & 0x07)

		f := Field{
			Num:      uint32(fieldNum),
			WireType: wt,
		}

		switch wt {
		case TypeVarint:
			v, vn := binary.Uvarint(data[pos:])
			if vn == 0 {
				return ErrTruncated
			}
			if vn < 0 {
				return ErrVarintOverflow
			}
			pos += vn
			f.Varint = v
		case TypeI64:
			if pos+8 > len(data) {
				return ErrTruncated
			}
			f.Bytes = data[pos : pos+8]
			pos += 8
		case TypeBytes:
			length, ln := binary.Uvarint(data[pos:])
			if ln == 0 {
				return ErrTruncated
			}
			if ln < 0 {
				return ErrVarintOverflow
			}
			pos += ln
			if length > uint64(len(data)-pos) {
				return ErrTruncated
			}
			end := pos + int(length)
			f.Bytes = data[pos:end]
			pos = end
		case TypeI32:
			if pos+4 > len(data) {
				return ErrTruncated
			}
			f.Bytes = data[pos : pos+4]
			pos += 4
		default:
			return fmt.Errorf("%w: %d", ErrUnsupportedWireType, wt)
		}

		if err := fn(f); err != nil {
			return err
		}
	}
	return nil
}

// Timestamp represents a google.protobuf.Timestamp message.
type Timestamp struct {
	Seconds int64
	Nanos   int32
}

// Time converts the Timestamp to a UTC time.Time.
func (ts Timestamp) Time() time.Time {
	return time.Unix(ts.Seconds, int64(ts.Nanos)).UTC()
}

// DecodeTimestamp decodes a google.protobuf.Timestamp message
// (field 1 seconds int64 varint, field 2 nanos int32 varint),
// ignoring unknown fields.
func DecodeTimestamp(b []byte) (Timestamp, error) {
	var ts Timestamp
	err := Decode(b, func(f Field) error {
		switch f.Num {
		case 1:
			ts.Seconds = Int64(f)
		case 2:
			ts.Nanos = Int32(f)
		}
		return nil
	})
	return ts, err
}

// AppendTimestampField appends a google.protobuf.Timestamp embedded message field,
// skipping it when both seconds and nanos are zero.
func AppendTimestampField(dst []byte, fieldNum uint32, ts Timestamp) []byte {
	var inner []byte
	inner = AppendInt64Field(inner, 1, ts.Seconds)
	inner = AppendInt64Field(inner, 2, int64(ts.Nanos))
	return AppendBytesField(dst, fieldNum, inner)
}

// Float64 returns the double value of a TypeI64 field (little endian), or 0 for
// any other wire type.
func Float64(f Field) float64 {
	if f.WireType != TypeI64 || len(f.Bytes) != 8 {
		return 0
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(f.Bytes))
}

// AppendDoubleField appends a double (TypeI64, little endian) field unconditionally.
func AppendDoubleField(dst []byte, fieldNum uint32, v float64) []byte {
	dst = AppendTag(dst, fieldNum, TypeI64)
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], math.Float64bits(v))
	return append(dst, buf[:]...)
}

// AppendOptionalInt64Field appends an int64 varint field unconditionally.
func AppendOptionalInt64Field(dst []byte, fieldNum uint32, v int64) []byte {
	dst = AppendTag(dst, fieldNum, TypeVarint)
	return AppendVarint(dst, uint64(v))
}

// Int32 returns a varint field value as int32.
func Int32(f Field) int32 {
	return int32(f.Varint)
}

// Int64 returns a varint field value as int64.
func Int64(f Field) int64 {
	return int64(f.Varint)
}

// AppendOptionalBytesField appends a bytes field unconditionally (for proto3 optional).
func AppendOptionalBytesField(dst []byte, fieldNum uint32, b []byte) []byte {
	dst = AppendTag(dst, fieldNum, TypeBytes)
	dst = AppendVarint(dst, uint64(len(b)))
	return append(dst, b...)
}
