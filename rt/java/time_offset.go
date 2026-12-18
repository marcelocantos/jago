// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

var (
	offsetDateTimeClass = jdkClass("java.time.OffsetDateTime", KindClass)
	dateClass           = jdkClass("java.util.Date", KindClass)
	uuidClass           = jdkClass("java.util.UUID", KindClass)
)

// DefaultZone is the zone the JVM would use as its default
// (ZoneId.systemDefault, Clock.systemDefaultZone, the no-argument now()
// methods, java.util.Date.toString): like the default locale (D61), an
// input of the service. JAGO_USER_TIMEZONE names it (a ZoneId.of id);
// unset, it is the region "UTC", what a JVM started with
// -Duser.timezone=UTC (or TZ=UTC) answers.
var defaultZone = defaultZoneFromEnv()

// DefaultZone reads the default zone: a process default.
func DefaultZone() *ZoneOffset {
	ProcessDefault("the default time zone")
	return defaultZone
}

func defaultZoneFromEnv() *ZoneOffset {
	if id := os.Getenv("JAGO_USER_TIMEZONE"); id != "" {
		return ZoneIdOf(id)
	}
	return &ZoneOffset{region: "UTC"}
}

// ZoneOffsetOf is ZoneOffset.of(String).
func ZoneOffsetOf(id string) *ZoneOffset {
	if id == NullString {
		panic(NewNullPointerException("offsetId"))
	}
	if id == "Z" {
		return zoneUTC
	}
	u := units(id)
	num := func(pos int, colon bool) int32 {
		if colon && u[pos-1] != ':' {
			panic(NewDateTimeException("Invalid ID for ZoneOffset, colon not found when expected: " + fromUnits(u)))
		}
		c1, c2 := u[pos], u[pos+1]
		if c1 < '0' || c1 > '9' || c2 < '0' || c2 > '9' {
			panic(NewDateTimeException("Invalid ID for ZoneOffset, non numeric characters found: " + fromUnits(u)))
		}
		return int32(c1-'0')*10 + int32(c2-'0')
	}
	var h, m, s int32
	switch len(u) {
	case 2:
		u = []uint16{u[0], '0', u[1]}
		h = num(1, false)
	case 3:
		h = num(1, false)
	case 5:
		h, m = num(1, false), num(3, false)
	case 6:
		h, m = num(1, false), num(4, true)
	case 7:
		h, m, s = num(1, false), num(3, false), num(5, false)
	case 9:
		h, m, s = num(1, false), num(4, true), num(7, true)
	default:
		panic(NewDateTimeException("Invalid ID for ZoneOffset, invalid format: " + id))
	}
	switch u[0] {
	case '-':
		return zoneOffsetOfHMS(-h, -m, -s)
	case '+':
		return zoneOffsetOfHMS(h, m, s)
	}
	panic(NewDateTimeException("Invalid ID for ZoneOffset, plus/minus not found when expected: " + fromUnits(u)))
}

// ZoneIdOf is ZoneId.of(String).
func ZoneIdOf(id string) *ZoneOffset {
	if id == NullString {
		panic(NewNullPointerException("zoneId"))
	}
	if StringLength(id) <= 1 || strings.HasPrefix(id, "+") || strings.HasPrefix(id, "-") {
		return ZoneOffsetOf(id)
	}
	for _, p := range []string{"UTC", "GMT", "UT"} {
		if !strings.HasPrefix(id, p) {
			continue
		}
		if len(id) == len(p) {
			return &ZoneOffset{region: p}
		}
		if id[len(p)] != '+' && id[len(p)] != '-' {
			return zoneRegionOf(id)
		}
		var off *ZoneOffset
		catchDateTime(func() { off = ZoneOffsetOf(id[len(p):]) }, func(c Throwable) Throwable {
			return newDateTimeExceptionCause("Invalid ID for offset-based ZoneId: "+id, c)
		})
		if off.seconds == 0 {
			return &ZoneOffset{region: p}
		}
		return &ZoneOffset{seconds: off.seconds, region: p + off.ToString()}
	}
	return zoneRegionOf(id)
}

// ZoneIdSystemDefault is ZoneId.systemDefault.
func ZoneIdSystemDefault() *ZoneOffset { return DefaultZone() }

// OffsetDateTime is java.time.OffsetDateTime.
type OffsetDateTime struct {
	ldt *LocalDateTime
	off *ZoneOffset
}

func (o *OffsetDateTime) Class_() *Class { return offsetDateTimeClass }

