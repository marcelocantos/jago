// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/rt/java"
)

// java.sql.Types constants.
const (
	TypesBit                   int32 = -7
	TypesTinyint               int32 = -6
	TypesSmallint              int32 = 5
	TypesInteger               int32 = 4
	TypesBigint                int32 = -5
	TypesFloat                 int32 = 6
	TypesReal                  int32 = 7
	TypesDouble                int32 = 8
	TypesNumeric               int32 = 2
	TypesDecimal               int32 = 3
	TypesChar                  int32 = 1
	TypesVarchar               int32 = 12
	TypesLongvarchar           int32 = -1
	TypesDate                  int32 = 91
	TypesTime                  int32 = 92
	TypesTimestamp             int32 = 93
	TypesBinary                int32 = -2
	TypesVarbinary             int32 = -3
	TypesLongvarbinary         int32 = -4
	TypesNull                  int32 = 0
	TypesOther                 int32 = 1111
	TypesDistinct              int32 = 2001
	TypesStruct                int32 = 2002
	TypesArray                 int32 = 2003
	TypesBlob                  int32 = 2004
	TypesClob                  int32 = 2005
	TypesBoolean               int32 = 16
	TypesNchar                 int32 = -15
	TypesNvarchar              int32 = -9
	TypesLongnvarchar          int32 = -16
	TypesNclob                 int32 = 2011
	TypesSqlxml                int32 = 2009
	TypesRefCursor             int32 = 2012
	TypesSQLXML                int32 = 2009
	TypesTimeWithTimezone      int32 = 2013
	TypesTimestampWithTimezone int32 = 2014
)

// TypeUnknown is Spring's SqlTypeValue.TYPE_UNKNOWN.
const TypeUnknown int32 = -2147483648

// PostgreSQL type OIDs.
const (
	oidBool        = 16
	oidBytea       = 17
	oidChar        = 18
	oidName        = 19
	oidInt8        = 20
	oidInt2        = 21
	oidInt4        = 23
	oidText        = 25
	oidOID         = 26
	oidJSON        = 114
	oidXML         = 142
	oidFloat4      = 700
	oidFloat8      = 701
	oidMoney       = 790
	oidBpchar      = 1042
	oidVarchar     = 1043
	oidDate        = 1082
	oidTime        = 1083
	oidTimestamp   = 1114
	oidTimestamptz = 1184
	oidInterval    = 1186
	oidTimetz      = 1266
	oidBit         = 1560
	oidVarbit      = 1562
	oidNumeric     = 1700
	oidUUID        = 2950
	oidJSONB       = 3802
)

// Value types the JDK owns (java.time, java.util.UUID, java.util.Date)
// are built through constructors registered by class name, from the
// class's own text form: the argument of its parse, fromString or
// valueOf method. rt/java registers its types; a column read as a
// class with no constructor fails naming the class.
var (
	valueTypesMu sync.RWMutex
	valueTypes   = map[string]func(text string) any{}
)

// RegisterValueType tells the pack how to build a value of a JDK class
// from its text form (LocalDate.parse, LocalDateTime.parse,
// OffsetDateTime.parse, Instant.parse, UUID.fromString and so on).
func RegisterValueType(class string, parse func(text string) any) {
	valueTypesMu.Lock()
	defer valueTypesMu.Unlock()
	valueTypes[class] = parse
}

func newValue(class, text string) any {
	valueTypesMu.RLock()
	parse := valueTypes[class]
	valueTypesMu.RUnlock()
	if parse == nil {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: no constructor is registered for " + class +
			" (jdbc.RegisterValueType)"))
	}
	return parse(text)
}

// className is x.getClass().getName().
func className(x any) string { return java.GetClass(x).GetName() }

// Timestamp is java.sql.Timestamp: an instant with nanosecond
// precision, printed in the default time zone.
type Timestamp struct {
	java.Object
	// seconds since the epoch and the nanosecond within the second.
	sec   int64
	nanos int32
}

var timestampClass = java.JDKClass("java.sql.Timestamp")

func (t *Timestamp) As_Timestamp() *Timestamp { return t }
func (t *Timestamp) Class_() *java.Class      { return timestampClass }

// NewTimestamp is new Timestamp(millis).
func NewTimestamp(millis int64) *Timestamp {
	sec := floorDiv(millis, 1000)
	t := &Timestamp{sec: sec, nanos: int32(millis-sec*1000) * 1000000}
	t.SetSelf(t)
	return t
}

