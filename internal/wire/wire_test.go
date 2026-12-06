package wire

import (
	"errors"
	"testing"
	"time"
)

func TestRoundtripAndSkipUnknown(t *testing.T) {
	var buf []byte
	buf = AppendStringField(buf, 1, "agent-123")
	buf = AppendStringField(buf, 2, "") // omitted in proto3
	buf = AppendOptionalStringField(buf, 3, "")
	buf = AppendInt64Field(buf, 4, 1700000000000)
	buf = AppendBoolField(buf, 5, true)
	buf = AppendUint32Field(buf, 6, 42)
	// Add unknown fixed64 (wire type 1) and fixed32 (wire type 5) to verify skip.
	buf = AppendTag(buf, 99, TypeI64)
	buf = append(buf, 1, 2, 3, 4, 5, 6, 7, 8)
	buf = AppendTag(buf, 100, TypeI32)
	buf = append(buf, 9, 10, 11, 12)
	buf = AppendBytesField(buf, 7, []byte{0xde, 0xad, 0xbe, 0xef})

	var (
		got1 string
		saw2 bool
		saw3 bool
		got4 int64
		got5 bool
		got6 uint32
		got7 []byte
	)
	err := Decode(buf, func(f Field) error {
		switch f.Num {
		case 1:
			got1 = string(f.Bytes)
		case 2:
			saw2 = true
		case 3:
			saw3 = true
		case 4:
			got4 = int64(f.Varint)
		case 5:
			got5 = f.Varint != 0
		case 6:
			got6 = uint32(f.Varint)
		case 7:
			got7 = f.Bytes
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if got1 != "agent-123" || saw2 || !saw3 || got4 != 1700000000000 || !got5 || got6 != 42 || len(got7) != 4 {
		t.Fatalf("unexpected decoded values: got1=%q saw2=%v saw3=%v got4=%d got5=%v got6=%d got7=%x",
			got1, saw2, saw3, got4, got5, got6, got7)
	}
}

func TestDecodeTruncated(t *testing.T) {
	// Length-delimited field claiming 10 bytes with only 2 present.
	bad := AppendTag(nil, 1, TypeBytes)
	bad = AppendVarint(bad, 10)
	bad = append(bad, 'a', 'b')
	if err := Decode(bad, func(Field) error { return nil }); err == nil {
		t.Fatal("expected error on truncated payload")
	}
}

func TestTimestampRoundtrip(t *testing.T) {
	ts := Timestamp{Seconds: 1700000000, Nanos: 123456789}
	var buf []byte
	buf = AppendTimestampField(buf, 2, ts)
	buf = AppendTimestampField(buf, 3, Timestamp{}) // zero value is omitted

	var gotSet bool
	var sawZero bool
	err := Decode(buf, func(f Field) error {
		switch f.Num {
		case 2:
			got, err := DecodeTimestamp(f.Bytes)
			if err != nil {
				return err
			}
			if got != ts {
				t.Fatalf("timestamp roundtrip = %+v, want %+v", got, ts)
			}
			gotSet = true
		case 3:
			sawZero = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if !gotSet {
		t.Fatal("field 2 with timestamp not decoded")
	}
	if sawZero {
		t.Fatal("zero timestamp should be omitted on the wire")
	}

	want := time.Unix(1700000000, 123456789).UTC()
	got := ts.Time()
	if !got.Equal(want) || got.Location() != time.UTC {
		t.Fatalf("Time() = %v, want %v", got, want)
	}
}

func TestDecodeTimestampUnknownFieldsSkipped(t *testing.T) {
	var inner []byte
	inner = AppendTag(inner, 9, TypeVarint) // unknown varint
	inner = AppendVarint(inner, 7)
	inner = AppendInt64Field(inner, 1, 1700000000)
	inner = AppendTag(inner, 10, TypeI64) // unknown fixed64
	inner = append(inner, 1, 2, 3, 4, 5, 6, 7, 8)
	inner = AppendTag(inner, 11, TypeBytes) // unknown length-delimited
	inner = AppendVarint(inner, 3)
	inner = append(inner, 'x', 'y', 'z')
	inner = AppendTag(inner, 12, TypeI32) // unknown fixed32
	inner = append(inner, 9, 10, 11, 12)
	inner = AppendInt64Field(inner, 2, 555)

	got, err := DecodeTimestamp(inner)
	if err != nil {
		t.Fatalf("DecodeTimestamp: %v", err)
	}
	if got.Seconds != 1700000000 || got.Nanos != 555 {
		t.Fatalf("decoded %+v, want seconds=1700000000 nanos=555", got)
	}
}

func TestDecodeTimestampTruncated(t *testing.T) {
	bad := AppendTag(nil, 9, TypeBytes)
	bad = AppendVarint(bad, 10)
	bad = append(bad, 'a', 'b')
	if _, err := DecodeTimestamp(bad); !errors.Is(err, ErrTruncated) {
		t.Fatalf("expected ErrTruncated, got %v", err)
	}
}

func TestDoubleRoundtrip(t *testing.T) {
	var buf []byte
	buf = AppendDoubleField(buf, 3, 42.5)
	buf = AppendDoubleField(buf, 4, 0) // emitted even when zero

	var got3 float64
	var saw4 bool
	err := Decode(buf, func(f Field) error {
		switch f.Num {
		case 3:
			got3 = Float64(f)
		case 4:
			saw4 = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if got3 != 42.5 {
		t.Fatalf("Float64 = %v, want 42.5", got3)
	}
	if !saw4 {
		t.Fatal("zero double should still be emitted")
	}
	if Float64(Field{Num: 1, WireType: TypeVarint, Varint: 99}) != 0 {
		t.Fatal("Float64 on non-I64 field should return 0")
	}
}

func TestAppendOptionalInt64FieldAndCasts(t *testing.T) {
	var buf []byte
	buf = AppendOptionalInt64Field(buf, 5, 0) // emitted even when zero
	buf = AppendOptionalInt64Field(buf, 6, -2)

	var got5 int64
	var got6 int64
	err := Decode(buf, func(f Field) error {
		switch f.Num {
		case 5:
			got5 = Int64(f)
		case 6:
			got6 = Int64(f)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if got5 != 0 {
		t.Fatalf("field 5 = %d, want 0", got5)
	}
	if got6 != -2 {
		t.Fatalf("field 6 = %d, want -2", got6)
	}
	if Int32(Field{Varint: 4294967295}) != -1 {
		t.Fatal("Int32 cast mismatch")
	}
	if Int64(Field{Varint: 42}) != 42 {
		t.Fatal("Int64 cast mismatch")
	}
}

func TestAppendOptionalBytesField(t *testing.T) {
	var buf []byte
	buf = AppendOptionalBytesField(buf, 3, []byte{})
	buf = AppendOptionalBytesField(buf, 4, []byte("body"))
	if got, want := buf, []byte{0x1a, 0x00, 0x22, 0x04, 'b', 'o', 'd', 'y'}; string(got) != string(want) {
		t.Fatalf("AppendOptionalBytesField = %x, want %x", got, want)
	}
}