// OffsetDateTimeOf is OffsetDateTime.of(LocalDateTime, ZoneOffset).
func OffsetDateTimeOf(ldt *LocalDateTime, off *ZoneOffset) *OffsetDateTime {
	if ldt == nil {
		panic(NewNullPointerException("dateTime"))
	}
	return &OffsetDateTime{ldt, needOffset(off)}
}

// OffsetDateTimeOfFields is OffsetDateTime.of(y, M, d, h, m, s, n,
// offset).
func OffsetDateTimeOfFields(y, mo, d, h, mi, s, n int32, off *ZoneOffset) *OffsetDateTime {
	return OffsetDateTimeOf(LocalDateTimeOf(y, mo, d, h, mi, s, n), off)
}

// OffsetDateTimeOfInstant is OffsetDateTime.ofInstant(instant, zone).
func OffsetDateTimeOfInstant(i *Instant, zone *ZoneOffset) *OffsetDateTime {
	if i == nil {
		panic(NewNullPointerException("instant"))
	}
	if zone == nil {
		panic(NewNullPointerException("zone"))
	}
	off := zone.offsetAt(i.seconds)
	return &OffsetDateTime{LocalDateTimeOfEpochSecond(i.seconds, i.nanos, off), off}
}

// OffsetDateTimeNow is OffsetDateTime.now(): the default zone.
func OffsetDateTimeNow() *OffsetDateTime { return OffsetDateTimeOfInstant(InstantNow(), DefaultZone()) }

func (o *OffsetDateTime) ToLocalDateTime() *LocalDateTime { return o.ldt }
func (o *OffsetDateTime) ToLocalDate() *LocalDate         { return o.ldt.date }
func (o *OffsetDateTime) ToLocalTime() *LocalTime         { return o.ldt.time }
func (o *OffsetDateTime) GetOffset() *ZoneOffset          { return o.off }
func (o *OffsetDateTime) GetYear() int32                  { return o.ldt.date.year }
func (o *OffsetDateTime) GetMonthValue() int32            { return o.ldt.date.month }
func (o *OffsetDateTime) GetMonth() *Month                { return o.ldt.date.GetMonth() }
func (o *OffsetDateTime) GetDayOfMonth() int32            { return o.ldt.date.day }
func (o *OffsetDateTime) GetDayOfYear() int32             { return o.ldt.date.GetDayOfYear() }
func (o *OffsetDateTime) GetDayOfWeek() *DayOfWeek        { return o.ldt.date.GetDayOfWeek() }
func (o *OffsetDateTime) GetHour() int32                  { return o.ldt.time.hour }
func (o *OffsetDateTime) GetMinute() int32                { return o.ldt.time.minute }
func (o *OffsetDateTime) GetSecond() int32                { return o.ldt.time.second }
func (o *OffsetDateTime) GetNano() int32                  { return o.ldt.time.nano }
func (o *OffsetDateTime) ToEpochSecond() int64            { return o.ldt.ToEpochSecond(o.off) }
func (o *OffsetDateTime) ToInstant() *Instant             { return o.ldt.ToInstant(o.off) }

func (o *OffsetDateTime) with(ldt *LocalDateTime, off *ZoneOffset) *OffsetDateTime {
	if o.ldt == ldt && o.off.Equals(off) {
		return o
	}
	return &OffsetDateTime{ldt, off}
}
func (o *OffsetDateTime) PlusDays(n int64) *OffsetDateTime  { return o.with(o.ldt.PlusDays(n), o.off) }
func (o *OffsetDateTime) PlusWeeks(n int64) *OffsetDateTime { return o.with(o.ldt.PlusWeeks(n), o.off) }
func (o *OffsetDateTime) PlusMonths(n int64) *OffsetDateTime {
	return o.with(o.ldt.PlusMonths(n), o.off)
}
func (o *OffsetDateTime) PlusYears(n int64) *OffsetDateTime { return o.with(o.ldt.PlusYears(n), o.off) }
func (o *OffsetDateTime) PlusHours(n int64) *OffsetDateTime { return o.with(o.ldt.PlusHours(n), o.off) }
func (o *OffsetDateTime) PlusMinutes(n int64) *OffsetDateTime {
	return o.with(o.ldt.PlusMinutes(n), o.off)
}
func (o *OffsetDateTime) PlusSeconds(n int64) *OffsetDateTime {
	return o.with(o.ldt.PlusSeconds(n), o.off)
}
func (o *OffsetDateTime) PlusNanos(n int64) *OffsetDateTime { return o.with(o.ldt.PlusNanos(n), o.off) }

