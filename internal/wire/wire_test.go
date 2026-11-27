package wire

import "testing"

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
