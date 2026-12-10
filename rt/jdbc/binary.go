// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
)

// Once pgjdbc has prepared a statement on the server and learnt its
// result fields, it asks for the results of most column types in
// binary form (internal/pgwire/querycache.go). The pack asks for the
// same formats, so those columns arrive as the same bytes, and the
// getters read them with ports of pgjdbc's own binary readers: this
// file. Each function names the pgjdbc method it ports; the sources
// are pgjdbc 42.7.11 and 42.7.14 (org.postgresql.jdbc.PgResultSet,
// TimestampUtils, ArrayDecoding, ArrayEncoding, PgArray,
// org.postgresql.util.ByteConverter), which agree on everything here
// except the scale applied to a numeric (getNumeric). A column type
// pgjdbc receives in binary that this file does not read (point, box)
// is refused by name. Fixtures: jdbc/r3-binary-matrix-*, the
// recorded matrix of every column type and getter before and after
// the threshold.

const millisPerDay = 86_400_000

// pgjdbc's infinity sentinels (PGStatement).
const (
	datePositiveInfinity        = 9223372036825200000
	dateNegativeInfinity        = -9223372036832400000
	datePositiveSmallerInfinity = 185543533774800000
	dateNegativeSmallerInfinity = -185543533774800000
)

// The long range pgjdbc accepts from a binary float before it stops
// truncating (PgResultSet.LONG_MAX_FLOAT and friends): nextDown of the
// float and double nearest Long.MAX_VALUE, nextUp of those nearest
// Long.MIN_VALUE.
var (
	longMaxFloat  = float64(math.Nextafter32(float32(math.MaxInt64), float32(math.Inf(-1))))
	longMinFloat  = float64(math.Nextafter32(float32(math.MinInt64), float32(math.Inf(1))))
	longMaxDouble = math.Nextafter(float64(math.MaxInt64), math.Inf(-1))
	longMinDouble = math.Nextafter(float64(math.MinInt64), math.Inf(1))
)

// isBinary is PgResultSet.isBinary.
func (rs *ResultSet) isBinary(index int32) bool {
	return rs.res != nil && rs.res.Binary(int(index-1))
}

// ByteConverter.int2, int4, int8, float4, float8.
func beInt2(b []byte) int16     { return int16(binary.BigEndian.Uint16(b)) }
func beInt4(b []byte) int32     { return int32(binary.BigEndian.Uint32(b)) }
func beInt8(b []byte) int64     { return int64(binary.BigEndian.Uint64(b)) }
func beFloat4(b []byte) float32 { return math.Float32frombits(binary.BigEndian.Uint32(b)) }
func beFloat8(b []byte) float64 { return math.Float64frombits(binary.BigEndian.Uint64(b)) }

// binaryNumeric is ByteConverter.numeric: a BigDecimal whose scale is
// the value's display scale (for a whole number, 0), or for NaN and
// the infinities a Double. The decimal it builds from the base-10000
// digits is exactly the value with that scale, which is what this
// builds through the decimal text.
func binaryNumeric(b []byte) (*java.BigDecimal, float64, bool) {
	if len(b) < 8 {
		illegalArgument("number of bytes should be at-least 8")
	}
	n := int(binary.BigEndian.Uint16(b))
	weight := int(beInt2(b[2:]))
	sign := uint16(beInt2(b[4:]))
	scale := int(beInt2(b[6:]))
	if len(b) != n*2+8 {
		illegalArgument("invalid length of bytes \"numeric\" value")
	}
	switch sign {
	case 0x0000, 0x4000:
	case 0xC000:
		return nil, math.NaN(), true
	case 0xD000:
		return nil, math.Inf(1), true
	case 0xF000:
		return nil, math.Inf(-1), true
	default:
		illegalArgument("invalid sign in \"numeric\" value")
	}
	if scale&0x3FFF != scale {
		illegalArgument("invalid scale in \"numeric\" value")
	}
	// The digits, four to a group, with the point after group weight.
	var digits strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&digits, "%04d", binary.BigEndian.Uint16(b[8+2*i:]))
	}
	all := digits.String()
	pointAt := (weight + 1) * 4 // digits before the point
	var whole, frac string
	switch {
	case pointAt <= 0:
		whole = "0"
		frac = strings.Repeat("0", -pointAt) + all
	case pointAt >= len(all):
		whole = all + strings.Repeat("0", pointAt-len(all))
	default:
		whole, frac = all[:pointAt], all[pointAt:]
	}
	if len(frac) > scale {
		frac = frac[:scale]
	} else {
		frac += strings.Repeat("0", scale-len(frac))
	}
	whole = strings.TrimLeft(whole, "0")
	if whole == "" {
		whole = "0"
	}
	text := whole
	if scale > 0 {
		text += "." + frac
	}
	if sign == 0x4000 && strings.Trim(text, "0.") != "" {
		text = "-" + text
	}
	return java.NewBigDecimalString(text), 0, false
}