// minusVia is the JDK's minusX: plusX(-n), or plusX(MAX).plusX(1) for
// Long.MIN_VALUE.
func (o *OffsetDateTime) minusVia(n int64, plus func(*OffsetDateTime, int64) *OffsetDateTime) *OffsetDateTime {
	if n == math.MinInt64 {
		return plus(plus(o, math.MaxInt64), 1)
	}
	return plus(o, -n)
}
func (o *OffsetDateTime) MinusDays(n int64) *OffsetDateTime {
	return o.minusVia(n, (*OffsetDateTime).PlusDays)
}
func (o *OffsetDateTime) MinusWeeks(n int64) *OffsetDateTime {
	return o.minusVia(n, (*OffsetDateTime).PlusWeeks)
}
func (o *OffsetDateTime) MinusMonths(n int64) *OffsetDateTime {
	return o.minusVia(n, (*OffsetDateTime).PlusMonths)
}
func (o *OffsetDateTime) MinusYears(n int64) *OffsetDateTime {
	return o.minusVia(n, (*OffsetDateTime).PlusYears)
}
func (o *OffsetDateTime) MinusHours(n int64) *OffsetDateTime {
	return o.minusVia(n, (*OffsetDateTime).PlusHours)
}
func (o *OffsetDateTime) MinusMinutes(n int64) *OffsetDateTime {
	return o.minusVia(n, (*OffsetDateTime).PlusMinutes)
}
func (o *OffsetDateTime) MinusSeconds(n int64) *OffsetDateTime {
	return o.minusVia(n, (*OffsetDateTime).PlusSeconds)
}
func (o *OffsetDateTime) MinusNanos(n int64) *OffsetDateTime {
	return o.minusVia(n, (*OffsetDateTime).PlusNanos)
}
func (o *OffsetDateTime) Plus(n int64, u *ChronoUnit) *OffsetDateTime {
	return o.with(o.ldt.Plus(n, u), o.off)
}
func (o *OffsetDateTime) Minus(n int64, u *ChronoUnit) *OffsetDateTime {
	if n == math.MinInt64 {
		return o.Plus(math.MaxInt64, u).Plus(1, u)
	}
	return o.Plus(-n, u)
}
func (o *OffsetDateTime) TruncatedTo(u *ChronoUnit) *OffsetDateTime {
	return o.with(o.ldt.TruncatedTo(u), o.off)
}

// WithOffsetSameInstant is OffsetDateTime.withOffsetSameInstant.
func (o *OffsetDateTime) WithOffsetSameInstant(off *ZoneOffset) *OffsetDateTime {
	if needOffset(off).Equals(o.off) {
		return o
	}
	return &OffsetDateTime{o.ldt.PlusSeconds(int64(off.seconds - o.off.seconds)), off}
}

// WithOffsetSameLocal is OffsetDateTime.withOffsetSameLocal.
func (o *OffsetDateTime) WithOffsetSameLocal(off *ZoneOffset) *OffsetDateTime {
	if off != nil && off.Equals(o.off) {
		return o
	}
	return &OffsetDateTime{o.ldt, needOffset(off)}
}

// UntilTemporal is OffsetDateTime.until(Temporal, TemporalUnit).
func (o *OffsetDateTime) UntilTemporal(endAny any, u *ChronoUnit) int64 {
	end := offsetDateTimeFrom(endAny)
	needUnit(u)
	start := o
	if tryDateTime(func() { end = end.WithOffsetSameInstant(o.off) }) != nil {
		start = o.WithOffsetSameInstant(end.off)
	}
	return start.ldt.Until(end.ldt, u)
}

