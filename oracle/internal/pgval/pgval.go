// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package pgval turns PostgreSQL values, in text or binary wire format,
// into one canonical string per logical value. The SQL, state and peer
// channels all use it, so a value bound by pgjdbc in text and the same
// value bound by pgx in binary give the same string.
//
// The form is "<family>:<value>": int:42, num:100.50 (scale kept),
// text:abc, bool:true, uuid:…, bytes:<hex>, date:2026-12-10,
// ts:2026-12-10T10:00:00.5 (no zone), tstz:2026-12-10T10:00:00.5Z
// (always UTC), json:<compact, keys sorted>, float:1.5,
// interval:<months>mon<days>d<micros>us, array:[…], range:[lo,hi),
// inet:<addr>/<bits>, mac:…, bits:0101, money:1.50, enum:label,
// record:[…], null. A value whose type was not declared or described is
// "untyped:<text>". A value of a type this package cannot canonicalise
// is an error naming the type: comparing raw forms would make two
// drivers disagree about one value.
package pgval

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// Type OIDs this package decodes without a catalogue.
const (
	OIDBool          = 16
	OIDBytea         = 17
	OIDChar          = 18
	OIDName          = 19
	OIDInt8          = 20
	OIDInt2          = 21
	OIDInt4          = 23
	OIDText          = 25
	OIDOID           = 26
	OIDXID           = 28
	OIDCID           = 29
	OIDJSON          = 114
	OIDXML           = 142
	OIDCIDR          = 650
	OIDFloat4        = 700
	OIDFloat8        = 701
	OIDUnknown       = 705
	OIDMACAddr8      = 774
	OIDMoney         = 790
	OIDMACAddr       = 829
	OIDInet          = 869
	OIDBPChar        = 1042
	OIDVarchar       = 1043
	OIDDate          = 1082
	OIDTime          = 1083
	OIDTimestamp     = 1114
	OIDTimestamptz   = 1184
	OIDInterval      = 1186
	OIDTimetz        = 1266
	OIDBit           = 1560
	OIDVarbit        = 1562
	OIDNumeric       = 1700
	OIDRecord        = 2249
	OIDUUID          = 2950
	OIDJSONB         = 3802
	OIDInt4Range     = 3904
	OIDNumRange      = 3906
	OIDTsRange       = 3908
	OIDTstzRange     = 3910
	OIDDateRange     = 3912
	OIDInt8Range     = 3926
	OIDInt4Multi     = 4451
	OIDNumMulti      = 4532
	OIDTsMulti       = 4533
	OIDTstzMulti     = 4534
	OIDDateMulti     = 4535
	OIDInt8Multi     = 4536
	firstUserTypeOID = 16384
)

// Wire formats.
const (
	FormatText   = 0
	FormatBinary = 1
)

// Null is the canonical form of SQL NULL.
const Null = "null"

// pgEpochMicros is 2000-01-01T00:00:00Z in Unix microseconds, the zero
// point of PostgreSQL's binary dates and timestamps.
const pgEpochMicros = 946684800000000

// moneyFractionDigits is lc_monetary's fractional digits. The oracle's
// PostgreSQL containers use the image's en_US.utf8 locale (2 digits); a
// suite on a database with another lc_monetary must not use money.
const moneyFractionDigits = 2

// arrayElem maps built-in array type OIDs to their element type.
var arrayElem = map[uint32]uint32{
	1000: OIDBool, 1001: OIDBytea, 1002: OIDChar, 1003: OIDName, 1005: OIDInt2, 1007: OIDInt4,
	1009: OIDText, 1014: OIDBPChar, 1015: OIDVarchar, 1016: OIDInt8, 1021: OIDFloat4, 1022: OIDFloat8,
	1028: OIDOID, 1182: OIDDate, 1183: OIDTime, 1115: OIDTimestamp, 1185: OIDTimestamptz,
	1187: OIDInterval, 1231: OIDNumeric, 2951: OIDUUID, 199: OIDJSON, 3807: OIDJSONB, 1270: OIDTimetz,
	791: OIDMoney, 1040: OIDMACAddr, 775: OIDMACAddr8, 1041: OIDInet, 651: OIDCIDR, 1561: OIDBit,
	1563: OIDVarbit, 3905: OIDInt4Range, 3907: OIDNumRange, 3909: OIDTsRange, 3911: OIDTstzRange,
	3913: OIDDateRange, 3927: OIDInt8Range, 143: OIDXML,
}

