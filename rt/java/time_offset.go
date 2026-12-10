// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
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
// (ZoneId.systemDefault, java.util.Date.toString). Only fixed offsets
// are implemented; the generated main sets it from configuration.
var DefaultZone = zoneUTC

// ZoneOffsetOf is ZoneOffset.of(String): "Z", "+hh", "+hh:mm",
// "+hhmm", "+hh:mm:ss".
func ZoneOffsetOf(id string) *ZoneOffset {
	argString(id)
	if id == "Z" {
		return zoneUTC
	}
	bad := func() Throwable { return NewDateTimeException("Invalid ID for ZoneOffset, invalid format: " + id) }
	if len(id) < 2 || (id[0] != '+' && id[0] != '-') {
		panic(bad())
	}
	digitsOnly := strings.ReplaceAll(id[1:], ":", "")
	var h, m, s int
	var err error
	switch len(digitsOnly) {
	case 1, 2:
		h, err = strconv.Atoi(digitsOnly)
	case 4:
		h, err = strconv.Atoi(digitsOnly[:2])
		if err == nil {
			m, err = strconv.Atoi(digitsOnly[2:])
		}
	case 6:
		h, err = strconv.Atoi(digitsOnly[:2])
		if err == nil {
			m, err = strconv.Atoi(digitsOnly[2:4])
		}
		if err == nil {
			s, err = strconv.Atoi(digitsOnly[4:])
		}
	default:
		panic(bad())
	}
	if err != nil {
		panic(bad())
	}
	switch {
	case h > 18:
		panic(NewDateTimeException("Zone offset hours not in valid range: value " + strconv.Itoa(h) + " is not in the range -18 to 18"))
	case m > 59:
		panic(NewDateTimeException("Zone offset minutes not in valid range: value " + strconv.Itoa(m) + " is not in the range 0 to 59"))
	case s > 59:
		panic(NewDateTimeException("Zone offset seconds not in valid range: value " + strconv.Itoa(s) + " is not in the range 0 to 59"))
	case h == 18 && (m != 0 || s != 0):
		panic(NewDateTimeException("Zone offset not in valid range: -18:00 to +18:00"))
	}
	total := int32(h*3600 + m*60 + s)
	if id[0] == '-' {
		total = -total
	}
	if total == 0 {
		return zoneUTC
	}
	return &ZoneOffset{seconds: total}
}

// ZoneOffsetOfHoursMinutes is ZoneOffset.ofHoursMinutes.
func ZoneOffsetOfHoursMinutes(h, m int32) *ZoneOffset {
	total := h*3600 + m*60
	if total == 0 {
		return zoneUTC
	}
	return &ZoneOffset{seconds: total}
}

// ZoneOffsetOfTotalSeconds is ZoneOffset.ofTotalSeconds.
func ZoneOffsetOfTotalSeconds(s int32) *ZoneOffset {
	if s == 0 {
		return zoneUTC
	}
	return &ZoneOffset{seconds: s}
}

// ZoneIdOf is ZoneId.of(String) for fixed offsets ("Z", "+02:00",
// "UTC", "GMT", "UTC+2"). A region ID needs the time-zone database,
// which is not implemented: it fails loudly. "UTC" and its relatives
// are regions in Java, distinct from ZoneOffset.UTC, and stay so.
func ZoneIdOf(id string) *ZoneOffset {
	argString(id)
	switch id {
	case "Z":
		return zoneUTC
	case "UTC", "GMT", "UT":
		return &ZoneOffset{region: id}
	}
	for _, p := range []string{"UTC", "GMT", "UT"} {
		if strings.HasPrefix(id, p) && len(id) > len(p) && (id[len(p)] == '+' || id[len(p)] == '-') {
			off := ZoneOffsetOf(id[len(p):])
			if off.seconds == 0 {
				return &ZoneOffset{region: p}
			}
			return &ZoneOffset{seconds: off.seconds, region: p + off.ToString()}
		}
	}
	if id != "" && (id[0] == '+' || id[0] == '-') {
		return ZoneOffsetOf(id)
	}
	panic(NewUnsupportedOperationException("jago: java.time zone region " + id + " is not supported (only fixed offsets)"))
}

// ZoneIdSystemDefault is ZoneId.systemDefault.
func ZoneIdSystemDefault() *ZoneOffset { return DefaultZone }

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
	return &OffsetDateTime{LocalDateTimeOf(y, mo, d, h, mi, s, n), needOffset(off)}
}

