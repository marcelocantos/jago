// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgval

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func be16(v uint16) []byte { b := make([]byte, 2); binary.BigEndian.PutUint16(b, v); return b }
func be32(v uint32) []byte { b := make([]byte, 4); binary.BigEndian.PutUint32(b, v); return b }
func be64(v uint64) []byte { b := make([]byte, 8); binary.BigEndian.PutUint64(b, v); return b }

func sbe64(v int64) []byte { return be64(uint64(v)) }
func sbe32(v int32) []byte { return be32(uint32(v)) }

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// numericBytes builds a binary numeric: weight, sign, dscale, digits.
func numericBytes(weight int16, sign uint16, dscale uint16, digits ...uint16) []byte {
	b := cat(be16(uint16(len(digits))), be16(uint16(weight)), be16(sign), be16(dscale))
	for _, d := range digits {
		b = append(b, be16(d)...)
	}
	return b
}

// binArray builds a one-dimensional binary array; nil elements are NULL.
func binArray(elem uint32, lb int32, elems ...[]byte) []byte {
	b := cat(be32(1), be32(0), be32(elem), be32(uint32(len(elems))), be32(uint32(lb)))
	for _, e := range elems {
		if e == nil {
			b = append(b, be32(0xFFFFFFFF)...)
			continue
		}
		b = append(b, cat(be32(uint32(len(e))), e)...)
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
		{"float8-negzero", OIDFloat8, "-0", be64(math.Float64bits(math.Copysign(0, -1))), "float:-0"},
		{"float4", OIDFloat4, "0.1", be32(math.Float32bits(0.1)), "float:0.1"},
		{"text", OIDText, "héllo", []byte("héllo"), "text:héllo"},
		{"varchar", OIDVarchar, "v", []byte("v"), "text:v"},
		{"uuid", OIDUUID, "5C03E3C3-2321-4351-94AA-04A66F59FF5E",
			[]byte{0x5c, 0x03, 0xe3, 0xc3, 0x23, 0x21, 0x43, 0x51, 0x94, 0xaa, 0x04, 0xa6, 0x6f, 0x59, 0xff, 0x5e},
			"uuid:5c03e3c3-2321-4351-94aa-04a66f59ff5e"},
		{"bytea", OIDBytea, `\x010203`, []byte{1, 2, 3}, "bytes:010203"},
		{"date", OIDDate, "2000-01-02", be32(1), "date:2000-01-02"},
		{"date-infinity", OIDDate, "-infinity", be32(0x80000000), "date:-infinity"},
		{"timestamp", OIDTimestamp, "2000-01-01 00:00:01.5", be64(1500000), "ts:2000-01-01T00:00:01.5"},
		{"timestamp-before-epoch", OIDTimestamp, "1969-07-20 20:17:40.123456", sbe64(-960867739876544), "ts:1969-07-20T20:17:40.123456"},
		{"timestamp-1600", OIDTimestamp, "1600-03-01 00:00:00", sbe64(-12617596800000000), "ts:1600-03-01T00:00:00"},
		{"timestamp-infinity", OIDTimestamp, "infinity", be64(math.MaxInt64), "ts:infinity"},
		{"timestamptz", OIDTimestamptz, "2000-01-01 11:00:01.5+11", be64(1500000), "tstz:2000-01-01T00:00:01.5Z"},
		{"timestamptz-infinity", OIDTimestamptz, "-infinity", be64(uint64(1) << 63), "tstz:-infinity"},
		{"time", OIDTime, "04:05:06.789", be64(14706789000), "time:04:05:06.789"},
		{"timetz", OIDTimetz, "04:05:06+11", cat(be64(14706000000), sbe32(-39600)), "timetz:04:05:06+11:00"},
		{"numeric", OIDNumeric, "123.4500", numericBytes(0, 0, 4, 123, 4500), "num:123.4500"},
		{"numeric-neg", OIDNumeric, "-0.5", numericBytes(-1, 0x4000, 1, 5000), "num:-0.5"},
		{"numeric-big", OIDNumeric, "10000.0001", numericBytes(1, 0, 4, 1, 0, 1), "num:10000.0001"},
		{"numeric-zero", OIDNumeric, "0.00", numericBytes(0, 0, 2), "num:0.00"},
		{"numeric-negzero", OIDNumeric, "-0", numericBytes(0, 0, 0), "num:0"},
		{"numeric-large", OIDNumeric, "123456789012345678901234567890.123456789",
			numericBytes(7, 0, 9, 12, 3456, 7890, 1234, 5678, 9012, 3456, 7890, 1234, 5678, 9000), "num:123456789012345678901234567890.123456789"},
		{"numeric-nan", OIDNumeric, "NaN", numericBytes(0, 0xC000, 0), "num:NaN"},
		{"interval", OIDInterval, "1 year 2 mons 3 days 04:00:00", cat(be64(4*3600*1000000), be32(3), be32(14)), "interval:14mon3d14400000000us"},
		{"interval-pgjdbc", OIDInterval, "1 years 2 mons 3 days 4 hours 0 mins 0.0 secs", cat(be64(4*3600*1000000), be32(3), be32(14)), "interval:14mon3d14400000000us"},
		{"interval-verbose-ago", OIDInterval, "@ 1 day 2 hours ago", cat(sbe64(-2*3600*1000000), sbe32(-1), be32(0)), "interval:0mon-1d-7200000000us"},
		{"interval-iso", OIDInterval, "P1Y2M3DT4H5M6.5S", cat(be64(4*3600*1000000+5*60*1000000+6500000), be32(3), be32(14)), "interval:14mon3d14706500000us"},
		{"interval-negclock", OIDInterval, "-1 days +02:03:00", cat(be64(2*3600*1000000+3*60*1000000), sbe32(-1), be32(0)), "interval:0mon-1d7380000000us"},
		{"jsonb", OIDJSONB, `{"b": 1, "a": [true, null]}`, append([]byte{1}, []byte(`{"a":[true,null],"b":1}`)...), `json:{"a":[true,null],"b":1}`},
		{"money", OIDMoney, "$1,234.56", be64(123456), "money:1234.56"},
		{"money-neg", OIDMoney, "-$0.50", sbe64(-50), "money:-0.50"},
		{"bit", OIDBit, "101", cat(be32(3), []byte{0xA0}), "bits:101"},
		{"varbit", OIDVarbit, "", be32(0), "bits:"},
		{"inet4", OIDInet, "192.168.0.1/24", []byte{2, 24, 0, 4, 192, 168, 0, 1}, "inet:192.168.0.1/24"},
		{"inet4-host", OIDInet, "10.0.0.1", []byte{2, 32, 0, 4, 10, 0, 0, 1}, "inet:10.0.0.1/32"},
		{"inet6", OIDInet, "::1", cat([]byte{3, 128, 0, 16}, make([]byte, 15), []byte{1}), "inet:::1/128"},
		{"cidr", OIDCIDR, "10.0.0.0/8", []byte{2, 8, 1, 4, 10, 0, 0, 0}, "cidr:10.0.0.0/8"},
		{"macaddr", OIDMACAddr, "08-00-2B-01-02-03", []byte{8, 0, 0x2b, 1, 2, 3}, "mac:08:00:2b:01:02:03"},
		{"int4-array", 1007, "{1,NULL,3}", binArray(OIDInt4, 1, be32(1), nil, be32(3)), `array:["int:1","null","int:3"]`},
		{"text-array", 1009, `{"h\"i",NULL,"a,b"}`, binArray(OIDText, 1, []byte(`h"i`), nil, []byte("a,b")), `array:["text:h\"i","null","text:a,b"]`},
		{"array-bounds", 1007, "[0:1]={5,6}", binArray(OIDInt4, 0, be32(5), be32(6)), `array[0:1]:["int:5","int:6"]`},
		{"empty-array", 1007, "{}", cat(be32(0), be32(0), be32(OIDInt4)), `array:[]`},
		{"int4range", OIDInt4Range, "[1,4]", cat([]byte{rangeLBInc}, be32(4), be32(1), be32(4), be32(5)), `range:["int:1","int:5")`},
		{"int4range-inc", OIDInt4Range, "(0,5)", cat([]byte{rangeLBInc | rangeUBInc}, be32(4), be32(1), be32(4), be32(4)), `range:["int:1","int:5")`},
		{"int4range-inf", OIDInt4Range, "[3,)", cat([]byte{rangeLBInc | rangeUBInf}, be32(4), be32(3)), `range:["int:3",infinity)`},
		{"range-empty", OIDInt4Range, "empty", []byte{rangeEmpty}, "range:empty"},
		{"numrange", OIDNumRange, "(1.5,2.50]", cat([]byte{rangeUBInc}, be32(12), numericBytes(0, 0, 1, 1, 5000), be32(12), numericBytes(0, 0, 2, 2, 5000)), `range:("num:1.5","num:2.50"]`},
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
	if got := Canonical(OIDDate, FormatText, []byte("2026-12-10 +11"), false); got != "date:2026-12-10" {
		t.Errorf("date with zone → %s", got)
	}
}

// TestUndecodableIsAnError: a value the package cannot canonicalise is an
// error naming its type, never a raw form that could be compared.
func TestUndecodableIsAnError(t *testing.T) {
	for _, c := range []struct {
		oid    uint32
		format int16
		data   string
		named  string
	}{
		{OIDInt4, FormatBinary, "\x01\x02", "int4"},
		{600, FormatText, "(1,2)", "point"},
		{3614, FormatBinary, "x", "tsvector"},
		{OIDTimestamp, FormatText, "0044-03-15 00:00:00 BC", "timestamp"},
		{OIDRecord, FormatText, "(1,a)", "record"},
		{20000, FormatText, "happy", "oid 20000"},
	} {
		_, err := Decode(nil, c.oid, c.format, []byte(c.data), false)
		if err == nil || !strings.Contains(err.Error(), c.named) {
			t.Errorf("oid %d %q: want an error naming %s, got %v", c.oid, c.data, c.named, err)
		}
	}
	if got := Canonical(0, FormatText, []byte("x"), false); got != "untyped:x" {
		t.Errorf("untyped → %s", got)
	}
}

type fakeCatalog map[uint32]*TypeInfo

func (f fakeCatalog) Lookup(oid uint32) (*TypeInfo, error) { return f[oid], nil }

func TestCatalogTypes(t *testing.T) {
	c := fakeCatalog{
		20001: {OID: 20001, Name: "mood", Kind: 'e'},
		20002: {OID: 20002, Name: "pair", Kind: 'c', Fields: []uint32{OIDInt4, OIDText}},
		20003: {OID: 20003, Name: "posint", Kind: 'd', Base: OIDInt4},
		20004: {OID: 20004, Name: "_mood", Kind: 'b', Elem: 20001},
	}
	for _, x := range []struct {
		oid    uint32
		format int16
		data   []byte
		want   string
	}{
		{20001, FormatText, []byte("happy"), "enum:happy"},
		{20001, FormatBinary, []byte("happy"), "enum:happy"},
		{20002, FormatText, []byte(`(1,"a b")`), `record:["int:1","text:a b"]`},
		{20002, FormatBinary, cat(be32(2), be32(OIDInt4), be32(4), be32(1), be32(OIDText), be32(3), []byte("a b")), `record:["int:1","text:a b"]`},
		{20002, FormatText, []byte(`(,x)`), `record:["null","text:x"]`},
		{20003, FormatBinary, be32(7), "int:7"},
		{20004, FormatText, []byte("{happy,sad}"), `array:["enum:happy","enum:sad"]`},
	} {
		got, err := Decode(c, x.oid, x.format, x.data, false)
		if err != nil || got != x.want {
			t.Errorf("oid %d: %q %v, want %q", x.oid, got, err, x.want)
		}
	}
}

func TestScaledDecimal(t *testing.T) {
	for in, want := range map[string]string{
		"100.00": "100.00", "100": "100", "-0.0": "0.0", "0.10": "0.10", "1E+3": "1000", "1.5E-2": "0.015",
		"007.50": "7.50", "+3": "3", ".5": "0.5",
	} {
		if got, ok := ScaledDecimal(in); !ok || got != want {
			t.Errorf("%s → %s (%v), want %s", in, got, ok, want)
		}
	}
	for in, want := range map[string]string{"100.00": "100", "-0.0": "0", "0.10": "0.1", "1e3": "1000"} {
		if got, ok := NormalizeDecimal(in); !ok || got != want {
			t.Errorf("NormalizeDecimal %s → %s, want %s", in, got, want)
		}
	}
}
