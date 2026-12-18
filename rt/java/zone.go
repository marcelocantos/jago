// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"sort"
	"time"
	_ "time/tzdata" // the zone rules region ZoneIds use
)

// Region time zones, ZonedDateTime and Clock.
//
// A region ZoneId (Europe/Paris) is a ZoneOffset with a loc: its offset
// is the function of the instant that Go's embedded tz database gives.
// ZoneId.of accepts only the ids in zoneIDsVerified, the ones whose
// offset function was compared with the JDK's own (every transition up
// to 2100 and windows of years far in the future; see
// gen/zones/verify): the rules of any other id are not known to agree,
// so the runtime throws rather than answer.

var zonedDateTimeClass = jdkClass("java.time.ZonedDateTime", KindClass)

// zoneRegionOf is ZoneRegion.ofId for an id that is not a fixed offset.
func zoneRegionOf(id string) *ZoneOffset {
	if len(id) <= 1 {
		return ZoneOffsetOf(id)
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if i != 0 && !ok {
			ok = (c >= '0' && c <= '9') || c == '~' || c == '/' || c == '.' || c == '_' || c == '+' || c == '-'
		}
		if !ok {
			panic(NewDateTimeException("Invalid ID for region-based ZoneId, invalid format: " + id))
		}
	}
	if zoneIDsVerified[id] {
		// The zone rules come from the host (ZONEINFO, the system's zone
		// files, then the embedded copy), as the JVM's come from its JDK.
		ProcessDefault("the time zone database")
		loc, err := time.LoadLocation(id)
		if err != nil {
			panic(NewUnsupportedOperationException("jago: the runtime's tz database has no zone " + id))
		}
		return &ZoneOffset{region: id, loc: loc}
	}
	if zoneIDsJDKOnly[id] {
		panic(NewUnsupportedOperationException("jago: the zone " + id + " is not in the runtime's tz database"))
	}
	panic(New1((*ZoneRulesException).InitM, "Unknown time-zone ID: "+id))
}

// offsetAt is the offset in force at an instant, as a plain ZoneOffset.
func (o *ZoneOffset) offsetAt(sec int64) *ZoneOffset {
	if o.loc == nil {
		return o.plain()
	}
	_, off := time.Unix(sec, 0).In(o.loc).Zone()
	return ZoneOffsetOfTotalSeconds(int32(off))
}

func (o *ZoneOffset) offsetSecondsAt(sec int64) int32 {
	if o.loc == nil {
		return o.seconds
	}
	_, off := time.Unix(sec, 0).In(o.loc).Zone()
	return int32(off)
}

// ZoneRules is java.time.zone.ZoneRules.
type ZoneRules struct{ zone *ZoneOffset }

var zoneRulesClass = jdkClass("java.time.zone.ZoneRules", KindClass)

func (r *ZoneRules) Class_() *Class { return zoneRulesClass }

// GetRules is ZoneId.getRules.
func (o *ZoneOffset) GetRules() *ZoneRules { return &ZoneRules{o} }

// GetOffset is ZoneRules.getOffset(Instant).
func (r *ZoneRules) GetOffset(i *Instant) *ZoneOffset {
	if i == nil {
		panic(NewNullPointerException(NullString))
	}
	return r.zone.offsetAt(i.seconds)
}

// IsFixedOffset is ZoneRules.isFixedOffset.
func (r *ZoneRules) IsFixedOffset() bool { return r.zone.loc == nil }

// zoneChange is an instant where the offset changes.
type zoneChange struct {
	at            int64
	before, after int32
}