// OffsetDateTimeOfInstant is OffsetDateTime.ofInstant(instant, zone).
func OffsetDateTimeOfInstant(i *Instant, off *ZoneOffset) *OffsetDateTime {
	return &OffsetDateTime{LocalDateTimeOfInstant(i, off), needOffset(off).plain()}
}

// OffsetDateTimeNow is OffsetDateTime.now(): the default zone.
func OffsetDateTimeNow() *OffsetDateTime { return OffsetDateTimeOfInstant(InstantNow(), DefaultZone) }

// OffsetDateTimeParse is OffsetDateTime.parse: ISO-8601 with an
// offset.
func OffsetDateTimeParse(cs any) *OffsetDateTime {
	s := CharSequenceToString(nonNullArg(cs))
	d, next, ok := parseISODate(s)
	if !ok {
		panic(parseFail(s, next))
	}
	if next >= len(s) || s[next] != 'T' {
		panic(parseFail(s, next))
	}
	t, end, ok := parseISOTime(s, next+1)
	if !ok {
		panic(parseFail(s, end))
	}
	if end >= len(s) {
		panic(parseFail(s, end))
	}
	var off *ZoneOffset
	func() {
		defer func() {
			if r := recover(); r != nil {
				if Caught(r) != nil {
					panic(parseFail(s, end).Self())
				}
				panic(r)
			}
		}()
		off = ZoneOffsetOf(s[end:])
	}()
	return &OffsetDateTime{&LocalDateTime{d.validated(s), t.validated(s)}, off}
}

func (o *OffsetDateTime) ToLocalDateTime() *LocalDateTime { return o.ldt }
func (o *OffsetDateTime) ToLocalDate() *LocalDate         { return o.ldt.date }
func (o *OffsetDateTime) ToLocalTime() *LocalTime         { return o.ldt.time }
func (o *OffsetDateTime) GetOffset() *ZoneOffset          { return o.off }
func (o *OffsetDateTime) GetYear() int32                  { return o.ldt.date.year }
func (o *OffsetDateTime) GetMonthValue() int32            { return o.ldt.date.month }
func (o *OffsetDateTime) GetMonth() *Month                { return o.ldt.date.GetMonth() }
func (o *OffsetDateTime) GetDayOfMonth() int32            { return o.ldt.date.day }
func (o *OffsetDateTime) GetDayOfWeek() *DayOfWeek        { return o.ldt.date.GetDayOfWeek() }
func (o *OffsetDateTime) GetHour() int32                  { return o.ldt.time.hour }
func (o *OffsetDateTime) GetMinute() int32                { return o.ldt.time.minute }
func (o *OffsetDateTime) GetSecond() int32                { return o.ldt.time.second }
func (o *OffsetDateTime) GetNano() int32                  { return o.ldt.time.nano }
func (o *OffsetDateTime) ToEpochSecond() int64            { return o.ldt.ToEpochSecond(o.off) }
func (o *OffsetDateTime) ToInstant() *Instant             { return o.ldt.ToInstant(o.off) }

func (o *OffsetDateTime) with(ldt *LocalDateTime) *OffsetDateTime {
	return &OffsetDateTime{ldt, o.off}
}
func (o *OffsetDateTime) PlusDays(n int64) *OffsetDateTime    { return o.with(o.ldt.PlusDays(n)) }
func (o *OffsetDateTime) PlusWeeks(n int64) *OffsetDateTime   { return o.with(o.ldt.PlusWeeks(n)) }
func (o *OffsetDateTime) PlusMonths(n int64) *OffsetDateTime  { return o.with(o.ldt.PlusMonths(n)) }
func (o *OffsetDateTime) PlusYears(n int64) *OffsetDateTime   { return o.with(o.ldt.PlusYears(n)) }
func (o *OffsetDateTime) PlusHours(n int64) *OffsetDateTime   { return o.with(o.ldt.PlusHours(n)) }
func (o *OffsetDateTime) PlusMinutes(n int64) *OffsetDateTime { return o.with(o.ldt.PlusMinutes(n)) }
func (o *OffsetDateTime) PlusSeconds(n int64) *OffsetDateTime { return o.with(o.ldt.PlusSeconds(n)) }
func (o *OffsetDateTime) MinusDays(n int64) *OffsetDateTime   { return o.with(o.ldt.MinusDays(n)) }
func (o *OffsetDateTime) MinusHours(n int64) *OffsetDateTime  { return o.with(o.ldt.MinusHours(n)) }
func (o *OffsetDateTime) MinusMinutes(n int64) *OffsetDateTime {
	return o.with(o.ldt.MinusMinutes(n))
}
func (o *OffsetDateTime) MinusSeconds(n int64) *OffsetDateTime {
	return o.with(o.ldt.MinusSeconds(n))
}
func (o *OffsetDateTime) Plus(n int64, u *ChronoUnit) *OffsetDateTime {
	return o.with(o.ldt.Plus(n, u))
}
func (o *OffsetDateTime) Minus(n int64, u *ChronoUnit) *OffsetDateTime {
	return o.with(o.ldt.Minus(n, u))
}
func (o *OffsetDateTime) TruncatedTo(u *ChronoUnit) *OffsetDateTime {
	return o.with(o.ldt.TruncatedTo(u))
}