// pgOidName is Oid.toString: the name of the constant of that value
// in org.postgresql.core.Oid (its OID_TO_NAME, built from the class's
// fields), "<unknown:N>" for any other. 42.7.14 has a few more.
func pgOidName(oid uint32) string {
	if name, ok := oidConstants[oid]; ok {
		return name
	}
	if pgwire.CurrentDriver == pgwire.PgJDBC42_7_14 {
		if name, ok := oidConstants42714[oid]; ok {
			return name
		}
	}
	return "<unknown:" + strconv.FormatUint(uint64(oid), 10) + ">"
}

// oidConstants is Oid's constants in pgjdbc 42.7.11 (and 42.7.14).
var oidConstants = map[uint32]string{
	0:    "UNSPECIFIED",
	16:   "BOOL",
	17:   "BYTEA",
	18:   "CHAR",
	19:   "NAME",
	20:   "INT8",
	21:   "INT2",
	23:   "INT4",
	25:   "TEXT",
	26:   "OID",
	114:  "JSON",
	142:  "XML",
	143:  "XML_ARRAY",
	199:  "JSON_ARRAY",
	600:  "POINT",
	601:  "LSEG",
	602:  "PATH",
	603:  "BOX",
	604:  "POLYGON",
	628:  "LINE",
	650:  "CIDR",
	700:  "FLOAT4",
	701:  "FLOAT8",
	718:  "CIRCLE",
	774:  "MACADDR8",
	790:  "MONEY",
	791:  "MONEY_ARRAY",
	829:  "MACADDR",
	869:  "INET",
	1000: "BOOL_ARRAY",
	1001: "BYTEA_ARRAY",
	1002: "CHAR_ARRAY",
	1003: "NAME_ARRAY",
	1005: "INT2_ARRAY",
	1007: "INT4_ARRAY",
	1009: "TEXT_ARRAY",
	1014: "BPCHAR_ARRAY",
	1015: "VARCHAR_ARRAY",
	1016: "INT8_ARRAY",
	1017: "POINT_ARRAY",
	1020: "BOX_ARRAY",
	1021: "FLOAT4_ARRAY",
	1022: "FLOAT8_ARRAY",
	1028: "OID_ARRAY",
	1042: "BPCHAR",
	1043: "VARCHAR",
	1082: "DATE",
	1083: "TIME",
	1114: "TIMESTAMP",
	1115: "TIMESTAMP_ARRAY",
	1182: "DATE_ARRAY",
	1183: "TIME_ARRAY",
	1184: "TIMESTAMPTZ",
	1185: "TIMESTAMPTZ_ARRAY",
	1186: "INTERVAL",
	1187: "INTERVAL_ARRAY",
	1231: "NUMERIC_ARRAY",
	1266: "TIMETZ",
	1270: "TIMETZ_ARRAY",
	1560: "BIT",
	1561: "BIT_ARRAY",
	1562: "VARBIT",
	1563: "VARBIT_ARRAY",
	1700: "NUMERIC",
	1790: "REF_CURSOR",
	2201: "REF_CURSOR_ARRAY",
	2278: "VOID",
	2950: "UUID",
	2951: "UUID_ARRAY",
	3614: "TSVECTOR",
	3615: "TSQUERY",
	3802: "JSONB",
	3807: "JSONB_ARRAY",
}

// oidConstants42714 are the constants 42.7.14 adds.
var oidConstants42714 = map[uint32]string{
	629:  "LINE_ARRAY",
	719:  "CIRCLE_ARRAY",
	1018: "LSEG_ARRAY",
	1019: "PATH_ARRAY",
	1027: "POLYGON_ARRAY",
	2249: "RECORD",
	2287: "RECORD_ARRAY",
}

func cannotConvertBinary(oid uint32, target string) {
	psql("Cannot convert the column of type "+pgOidName(oid)+" to requested type "+target+".", "42821")
}

// geometricTypes are the column types pgjdbc reads as its own
// geometric classes (org.postgresql.geometric.PGpoint and the rest);
// this pack refuses every getter on them, in text and in binary form.
// jdbc/r3-binary-matrix-point and -box record the refusal.
var geometricTypes = map[uint32]string{600: "point", 601: "lseg", 602: "path", 603: "box", 604: "polygon", 628: "line", 718: "circle"}

func refuseGeometric(oid uint32) {
	if name, ok := geometricTypes[oid]; ok {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: reading a column of the geometric type " + name + " is not implemented"))
	}
}