// changesBetween lists the offset changes in (from, to]: the zone's
// offset is sampled every hour and a change is located to the second.
func (o *ZoneOffset) changesBetween(from, to int64) []zoneChange {
	var out []zoneChange
	prev := o.offsetSecondsAt(from)
	lo := from
	for t := from + 3600; ; t += 3600 {
		if t > to {
			t = to
		}
		cur := o.offsetSecondsAt(t)
		if cur != prev {
			a, b := lo, t // offset(a) = prev, offset(b) != prev
			for b-a > 1 {
				m := a + (b-a)/2
				if o.offsetSecondsAt(m) == prev {
					a = m
				} else {
					b = m
				}
			}
			out = append(out, zoneChange{at: b, before: prev, after: o.offsetSecondsAt(b)})
			prev = o.offsetSecondsAt(b)
			if prev != cur {
				// Two changes within the hour: continue from the change.
				lo = b
				t = b
				continue
			}
		}
		lo = t
		if t == to {
			break
		}
	}
	return out
}

// localInfo is what ZoneRules.getOffsetInfo knows of a local
// date-time: its valid offsets (none in a gap, two in an overlap) and,
// in a gap, the change.
type localInfo struct {
	valid []int32
	gap   *zoneChange
}

func (o *ZoneOffset) localInfo(ldt *LocalDateTime) localInfo {
	if o.loc == nil {
		return localInfo{valid: []int32{o.seconds}}
	}
	l := ldt.date.ToEpochDay()*secondsPerDay + int64(ldt.time.ToSecondOfDay())
	const window = 18*3600 + 3600
	var valid []int32
	seen := map[int32]bool{}
	check := func(off int32) {
		if !seen[off] {
			seen[off] = true
			if o.offsetSecondsAt(l-int64(off)) == off {
				valid = append(valid, off)
			}
		}
	}
	// Candidates in chronological order: the offset at the start of the
	// window, then each offset a change in it introduces.
	check(o.offsetSecondsAt(l - window))
	changes := o.changesBetween(l-window, l+window)
	for _, c := range changes {
		check(c.after)
	}
	// An overlap lists the offset before the change first.
	sort.SliceStable(valid, func(i, j int) bool { return false })
	if len(valid) > 0 {
		return localInfo{valid: valid}
	}
	for i := range changes {
		c := changes[i]
		if l >= c.at+int64(c.before) && l < c.at+int64(c.after) {
			return localInfo{gap: &c}
		}
	}
	// Not a gap the sampling found: the offset in force at the guess.
	return localInfo{valid: []int32{o.offsetSecondsAt(l)}}
}

// ZonedDateTime is java.time.ZonedDateTime.
type ZonedDateTime struct {
	ldt  *LocalDateTime
	off  *ZoneOffset // the plain offset in force
	zone *ZoneOffset // the ZoneId
}

func (z *ZonedDateTime) Class_() *Class { return zonedDateTimeClass }

func needZone(z *ZoneOffset) *ZoneOffset {
	if z == nil {
		panic(NewNullPointerException("zone"))
	}
	return z
}

// ofLocal is ZonedDateTime.ofLocal(ldt, zone, preferredOffset).
func ofLocal(ldt *LocalDateTime, zone, preferred *ZoneOffset) *ZonedDateTime {
	if zone.isOffset() {
		return &ZonedDateTime{ldt, zone, zone}
	}
	if zone.loc == nil {
		return &ZonedDateTime{ldt, zone.plain(), zone}
	}
	info := zone.localInfo(ldt)
	switch {
	case info.gap != nil:
		shifted := ldt.PlusSeconds(int64(info.gap.after - info.gap.before))
		return &ZonedDateTime{shifted, ZoneOffsetOfTotalSeconds(info.gap.after), zone}
	case len(info.valid) == 1:
		return &ZonedDateTime{ldt, ZoneOffsetOfTotalSeconds(info.valid[0]), zone}
	}
	off := info.valid[0]
	if preferred != nil {
		for _, v := range info.valid {
			if v == preferred.seconds {
				off = v
			}
		}
	}
	return &ZonedDateTime{ldt, ZoneOffsetOfTotalSeconds(off), zone}
}

// ZonedDateTimeOf is ZonedDateTime.of(LocalDateTime, ZoneId).
func ZonedDateTimeOf(ldt *LocalDateTime, zone *ZoneOffset) *ZonedDateTime {
	if ldt == nil {
		panic(NewNullPointerException("localDateTime"))
	}
	return ofLocal(ldt, needZone(zone), nil)
}

