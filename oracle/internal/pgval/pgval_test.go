// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgval

import (
	"encoding/binary"
	"math"
	"testing"
)

func be16(v uint16) []byte { b := make([]byte, 2); binary.BigEndian.PutUint16(b, v); return b }
func be32(v uint32) []byte { b := make([]byte, 4); binary.BigEndian.PutUint32(b, v); return b }
func be64(v uint64) []byte { b := make([]byte, 8); binary.BigEndian.PutUint64(b, v); return b }

// numericBytes builds a binary numeric: weight, sign, dscale, digits.
func numericBytes(weight int16, sign uint16, dscale uint16, digits ...uint16) []byte {
	var b []byte
	b = append(b, be16(uint16(len(digits)))...)
	b = append(b, be16(uint16(weight))...)
	b = append(b, be16(sign)...)
	b = append(b, be16(dscale)...)
	for _, d := range digits {
		b = append(b, be16(d)...)
	}
	return b
}

// TestTextAndBinaryAgree: the same logical value in text (as pgjdbc
// often sends it) and binary (as pgx sends it) has one canonical form.
func TestTextAndBinaryAgree(t *testing.T) {
	cases := []struct {
		name   string
		oid    uint32
		text   string
		binary []byte
		want   string
	}{
		{"int2", OIDInt2, "-7", be16(uint16(0xFFF9)), "int:-7"},
		{"int4", OIDInt4, "42", be32(42), "int:42"},
		{"int8", OIDInt8, "9000000000", be64(9000000000), "int:9000000000"},
		{"bool", OIDBool, "t", []byte{1}, "bool:true"},
		{"bool-word", OIDBool, "false", []byte{0}, "bool:false"},
		{"float8", OIDFloat8, "1.5", be64(math.Float64bits(1.5)), "float:1.5"},
		{"float4", OIDFloat4, "0.1", be32(math.Float32bits(0.1)), "float:0.1"},
		{"text", OIDText, "héllo", []byte("héllo"), "text:héllo"},
		{"varchar", OIDVarchar, "v", []byte("v"), "text:v"},
		{"uuid", OIDUUID, "5C03E3C3-2321-4351-94AA-04A66F59FF5E",
			[]byte{0x5c, 0x03, 0xe3, 0xc3, 0x23, 0x21, 0x43, 0x51, 0x94, 0xaa, 0x04, 0xa6, 0x6f, 0x59, 0xff, 0x5e},
			"uuid:5c03e3c3-2321-4351-94aa-04a66f59ff5e"},
		{"bytea", OIDBytea, `\x010203`, []byte{1, 2, 3}, "bytes:010203"},
		{"date", OIDDate, "2000-01-02", be32(1), "date:2000-01-02"},
		{"timestamp", OIDTimestamp, "2000-01-01 00:00:01.5", be64(1500000), "ts:2000-01-01T00:00:01.5"},
		{"timestamptz", OIDTimestamptz, "2000-01-01 11:00:01.5+11", be64(1500000), "tstz:2000-01-01T00:00:01.5Z"},
		{"numeric", OIDNumeric, "123.4500", numericBytes(0, 0, 4, 123, 4500), "num:123.45"},
		{"numeric-neg", OIDNumeric, "-0.5", numericBytes(-1, 0x4000, 1, 5000), "num:-0.5"},
		{"numeric-big", OIDNumeric, "10000.0001", numericBytes(1, 0, 4, 1, 0, 1), "num:10000.0001"},
		{"numeric-zero", OIDNumeric, "0.00", numericBytes(0, 0, 2), "num:0"},
		{"jsonb", OIDJSONB, `{"b": 1, "a": [true, null]}`, append([]byte{1}, []byte(`{"a":[true,null],"b":1}`)...), `json:{"a":[true,null],"b":1}`},
	}
	for _, c := range cases {
		gotText := Canonical(c.oid, FormatText, []byte(c.text), false)
		gotBin := Canonical(c.oid, FormatBinary, c.binary, false)
		if gotText != c.want || gotBin != c.want {
			t.Errorf("%s: text %q, binary %q, want %q", c.name, gotText, gotBin, c.want)
		}
	}
}

func TestTimestampForms(t *testing.T) {
	for _, in := range []string{
		"2026-12-10 10:00:00.123456+11",
		"2026-12-10T10:00:00.123456+11:00",
		"2026-12-09 23:00:00.123456Z",
		"2026-12-09T23:00:00.123456+00",
		"2026-12-10 00:30:00.123456+0130",
	} {
		if got := Canonical(OIDTimestamptz, FormatText, []byte(in), false); got != "tstz:2026-12-09T23:00:00.123456Z" {
			t.Errorf("%s → %s", in, got)
		}
	}
	// pgjdbc may send a date with a zone suffix.
	if got := Canonical(OIDDate, FormatText, []byte("2026-12-10 +11"), false); got != "date:2026-12-10" {
		t.Errorf("date with zone → %s", got)
	}
}

func TestNullUnknownAndUndecodable(t *testing.T) {
	if got := Canonical(OIDInt4, FormatBinary, nil, true); got != Null {
		t.Errorf("null → %s", got)
	}
	if got := Canonical(0, FormatText, []byte("x"), false); got != "untyped:x" {
		t.Errorf("untyped → %s", got)
	}
	// A wrong-length binary int is not silently accepted.
	if got := Canonical(OIDInt4, FormatBinary, []byte{1, 2}, false); got != "oid23:undecodable:hex:0102" {
		t.Errorf("bad int4 → %s", got)
	}
}

func TestNormalizeDecimal(t *testing.T) {
	for in, want := range map[string]string{
		"100.00": "100", "100": "100", "-0.0": "0", "0.10": "0.1", "1e3": "1000", "1.5E-2": "0.015", "007.50": "7.5",
	} {
		if got, ok := NormalizeDecimal(in); !ok || got != want {
			t.Errorf("%s → %s (%v), want %s", in, got, ok, want)
		}
	}
}