// rangeSub maps built-in range types to their subtype.
var rangeSub = map[uint32]uint32{
	OIDInt4Range: OIDInt4, OIDInt8Range: OIDInt8, OIDNumRange: OIDNumeric,
	OIDTsRange: OIDTimestamp, OIDTstzRange: OIDTimestamptz, OIDDateRange: OIDDate,
}

// multiRange maps built-in multirange types to their range type.
var multiRange = map[uint32]uint32{
	OIDInt4Multi: OIDInt4Range, OIDInt8Multi: OIDInt8Range, OIDNumMulti: OIDNumRange,
	OIDTsMulti: OIDTsRange, OIDTstzMulti: OIDTstzRange, OIDDateMulti: OIDDateRange,
}

// TypeInfo describes a type from the server's catalogue.
type TypeInfo struct {
	OID  uint32
	Name string
	// Kind is pg_type.typtype: b base, e enum, c composite, d domain,
	// r range, m multirange, p pseudo.
	Kind byte
	// Elem is the element type of an array type, else 0.
	Elem uint32
	// Base is a domain's base type.
	Base uint32
	// Sub is a range's subtype; for a multirange, Range is its range type.
	Sub   uint32
	Range uint32
	// Fields are a composite's attribute types in order.
	Fields []uint32
}

// Catalog looks up types the package does not know by OID. Nil means no
// catalogue: user-defined types are then an error.
type Catalog interface {
	Lookup(oid uint32) (*TypeInfo, error)
}

// Error is a value that cannot be canonicalised.
type Error struct {
	OID    uint32
	Type   string
	Format int16
	Reason string
}

func (e *Error) Error() string {
	name := e.Type
	if name == "" {
		name = "oid " + strconv.FormatUint(uint64(e.OID), 10)
	}
	f := "text"
	if e.Format == FormatBinary {
		f = "binary"
	}
	return fmt.Sprintf("cannot canonicalise a value of type %s (%s format): %s", name, f, e.Reason)
}

// Decode returns the canonical string of one value. oid 0 means the type
// is unknown (the value is recorded as untyped text).
func Decode(cat Catalog, oid uint32, format int16, data []byte, isNull bool) (string, error) {
	if isNull {
		return Null, nil
	}
	d := &decoder{cat: cat}
	s, err := d.value(oid, format, data)
	if err != nil {
		var pe *Error
		if e, ok := err.(*Error); ok {
			pe = e
		} else {
			pe = &Error{OID: oid, Format: format, Reason: err.Error()}
		}
		if pe.Type == "" {
			pe.Type = d.name(pe.OID)
		}
		return "", pe
	}
	return s, nil
}

// Canonical is Decode without a catalogue; a value it cannot decode comes
// back as "error:<reason>", which never equals a decoded value.
func Canonical(oid uint32, format int16, data []byte, isNull bool) string {
	s, err := Decode(nil, oid, format, data, isNull)
	if err != nil {
		return "error:" + err.Error()
	}
	return s
}

type decoder struct {
	cat Catalog
}

// builtinNames names built-in types for error messages.
var builtinNames = map[uint32]string{
	OIDBool: "bool", OIDBytea: "bytea", OIDChar: "char", OIDName: "name", OIDInt8: "int8", OIDInt2: "int2",
	OIDInt4: "int4", OIDText: "text", OIDOID: "oid", OIDJSON: "json", OIDXML: "xml", OIDFloat4: "float4",
	OIDFloat8: "float8", OIDMoney: "money", OIDBPChar: "bpchar", OIDVarchar: "varchar", OIDDate: "date",
	OIDTime: "time", OIDTimestamp: "timestamp", OIDTimestamptz: "timestamptz", OIDInterval: "interval",
	OIDTimetz: "timetz", OIDBit: "bit", OIDVarbit: "varbit", OIDNumeric: "numeric", OIDUUID: "uuid",
	OIDJSONB: "jsonb", OIDInet: "inet", OIDCIDR: "cidr", OIDMACAddr: "macaddr", OIDMACAddr8: "macaddr8",
	OIDRecord: "record", 600: "point", 601: "lseg", 602: "path", 603: "box", 604: "polygon", 628: "line",
	718: "circle", 3614: "tsvector", 3615: "tsquery", 4072: "jsonpath", 2205: "regclass", 24: "regproc",
	3220: "pg_lsn", 5038: "pg_snapshot", 2970: "txid_snapshot",
}