func newTimestampAt(at time.Time) *Timestamp {
	t := &Timestamp{sec: at.Unix(), nanos: int32(at.Nanosecond())}
	t.SetSelf(t)
	return t
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// GetTime is getTime: milliseconds since the epoch.
func (t *Timestamp) GetTime() int64 { return t.sec*1000 + int64(t.nanos/1000000) }

// GetNanos is getNanos.
func (t *Timestamp) GetNanos() int32 { return t.nanos }

// SetNanos is setNanos.
func (t *Timestamp) SetNanos(n int32) {
	if n < 0 || n > 999999999 {
		illegalArgument("nanos > 999999999 or < 0")
	}
	t.nanos = n
}

func (t *Timestamp) time() civil { return inZone(time.Unix(t.sec, int64(t.nanos)), defaultZone()) }

// ToString is Timestamp.toString: "yyyy-mm-dd hh:mm:ss.fffffffff" in
// the default zone, with at least one fraction digit.
func (t *Timestamp) ToString() string {
	at := t.time()
	frac := "0"
	if t.nanos != 0 {
		frac = strings.TrimRight(fmt.Sprintf("%09d", t.nanos), "0")
	}
	return fmt.Sprintf("%s %02d:%02d:%02d.%s", timestampDate(at), at.Hour(), at.Minute(), at.Second(), frac)
}

// timestampDate prints the date of Timestamp.toString: the year of the
// era, zero-filled to four digits, in full when longer.
func timestampDate(at civil) string {
	return fmt.Sprintf("%04d-%02d-%02d", at.eraYear(), at.month, at.day)
}

// sqlDateString is java.sql.Date.toString: the last four digits of the
// year of the era.
func sqlDateString(at civil) string {
	return fmt.Sprintf("%04d-%02d-%02d", at.eraYear()%10000, at.month, at.day)
}

// Equals is Timestamp.equals.
func (t *Timestamp) Equals(other any) bool {
	o, ok := other.(interface{ As_Timestamp() *Timestamp })
	return ok && o.As_Timestamp().sec == t.sec && o.As_Timestamp().nanos == t.nanos
}

// HashCode is java.util.Date.hashCode over getTime.
func (t *Timestamp) HashCode() int32 {
	ms := t.GetTime()
	return int32(ms) ^ int32(ms>>32)
}

// CompareTo is Timestamp.compareTo.
func (t *Timestamp) CompareTo(other any) int32 {
	o := other.(interface{ As_Timestamp() *Timestamp }).As_Timestamp()
	switch {
	case t.sec != o.sec:
		if t.sec < o.sec {
			return -1
		}
		return 1
	case t.nanos != o.nanos:
		if t.nanos < o.nanos {
			return -1
		}
		return 1
	}
	return 0
}

// Before and After are Timestamp.before and after.
func (t *Timestamp) Before(o *Timestamp) bool { return t.CompareTo(o) < 0 }
func (t *Timestamp) After(o *Timestamp) bool  { return t.CompareTo(o) > 0 }

// ToLocalDateTime is toLocalDateTime, in the default zone.
func (t *Timestamp) ToLocalDateTime() *java.LocalDateTime {
	at := t.time()
	return java.LocalDateTimeOf(int32(at.Year()), int32(at.Month()), int32(at.Day()),
		int32(at.Hour()), int32(at.Minute()), int32(at.Second()), int32(at.Nanosecond()))
}

// ToInstant is toInstant.
func (t *Timestamp) ToInstant() *java.Instant {
	return java.InstantOfEpochSecondNanos(t.sec, int64(t.nanos))
}

// TimestampValueOf is Timestamp.valueOf(String): "yyyy-[m]m-[d]d
// hh:mm:ss[.f...]" in the default zone.
func TimestampValueOf(s string) *Timestamp {
	const bad = "Timestamp format must be yyyy-mm-dd hh:mm:ss[.fffffffff]"
	if s == java.NullString {
		illegalArgument("null string")
	}
	s = strings.TrimSpace(s)
	datePart, timePart, ok := strings.Cut(s, " ")
	if !ok {
		illegalArgument(bad)
	}
	d := strings.Split(datePart, "-")
	clock, frac, hasFrac := strings.Cut(timePart, ".")
	c := strings.Split(clock, ":")
	if len(d) != 3 || len(c) != 3 {
		illegalArgument(bad)
	}
	n := make([]int, 6)
	for i, part := range append(d, c...) {
		v, err := strconv.Atoi(part)
		if err != nil {
			illegalArgument(bad)
		}
		n[i] = v
	}
	nanos := 0
	if hasFrac {
		if len(frac) == 0 || len(frac) > 9 {
			illegalArgument(bad)
		}
		v, err := strconv.Atoi(frac + strings.Repeat("0", 9-len(frac)))
		if err != nil {
			illegalArgument(bad)
		}
		nanos = v
	}
	return newTimestampAt(wallTime(n[0], time.Month(n[1]), n[2], n[3], n[4], n[5], nanos, defaultZone()))
}

// TimestampValueOfLocalDateTime is Timestamp.valueOf(LocalDateTime).
func TimestampValueOfLocalDateTime(ldt any) *Timestamp {
	p := parseISO(java.ToString(ldt))
	return newTimestampAt(wallTime(p.year, time.Month(p.month), p.day, p.hour, p.minute, p.second, p.nanos, defaultZone()))
}

// TimestampFrom is Timestamp.from(Instant).
func TimestampFrom(instant any) *Timestamp {
	at, err := time.Parse(time.RFC3339Nano, java.ToString(instant))
	if err != nil {
		illegalArgument("rt/jdbc: cannot read the instant " + java.ToString(instant))
	}
	return newTimestampAt(at)
}

// Date is java.sql.Date: a day, held as the instant of its midnight in
// the default zone.
type Date struct {
	java.Object
	millis int64
}

var dateClass = java.JDKClass("java.sql.Date")

func (d *Date) As_SqlDate() *Date   { return d }
func (d *Date) Class_() *java.Class { return dateClass }

// NewDate is new java.sql.Date(millis).
func NewDate(millis int64) *Date {
	d := &Date{millis: millis}
	d.SetSelf(d)
	return d
}

// GetTime is getTime.
func (d *Date) GetTime() int64 { return d.millis }

func (d *Date) time() civil { return inZone(time.UnixMilli(d.millis), defaultZone()) }

// ToString is Date.toString: "yyyy-mm-dd" in the default zone.
func (d *Date) ToString() string { return sqlDateString(d.time()) }

// Equals is java.util.Date.equals.
func (d *Date) Equals(other any) bool {
	o, ok := other.(interface{ GetTime() int64 })
	return ok && o.GetTime() == d.millis
}

// HashCode is java.util.Date.hashCode.
func (d *Date) HashCode() int32 { return int32(d.millis) ^ int32(d.millis>>32) }

// ToLocalDate is toLocalDate.
func (d *Date) ToLocalDate() *java.LocalDate {
	at := d.time()
	return java.LocalDateOf(int32(at.Year()), int32(at.Month()), int32(at.Day()))
}

// DateValueOf is Date.valueOf(String): "yyyy-[m]m-[d]d".
func DateValueOf(s string) *Date {
	parts := strings.Split(strings.TrimSpace(s), "-")
	if s == java.NullString || len(parts) != 3 {
		illegalArgument(java.NullString)
	}
	n := make([]int, 3)
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil {
			illegalArgument(java.NullString)
		}
		n[i] = v
	}
	return NewDate(wallTime(n[0], time.Month(n[1]), n[2], 0, 0, 0, 0, defaultZone()).UnixMilli())
}

