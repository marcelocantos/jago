// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package pgval turns PostgreSQL values, in text or binary wire format,
// into one canonical string per logical value. The SQL, state and peer
// channels all use it, so a value bound by pgjdbc in text and the same
// value bound by pgx in binary give the same string.
//
// The form is "<family>:<value>": int:42, num:100.5, text:abc,
// bool:true, uuid:…, bytes:<hex>, date:2026-12-10,
// ts:2026-12-10T10:00:00.5 (no zone), tstz:2026-12-10T10:00:00.5Z
// (always UTC), json:<compact, keys sorted>, float:1.5, null.
// A value whose type is not known is "untyped:<text>"; a type this
// package does not decode is "oid<N>:<text>" or "oid<N>:hex:<bytes>".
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

// Type OIDs this package decodes.
const (
	OIDBool        = 16
	OIDBytea       = 17
	OIDChar        = 18
	OIDName        = 19
	OIDInt8        = 20
	OIDInt2        = 21
	OIDInt4        = 23
	OIDText        = 25
	OIDOID         = 26
	OIDJSON        = 114
	OIDXML         = 142
	OIDFloat4      = 700
	OIDFloat8      = 701
	OIDUnknown     = 705
	OIDBPChar      = 1042
	OIDVarchar     = 1043
	OIDDate        = 1082
	OIDTime        = 1083
	OIDTimestamp   = 1114
	OIDTimestamptz = 1184
	OIDInterval    = 1186
	OIDNumeric     = 1700
	OIDUUID        = 2950
	OIDJSONB       = 3802
)

// Wire formats.
const (
	FormatText   = 0
	FormatBinary = 1
)

// Null is the canonical form of SQL NULL.
const Null = "null"

// pgEpoch is the zero point of PostgreSQL's binary dates and timestamps.
var pgEpoch = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// Canonical returns the canonical string of one value. oid 0 means the
// type is unknown.
func Canonical(oid uint32, format int16, data []byte, isNull bool) string {
	if isNull {
		return Null
	}
	var s string
	var err error
	if format == FormatBinary {
		s, err = binaryValue(oid, data)
	} else {
		s, err = textValue(oid, string(data))
	}
	if err != nil {
		// Undecodable: keep the bytes so nothing is lost, and make the
		// failure visible in the value itself.
		if format == FormatBinary {
			return fmt.Sprintf("oid%d:undecodable:hex:%s", oid, hex.EncodeToString(data))
		}
		return fmt.Sprintf("oid%d:undecodable:%s", oid, data)
	}
	return s
}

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
	case OIDInt2, OIDInt4, OIDInt8, OIDOID:
		n, ok := new(big.Int).SetString(strings.TrimSpace(s), 10)
		if !ok {
			return "", fmt.Errorf("bad int %q", s)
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
	case OIDTimestamp:
		t, err := parseTimestamp(s, false)
		if err != nil {
			return "", err
		}
		return "ts:" + formatLocal(t), nil
	case OIDTimestamptz:
		t, err := parseTimestamp(s, true)
		if err != nil {
			return "", err
		}
		return "tstz:" + formatUTC(t), nil
	case OIDJSON, OIDJSONB:
		return jsonText([]byte(s))
	}
	return fmt.Sprintf("oid%d:%s", oid, s), nil
}