// readDoubleValue is PgResultSet.readDoubleValue.
func readDoubleValue(b []byte, oid uint32, target string) float64 {
	switch oid {
	case oidInt2:
		return float64(beInt2(b))
	case oidInt4:
		return float64(beInt4(b))
	case oidInt8:
		return float64(beInt8(b))
	case oidFloat4:
		return float64(beFloat4(b))
	case oidFloat8:
		return beFloat8(b)
	case oidNumeric:
		d, f, special := binaryNumeric(b)
		if special {
			return f
		}
		return d.DoubleValue()
	}
	cannotConvertBinary(oid, target)
	return 0
}

// readLongValue is PgResultSet.readLongValue. Its messages format the
// value with MessageFormat (grouping, at most three fraction digits).
func readLongValue(b []byte, oid uint32, min, max int64, target string) int64 {
	var val int64
	switch oid {
	case oidInt2:
		val = int64(beInt2(b))
	case oidInt4:
		val = int64(beInt4(b))
	case oidInt8:
		val = beInt8(b)
	case oidFloat4:
		f := beFloat4(b)
		if float64(f) <= longMaxFloat && float64(f) >= longMinFloat {
			val = int64(f)
		} else {
			// The Float is formatted through its double value.
			badValue(target, messageFormatJava(java.DoubleToString(float64(f))))
		}
	case oidFloat8:
		d := beFloat8(b)
		if d <= longMaxDouble && d >= longMinDouble {
			val = int64(d)
		} else {
			badValue(target, messageFormatJava(java.DoubleToString(d)))
		}
	case oidNumeric:
		d, _, special := binaryNumeric(b)
		if special {
			// ((BigDecimal) num) of a Double.
			throwJava(java.New1((*java.ClassCastException).InitM,
				"class java.lang.Double cannot be cast to class java.math.BigDecimal (java.lang.Double and java.math.BigDecimal are in module java.base of loader 'bootstrap')"))
		}
		whole := bigIntegerPart(d)
		if !whole.IsInt64() {
			badValue("long", messageFormatDecimal(d))
		}
		val = whole.Int64()
	default:
		cannotConvertBinary(oid, target)
	}
	if val < min || val > max {
		badValue(target, formatGrouped64(val))
	}
	return val
}

// formatGrouped64 is MessageFormat of a long.
func formatGrouped64(v int64) string {
	if v < 0 {
		return "-" + formatGrouped(strconv.FormatUint(uint64(-(v+1))+1, 10))
	}
	return formatGrouped(strconv.FormatInt(v, 10))
}

// messageFormatDecimal is MessageFormat of a BigDecimal: the default
// NumberFormat, grouping, at most three fraction digits rounded half
// even.
func messageFormatDecimal(d *java.BigDecimal) string {
	r := d.SetScaleMode(3, java.RoundingModeHalfEven).StripTrailingZeros().ToPlainString()
	sign := ""
	if strings.HasPrefix(r, "-") {
		sign, r = "-", r[1:]
	}
	whole, frac, _ := strings.Cut(r, ".")
	out := formatGrouped(whole)
	if frac != "" {
		out += "." + frac
	}
	if out == "0" {
		sign = ""
	}
	return sign + out
}

// Temporal values (TimestampUtils).

// toJavaSecs is TimestampUtils.toJavaSecs: seconds since 2000-01-01 in
// the proleptic Gregorian calendar the server counts in, to Unix
// seconds whose java.util calendar date (Julian before 15 October
// 1582) shows the same day.
func toJavaSecs(secs int64) int64 {
	secs += 946684800
	if secs < -12219292800 {
		secs += 86400 * 10
		if secs < -14825808000 {
			extraLeaps := int32((secs + 14825808000) / 3155760000)
			extraLeaps--
			extraLeaps -= extraLeaps / 4
			secs += int64(extraLeaps) * 86400
		}
	}
	return secs
}

// isSimpleTimeZone is TimestampUtils.isSimpleTimeZone.
func isSimpleTimeZone(loc *time.Location) bool {
	id := loc.String()
	return strings.HasPrefix(id, "GMT") || strings.HasPrefix(id, "UTC")
}

// rawOffsetMillis is TimeZone.getRawOffset of a zone without daylight
// saving.
func rawOffsetMillis(loc *time.Location) int64 {
	_, off := time.Unix(0, 0).In(loc).Zone()
	return int64(off) * 1000
}

// guessTimestamp is TimestampUtils.guessTimestamp: the instant that
// shows, in tz, the calendar fields millis shows in UTC.
func guessTimestamp(millis int64, tz *time.Location) int64 {
	if isSimpleTimeZone(tz) {
		return millis - rawOffsetMillis(tz)
	}
	c := inZone(time.UnixMilli(millis), time.UTC)
	ms := c.nanos / 1_000_000
	return wallTime(c.year, time.Month(c.month), c.day, c.hour, c.minute, c.second, 0, tz).UnixMilli() + int64(ms)
}