// WithOffsetSameInstant is OffsetDateTime.withOffsetSameInstant.
func (o *OffsetDateTime) WithOffsetSameInstant(off *ZoneOffset) *OffsetDateTime {
	needOffset(off)
	if off.seconds == o.off.seconds {
		return &OffsetDateTime{o.ldt, off}
	}
	return &OffsetDateTime{o.ldt.plusSeconds(int64(off.seconds - o.off.seconds)), off}
}

// WithOffsetSameLocal is OffsetDateTime.withOffsetSameLocal.
func (o *OffsetDateTime) WithOffsetSameLocal(off *ZoneOffset) *OffsetDateTime {
	return &OffsetDateTime{o.ldt, needOffset(off)}
}

func (o *OffsetDateTime) compareInstant(p *OffsetDateTime) int32 {
	if c := LongCompare(o.ToEpochSecond(), p.ToEpochSecond()); c != 0 {
		return c
	}
	return o.ldt.time.nano - p.ldt.time.nano
}
func (o *OffsetDateTime) IsBefore(p *OffsetDateTime) bool { return o.compareInstant(p) < 0 }
func (o *OffsetDateTime) IsAfter(p *OffsetDateTime) bool  { return o.compareInstant(p) > 0 }
func (o *OffsetDateTime) IsEqual(p *OffsetDateTime) bool  { return o.compareInstant(p) == 0 }
func (o *OffsetDateTime) CompareTo(other any) int32 {
	p := nonNullArg(other).(*OffsetDateTime)
	if c := o.compareInstant(p); c != 0 {
		return c
	}
	return o.ldt.compare(p.ldt)
}
func (o *OffsetDateTime) Equals(other any) bool {
	p, ok := other.(*OffsetDateTime)
	return ok && o.ldt.Equals(p.ldt) && o.off.seconds == p.off.seconds
}
func (o *OffsetDateTime) HashCode() int32  { return o.ldt.HashCode() ^ o.off.seconds }
func (o *OffsetDateTime) ToString() string { return o.ldt.ToString() + o.off.ToString() }
func (o *OffsetDateTime) Format(f *DateTimeFormatter) string {
	return needFormatter(f).formatOff(o.ldt.date, o.ldt.time, o.off)
}

// AtOffset is LocalDateTime.atOffset.
func (d *LocalDateTime) AtOffset(off *ZoneOffset) *OffsetDateTime { return OffsetDateTimeOf(d, off) }

// AtOffset is Instant.atOffset.
func (i *Instant) AtOffset(off *ZoneOffset) *OffsetDateTime { return OffsetDateTimeOfInstant(i, off) }

// Date is java.util.Date: milliseconds since the epoch, mutable.
type Date struct{ ms int64 }

func (d *Date) Class_() *Class { return dateClass }

// NewDate is `new Date()`.
func NewDate() *Date { return &Date{time.Now().UnixMilli()} }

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
	ldt := LocalDateTimeOfEpochSecond(floorDiv(d.ms, 1000), 0, DefaultZone)
	zone := "UTC"
	if DefaultZone.seconds != 0 {
		zone = "GMT" + DefaultZone.ToString()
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
	bad := func() Throwable { return NewIllegalArgumentException("Invalid UUID string: " + s) }
	parts := strings.Split(s, "-")
	if len(parts) != 5 || len(s) > 36 {
		if len(s) > 36 {
			panic(NewIllegalArgumentException("UUID string too large"))
		}
		panic(bad())
	}
	var vals [5]uint64
	for i, p := range parts {
		if p == "" || len(p) > 16 {
			panic(bad())
		}
		v, err := strconv.ParseUint(p, 16, 64)
		if err != nil {
			panic(bad())
		}
		vals[i] = v
	}
	msb := (vals[0]&0xffffffff)<<32 | (vals[1]&0xffff)<<16 | vals[2]&0xffff
	lsb := (vals[3]&0xffff)<<48 | vals[4]&0xffffffffffff
	return &UUID{int64(msb), int64(lsb)}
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