func (d *decoder) name(oid uint32) string {
	if n, ok := builtinNames[oid]; ok {
		return n
	}
	if d.cat != nil {
		if ti, err := d.cat.Lookup(oid); err == nil && ti != nil && ti.Name != "" {
			return ti.Name
		}
	}
	return ""
}

func (d *decoder) value(oid uint32, format int16, data []byte) (string, error) {
	if format != FormatText && format != FormatBinary {
		return "", &Error{OID: oid, Format: format, Reason: "unknown wire format"}
	}
	if s, ok, err := builtin(oid, format, data); ok {
		return s, err
	}
	if elem, ok := arrayElem[oid]; ok {
		return d.array(elem, format, data)
	}
	if sub, ok := rangeSub[oid]; ok {
		return d.rangeValue(sub, format, data)
	}
	if r, ok := multiRange[oid]; ok {
		return d.multirange(rangeSub[r], format, data)
	}
	if oid < firstUserTypeOID || d.cat == nil {
		return "", &Error{OID: oid, Format: format, Reason: "type not supported"}
	}
	ti, err := d.cat.Lookup(oid)
	if err != nil || ti == nil {
		return "", &Error{OID: oid, Format: format, Reason: fmt.Sprintf("type lookup failed: %v", err)}
	}
	switch {
	case ti.Kind == 'e':
		return "enum:" + string(data), nil
	case ti.Kind == 'd':
		return d.value(ti.Base, format, data)
	case ti.Kind == 'r':
		return d.rangeValue(ti.Sub, format, data)
	case ti.Kind == 'm':
		sub := ti.Sub
		return d.multirange(sub, format, data)
	case ti.Kind == 'c':
		return d.composite(ti, format, data)
	case ti.Elem != 0:
		return d.array(ti.Elem, format, data)
	}
	return "", &Error{OID: oid, Type: ti.Name, Format: format, Reason: "type not supported"}
}

// builtin decodes the scalar types. ok is false for types it does not
// handle.
func builtin(oid uint32, format int16, b []byte) (string, bool, error) {
	if format == FormatText {
		s, err := textValue(oid, string(b))
		if err == errNotBuiltin {
			return "", false, nil
		}
		return s, true, err
	}
	s, err := binaryValue(oid, b)
	if err == errNotBuiltin {
		return "", false, nil
	}
	return s, true, err
}

var errNotBuiltin = fmt.Errorf("not a built-in scalar")

func textValue(oid uint32, s string) (string, error) {
	switch oid {
	case 0:
		return "untyped:" + s, nil
	case OIDBool:
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "t", "true", "1", "y", "yes", "on":
			return "bool:true", nil
		case "f", "false", "0", "n", "no", "off":
			return "bool:false", nil
		}
		return "", fmt.Errorf("bad bool %q", s)
	case OIDInt2, OIDInt4, OIDInt8, OIDOID, OIDXID, OIDCID:
		n, ok := new(big.Int).SetString(strings.TrimSpace(s), 10)
		if !ok {
			return "", fmt.Errorf("bad integer %q", s)
		}
		return "int:" + n.String(), nil
	case OIDFloat4, OIDFloat8:
		return floatText(oid, s)
	case OIDNumeric:
		return numericText(s)
	case OIDText, OIDVarchar, OIDBPChar, OIDName, OIDChar, OIDUnknown, OIDXML:
		return "text:" + s, nil
	case OIDUUID:
		return uuidText(s)
	case OIDBytea:
		return byteaText(s)
	case OIDDate:
		return dateText(s)
	case OIDTime:
		return timeText(s)
	case OIDTimetz:
		return timetzText(s)
	case OIDTimestamp, OIDTimestamptz:
		return timestampText(oid, s)
	case OIDInterval:
		return intervalText(s)
	case OIDJSON, OIDJSONB:
		return jsonText([]byte(s))
	case OIDMoney:
		return moneyText(s)
	case OIDBit, OIDVarbit:
		return bitsText(s)
	case OIDInet, OIDCIDR:
		return inetText(oid, s)
	case OIDMACAddr, OIDMACAddr8:
		return macText(oid, s)
	}
	return "", errNotBuiltin
}