// compareInstant is OffsetDateTime.compareInstant.
func (o *OffsetDateTime) compareInstant(p *OffsetDateTime) int32 {
	if o.off.Equals(p.off) {
		return o.ldt.compare(p.ldt)
	}
	if c := LongCompare(o.ToEpochSecond(), p.ToEpochSecond()); c != 0 {
		return c
	}
	return o.ldt.time.nano - p.ldt.time.nano
}
func (o *OffsetDateTime) IsBefore(p *OffsetDateTime) bool {
	a, b := o.ToEpochSecond(), nonNullODT(p).ToEpochSecond()
	return a < b || a == b && o.ldt.time.nano < p.ldt.time.nano
}
func (o *OffsetDateTime) IsAfter(p *OffsetDateTime) bool {
	a, b := o.ToEpochSecond(), nonNullODT(p).ToEpochSecond()
	return a > b || a == b && o.ldt.time.nano > p.ldt.time.nano
}
func (o *OffsetDateTime) IsEqual(p *OffsetDateTime) bool {
	return o.ToEpochSecond() == nonNullODT(p).ToEpochSecond() && o.ldt.time.nano == p.ldt.time.nano
}
func nonNullODT(p *OffsetDateTime) *OffsetDateTime {
	if p == nil {
		panic(NewNullPointerException(NullString))
	}
	return p
}
func (o *OffsetDateTime) CompareTo(other any) int32 {
	p := nonNullArg(other).(*OffsetDateTime)
	cmp := o.compareInstant(p)
	if cmp == 0 {
		cmp = o.ldt.compare(p.ldt)
	}
	return cmp
}
func (o *OffsetDateTime) Equals(other any) bool {
	p, ok := other.(*OffsetDateTime)
	return ok && o.ldt.Equals(p.ldt) && o.off.Equals(p.off)
}
func (o *OffsetDateTime) HashCode() int32  { return o.ldt.HashCode() ^ o.off.HashCode() }
func (o *OffsetDateTime) ToString() string { return o.ldt.ToString() + o.off.ToString() }
func (o *OffsetDateTime) Format(f *DateTimeFormatter) string {
	return needFormatter(f).Format(o)
}

// AtOffset is LocalDateTime.atOffset.
func (d *LocalDateTime) AtOffset(off *ZoneOffset) *OffsetDateTime { return OffsetDateTimeOf(d, off) }

// AtOffset is Instant.atOffset.
func (i *Instant) AtOffset(off *ZoneOffset) *OffsetDateTime { return OffsetDateTimeOfInstant(i, off) }

// Date is java.util.Date: milliseconds since the epoch, mutable.
type Date struct{ ms int64 }

func (d *Date) Class_() *Class { return dateClass }

// NewDate is `new Date()`.
func NewDate() *Date {
	nondeterministic("new Date()")
	return &Date{time.Now().UnixMilli()}
}

// NewDateMillis is `new Date(long)`.
func NewDateMillis(ms int64) *Date { return &Date{ms} }

// DateFrom is Date.from(Instant).
func DateFrom(i *Instant) *Date {
	if i == nil {
		panic(NewNullPointerException(NullString))
	}
	return &Date{i.ToEpochMilli()}
}

func (d *Date) GetTime() int64      { return d.ms }
func (d *Date) SetTime(ms int64)    { d.ms = ms }
func (d *Date) Before(o *Date) bool { return d.ms < o.ms }
func (d *Date) After(o *Date) bool  { return d.ms > o.ms }
func (d *Date) ToInstant() *Instant { return InstantOfEpochMilli(d.ms) }
func (d *Date) CompareTo(other any) int32 {
	return LongCompare(d.ms, nonNullArg(other).(*Date).ms)
}
func (d *Date) Equals(other any) bool {
	o, ok := other.(*Date)
	return ok && o.ms == d.ms
}
func (d *Date) HashCode() int32 { return int32(d.ms) ^ int32(d.ms>>32) }

// ToString is Date.toString: "EEE MMM dd HH:mm:ss zzz yyyy" in the
// default zone.
func (d *Date) ToString() string {
	sec := floorDiv(d.ms, 1000)
	ldt := LocalDateTimeOfEpochSecond(sec, 0, DefaultZone().offsetAt(sec))
	zone := "UTC"
	if DefaultZone().loc != nil {
		panic(NewUnsupportedOperationException("jago: Date.toString in the default zone " + DefaultZone().GetId() + " (a TimeZone display name) is not modelled"))
	}
	if DefaultZone().seconds != 0 {
		zone = "GMT" + DefaultZone().plain().ToString()
	}
	return dayNames[ldt.date.GetDayOfWeek().ordinal][:3] + " " + monthNames[ldt.date.month-1][:3] + " " + pad(int64(ldt.date.day), 2) + " " +
		pad(int64(ldt.time.hour), 2) + ":" + pad(int64(ldt.time.minute), 2) + ":" + pad(int64(ldt.time.second), 2) + " " + zone + " " + IntToString(ldt.date.year)
}

// UUID is java.util.UUID.
type UUID struct{ msb, lsb int64 }

func (u *UUID) Class_() *Class { return uuidClass }

// NewUUID is `new UUID(long, long)`.
func NewUUID(msb, lsb int64) *UUID { return &UUID{msb, lsb} }

// UUIDRandom is UUID.randomUUID: version 4.
func UUIDRandom() *UUID {
	nondeterministic("UUID.randomUUID")
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(NewIllegalStateException("no entropy: " + err.Error()))
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return uuidOfBytes(b)
}