// ZonedDateTimeOfParts is ZonedDateTime.of(LocalDate, LocalTime, ZoneId).
func ZonedDateTimeOfParts(d *LocalDate, t *LocalTime, zone *ZoneOffset) *ZonedDateTime {
	return ZonedDateTimeOf(LocalDateTimeOfParts(d, t), zone)
}

// ZonedDateTimeOfFields is ZonedDateTime.of(y, M, d, h, m, s, n, zone).
func ZonedDateTimeOfFields(y, mo, d, h, mi, s, n int32, zone *ZoneOffset) *ZonedDateTime {
	return ZonedDateTimeOf(LocalDateTimeOf(y, mo, d, h, mi, s, n), zone)
}

// ZonedDateTimeOfInstant is ZonedDateTime.ofInstant(Instant, ZoneId).
func ZonedDateTimeOfInstant(i *Instant, zone *ZoneOffset) *ZonedDateTime {
	if i == nil {
		panic(NewNullPointerException("instant"))
	}
	return zonedCreate(i.seconds, i.nanos, needZone(zone))
}

// zonedCreate is ZonedDateTime.create(epochSecond, nano, zone).
func zonedCreate(sec int64, nano int32, zone *ZoneOffset) *ZonedDateTime {
	off := zone.offsetAt(sec)
	if zone.isOffset() {
		off = zone
	}
	return &ZonedDateTime{LocalDateTimeOfEpochSecond(sec, nano, off), off, zone}
}

// zonedOfInstantLocal is ZonedDateTime.ofInstant(ldt, offset, zone).
func zonedOfInstantLocal(ldt *LocalDateTime, off, zone *ZoneOffset) *ZonedDateTime {
	if zone.isValidOffset(ldt, off) {
		return &ZonedDateTime{ldt, off, zone}
	}
	return zonedCreate(ldt.ToEpochSecond(off), ldt.time.nano, zone)
}

// isValidOffset is ZoneRules.isValidOffset(ldt, offset).
func (o *ZoneOffset) isValidOffset(ldt *LocalDateTime, off *ZoneOffset) bool {
	if o.loc == nil {
		return o.seconds == off.seconds
	}
	for _, v := range o.localInfo(ldt).valid {
		if v == off.seconds {
			return true
		}
	}
	return false
}

// ZonedDateTimeNowZone is ZonedDateTime.now(ZoneId).
func ZonedDateTimeNowZone(zone *ZoneOffset) *ZonedDateTime {
	return ZonedDateTimeOfInstant(InstantNow(), needZone(zone))
}

// ZonedDateTimeNow is ZonedDateTime.now(): the default zone.
func ZonedDateTimeNow() *ZonedDateTime { return ZonedDateTimeNowZone(DefaultZone()) }

// ZonedDateTimeNowClock is ZonedDateTime.now(Clock).
func ZonedDateTimeNowClock(c *Clock) *ZonedDateTime {
	return ZonedDateTimeOfInstant(c.Instant(), c.zone)
}

// AtZone is LocalDateTime.atZone.
func (d *LocalDateTime) AtZone(zone *ZoneOffset) *ZonedDateTime { return ZonedDateTimeOf(d, zone) }

// AtZone is Instant.atZone.
func (i *Instant) AtZone(zone *ZoneOffset) *ZonedDateTime { return ZonedDateTimeOfInstant(i, zone) }

// AtStartOfDayZone is LocalDate.atStartOfDay(ZoneId): the first moment
// of the day, which is later than midnight where a gap covers it.
func (d *LocalDate) AtStartOfDayZone(zone *ZoneOffset) *ZonedDateTime {
	return ZonedDateTimeOf(&LocalDateTime{d, localMidnight}, zone)
}