func binaryValue(oid uint32, b []byte) (string, error) {
	switch oid {
	case OIDBool:
		if len(b) != 1 {
			return "", fmt.Errorf("bool length %d", len(b))
		}
		return "bool:" + strconv.FormatBool(b[0] != 0), nil
	case OIDInt2:
		if len(b) != 2 {
			return "", fmt.Errorf("int2 length %d", len(b))
		}
		return "int:" + strconv.FormatInt(int64(int16(binary.BigEndian.Uint16(b))), 10), nil
	case OIDInt4:
		if len(b) != 4 {
			return "", fmt.Errorf("int4 length %d", len(b))
		}
		return "int:" + strconv.FormatInt(int64(int32(binary.BigEndian.Uint32(b))), 10), nil
	case OIDOID:
		if len(b) != 4 {
			return "", fmt.Errorf("oid length %d", len(b))
		}
		return "int:" + strconv.FormatUint(uint64(binary.BigEndian.Uint32(b)), 10), nil
	case OIDInt8:
		if len(b) != 8 {
			return "", fmt.Errorf("int8 length %d", len(b))
		}
		return "int:" + strconv.FormatInt(int64(binary.BigEndian.Uint64(b)), 10), nil
	case OIDFloat4:
		if len(b) != 4 {
			return "", fmt.Errorf("float4 length %d", len(b))
		}
		return "float:" + formatFloat(float64(math.Float32frombits(binary.BigEndian.Uint32(b))), 32), nil
	case OIDFloat8:
		if len(b) != 8 {
			return "", fmt.Errorf("float8 length %d", len(b))
		}
		return "float:" + formatFloat(math.Float64frombits(binary.BigEndian.Uint64(b)), 64), nil
	case OIDNumeric:
		return numericBinary(b)
	case OIDText, OIDVarchar, OIDBPChar, OIDName, OIDChar, OIDUnknown, OIDXML:
		return "text:" + string(b), nil
	case OIDUUID:
		if len(b) != 16 {
			return "", fmt.Errorf("uuid length %d", len(b))
		}
		return "uuid:" + formatUUID(b), nil
	case OIDBytea:
		return "bytes:" + hex.EncodeToString(b), nil
	case OIDDate:
		if len(b) != 4 {
			return "", fmt.Errorf("date length %d", len(b))
		}
		days := int32(binary.BigEndian.Uint32(b))
		switch days {
		case math.MaxInt32:
			return "date:infinity", nil
		case math.MinInt32:
			return "date:-infinity", nil
		}
		return "date:" + pgEpoch.AddDate(0, 0, int(days)).Format("2006-01-02"), nil
	case OIDTime:
		if len(b) != 8 {
			return "", fmt.Errorf("time length %d", len(b))
		}
		us := int64(binary.BigEndian.Uint64(b))
		t := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(us) * time.Microsecond)
		return "time:" + trimFraction(t.Format("15:04:05.000000")), nil
	case OIDTimestamp, OIDTimestamptz:
		if len(b) != 8 {
			return "", fmt.Errorf("timestamp length %d", len(b))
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
		t := pgEpoch.Add(time.Duration(us) * time.Microsecond)
		if oid == OIDTimestamptz {
			return prefix + formatUTC(t), nil
		}
		return prefix + formatLocal(t), nil
	case OIDJSON:
		return jsonText(b)
	case OIDJSONB:
		if len(b) < 1 || b[0] != 1 {
			return "", fmt.Errorf("jsonb version")
		}
		return jsonText(b[1:])
	case OIDInterval:
		if len(b) != 16 {
			return "", fmt.Errorf("interval length %d", len(b))
		}
		us := int64(binary.BigEndian.Uint64(b[0:8]))
		days := int32(binary.BigEndian.Uint32(b[8:12]))
		months := int32(binary.BigEndian.Uint32(b[12:16]))
		return fmt.Sprintf("interval:%dmon%dd%dus", months, days, us), nil
	}
	return fmt.Sprintf("oid%d:hex:%s", oid, hex.EncodeToString(b)), nil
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

// NormalizeDecimal writes a decimal without a sign on zero, without
// leading zeros and without trailing fractional zeros, so 100.00 and
// 100 are the same value.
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
	// A decimal input has a denominator of the form 2^a*5^b, so some
	// number of places represents it exactly; find it.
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
	n, ok := NormalizeDecimal(s)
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
	// value = sum(digit[i] * 10000^(weight-i))
	val := new(big.Rat)
	base := big.NewRat(10000, 1)
	for i := 0; i < ndigits; i++ {
		d := int64(binary.BigEndian.Uint16(b[8+2*i:]))
		p := weight - i
		term := new(big.Rat).SetInt64(d)
		term.Mul(term, ratPow(base, p))
		val.Add(val, term)
	}
	if sign == 0x4000 {
		val.Neg(val)
	}
	// 4 decimal digits per base-10000 digit below the point.
	frac := 0
	if lowest := weight - ndigits + 1; lowest < 0 {
		frac = -lowest * 4
	}
	n, ok := NormalizeDecimal(val.FloatString(frac))
	if !ok {
		return "", fmt.Errorf("numeric")
	}
	return "num:" + n, nil
}

func ratPow(base *big.Rat, p int) *big.Rat {
	r := big.NewRat(1, 1)
	if p >= 0 {
		for range p {
			r.Mul(r, base)
		}
		return r
	}
	for range -p {
		r.Quo(r, base)
	}
	return r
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
	// Escape format.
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

func dateText(s string) (string, error) {
	s = strings.TrimSpace(s)
	switch s {
	case "infinity", "-infinity":
		return "date:" + s, nil
	}
	if len(s) < 10 {
		return "", fmt.Errorf("bad date %q", s)
	}
	// pgjdbc may append a zone to a date; the date part is what counts.
	t, err := time.Parse("2006-01-02", s[:10])
	if err != nil {
		return "", err
	}
	return "date:" + t.Format("2006-01-02"), nil
}

func timeText(s string) (string, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"15:04:05.999999999", "15:04:05", "15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			return "time:" + trimFraction(t.Format("15:04:05.000000")), nil
		}
	}
	return "", fmt.Errorf("bad time %q", s)
}

// parseTimestamp accepts PostgreSQL's output and the forms drivers send:
// a space or T between date and time, an optional fraction, and an
// optional zone as Z, +hh, +hhmm or +hh:mm.
func parseTimestamp(s string, withZone bool) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "infinity" || s == "-infinity" {
		return time.Time{}, fmt.Errorf("infinite timestamp")
	}
	s = strings.Replace(s, "T", " ", 1)
	// Split off the zone.
	zone := ""
	if strings.HasSuffix(s, "Z") {
		zone = "+00:00"
		s = strings.TrimSuffix(s, "Z")
	} else if i := strings.LastIndexAny(s, "+-"); i > 10 {
		zone = s[i:]
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	t, err := time.Parse("2006-01-02 15:04:05.999999999", s)
	if err != nil {
		t, err = time.Parse("2006-01-02 15:04", s)
		if err != nil {
			return time.Time{}, err
		}
	}
	if !withZone || zone == "" {
		return t, nil
	}
	sign := 1
	if zone[0] == '-' {
		sign = -1
	}
	z := strings.ReplaceAll(zone[1:], ":", "")
	var h, m, sec int
	switch len(z) {
	case 2:
		h, _ = strconv.Atoi(z)
	case 4:
		h, _ = strconv.Atoi(z[:2])
		m, _ = strconv.Atoi(z[2:])
	case 6:
		h, _ = strconv.Atoi(z[:2])
		m, _ = strconv.Atoi(z[2:4])
		sec, _ = strconv.Atoi(z[4:])
	default:
		return time.Time{}, fmt.Errorf("bad zone %q", zone)
	}
	off := sign * (h*3600 + m*60 + sec)
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(),
		time.FixedZone("", off)).UTC(), nil
}

func trimFraction(s string) string {
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	return s
}

func formatLocal(t time.Time) string {
	return trimFraction(t.Format("2006-01-02T15:04:05.000000"))
}

func formatUTC(t time.Time) string {
	return trimFraction(t.UTC().Format("2006-01-02T15:04:05.000000")) + "Z"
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