// convertToDate is TimestampUtils.convertToDate: midnight of the day.
func convertToDate(millis int64, tz *time.Location) *Date {
	if millis <= dateNegativeInfinity || millis >= datePositiveInfinity {
		return NewDate(millis)
	}
	if isSimpleTimeZone(tz) {
		offset := rawOffsetMillis(tz)
		millis += offset
		millis = floorDiv(millis, millisPerDay) * millisPerDay
		return NewDate(millis - offset)
	}
	c := inZone(time.UnixMilli(millis), tz)
	return NewDate(wallTime(c.year, time.Month(c.month), c.day, 0, 0, 0, 0, tz).UnixMilli())
}

// convertToTime is TimestampUtils.convertToTime: the same time of day
// on 1970-01-01.
func convertToTime(millis int64, tz *time.Location) *Time {
	if isSimpleTimeZone(tz) {
		offset := rawOffsetMillis(tz)
		millis += offset
		millis -= floorDiv(millis, millisPerDay) * millisPerDay
		return NewTime(millis - offset)
	}
	c := inZone(time.UnixMilli(millis), tz)
	ms := c.nanos / 1_000_000
	return NewTime(wallTime(1970, 1, 1, c.hour, c.minute, c.second, 0, tz).UnixMilli() + int64(ms))
}

// binaryLength refuses a value of an unexpected length as pgjdbc does.
func binaryLength(b []byte, want int, typ string) {
	if len(b) != want {
		psql("Unsupported binary encoding of "+typ+".", "22007")
	}
}

// toDateBin is TimestampUtils.toDateBin.
func toDateBin(b []byte, tz *time.Location) *Date {
	binaryLength(b, 4, "date")
	days := int64(beInt4(b))
	millis := toJavaSecs(days*86400) * 1000
	switch {
	case millis <= dateNegativeSmallerInfinity:
		millis = dateNegativeInfinity
	case millis >= datePositiveSmallerInfinity:
		millis = datePositiveInfinity
	default:
		millis = guessTimestamp(millis, tz)
	}
	return NewDate(millis)
}

// toTimeBin is TimestampUtils.toTimeBin.
func toTimeBin(b []byte, tz *time.Location) *Time {
	if len(b) != 8 && len(b) != 12 {
		psql("Unsupported binary encoding of time.", "22007")
	}
	millis := beInt8(b) / 1000
	if len(b) == 12 {
		timeOffset := int64(beInt4(b[8:])) * -1000
		return NewTime(millis - timeOffset)
	}
	return convertToTime(guessTimestamp(millis, tz), tz)
}

// binaryTimestamp is ParsedBinaryTimestamp.
type binaryTimestamp struct {
	infinity int // 1, -1, 0
	millis   int64
	nanos    int32
}

// toParsedTimestampBinPlain is TimestampUtils.toParsedTimestampBinPlain.
func toParsedTimestampBinPlain(b []byte) binaryTimestamp {
	binaryLength(b, 8, "timestamp")
	t := beInt8(b)
	switch t {
	case math.MaxInt64:
		return binaryTimestamp{infinity: 1}
	case math.MinInt64:
		return binaryTimestamp{infinity: -1}
	}
	secs := t / 1_000_000
	nanos := t - secs*1_000_000
	if nanos < 0 {
		secs--
		nanos += 1_000_000
	}
	return binaryTimestamp{millis: secs * 1000, nanos: int32(nanos * 1000)}
}

// toTimestampBin is TimestampUtils.toTimestampBin.
func toTimestampBin(b []byte, tz *time.Location, withZone bool) *Timestamp {
	p := toParsedTimestampBinPlain(b)
	switch p.infinity {
	case 1:
		return NewTimestamp(datePositiveInfinity)
	case -1:
		return NewTimestamp(dateNegativeInfinity)
	}
	millis := toJavaSecs(p.millis/1000) * 1000
	if !withZone {
		millis = guessTimestamp(millis, tz)
	}
	ts := NewTimestamp(millis)
	ts.SetNanos(p.nanos)
	return ts
}

// prolepticMillis is toProlepticParsedTimestampBin: Unix millis.
func prolepticMillis(p binaryTimestamp) int64 { return (p.millis/1000)*1000 + 946684800000 }

// toLocalDateTimeBin is TimestampUtils.toLocalDateTimeBin.
func toLocalDateTimeBin(b []byte) any {
	p := toParsedTimestampBinPlain(b)
	switch p.infinity {
	case 1:
		return java.LocalDateTimeOf(999999999, 12, 31, 23, 59, 59, 999999999)
	case -1:
		return java.LocalDateTimeOf(-999999999, 1, 1, 0, 0, 0, 0)
	}
	return java.LocalDateTimeOfEpochSecond(prolepticMillis(p)/1000, p.nanos, java.ZoneOffsetOfTotalSeconds(0))
}