func (z *ZonedDateTime) ToLocalDateTime() *LocalDateTime { return z.ldt }
func (z *ZonedDateTime) ToLocalDate() *LocalDate         { return z.ldt.date }
func (z *ZonedDateTime) ToLocalTime() *LocalTime         { return z.ldt.time }
func (z *ZonedDateTime) GetOffset() *ZoneOffset          { return z.off }
func (z *ZonedDateTime) GetZone() *ZoneOffset            { return z.zone }
func (z *ZonedDateTime) GetYear() int32                  { return z.ldt.date.year }
func (z *ZonedDateTime) GetMonthValue() int32            { return z.ldt.date.month }
func (z *ZonedDateTime) GetMonth() *Month                { return z.ldt.date.GetMonth() }
func (z *ZonedDateTime) GetDayOfMonth() int32            { return z.ldt.date.day }
func (z *ZonedDateTime) GetDayOfYear() int32             { return z.ldt.date.GetDayOfYear() }
func (z *ZonedDateTime) GetDayOfWeek() *DayOfWeek        { return z.ldt.date.GetDayOfWeek() }
func (z *ZonedDateTime) GetHour() int32                  { return z.ldt.time.hour }
func (z *ZonedDateTime) GetMinute() int32                { return z.ldt.time.minute }
func (z *ZonedDateTime) GetSecond() int32                { return z.ldt.time.second }
func (z *ZonedDateTime) GetNano() int32                  { return z.ldt.time.nano }
func (z *ZonedDateTime) ToEpochSecond() int64            { return z.ldt.ToEpochSecond(z.off) }
func (z *ZonedDateTime) ToInstant() *Instant             { return z.ldt.ToInstant(z.off) }
func (z *ZonedDateTime) ToOffsetDateTime() *OffsetDateTime {
	return &OffsetDateTime{z.ldt, z.off}
}

// resolveLocal is ZonedDateTime.resolveLocal: the local date-time in the
// same zone, keeping the offset where it is still valid.
func (z *ZonedDateTime) resolveLocal(ldt *LocalDateTime) *ZonedDateTime {
	return ofLocal(ldt, z.zone, z.off)
}

// resolveInstant is ZonedDateTime.resolveInstant: ldt read at the
// current offset is an instant, shown in the zone.
func (z *ZonedDateTime) resolveInstant(ldt *LocalDateTime) *ZonedDateTime {
	return zonedOfInstantLocal(ldt, z.off, z.zone)
}

// WithZoneSameInstant is ZonedDateTime.withZoneSameInstant.
func (z *ZonedDateTime) WithZoneSameInstant(zone *ZoneOffset) *ZonedDateTime {
	needZone(zone)
	if z.zone.Equals(zone) {
		return z
	}
	return zonedCreate(z.ldt.ToEpochSecond(z.off), z.ldt.time.nano, zone)
}

// WithZoneSameLocal is ZonedDateTime.withZoneSameLocal.
func (z *ZonedDateTime) WithZoneSameLocal(zone *ZoneOffset) *ZonedDateTime {
	needZone(zone)
	if z.zone.Equals(zone) {
		return z
	}
	return ofLocal(z.ldt, zone, z.off)
}