// DateValueOfLocalDate is Date.valueOf(LocalDate).
func DateValueOfLocalDate(ld any) *Date {
	p := parseISO(java.ToString(ld))
	return NewDate(wallTime(p.year, time.Month(p.month), p.day, 0, 0, 0, 0, defaultZone()).UnixMilli())
}

// Time is java.sql.Time: a time of day, held as an instant on
// 1970-01-01 in the default zone.
type Time struct {
	java.Object
	millis int64
}

var timeClass = java.JDKClass("java.sql.Time")

func (t *Time) As_SqlTime() *Time   { return t }
func (t *Time) Class_() *java.Class { return timeClass }

// NewTime is new java.sql.Time(millis).
func NewTime(millis int64) *Time {
	t := &Time{millis: millis}
	t.SetSelf(t)
	return t
}

// GetTime is getTime.
func (t *Time) GetTime() int64 { return t.millis }

func (t *Time) time() civil { return inZone(time.UnixMilli(t.millis), defaultZone()) }

// ToString is Time.toString: "hh:mm:ss" in the default zone.
func (t *Time) ToString() string {
	at := t.time()
	return fmt.Sprintf("%02d:%02d:%02d", at.Hour(), at.Minute(), at.Second())
}

// Equals is java.util.Date.equals.
func (t *Time) Equals(other any) bool {
	o, ok := other.(interface{ GetTime() int64 })
	return ok && o.GetTime() == t.millis
}

// HashCode is java.util.Date.hashCode.
func (t *Time) HashCode() int32 { return int32(t.millis) ^ int32(t.millis>>32) }