// toLocalDateBin is TimestampUtils.toLocalDateBin.
func toLocalDateBin(b []byte) *java.LocalDate {
	binaryLength(b, 4, "date")
	days := beInt4(b)
	switch days {
	case math.MaxInt32:
		return java.LocalDateOf(999999999, 12, 31)
	case math.MinInt32:
		return java.LocalDateOf(-999999999, 1, 1)
	}
	return java.LocalDateOfEpochDay(10957 + int64(days))
}

const maxTimeNanos = 86_399_999_999_500 // LocalTime.MAX minus 500 ns

// toLocalTimeBin is TimestampUtils.toLocalTimeBin.
func toLocalTimeBin(b []byte) *java.LocalTime {
	binaryLength(b, 8, "time")
	nanos := multiplyExact(beInt8(b), 1000)
	if nanos > maxTimeNanos {
		return java.LocalTimeOf(23, 59, 59, 999999999)
	}
	return localTimeOfNanoOfDay(nanos)
}

func multiplyExact(a, b int64) int64 {
	r := a * b
	if a != 0 && (r/a != b || (a == -1 && b == math.MinInt64)) {
		throwJava(java.New1((*java.ArithmeticException).InitM, "long overflow"))
	}
	return r
}

// localTimeOfNanoOfDay is LocalTime.ofNanoOfDay, with its range check.
func localTimeOfNanoOfDay(nanos int64) *java.LocalTime {
	if nanos < 0 || nanos > 86_399_999_999_999 {
		throwJava(java.NewDateTimeException(fmt.Sprintf(
			"Invalid value for NanoOfDay (valid values 0 - 86399999999999): %d", nanos)))
	}
	secs := nanos / 1_000_000_000
	return java.LocalTimeOf(int32(secs/3600), int32(secs/60%60), int32(secs%60), int32(nanos%1_000_000_000))
}

// toOffsetTimeBin is TimestampUtils.toOffsetTimeBin.
func toOffsetTimeBin(b []byte) *offsetTime {
	if len(b) != 12 {
		psql("Unsupported binary encoding of time.", "22007")
	}
	micros := beInt8(b)
	offset := zoneOffsetOfTotalSeconds(-int64(beInt4(b[8:])))
	return newOffsetTime(localTimeOfNanoOfDay(multiplyExact(micros, 1000)), offset)
}

// zoneOffsetOfTotalSeconds is ZoneOffset.ofTotalSeconds with its range check.
func zoneOffsetOfTotalSeconds(s int64) *java.ZoneOffset {
	if s < -18*3600 || s > 18*3600 {
		throwJava(java.NewDateTimeException("Zone offset not in valid range: -18:00 to +18:00"))
	}
	return java.ZoneOffsetOfTotalSeconds(int32(s))
}

// toOffsetDateTimeBin is TimestampUtils.toOffsetDateTimeBin: the
// instant at offset zero.
func toOffsetDateTimeBin(b []byte) any {
	p := toParsedTimestampBinPlain(b)
	switch p.infinity {
	case 1:
		return infinityJavaTime("java.time.OffsetDateTime", true)
	case -1:
		return infinityJavaTime("java.time.OffsetDateTime", false)
	}
	at := time.Unix(prolepticMillis(p)/1000, int64(p.nanos)).UTC()
	return newValue("java.time.OffsetDateTime", isoLocalDateTime(at)+"Z")
}

// The texts getString prints for binary temporal columns
// (TimestampUtils.toString of the java.time value).

// pgEraDate is appendDate and appendEra of a proleptic date.
func pgEraDate(year, month, day int) (string, bool) { return pgDate(year, month, day) }

// localTimeText is TimestampUtils.toString(LocalTime).
func localTimeText(nanoOfDay int64) string {
	if nanoOfDay > maxTimeNanos {
		return "24:00:00"
	}
	if nanoOfDay%1000 > 499 {
		nanoOfDay += 1000
	}
	secs := nanoOfDay / 1_000_000_000
	return pgTime(int(secs/3600), int(secs/60%60), int(secs%60), int(nanoOfDay%1_000_000_000))
}

// binaryTimeText is getString of a binary time.
func binaryTimeText(b []byte) string {
	t := toLocalTimeBin(b)
	return localTimeText(t.ToNanoOfDay())
}