func (z *ZonedDateTime) PlusYears(n int64) *ZonedDateTime { return z.resolveLocal(z.ldt.PlusYears(n)) }
func (z *ZonedDateTime) PlusMonths(n int64) *ZonedDateTime {
	return z.resolveLocal(z.ldt.PlusMonths(n))
}
func (z *ZonedDateTime) PlusWeeks(n int64) *ZonedDateTime { return z.resolveLocal(z.ldt.PlusWeeks(n)) }
func (z *ZonedDateTime) PlusDays(n int64) *ZonedDateTime  { return z.resolveLocal(z.ldt.PlusDays(n)) }
func (z *ZonedDateTime) PlusHours(n int64) *ZonedDateTime {
	return z.resolveInstant(z.ldt.PlusHours(n))
}
func (z *ZonedDateTime) PlusMinutes(n int64) *ZonedDateTime {
	return z.resolveInstant(z.ldt.PlusMinutes(n))
}
func (z *ZonedDateTime) PlusSeconds(n int64) *ZonedDateTime {
	return z.resolveInstant(z.ldt.PlusSeconds(n))
}
func (z *ZonedDateTime) PlusNanos(n int64) *ZonedDateTime {
	return z.resolveInstant(z.ldt.PlusNanos(n))
}
func (z *ZonedDateTime) MinusYears(n int64) *ZonedDateTime {
	if n == math.MinInt64 {
		return z.PlusYears(math.MaxInt64).PlusYears(1)
	}
	return z.PlusYears(-n)
}
func (z *ZonedDateTime) MinusMonths(n int64) *ZonedDateTime {
	if n == math.MinInt64 {
		return z.PlusMonths(math.MaxInt64).PlusMonths(1)
	}
	return z.PlusMonths(-n)
}
func (z *ZonedDateTime) MinusWeeks(n int64) *ZonedDateTime {
	if n == math.MinInt64 {
		return z.PlusWeeks(math.MaxInt64).PlusWeeks(1)
	}
	return z.PlusWeeks(-n)
}
func (z *ZonedDateTime) MinusDays(n int64) *ZonedDateTime {
	if n == math.MinInt64 {
		return z.PlusDays(math.MaxInt64).PlusDays(1)
	}
	return z.PlusDays(-n)
}
func (z *ZonedDateTime) MinusHours(n int64) *ZonedDateTime {
	if n == math.MinInt64 {
		return z.PlusHours(math.MaxInt64).PlusHours(1)
	}
	return z.PlusHours(-n)
}
func (z *ZonedDateTime) MinusMinutes(n int64) *ZonedDateTime {
	if n == math.MinInt64 {
		return z.PlusMinutes(math.MaxInt64).PlusMinutes(1)
	}
	return z.PlusMinutes(-n)
}
func (z *ZonedDateTime) MinusSeconds(n int64) *ZonedDateTime {
	if n == math.MinInt64 {
		return z.PlusSeconds(math.MaxInt64).PlusSeconds(1)
	}
	return z.PlusSeconds(-n)
}
func (z *ZonedDateTime) MinusNanos(n int64) *ZonedDateTime {
	if n == math.MinInt64 {
		return z.PlusNanos(math.MaxInt64).PlusNanos(1)
	}
	return z.PlusNanos(-n)
}

// Plus is plus(long, TemporalUnit): a date-based unit moves the local
// date-time, a time-based one moves the instant.
func (z *ZonedDateTime) Plus(n int64, u *ChronoUnit) *ZonedDateTime {
	if needUnit(u).isDateBased() {
		return z.resolveLocal(z.ldt.Plus(n, u))
	}
	return z.resolveInstant(z.ldt.Plus(n, u))
}

// Minus is minus(long, TemporalUnit).
func (z *ZonedDateTime) Minus(n int64, u *ChronoUnit) *ZonedDateTime {
	if n == math.MinInt64 {
		return z.Plus(math.MaxInt64, u).Plus(1, u)
	}
	return z.Plus(-n, u)
}

// PlusDuration is plus(Duration): Duration.addTo.
func (z *ZonedDateTime) PlusDuration(d *Duration) *ZonedDateTime {
	return amountAddTo(d, z).(*ZonedDateTime)
}

// MinusDuration is minus(Duration).
func (z *ZonedDateTime) MinusDuration(d *Duration) *ZonedDateTime {
	return amountSubtractFrom(d, z).(*ZonedDateTime)
}

func (z *ZonedDateTime) TruncatedTo(u *ChronoUnit) *ZonedDateTime {
	return z.resolveLocal(z.ldt.TruncatedTo(u))
}
func (z *ZonedDateTime) WithHour(v int32) *ZonedDateTime { return z.resolveLocal(z.ldt.WithHour(v)) }
func (z *ZonedDateTime) WithMinute(v int32) *ZonedDateTime {
	return z.resolveLocal(z.ldt.WithMinute(v))
}
func (z *ZonedDateTime) WithSecond(v int32) *ZonedDateTime {
	return z.resolveLocal(z.ldt.WithSecond(v))
}
func (z *ZonedDateTime) WithNano(v int32) *ZonedDateTime { return z.resolveLocal(z.ldt.WithNano(v)) }
func (z *ZonedDateTime) WithDayOfMonth(v int32) *ZonedDateTime {
	return z.resolveLocal(z.ldt.WithDayOfMonth(v))
}
func (z *ZonedDateTime) WithMonth(v int32) *ZonedDateTime { return z.resolveLocal(z.ldt.WithMonth(v)) }
func (z *ZonedDateTime) WithYear(v int32) *ZonedDateTime  { return z.resolveLocal(z.ldt.WithYear(v)) }