func binaryValue(oid uint32, b []byte) (string, error) {
	need := func(n int) error {
		if len(b) != n {
			return fmt.Errorf("length %d, want %d", len(b), n)
		}
		return nil
	}
	switch oid {
	case OIDBool:
		if err := need(1); err != nil {
			return "", err
		}
		return "bool:" + strconv.FormatBool(b[0] != 0), nil
	case OIDInt2:
		if err := need(2); err != nil {
			return "", err
		}
		return "int:" + strconv.FormatInt(int64(int16(binary.BigEndian.Uint16(b))), 10), nil
	case OIDInt4:
		if err := need(4); err != nil {
			return "", err
		}
		return "int:" + strconv.FormatInt(int64(int32(binary.BigEndian.Uint32(b))), 10), nil
	case OIDOID, OIDXID, OIDCID:
		if err := need(4); err != nil {
			return "", err
		}
		return "int:" + strconv.FormatUint(uint64(binary.BigEndian.Uint32(b)), 10), nil
	case OIDInt8:
		if err := need(8); err != nil {
			return "", err
		}
		return "int:" + strconv.FormatInt(int64(binary.BigEndian.Uint64(b)), 10), nil
	case OIDFloat4:
		if err := need(4); err != nil {
			return "", err
		}
		return "float:" + formatFloat(float64(math.Float32frombits(binary.BigEndian.Uint32(b))), 32), nil
	case OIDFloat8:
		if err := need(8); err != nil {
			return "", err
		}
		return "float:" + formatFloat(math.Float64frombits(binary.BigEndian.Uint64(b)), 64), nil
	case OIDNumeric:
		return numericBinary(b)
	case OIDText, OIDVarchar, OIDBPChar, OIDName, OIDChar, OIDUnknown, OIDXML:
		return "text:" + string(b), nil
	case OIDUUID:
		if err := need(16); err != nil {
			return "", err
		}
		return "uuid:" + formatUUID(b), nil
	case OIDBytea:
		return "bytes:" + hex.EncodeToString(b), nil
	case OIDDate:
		if err := need(4); err != nil {
			return "", err
		}
		days := int32(binary.BigEndian.Uint32(b))
		switch days {
		case math.MaxInt32:
			return "date:infinity", nil
		case math.MinInt32:
			return "date:-infinity", nil
		}
		t := time.UnixMicro(pgEpochMicros).UTC().AddDate(0, 0, int(days))
		if err := supportedYear(t); err != nil {
			return "", err
		}
		return "date:" + t.Format("2006-01-02"), nil
	case OIDTime:
		if err := need(8); err != nil {
			return "", err
		}
		return "time:" + clockMicros(int64(binary.BigEndian.Uint64(b))), nil
	case OIDTimetz:
		if err := need(12); err != nil {
			return "", err
		}
		us := int64(binary.BigEndian.Uint64(b[:8]))
		west := int32(binary.BigEndian.Uint32(b[8:]))
		return "timetz:" + clockMicros(us) + formatOffset(-int(west)), nil
	case OIDTimestamp, OIDTimestamptz:
		if err := need(8); err != nil {
			return "", err
		}
		us := int64(binary.BigEndian.Uint64(b))
		prefix := "ts:"
		if oid == OIDTimestamptz {
			prefix = "tstz:"
		}
		switch us {
		case math.MaxInt64:
			return prefix + "infinity", nil
		case math.MinInt64:
			return prefix + "-infinity", nil
		}
		t := time.UnixMicro(pgEpochMicros + us).UTC()
		if err := supportedYear(t); err != nil {
			return "", err
		}
		if oid == OIDTimestamptz {
			return prefix + formatUTC(t), nil
		}
		return prefix + formatLocal(t), nil
	case OIDInterval:
		if err := need(16); err != nil {
			return "", err
		}
		us := int64(binary.BigEndian.Uint64(b[0:8]))
		days := int32(binary.BigEndian.Uint32(b[8:12]))
		months := int32(binary.BigEndian.Uint32(b[12:16]))
		return formatInterval(int64(months), int64(days), us), nil
	case OIDJSON:
		return jsonText(b)
	case OIDJSONB:
		if len(b) < 1 || b[0] != 1 {
			return "", fmt.Errorf("jsonb version")
		}
		return jsonText(b[1:])
	case OIDMoney:
		if err := need(8); err != nil {
			return "", err
		}
		return "money:" + scaledDecimal(big.NewInt(int64(binary.BigEndian.Uint64(b))), moneyFractionDigits), nil
	case OIDBit, OIDVarbit:
		if len(b) < 4 {
			return "", fmt.Errorf("bit string length")
		}
		n := int(int32(binary.BigEndian.Uint32(b)))
		if n < 0 || len(b) != 4+(n+7)/8 {
			return "", fmt.Errorf("bit string length")
		}
		var sb strings.Builder
		for i := 0; i < n; i++ {
			if b[4+i/8]&(0x80>>(i%8)) != 0 {
				sb.WriteByte('1')
			} else {
				sb.WriteByte('0')
			}
		}
		return "bits:" + sb.String(), nil
	case OIDInet, OIDCIDR:
		return inetBinary(oid, b)
	case OIDMACAddr, OIDMACAddr8:
		want := 6
		if oid == OIDMACAddr8 {
			want = 8
		}
		if err := need(want); err != nil {
			return "", err
		}
		return macCanonical(oid, b), nil
	}
	return "", errNotBuiltin
}