// binaryDateText is getString of a binary date:
// TimestampUtils.toString(LocalDate).
func binaryDateText(b []byte) string {
	days := int64(beInt4(b))
	binaryLength(b, 4, "date")
	switch int32(days) {
	case math.MaxInt32:
		return "infinity"
	case math.MinInt32:
		return "-infinity"
	}
	at := time.Unix((10957+days)*86400, 0).UTC()
	if at.Before(time.Date(-4712, 1, 1, 0, 0, 0, 0, time.UTC)) {
		return "-infinity"
	}
	text, bc := pgEraDate(at.Year(), int(at.Month()), at.Day())
	if bc {
		text += " BC"
	}
	return text
}

// localDateTimeText is TimestampUtils.toString(LocalDateTime) and,
// with an offset, toString(OffsetDateTime).
func localDateTimeText(sec int64, nanos int32, offset *int) string {
	at := time.Unix(sec, int64(nanos)).UTC()
	if offset != nil {
		at = at.Add(time.Duration(*offset) * time.Second)
	}
	if nanos%1000 > 499 {
		at = at.Add(time.Microsecond)
	}
	date, bc := pgEraDate(at.Year(), int(at.Month()), at.Day())
	s := date + " " + pgTime(at.Hour(), at.Minute(), at.Second(), at.Nanosecond())
	if offset != nil {
		s += pgOffset(*offset)
	}
	if bc {
		s += " BC"
	}
	return s
}

// minLocalDateTimeSec is 4713-01-01 BC: TimestampUtils prints
// anything before it as -infinity. (Its upper bound, LocalDateTime.MAX
// less 500 ms, is past any timestamp the server sends.)
var minLocalDateTimeSec = time.Date(-4712, 1, 1, 0, 0, 0, 0, time.UTC).Unix()

// binaryTimestampText is getString of a binary timestamp.
func binaryTimestampText(b []byte) string {
	p := toParsedTimestampBinPlain(b)
	switch p.infinity {
	case 1:
		return "infinity"
	case -1:
		return "-infinity"
	}
	sec := prolepticMillis(p) / 1000
	if sec < minLocalDateTimeSec {
		return "-infinity"
	}
	return localDateTimeText(sec, p.nanos, nil)
}

// binaryTimestamptzText is TimestampUtils.toStringOffsetDateTime: the
// instant at the client zone's offset at that instant (its raw offset
// for a GMT or UTC zone).
func binaryTimestamptzText(b []byte, zone *time.Location) string {
	p := toParsedTimestampBinPlain(b)
	switch p.infinity {
	case 1:
		return "infinity"
	case -1:
		return "-infinity"
	}
	sec := prolepticMillis(p) / 1000
	var offset int
	if isSimpleTimeZone(zone) {
		offset = int(rawOffsetMillis(zone) / 1000)
	} else {
		offset = javaZoneOf(zone).offsetAt(sec)
	}
	if sec+int64(offset) < minLocalDateTimeSec {
		return "-infinity"
	}
	return localDateTimeText(sec, p.nanos, &offset)
}

// binaryTimetzText is TimestampUtils.toStringOffsetTimeBin: the time
// moved to the client zone's raw offset.
func binaryTimetzText(b []byte, zone *time.Location) string {
	t := toOffsetTimeBin(b)
	raw := 0
	if isSimpleTimeZone(zone) {
		raw = int(rawOffsetMillis(zone) / 1000)
	} else {
		raw = javaZoneOf(zone).raw
	}
	nanos := t.clock.ToNanoOfDay() + int64(raw-int(t.offset.GetTotalSeconds()))*1_000_000_000
	nanos = ((nanos % (86400 * 1_000_000_000)) + 86400*1_000_000_000) % (86400 * 1_000_000_000)
	return localTimeText(nanos) + pgOffset(raw)
}

// Arrays (PgArray.toString of a binary array: ArrayDecoding.readBinaryArray,
// then ArrayEncoding's toArrayString).