func (z *ZonedDateTime) compareInstant(o *ZonedDateTime) int32 {
	if c := LongCompare(z.ToEpochSecond(), o.ToEpochSecond()); c != 0 {
		return c
	}
	return z.ldt.time.nano - o.ldt.time.nano
}
func (z *ZonedDateTime) IsBefore(o *ZonedDateTime) bool { return z.compareInstant(nonNullZdt(o)) < 0 }
func (z *ZonedDateTime) IsAfter(o *ZonedDateTime) bool  { return z.compareInstant(nonNullZdt(o)) > 0 }
func (z *ZonedDateTime) IsEqual(o *ZonedDateTime) bool  { return z.compareInstant(nonNullZdt(o)) == 0 }

func nonNullZdt(o *ZonedDateTime) *ZonedDateTime {
	if o == nil {
		panic(NewNullPointerException(NullString))
	}
	return o
}

// CompareTo is ChronoZonedDateTime.compareTo: the instant, then the
// local date-time, then the zone id.
func (z *ZonedDateTime) CompareTo(other any) int32 {
	o := nonNullArg(other).(*ZonedDateTime)
	if c := z.compareInstant(o); c != 0 {
		return c
	}
	if c := z.ldt.compare(o.ldt); c != 0 {
		return c
	}
	return StringCompareTo(z.zone.GetId(), o.zone.GetId())
}

func (z *ZonedDateTime) Equals(other any) bool {
	o, ok := other.(*ZonedDateTime)
	return ok && z.ldt.Equals(o.ldt) && z.off.Equals(o.off) && z.zone.Equals(o.zone)
}

func (z *ZonedDateTime) HashCode() int32 {
	h := z.zone.HashCode()
	return z.ldt.HashCode() ^ z.off.HashCode() ^ int32(uint32(h)<<3|uint32(h)>>29)
}

// ToString is ZonedDateTime.toString: the date-time and offset, then
// the zone in brackets unless it is the offset itself.
func (z *ZonedDateTime) ToString() string {
	s := z.ldt.ToString() + z.off.ToString()
	if z.zone.region != "" {
		s += "[" + z.zone.ToString() + "]"
	}
	return s
}

func (z *ZonedDateTime) Format(f *DateTimeFormatter) string { return needFormatter(f).Format(z) }

// Clock is java.time.Clock: the system clock in UTC, a fixed one, or one
// in another zone.
type Clock struct {
	Object
	zone  *ZoneOffset
	fixed *Instant
}

var clockClass = jdkClass("java.time.Clock", KindClass)

func (c *Clock) Class_() *Class {
	if c == nil {
		return clockClass // component type of Clock[]
	}
	if c.fixed != nil {
		return JDKClass("java.time.Clock$FixedClock")
	}
	return JDKClass("java.time.Clock$SystemClock")
}

func newClock(zone *ZoneOffset, fixed *Instant) *Clock {
	c := &Clock{zone: zone, fixed: fixed}
	c.SetSelf(c)
	return c
}

// ClockSystemUTC is Clock.systemUTC.
func ClockSystemUTC() *Clock { return newClock(zoneUTC, nil) }

// ClockSystemDefaultZone is Clock.systemDefaultZone.
func ClockSystemDefaultZone() *Clock { return newClock(DefaultZone(), nil) }

// ClockSystem is Clock.system(ZoneId).
func ClockSystem(zone *ZoneOffset) *Clock { return newClock(needZone(zone), nil) }