func uuidOfBytes(b [16]byte) *UUID {
	return &UUID{int64(binary.BigEndian.Uint64(b[:8])), int64(binary.BigEndian.Uint64(b[8:]))}
}

// UUIDNameFromBytes is UUID.nameUUIDFromBytes: version 3 (MD5).
func UUIDNameFromBytes(name []int8) *UUID {
	if name == nil {
		panic(NewNullPointerException(NullString))
	}
	raw := make([]byte, len(name))
	for i, v := range name {
		raw[i] = byte(v)
	}
	b := md5.Sum(raw)
	b[6] = b[6]&0x0f | 0x30
	b[8] = b[8]&0x3f | 0x80
	return uuidOfBytes(b)
}

// UUIDFromString is UUID.fromString.
func UUIDFromString(s string) *UUID {
	argString(s)
	u := units(s)
	if len(u) == 36 && u[8] == '-' && u[13] == '-' && u[18] == '-' && u[23] == '-' {
		nibbles := func(pos int) int64 {
			v := int64(0)
			for _, c := range u[pos : pos+4] {
				d := int64(-1)
				switch {
				case c >= '0' && c <= '9':
					d = int64(c - '0')
				case c >= 'a' && c <= 'f':
					d = int64(c-'a') + 10
				case c >= 'A' && c <= 'F':
					d = int64(c-'A') + 10
				}
				if d < 0 {
					return -1
				}
				v = v<<4 | d
			}
			return v
		}
		m1, m2, m3, m4 := nibbles(0), nibbles(4), nibbles(9), nibbles(14)
		l1, l2, l3, l4 := nibbles(19), nibbles(24), nibbles(28), nibbles(32)
		if m1|m2|m3|m4|l1|l2|l3|l4 >= 0 {
			return &UUID{m1<<48 | m2<<32 | m3<<16 | m4, l1<<48 | l2<<32 | l3<<16 | l4}
		}
	}
	// fromString1: the dashes, then Long.parseLong of each group.
	if len(u) > 36 {
		panic(NewIllegalArgumentException("UUID string too large"))
	}
	dash := func(from int) int {
		for k := from; k < len(u); k++ {
			if u[k] == '-' {
				return k
			}
		}
		return -1
	}
	d1 := dash(0)
	d2 := dash(d1 + 1)
	d3 := dash(d2 + 1)
	d4 := dash(d3 + 1)
	d5 := dash(d4 + 1)
	if d4 < 0 || d5 >= 0 {
		panic(NewIllegalArgumentException("Invalid UUID string: " + s))
	}
	msb := parseLongRange(u, 0, d1, 16) & 0xffffffff
	msb <<= 16
	msb |= parseLongRange(u, d1+1, d2, 16) & 0xffff
	msb <<= 16
	msb |= parseLongRange(u, d2+1, d3, 16) & 0xffff
	lsb := parseLongRange(u, d3+1, d4, 16) & 0xffff
	lsb <<= 48
	lsb |= parseLongRange(u, d4+1, len(u), 16) & 0xffffffffffff
	return &UUID{msb, lsb}
}

func (u *UUID) GetMostSignificantBits() int64  { return u.msb }
func (u *UUID) GetLeastSignificantBits() int64 { return u.lsb }
func (u *UUID) Version() int32                 { return int32(u.msb>>12) & 0x0f }
func (u *UUID) Variant() int32 {
	return int32((uint64(u.lsb) >> (64 - (uint64(u.lsb) >> 62))) & uint64(u.lsb>>63))
}
func (u *UUID) CompareTo(other any) int32 {
	o := nonNullArg(other).(*UUID)
	if c := LongCompare(u.msb, o.msb); c != 0 {
		return c
	}
	return LongCompare(u.lsb, o.lsb)
}
func (u *UUID) Equals(other any) bool {
	o, ok := other.(*UUID)
	return ok && *o == *u
}
func (u *UUID) HashCode() int32 {
	hilo := u.msb ^ u.lsb
	return int32(hilo>>32) ^ int32(hilo)
}
func (u *UUID) ToString() string {
	hex := func(v uint64, digits int) string {
		s := strconv.FormatUint(v, 16)
		for len(s) < digits {
			s = "0" + s
		}
		return s
	}
	m, l := uint64(u.msb), uint64(u.lsb)
	return hex(m>>32, 8) + "-" + hex(m>>16&0xffff, 4) + "-" + hex(m&0xffff, 4) + "-" + hex(l>>48, 4) + "-" + hex(l&0xffffffffffff, 12)
}