func formatFloat(f float64, bits int) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	return strconv.FormatFloat(f, 'g', -1, bits)
}

func floatText(oid uint32, s string) (string, error) {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "nan":
		return "float:NaN", nil
	case "infinity", "inf", "+infinity":
		return "float:Infinity", nil
	case "-infinity", "-inf":
		return "float:-Infinity", nil
	}
	bits := 64
	if oid == OIDFloat4 {
		bits = 32
	}
	f, err := strconv.ParseFloat(s, bits)
	if err != nil {
		return "", err
	}
	return "float:" + formatFloat(f, bits), nil
}

// ScaledDecimal reads a decimal and returns it in plain notation with its
// scale (digits after the point) kept: "100.00" stays "100.00",
// "1.5E+2" becomes "150", "-0.0" becomes "0.0". ok is false for text
// that is not a decimal.
func ScaledDecimal(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	mant, exp := s, 0
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		e, err := strconv.Atoi(s[i+1:])
		if err != nil {
			return "", false
		}
		mant, exp = s[:i], e
	}
	neg := false
	switch {
	case strings.HasPrefix(mant, "-"):
		neg, mant = true, mant[1:]
	case strings.HasPrefix(mant, "+"):
		mant = mant[1:]
	}
	intPart, frac, _ := strings.Cut(mant, ".")
	if intPart == "" && frac == "" {
		return "", false
	}
	digits := intPart + frac
	for _, c := range digits {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	scale := len(frac) - exp
	n, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		n = new(big.Int)
	}
	if scale < 0 {
		n.Mul(n, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-scale)), nil))
		scale = 0
	}
	if neg {
		n.Neg(n)
	}
	return scaledDecimal(n, scale), true
}

// scaledDecimal writes unscaled × 10^-scale with exactly scale digits
// after the point. Negative zero is written without its sign.
func scaledDecimal(unscaled *big.Int, scale int) string {
	neg := unscaled.Sign() < 0
	digits := new(big.Int).Abs(unscaled).String()
	if scale > 0 {
		for len(digits) <= scale {
			digits = "0" + digits
		}
		digits = digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	}
	if neg {
		return "-" + digits
	}
	return digits
}

// NormalizeDecimal writes a decimal by value only: no trailing fractional
// zeros, so 100.00 and 100 are one value. Used only where a suite opts out
// of comparing scale.
func NormalizeDecimal(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if strings.EqualFold(s, "nan") {
		return "NaN", true
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return "", false
	}
	if r.IsInt() {
		return r.Num().String(), true
	}
	places := 0
	scaled := new(big.Rat).Set(r)
	ten := big.NewRat(10, 1)
	for !scaled.IsInt() {
		if places > maxDecimalPlaces {
			return "", false
		}
		scaled.Mul(scaled, ten)
		places++
	}
	out := r.FloatString(places)
	if out == "-0" {
		out = "0"
	}
	return out, true
}

// maxDecimalPlaces bounds the search for an exact decimal expansion;
// PostgreSQL numeric allows 16383 digits after the point.
const maxDecimalPlaces = 16383

func numericText(s string) (string, error) {
	t := strings.TrimSpace(s)
	switch strings.ToLower(t) {
	case "nan":
		return "num:NaN", nil
	case "infinity", "+infinity", "inf":
		return "num:Infinity", nil
	case "-infinity", "-inf":
		return "num:-Infinity", nil
	}
	n, ok := ScaledDecimal(t)
	if !ok {
		return "", fmt.Errorf("bad numeric %q", s)
	}
	return "num:" + n, nil
}