// ClockFixed is Clock.fixed(Instant, ZoneId).
func ClockFixed(i *Instant, zone *ZoneOffset) *Clock {
	if i == nil {
		panic(NewNullPointerException("fixedInstant"))
	}
	return newClock(needZone(zone), i)
}

// Instant is Clock.instant().
func (c *Clock) Instant() *Instant {
	if c.fixed != nil {
		return c.fixed
	}
	return InstantNow()
}

// Millis is Clock.millis().
func (c *Clock) Millis() int64 { return c.Instant().ToEpochMilli() }

// GetZone is Clock.getZone().
func (c *Clock) GetZone() *ZoneOffset { return c.zone }

// WithZone is Clock.withZone.
func (c *Clock) WithZone(zone *ZoneOffset) *Clock { return newClock(needZone(zone), c.fixed) }

// ToString is Clock.toString: SystemClock[Z], FixedClock[2024-..Z,UTC].
func (c *Clock) ToString() string {
	if c.fixed != nil {
		return "FixedClock[" + c.fixed.ToString() + "," + c.zone.ToString() + "]"
	}
	return "SystemClock[" + c.zone.ToString() + "]"
}

// ZonedDateTimePlusAmount is ZonedDateTime.plus(TemporalAmount).
func ZonedDateTimePlusAmount(z *ZonedDateTime, a any) *ZonedDateTime {
	if p, ok := a.(*Period); ok {
		return z.resolveLocal(z.ldt.with(z.ldt.date.PlusPeriod(p), z.ldt.time))
	}
	if a == nil {
		panic(NewNullPointerException("amountToAdd"))
	}
	return amountAddTo(a, z).(*ZonedDateTime)
}

// ZonedDateTimeMinusAmount is ZonedDateTime.minus(TemporalAmount).
func ZonedDateTimeMinusAmount(z *ZonedDateTime, a any) *ZonedDateTime {
	if p, ok := a.(*Period); ok {
		return z.resolveLocal(z.ldt.with(z.ldt.date.MinusPeriod(p), z.ldt.time))
	}
	if a == nil {
		panic(NewNullPointerException("amountToSubtract"))
	}
	return amountSubtractFrom(a, z).(*ZonedDateTime)
}

// InstantNowClock is Instant.now(Clock).
func InstantNowClock(c *Clock) *Instant {
	if c == nil {
		panic(NewNullPointerException("clock"))
	}
	return c.Instant()
}

// LocalDateNowZone is LocalDate.now(ZoneId).
func LocalDateNowZone(zone *ZoneOffset) *LocalDate {
	return ZonedDateTimeNowZone(zone).ToLocalDate()
}

// LocalDateNowClock is LocalDate.now(Clock).
func LocalDateNowClock(c *Clock) *LocalDate { return ZonedDateTimeNowClock(c).ToLocalDate() }

// LocalDateTimeNowClock is LocalDateTime.now(Clock).
func LocalDateTimeNowClock(c *Clock) *LocalDateTime {
	return ZonedDateTimeNowClock(c).ToLocalDateTime()
}

// ChronoFields are the constants of ChronoField by ordinal.
var ChronoFields = chronoFields

// ZoneIdNotSupported reports whether the JDK has a zone with this id
// that the runtime does not accept (ZoneId.of throws for it): the
// translator refuses a constant such id where it is written.
func ZoneIdNotSupported(id string) bool { return zoneIDsJDKOnly[id] }

// UntilTemporal is ZonedDateTime.until(Temporal, TemporalUnit).
func (z *ZonedDateTime) UntilTemporal(endAny any, u *ChronoUnit) int64 {
	end := zonedDateTimeFrom(endAny)
	needUnit(u)
	start := z
	if tryDateTime(func() { end = end.WithZoneSameInstant(z.zone) }) != nil {
		start = z.WithZoneSameInstant(end.zone)
	}
	if u.isDateBased() {
		return start.ldt.Until(end.ldt, u)
	}
	return start.ToOffsetDateTime().UntilTemporal(end.ToOffsetDateTime(), u)
}