func binaryArrayText(b []byte) string {
	if len(b) < 12 {
		return "NULL"
	}
	dims := int(beInt4(b))
	elem := uint32(beInt4(b[8:]))
	switch elem {
	case oidInt2, oidInt4, oidInt8, oidOID, oidFloat4, oidFloat8, oidText, oidVarchar, oidBytea:
	default:
		// No binary decoder: Driver.notImplemented, which toString
		// turns into "NULL".
		return "NULL"
	}
	if dims == 0 {
		return "{}"
	}
	lengths := make([]int, dims)
	pos := 12
	for d := 0; d < dims; d++ {
		lengths[d] = int(beInt4(b[pos:]))
		pos += 8
	}
	var sb strings.Builder
	var walk func(d int)
	walk = func(d int) {
		sb.WriteByte('{')
		for i := 0; i < lengths[d]; i++ {
			if i > 0 {
				sb.WriteByte(',')
			}
			if d < dims-1 {
				walk(d + 1)
				continue
			}
			n := int(beInt4(b[pos:]))
			pos += 4
			if n < 0 {
				sb.WriteString("NULL")
				continue
			}
			v := b[pos : pos+n]
			pos += n
			switch elem {
			case oidInt2:
				sb.WriteString(`"` + strconv.Itoa(int(beInt2(v))) + `"`)
			case oidInt4:
				sb.WriteString(`"` + strconv.Itoa(int(beInt4(v))) + `"`)
			case oidInt8:
				sb.WriteString(`"` + strconv.FormatInt(beInt8(v), 10) + `"`)
			case oidOID:
				sb.WriteString(`"` + strconv.FormatUint(uint64(uint32(beInt4(v))), 10) + `"`)
			case oidFloat4:
				sb.WriteString(`"` + java.FloatToString(beFloat4(v)) + `"`)
			case oidFloat8:
				sb.WriteString(`"` + java.DoubleToString(beFloat8(v)) + `"`)
			case oidBytea:
				sb.WriteString(`"\\x` + hex.EncodeToString(v) + `"`)
			default:
				escapeArrayElement(&sb, string(v))
			}
		}
		sb.WriteByte('}')
	}
	walk(0)
	return sb.String()
}

// escapeArrayElement is PgArray.escapeArrayElement.
func escapeArrayElement(sb *strings.Builder, s string) {
	sb.WriteByte('"')
	for _, r := range s {
		if r == '"' || r == '\\' {
			sb.WriteByte('\\')
		}
		sb.WriteRune(r)
	}
	sb.WriteByte('"')
}

// binaryUUID is PgResultSet.getUUID(byte[]).
func binaryUUID(b []byte) any {
	h := hex.EncodeToString(b)
	if len(h) != 32 {
		illegalArgument("uuid")
	}
	return newValue("java.util.UUID", h[0:8]+"-"+h[8:12]+"-"+h[12:16]+"-"+h[16:20]+"-"+h[20:32])
}

// byteArrayString is Object.toString of a byte[]: the class name and
// the identity hash.
// The hash has eight hex digits, as a JVM's usually has; a shorter
// one would change how text built from it fails to parse as a number.
func byteArrayString(v []int8) string {
	return fmt.Sprintf("[B@%08x", 0x10000000|uint32(java.IdentityHashCode(v))&0x0fffffff)
}

// objectString is String.valueOf of a column value.
func objectString(v any) string {
	if b, ok := v.([]int8); ok {
		return byteArrayString(b)
	}
	return java.ToString(v)
}

// bigIntegerPart is BigDecimal.toBigInteger: the integer part toward zero.
func bigIntegerPart(d *java.BigDecimal) *big.Int {
	s := d.ToPlainString()
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	if s == "" || s == "-" {
		return big.NewInt(0)
	}
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		badValue("long", s)
	}
	return n
}

// messageFormatJava is java.text.MessageFormat of a number whose
// Double.toString or Float.toString is s. Infinity is ∞. A finite
// value is that decimal expanded and grouped; the formatter builds the
// digits from the Java string, so a short significand is padded with
// zeros rather than printed as the exact binary integer.
func messageFormatJava(s string) string {
	switch s {
	case "Infinity":
		return "∞"
	case "-Infinity":
		return "-∞"
	case "NaN":
		return "NaN"
	}
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	exp := 0
	if i := strings.IndexByte(s, 'E'); i >= 0 {
		n, err := strconv.Atoi(s[i+1:])
		if err != nil {
			return sign + s
		}
		exp = n
		s = s[:i]
	}
	point := strings.IndexByte(s, '.')
	digits := strings.ReplaceAll(s, ".", "")
	if point < 0 {
		point = len(digits)
	}
	decimalAt := point + exp
	var integer string
	switch {
	case decimalAt <= 0:
		integer = "0"
	case decimalAt >= len(digits):
		integer = digits + strings.Repeat("0", decimalAt-len(digits))
	default:
		integer = digits[:decimalAt]
	}
	integer = strings.TrimLeft(integer, "0")
	if integer == "" {
		integer = "0"
		sign = ""
	}
	return sign + formatGrouped(integer)
}

// formatGrouped inserts a comma every three digits from the right.
func formatGrouped(digits string) string {
	var b strings.Builder
	for i := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(digits[i])
	}
	return b.String()
}

// foldDecimalDigits maps Unicode decimal digits to ASCII the way
// new BigDecimal(String) does (Character.digit, radix 10). Other
// characters stay, so a failure still quotes the original text.
func foldDecimalDigits(s string) string {
	if s == "" {
		return s
	}
	for _, r := range s {
		if r > unicode.MaxASCII {
			return foldDecimalDigitsSlow(s)
		}
	}
	return s
}