// ToLocalTime is toLocalTime (whole seconds, as Java's).
func (t *Time) ToLocalTime() *java.LocalTime {
	at := t.time()
	return java.LocalTimeOf(int32(at.Hour()), int32(at.Minute()), int32(at.Second()), 0)
}

// TimeValueOf is Time.valueOf(String): "hh:mm:ss".
func TimeValueOf(s string) *Time {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if s == java.NullString || len(parts) != 3 {
		illegalArgument(java.NullString)
	}
	n := make([]int, 3)
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil {
			illegalArgument(java.NullString)
		}
		n[i] = v
	}
	return NewTime(wallTime(1970, 1, 1, n[0], n[1], n[2], 0, defaultZone()).UnixMilli())
}

// PGobject is org.postgresql.util.PGobject: a value of a type the
// driver has no Java class for (json, jsonb, an enum), as its type
// name and text.
type PGobject struct {
	java.Object
	typ   string
	value string
	// class is the subclass pgjdbc makes for the type (PGInterval);
	// nil for PGobject itself. interval is a PGInterval's state.
	class    *java.Class
	interval *pgInterval
}

var pgObjectClass = java.JDKClass("org.postgresql.util.PGobject")

func (o *PGobject) As_PGobject() *PGobject { return o }
func (o *PGobject) Class_() *java.Class {
	if o.class != nil {
		return o.class
	}
	return pgObjectClass
}

// NewPGobject is new PGobject().
func NewPGobject() *PGobject {
	o := &PGobject{typ: java.NullString, value: java.NullString}
	o.SetSelf(o)
	return o
}

// GetType, SetType, GetValue and SetValue are the bean accessors.
func (o *PGobject) GetType() string  { return o.typ }
func (o *PGobject) SetType(t string) { o.typ = t }
func (o *PGobject) GetValue() string { return o.value }
func (o *PGobject) SetValue(v string) {
	if o.interval != nil {
		// PGInterval.setValue parses the text into its fields.
		if v == java.NullString {
			throwJava(java.NewUnsupportedOperationException("rt/jdbc: setting a PGInterval's value to null is not implemented"))
		}
		iv := parseInterval(v)
		o.interval = &iv
		o.value = java.FromGo(iv.value())
		return
	}
	o.value = v
}

// ToString is PGobject.toString: the value.
func (o *PGobject) ToString() string { return nullText(o.value) }

// Equals is PGobject.equals: another PGobject with the same value,
// whatever its type (pgjdbc 42.7.11 and 42.7.14 alike). A PGInterval
// equals only another PGInterval of the same fields
// (PGInterval.equals). Fixture: jdbc/r2-pgobject-interval-money-arrays-enums,
// jdbc/r3-pgobject-equality.
func (o *PGobject) Equals(other any) bool {
	p, ok := other.(interface{ As_PGobject() *PGobject })
	if !ok {
		return false
	}
	q := p.As_PGobject()
	if o.interval != nil {
		return q.interval != nil && *q.interval == *o.interval
	}
	if q.value == java.NullString {
		return o.value == java.NullString
	}
	return q.value == o.value
}

// HashCode is PGobject.hashCode, the value's hash (0 for null);
// PGInterval.hashCode for an interval.
func (o *PGobject) HashCode() int32 {
	if o.interval != nil {
		return o.interval.hashCode()
	}
	if o.value == java.NullString {
		return 0
	}
	return java.HashCode(o.value)
}

// Array is a java.sql.Array as pgjdbc returns one: only its text form
// is available.
type Array struct {
	java.Object
	text     string
	typeName string
}

var arrayClass = java.JDKClass("org.postgresql.jdbc.PgArray")

func (a *Array) Class_() *java.Class { return arrayClass }

// ToString is PgArray.toString: the array literal.
func (a *Array) ToString() string { return a.text }

// GetBaseTypeName is getBaseTypeName.
func (a *Array) GetBaseTypeName() string { return strings.TrimPrefix(a.typeName, "_") }

// GetArray is getArray, which needs element conversion this pack does
// not implement.
func (a *Array) GetArray() any {
	throwJava(java.NewUnsupportedOperationException("rt/jdbc: java.sql.Array.getArray is not implemented"))
	return nil
}

// ISO-8601 text, for moving java.time values across the boundary.

type isoParts struct {
	year, month, day            int
	hour, minute, second, nanos int
	hasDate, hasTime, hasOffset bool
	offsetSeconds               int
}