func numericBinary(b []byte) (string, error) {
	if len(b) < 8 {
		return "", fmt.Errorf("numeric length %d", len(b))
	}
	ndigits := int(binary.BigEndian.Uint16(b[0:2]))
	weight := int(int16(binary.BigEndian.Uint16(b[2:4])))
	sign := binary.BigEndian.Uint16(b[4:6])
	dscale := int(binary.BigEndian.Uint16(b[6:8]))
	if len(b) != 8+2*ndigits {
		return "", fmt.Errorf("numeric digits")
	}
	switch sign {
	case 0xC000:
		return "num:NaN", nil
	case 0xD000:
		return "num:Infinity", nil
	case 0xF000:
		return "num:-Infinity", nil
	}
	// value = Σ digit[i] × 10000^(weight-i); express as an integer scaled
	// by 10^(4×(ndigits-weight-1)), then rescale to dscale.
	n := new(big.Int)
	base := big.NewInt(10000)
	for i := 0; i < ndigits; i++ {
		n.Mul(n, base)
		n.Add(n, big.NewInt(int64(binary.BigEndian.Uint16(b[8+2*i:]))))
	}
	scale := 4 * (ndigits - weight - 1) // digits after the point in n
	ten := big.NewInt(10)
	for scale < dscale {
		n.Mul(n, ten)
		scale++
	}
	for scale > dscale {
		q, r := new(big.Int).QuoRem(n, ten, new(big.Int))
		if r.Sign() != 0 {
			break // more digits than dscale: keep them, never round
		}
		n = q
		scale--
	}
	if sign == 0x4000 {
		n.Neg(n)
	}
	if scale < 0 {
		n.Mul(n, new(big.Int).Exp(ten, big.NewInt(int64(-scale)), nil))
		scale = 0
	}
	return "num:" + scaledDecimal(n, scale), nil
}

func formatUUID(b []byte) string {
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func uuidText(s string) (string, error) {
	h := strings.ToLower(strings.NewReplacer("-", "", "{", "", "}", "").Replace(strings.TrimSpace(s)))
	b, err := hex.DecodeString(h)
	if err != nil || len(b) != 16 {
		return "", fmt.Errorf("bad uuid %q", s)
	}
	return "uuid:" + formatUUID(b), nil
}

func byteaText(s string) (string, error) {
	if strings.HasPrefix(s, `\x`) {
		b, err := hex.DecodeString(s[2:])
		if err != nil {
			return "", err
		}
		return "bytes:" + hex.EncodeToString(b), nil
	}
	var out bytes.Buffer
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			out.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) && s[i+1] == '\\' {
			out.WriteByte('\\')
			i++
			continue
		}
		if i+3 < len(s) {
			v, err := strconv.ParseUint(s[i+1:i+4], 8, 8)
			if err != nil {
				return "", err
			}
			out.WriteByte(byte(v))
			i += 3
			continue
		}
		return "", fmt.Errorf("bad bytea escape")
	}
	return "bytes:" + hex.EncodeToString(out.Bytes()), nil
}

func jsonText(b []byte) (string, error) {
	v, err := DecodeJSON(b)
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return "json:" + string(out), nil
}

// DecodeJSON decodes one JSON document keeping numbers exact.
func DecodeJSON(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("trailing data after JSON value")
	}
	return v, nil
}

func moneyText(s string) (string, error) {
	t := strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		neg, t = true, t[1:len(t)-1]
	}
	if strings.HasPrefix(t, "-") {
		neg, t = !neg, t[1:]
	}
	t = strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || r == '.' || r == '-' {
			return r
		}
		return -1
	}, t)
	if strings.HasPrefix(t, "-") {
		neg, t = !neg, t[1:]
	}
	n, ok := ScaledDecimal(t)
	if !ok {
		return "", fmt.Errorf("bad money %q", s)
	}
	r, _ := new(big.Rat).SetString(n)
	r.Mul(r, big.NewRat(100, 1))
	if !r.IsInt() {
		return "", fmt.Errorf("money %q has more than %d fractional digits", s, moneyFractionDigits)
	}
	u := r.Num()
	if neg {
		u.Neg(u)
	}
	return "money:" + scaledDecimal(u, moneyFractionDigits), nil
}

func bitsText(s string) (string, error) {
	t := strings.TrimSpace(s)
	for _, c := range t {
		if c != '0' && c != '1' {
			return "", fmt.Errorf("bad bit string %q", s)
		}
	}
	return "bits:" + t, nil
}