func foldDecimalDigitsSlow(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if d, ok := decimalDigit(r); ok {
			b.WriteByte('0' + d)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// decimalDigit is Character.digit(r, 10) for a decimal digit, else ok false.
func decimalDigit(r rune) (byte, bool) {
	if r >= '0' && r <= '9' {
		return byte(r - '0'), true
	}
	for _, block := range decimalDigitBlocks {
		if r >= block && r < block+10 {
			return byte(r - block), true
		}
	}
	return 0, false
}

// decimalDigitBlocks are the Unicode Nd blocks of ten digits Character.digit
// accepts at radix 10. The fixtures use fullwidth and Arabic-Indic.
var decimalDigitBlocks = []rune{
	0x0660, 0x06F0, 0x07C0, 0x0966, 0x09E6, 0x0A66, 0x0AE6, 0x0B66, 0x0BE6,
	0x0C66, 0x0CE6, 0x0D66, 0x0DE6, 0x0E50, 0x0ED0, 0x0F20, 0x1040, 0x1090,
	0x17E0, 0x1810, 0x1946, 0x19D0, 0x1A80, 0x1A90, 0x1B50, 0x1BB0, 0x1C40,
	0x1C50, 0xA620, 0xA8D0, 0xA900, 0xA9D0, 0xA9F0, 0xAA50, 0xABF0, 0xFF10,
	0x104A0, 0x10D30, 0x11066, 0x110F0, 0x11136, 0x111D0, 0x112F0, 0x11450,
	0x114D0, 0x11650, 0x116C0, 0x11730, 0x118E0, 0x11950, 0x11C50, 0x11D50,
	0x11DA0, 0x16A60, 0x16AC0, 0x16B50, 0x1E140, 0x1E2F0, 0x1E950, 0x1FBF0,
}

// binaryDecimal is getNumeric of a binary column. For a numeric it is
// ByteConverter.numeric, scaled; NaN and the infinities are the
// Double getObject returns (allowSpecial) or a Bad value. For another
// type it is the column's getObject, through BigDecimal.valueOf for a
// whole number and new BigDecimal of its toString otherwise.
func (rs *ResultSet) binaryDecimal(index int32, v []byte, allowSpecial bool, scale *int) (*java.BigDecimal, float64) {
	if oid := rs.oid(index); oid != oidNumeric {
		obj := rs.GetObject(index)
		switch o := obj.(type) {
		case nil:
			return nil, 0
		case *int32:
			return scaleBigDecimal(java.BigDecimalValueOf(int64(*o)), scale), 0
		case *int64:
			return scaleBigDecimal(java.BigDecimalValueOf(*o), scale), 0
		}
		// toBigDecimal(trimMoney(String.valueOf(obj)), scale).
		text := strings.TrimSpace(trimMoney(objectString(obj)))
		if !decimalPattern.MatchString(foldDecimalDigits(text)) {
			badValue("BigDecimal", text)
		}
		return scaleBigDecimal(java.NewBigDecimalString(foldDecimalDigits(text)), scale), 0
	}
	d, f, special := binaryNumeric(v)
	if special {
		if !allowSpecial {
			badValue("BigDecimal", java.DoubleToString(f))
		}
		return nil, f
	}
	return scaleBigDecimal(d, scale), 0
}

// numericScale is the scale getObject applies to a numeric column: its
// type modifier's scale, nil when it has none. pgjdbc 42.7.11 masks
// the modifier's low 16 bits; 42.7.14 sign-extends the 11-bit scale
// PostgreSQL 15 introduced (PgResultSet.internalGetObject,
// decodeNumericScale).
func (rs *ResultSet) numericScale(index int32) *int {
	mod := rs.res.Fields[index-1].TypeModifier
	if mod == -1 {
		return nil
	}
	var scale int
	if pgwire.CurrentDriver == pgwire.PgJDBC42_7_14 {
		scale = int((((mod - 4) & 0x7ff) ^ 0x400) - 0x400)
	} else {
		scale = int((mod - 4) & 0xffff)
	}
	return &scale
}

// scaleBigDecimal is PgResultSet.scaleBigDecimal: setScale, exact in
// 42.7.11 and rounding half even in 42.7.14; a value that cannot take
// the scale is a Bad value.
func scaleBigDecimal(d *java.BigDecimal, scale *int) *java.BigDecimal {
	if d == nil || scale == nil {
		return d
	}
	var out *java.BigDecimal
	failed := false
	func() {
		defer func() {
			if r := recover(); r != nil {
				failed = true
			}
		}()
		if pgwire.CurrentDriver == pgwire.PgJDBC42_7_14 {
			out = d.SetScaleMode(int32(*scale), java.RoundingModeHalfEven)
		} else {
			out = d.SetScale(int32(*scale))
		}
	}()
	if failed {
		badValue("BigDecimal", d.ToString())
	}
	return out
}