// parseISO reads the toString form of LocalDate, LocalTime,
// LocalDateTime, OffsetTime or OffsetDateTime.
func parseISO(s string) isoParts {
	var p isoParts
	bad := func() {
		illegalArgument("rt/jdbc: cannot read the date-time text " + s)
	}
	rest := s
	num := func(text string) int {
		n, err := strconv.Atoi(text)
		if err != nil {
			bad()
		}
		return n
	}
	// A date starts with an optional sign and has two dashes after
	// the year.
	if i := strings.IndexByte(rest, 'T'); i >= 0 || (strings.Count(strings.TrimLeft(rest, "+-"), "-") >= 2 && !strings.Contains(rest, ":")) {
		datePart := rest
		if i >= 0 {
			datePart, rest = rest[:i], rest[i+1:]
		} else {
			rest = ""
		}
		neg := strings.HasPrefix(datePart, "-")
		datePart = strings.TrimLeft(datePart, "+-")
		d := strings.Split(datePart, "-")
		if len(d) != 3 {
			bad()
		}
		p.year, p.month, p.day, p.hasDate = num(d[0]), num(d[1]), num(d[2]), true
		if neg {
			p.year = -p.year
		}
	}
	if rest != "" {
		clock := rest
		if i := strings.IndexAny(rest, "Z+-"); i >= 0 {
			clock = rest[:i]
			off := rest[i:]
			p.hasOffset = true
			if off != "Z" {
				sign := 1
				if off[0] == '-' {
					sign = -1
				}
				o := strings.Split(off[1:], ":")
				p.offsetSeconds = num(o[0]) * 3600
				if len(o) > 1 {
					p.offsetSeconds += num(o[1]) * 60
				}
				if len(o) > 2 {
					p.offsetSeconds += num(o[2])
				}
				p.offsetSeconds *= sign
			}
		}
		hms, frac, hasFrac := strings.Cut(clock, ".")
		c := strings.Split(hms, ":")
		if len(c) < 2 {
			bad()
		}
		p.hour, p.minute, p.hasTime = num(c[0]), num(c[1]), true
		if len(c) > 2 {
			p.second = num(c[2])
		}
		if hasFrac {
			if len(frac) > 9 {
				bad()
			}
			p.nanos = num(frac + strings.Repeat("0", 9-len(frac)))
		}
	}
	return p
}

func isoLocalDate(at clock) string {
	y := at.Year()
	switch {
	case y > 9999:
		return fmt.Sprintf("+%d-%02d-%02d", y, int(at.Month()), at.Day())
	case y < 0:
		return fmt.Sprintf("-%04d-%02d-%02d", -y, int(at.Month()), at.Day())
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, int(at.Month()), at.Day())
}

func isoLocalTime(hour, minute, second, nanos int) string {
	s := fmt.Sprintf("%02d:%02d:%02d", hour, minute, second)
	if nanos != 0 {
		s += "." + strings.TrimRight(fmt.Sprintf("%09d", nanos), "0")
	}
	return s
}

func isoLocalDateTime(at clock) string {
	return isoLocalDate(at) + "T" + isoLocalTime(at.Hour(), at.Minute(), at.Second(), at.Nanosecond())
}

func isoInstant(at time.Time) string {
	at = at.UTC()
	return isoLocalDate(at) + "T" + isoLocalTime(at.Hour(), at.Minute(), at.Second(), at.Nanosecond()) + "Z"
}

func isoOffset(seconds int) string {
	if seconds == 0 {
		return "Z"
	}
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	s := fmt.Sprintf("%s%02d:%02d", sign, seconds/3600, seconds/60%60)
	if seconds%60 != 0 {
		s += fmt.Sprintf(":%02d", seconds%60)
	}
	return s
}

// DateToUtil, TimeToUtil and TimestampToUtil are the widening of a
// java.sql.Date, Time or Timestamp to the java.util.Date they extend
// (the translator emits one where Java assigns one to the other with no
// cast). The Go types differ, so the java.util.Date is a new value of
// the same millisecond: a setTime on it does not reach the sql value,
// and it is not an instance of the sql class. A null passes through.
func DateToUtil(d *Date) *java.Date {
	if d == nil {
		return nil
	}
	return java.NewDateMillis(d.GetTime())
}

// TimeToUtil is DateToUtil for a java.sql.Time.
func TimeToUtil(t *Time) *java.Date {
	if t == nil {
		return nil
	}
	return java.NewDateMillis(t.GetTime())
}

// TimestampToUtil is DateToUtil for a java.sql.Timestamp; its
// nanoseconds beyond the millisecond are not part of a java.util.Date.
func TimestampToUtil(t *Timestamp) *java.Date {
	if t == nil {
		return nil
	}
	return java.NewDateMillis(t.GetTime())
}
