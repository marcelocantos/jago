// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
	"math/bits"
	"strconv"
	"time"
)

// ZoneOffset, Instant and Duration (🎯T36, D-time; sources in time.go).

// ZoneOffset.

// ZoneOffsetUTC is ZoneOffset.UTC.
func ZoneOffsetUTC() *ZoneOffset { return zoneUTC }

// ZoneOffsetOfHours is ZoneOffset.ofHours.
func ZoneOffsetOfHours(h int32) *ZoneOffset { return zoneOffsetOfHMS(h, 0, 0) }

// ZoneOffsetOfHoursMinutes is ZoneOffset.ofHoursMinutes.
func ZoneOffsetOfHoursMinutes(h, m int32) *ZoneOffset { return zoneOffsetOfHMS(h, m, 0) }

func absInt32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// zoneOffsetOfHMS is ZoneOffset.ofHoursMinutesSeconds: the three parts
// must agree in sign, and be within their ranges.
func zoneOffsetOfHMS(hours, minutes, seconds int32) *ZoneOffset {
	if hours < -18 || hours > 18 {
		panic(NewDateTimeException("Zone offset hours not in valid range: value " + IntToString(hours) + " is not in the range -18 to 18"))
	}
	switch {
	case hours > 0:
		if minutes < 0 || seconds < 0 {
			panic(NewDateTimeException("Zone offset minutes and seconds must be positive because hours is positive"))
		}
	case hours < 0:
		if minutes > 0 || seconds > 0 {
			panic(NewDateTimeException("Zone offset minutes and seconds must be negative because hours is negative"))
		}
	case minutes > 0 && seconds < 0, minutes < 0 && seconds > 0:
		panic(NewDateTimeException("Zone offset minutes and seconds must have the same sign"))
	}
	if minutes < -59 || minutes > 59 {
		panic(NewDateTimeException("Zone offset minutes not in valid range: value " + IntToString(minutes) + " is not in the range -59 to 59"))
	}
	if seconds < -59 || seconds > 59 {
		panic(NewDateTimeException("Zone offset seconds not in valid range: value " + IntToString(seconds) + " is not in the range -59 to 59"))
	}
	if absInt32(hours) == 18 && (absInt32(minutes) > 0 || absInt32(seconds) > 0) {
		panic(NewDateTimeException("Zone offset not in valid range: -18:00 to +18:00"))
	}
	return ZoneOffsetOfTotalSeconds(hours*3600 + minutes*60 + seconds)
}

// ZoneOffsetOfTotalSeconds is ZoneOffset.ofTotalSeconds.
func ZoneOffsetOfTotalSeconds(s int32) *ZoneOffset {
	if s < -18*3600 || s > 18*3600 {
		panic(NewDateTimeException("Zone offset not in valid range: -18:00 to +18:00"))
	}
	if s == 0 {
		return zoneUTC
	}
	return &ZoneOffset{seconds: s}
}

func needOffset(o *ZoneOffset) *ZoneOffset {
	if o == nil {
		panic(NewNullPointerException("offset"))
	}
	return o
}

// Class_ is Object.getClass.
func (o *ZoneOffset) Class_() *Class {
	if o.region != "" {
		return zoneRegionClass
	}
	return zoneOffsetClass
}

// isOffset reports a fixed offset rather than a region.
func (o *ZoneOffset) isOffset() bool { return o.region == "" }

// plain is the fixed offset a region zone holds (its own, for an offset).
func (o *ZoneOffset) plain() *ZoneOffset {
	if o.region == "" {
		return o
	}
	return ZoneOffsetOfTotalSeconds(o.seconds)
}

// GetTotalSeconds is ZoneOffset.getTotalSeconds.
func (o *ZoneOffset) GetTotalSeconds() int32 { return o.seconds }

// GetId is ZoneId.getId.
func (o *ZoneOffset) GetId() string { return o.ToString() }

// Equals is ZoneOffset.equals and ZoneRegion.equals.
func (o *ZoneOffset) Equals(x any) bool {
	p, ok := x.(*ZoneOffset)
	if !ok {
		return false
	}
	if o.region != "" || p.region != "" {
		return o.region == p.region
	}
	return o.seconds == p.seconds
}

// HashCode is ZoneOffset.hashCode, or ZoneRegion.hashCode for a region.
func (o *ZoneOffset) HashCode() int32 {
	if o.region != "" {
		return StringHashCode(o.region)
	}
	return o.seconds
}

// ToString is ZoneOffset.toString: Z, or ±hh:mm with :ss when needed;
// a region prints as its id.
func (o *ZoneOffset) ToString() string {
	if o.region != "" {
		return o.region
	}
	if o.seconds == 0 {
		return "Z"
	}
	abs := absInt32(o.seconds)
	s := "+"
	if o.seconds < 0 {
		s = "-"
	}
	var buf [10]byte
	b := append(buf[:0], s[0])
	b = appendPad(b, int64(abs/3600), 2)
	b = append(b, ':')
	b = appendPad(b, int64(abs/60%60), 2)
	if abs%60 != 0 {
		b = append(b, ':')
		b = appendPad(b, int64(abs%60), 2)
	}
	return string(b)
}

// Instant.

// InstantEpoch is Instant.EPOCH.
func InstantEpoch() *Instant { return instantEpoch }

// Class_ is Object.getClass.
func (i *Instant) Class_() *Class { return instantClass }

// createInstant checks the range of the Instant class.
func createInstant(sec int64, nano int32) *Instant {
	if sec < instantMin || sec > instantMax {
		panic(NewDateTimeException("Instant exceeds minimum or maximum instant"))
	}
	if sec == 0 && nano == 0 {
		return instantEpoch
	}
	return &Instant{sec, nano}
}

func (i *Instant) withNanos(n int32) *Instant { return createInstant(i.seconds, n) }

// InstantOfEpochSecond is Instant.ofEpochSecond(long).
func InstantOfEpochSecond(sec int64) *Instant { return createInstant(sec, 0) }

// InstantOfEpochSecondNanos is Instant.ofEpochSecond(long, long).
func InstantOfEpochSecondNanos(sec, adj int64) *Instant {
	return createInstant(addExact(sec, floorDiv(adj, nanosPerSecond)), int32(floorMod(adj, nanosPerSecond)))
}

// InstantOfEpochMilli is Instant.ofEpochMilli.
func InstantOfEpochMilli(ms int64) *Instant {
	sec, rem := ms/1000, ms%1000
	if rem < 0 {
		sec, rem = sec-1, rem+1000
	}
	return createInstant(sec, int32(rem*1_000_000))
}

// InstantNow is Instant.now().
func InstantNow() *Instant {
	now := time.Now()
	return &Instant{now.Unix(), int32(now.Nanosecond())}
}

// GetEpochSecond is Instant.getEpochSecond.
func (i *Instant) GetEpochSecond() int64 { return i.seconds }

// GetNano is Instant.getNano.
func (i *Instant) GetNano() int32 { return i.nanos }

// ToEpochMilli is Instant.toEpochMilli: the milliseconds, rounded down,
// or an ArithmeticException when they do not fit a long. A negative
// instant with a fraction is counted from the next second up, so that
// the most negative millisecond count (which has no whole second to
// scale) is reachable.
func (i *Instant) ToEpochMilli() int64 {
	if i.seconds < 0 && i.nanos > 0 {
		ms := mulExact(i.seconds+1, 1000)
		return addExact(ms, int64(i.nanos/1_000_000)-1000)
	}
	return addExact(mulExact(i.seconds, 1000), int64(i.nanos/1_000_000))
}

// plus is the instant secs seconds and nanos nanoseconds later.
func (i *Instant) plus(secs, nanos int64) *Instant {
	if secs|nanos == 0 {
		return i
	}
	sec := addExact(addExact(i.seconds, secs), nanos/nanosPerSecond)
	adj := int64(i.nanos) + nanos%nanosPerSecond // within (-1e9, 2e9): at most one carry
	if adj < 0 {
		sec, adj = addExact(sec, -1), adj+nanosPerSecond
	} else if adj >= nanosPerSecond {
		sec, adj = addExact(sec, 1), adj-nanosPerSecond
	}
	return createInstant(sec, int32(adj))
}

// PlusSeconds is Instant.plusSeconds.
func (i *Instant) PlusSeconds(n int64) *Instant { return i.plus(n, 0) }

// PlusMillis is Instant.plusMillis.
func (i *Instant) PlusMillis(n int64) *Instant { return i.plus(n/1000, n%1000*1_000_000) }

// PlusNanos is Instant.plusNanos.
func (i *Instant) PlusNanos(n int64) *Instant { return i.plus(0, n) }

// MinusSeconds is Instant.minusSeconds.
func (i *Instant) MinusSeconds(n int64) *Instant {
	return minusVia(n, (*Instant).PlusSeconds, i)
}

// MinusMillis is Instant.minusMillis.
func (i *Instant) MinusMillis(n int64) *Instant { return minusVia(n, (*Instant).PlusMillis, i) }

// MinusNanos is Instant.minusNanos.
func (i *Instant) MinusNanos(n int64) *Instant { return minusVia(n, (*Instant).PlusNanos, i) }

// PlusDuration is Instant.plus(TemporalAmount) for a Duration.
func (i *Instant) PlusDuration(d *Duration) *Instant { return i.PlusAmount(d) }

// MinusDuration is Instant.minus(TemporalAmount) for a Duration.
func (i *Instant) MinusDuration(d *Duration) *Instant { return i.MinusAmount(d) }

// Plus is Instant.plus(long, TemporalUnit): time-based units and DAYS.
func (i *Instant) Plus(n int64, u *ChronoUnit) *Instant {
	switch needUnit(u).ordinal {
	case unitNanos:
		return i.PlusNanos(n)
	case unitMicros:
		return i.plus(n/1_000_000, n%1_000_000*1000)
	case unitMillis:
		return i.PlusMillis(n)
	case unitSeconds:
		return i.PlusSeconds(n)
	case unitMinutes:
		return i.PlusSeconds(mulExact(n, 60))
	case unitHours:
		return i.PlusSeconds(mulExact(n, 3600))
	case unitHalfDays:
		return i.PlusSeconds(mulExact(n, 43200))
	case unitDays:
		return i.PlusSeconds(mulExact(n, secondsPerDay))
	}
	panic(unsupportedUnit(u))
}

// Minus is Instant.minus(long, TemporalUnit).
func (i *Instant) Minus(n int64, u *ChronoUnit) *Instant {
	if n == math.MinInt64 {
		return i.Plus(math.MaxInt64, u).Plus(1, u)
	}
	return i.Plus(-n, u)
}

// nanosUntil is the nanoseconds from i to end.
func (i *Instant) nanosUntil(end *Instant) int64 {
	secs := subExact(end.seconds, i.seconds)
	return addExact(mulExact(secs, nanosPerSecond), int64(end.nanos-i.nanos))
}

// microsUntil and millisUntil are the whole microseconds and
// milliseconds from i to end, truncated toward zero: the seconds are
// brought to the sign of the whole difference before the nanoseconds are
// added. Measured: when that adjustment was made, the JVM throws where
// only the adjusted count would have fitted, so the raw seconds are
// scaled (and may overflow) too.
func (i *Instant) microsUntil(end *Instant) int64 {
	secs := subExact(end.seconds, i.seconds)
	nanos := int64(end.nanos) - int64(i.nanos)
	if secs > 0 && nanos < 0 {
		mulExact(secs, 1_000_000)
		secs, nanos = secs-1, nanos+nanosPerSecond
	} else if secs < 0 && nanos > 0 {
		mulExact(secs, 1_000_000)
		secs, nanos = secs+1, nanos-nanosPerSecond
	}
	return addExact(mulExact(secs, 1_000_000), nanos/1000)
}

func (i *Instant) millisUntil(end *Instant) int64 {
	secs := subExact(end.seconds, i.seconds)
	nanos := int64(end.nanos) - int64(i.nanos)
	if secs > 0 && nanos < 0 {
		mulExact(secs, 1000)
		secs, nanos = secs-1, nanos+nanosPerSecond
	} else if secs < 0 && nanos > 0 {
		mulExact(secs, 1000)
		secs, nanos = secs+1, nanos-nanosPerSecond
	}
	return addExact(mulExact(secs, 1000), nanos/1_000_000)
}

// secondsUntil is the whole seconds from i to end.
func (i *Instant) secondsUntil(end *Instant) int64 {
	secs := subExact(end.seconds, i.seconds)
	nanos := end.nanos - i.nanos
	if secs > 0 && nanos < 0 {
		secs--
	} else if secs < 0 && nanos > 0 {
		secs++
	}
	return secs
}

// Until is Instant.until(end, unit) for an Instant end.
func (i *Instant) Until(end *Instant, u *ChronoUnit) int64 {
	switch needUnit(u).ordinal {
	case unitNanos:
		return i.nanosUntil(end)
	case unitMicros:
		return i.microsUntil(end)
	case unitMillis:
		return i.millisUntil(end)
	case unitSeconds:
		return i.secondsUntil(end)
	case unitMinutes:
		return i.secondsUntil(end) / 60
	case unitHours:
		return i.secondsUntil(end) / 3600
	case unitHalfDays:
		return i.secondsUntil(end) / 43200
	case unitDays:
		return i.secondsUntil(end) / secondsPerDay
	}
	panic(unsupportedUnit(u))
}

// UntilTemporal is Instant.until(Temporal, TemporalUnit).
func (i *Instant) UntilTemporal(end any, u *ChronoUnit) int64 {
	return i.Until(instantFrom(end), u)
}

// compare orders by seconds (-1, 0, 1), then by the nanos difference.
func (i *Instant) compare(o *Instant) int32 {
	if i.seconds != o.seconds {
		if i.seconds < o.seconds {
			return -1
		}
		return 1
	}
	return i.nanos - o.nanos
}

// CompareTo is Instant.compareTo.
func (i *Instant) CompareTo(other any) int32 {
	o, ok := other.(*Instant)
	if !ok {
		panic(NewNullPointerException(NullString))
	}
	return i.compare(o)
}

func nonNullInstant(o *Instant) *Instant {
	if o == nil {
		panic(NewNullPointerException("otherInstant"))
	}
	return o
}

// IsBefore is Instant.isBefore.
func (i *Instant) IsBefore(o *Instant) bool { return i.compare(nonNullInstant(o)) < 0 }

// IsAfter is Instant.isAfter.
func (i *Instant) IsAfter(o *Instant) bool { return i.compare(nonNullInstant(o)) > 0 }

// Equals is Instant.equals.
func (i *Instant) Equals(other any) bool {
	o, ok := other.(*Instant)
	return ok && *i == *o
}

// HashCode is Instant.hashCode.
func (i *Instant) HashCode() int32 { return LongHashCode(i.seconds) + 51*i.nanos }

// TruncatedTo is Instant.truncatedTo.
func (i *Instant) TruncatedTo(u *ChronoUnit) *Instant {
	if needUnit(u) == ChronoUnitNanos {
		return i
	}
	n := truncationNanos(u)
	sod := i.seconds%secondsPerDay*nanosPerSecond + int64(i.nanos)
	return i.PlusNanos(floorDiv(sod, n)*n - sod)
}

// ToString is Instant.toString: ISO-8601 in UTC, seconds always present,
// the fraction in groups of three digits.
func (i *Instant) ToString() string {
	y, m, d := isoCivilFromDays(floorDiv(i.seconds, secondsPerDay))
	sod := floorMod(i.seconds, secondsPerDay)
	var buf [48]byte
	b := appendDate(buf[:0], y, m, d)
	b = append(b, 'T')
	b = appendPad(b, sod/3600, 2)
	b = append(b, ':')
	b = appendPad(b, sod%3600/60, 2)
	b = append(b, ':')
	b = appendPad(b, sod%60, 2)
	if i.nanos > 0 {
		b = append(b, '.')
		b = appendFraction(b, i.nanos)
	}
	return string(append(b, 'Z'))
}

// Duration.

// DurationZero is Duration.ZERO.
func DurationZero() *Duration { return durationZero }

// Class_ is Object.getClass.
func (d *Duration) Class_() *Class { return durationClass }

func createDuration(sec int64, nanos int32) *Duration {
	if sec == 0 && nanos == 0 {
		return durationZero
	}
	return &Duration{sec, nanos}
}

// DurationOfSecondsNanos is Duration.ofSeconds(long, long).
func DurationOfSecondsNanos(n, adj int64) *Duration {
	return createDuration(addExact(n, floorDiv(adj, nanosPerSecond)), int32(floorMod(adj, nanosPerSecond)))
}

// DurationOfDays is Duration.ofDays.
func DurationOfDays(n int64) *Duration {
	return createDuration(mulExact(n, secondsPerDay), 0)
}

// DurationOfHours is Duration.ofHours.
func DurationOfHours(n int64) *Duration { return createDuration(mulExact(n, 3600), 0) }

// DurationOfMinutes is Duration.ofMinutes.
func DurationOfMinutes(n int64) *Duration { return createDuration(mulExact(n, 60), 0) }

// DurationOfSeconds is Duration.ofSeconds(long).
func DurationOfSeconds(n int64) *Duration { return createDuration(n, 0) }

// DurationOfMillis is Duration.ofMillis.
func DurationOfMillis(n int64) *Duration {
	sec, ms := n/1000, n%1000
	if ms < 0 {
		sec, ms = sec-1, ms+1000
	}
	return createDuration(sec, int32(ms*1_000_000))
}

// DurationOfNanos is Duration.ofNanos.
func DurationOfNanos(n int64) *Duration { return durationOfNanos64(n) }

// DurationOf is Duration.of(long, TemporalUnit).
func DurationOf(n int64, u *ChronoUnit) *Duration { return durationZero.PlusUnit(n, u) }

// PlusUnit is Duration.plus(long, TemporalUnit): DAYS count as 24 hours,
// the other estimated units are refused.
func (d *Duration) PlusUnit(n int64, u *ChronoUnit) *Duration {
	if needUnit(u) == ChronoUnitDays {
		return d.plus(mulExact(n, secondsPerDay), 0)
	}
	if u.isDurationEstimated() {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unit must not have an estimated duration"))
	}
	if n == 0 {
		return d
	}
	switch u.ordinal {
	case unitNanos:
		return d.PlusNanos(n)
	case unitMicros:
		return d.plus(n/1_000_000, n%1_000_000*1000)
	case unitMillis:
		return d.PlusMillis(n)
	case unitSeconds:
		return d.PlusSeconds(n)
	}
	return d.PlusSeconds(mulExact(u.durSeconds, n))
}

// DurationBetween is Duration.between: the nanoseconds when they fit,
// otherwise the seconds with the nanosecond remainder.
func DurationBetween(a, b any) (out *Duration) {
	if a == nil || b == nil {
		panic(NewNullPointerException(NullString))
	}
	defer func() {
		if r := recover(); r != nil {
			t := Caught(r)
			if t == nil {
				panic(r)
			}
			_, dte := t.Self().(interface{ As_DateTimeException() *DateTimeException })
			_, arith := t.Self().(interface{ As_ArithmeticException() *ArithmeticException })
			if !dte && !arith {
				panic(r)
			}
			secs := temporalUntil(a, b, ChronoUnitSeconds)
			var nanos int64
			if tryDateTime(func() {
				nanos = temporalGetLong(b, fieldNanoOfSecond) - temporalGetLong(a, fieldNanoOfSecond)
			}) != nil {
				nanos = 0
			} else if secs > 0 && nanos < 0 {
				secs++
			} else if secs < 0 && nanos > 0 {
				secs--
			}
			out = DurationOfSecondsNanos(secs, nanos)
		}
	}()
	return DurationOfNanos(temporalUntil(a, b, ChronoUnitNanos))
}

// GetSeconds is Duration.getSeconds.
func (d *Duration) GetSeconds() int64 { return d.seconds }

// ToSeconds is Duration.toSeconds.
func (d *Duration) ToSeconds() int64 { return d.seconds }

// GetNano is Duration.getNano.
func (d *Duration) GetNano() int32 { return d.nanos }

// ToDays is Duration.toDays.
func (d *Duration) ToDays() int64 { return d.seconds / secondsPerDay }

// ToHours is Duration.toHours.
func (d *Duration) ToHours() int64 { return d.seconds / 3600 }

// ToMinutes is Duration.toMinutes.
func (d *Duration) ToMinutes() int64 { return d.seconds / 60 }

// negativeSplit is the duration as whole seconds and a nanosecond part
// of the same sign, which is how a truncating division sees it.
func (d *Duration) negativeSplit() (int64, int64) {
	if d.seconds < 0 && d.nanos > 0 {
		return d.seconds + 1, int64(d.nanos) - nanosPerSecond
	}
	return d.seconds, int64(d.nanos)
}

// ToMillis is Duration.toMillis: truncated toward zero.
func (d *Duration) ToMillis() int64 {
	s, n := d.negativeSplit()
	return addExact(mulExact(s, 1000), n/1_000_000)
}

// ToNanos is Duration.toNanos.
func (d *Duration) ToNanos() int64 {
	s, n := d.negativeSplit()
	return addExact(mulExact(s, nanosPerSecond), n)
}

// ToHoursPart is Duration.toHoursPart.
func (d *Duration) ToHoursPart() int32 { return int32(d.ToHours() % 24) }

// ToMinutesPart is Duration.toMinutesPart.
func (d *Duration) ToMinutesPart() int32 { return int32(d.ToMinutes() % 60) }

// ToSecondsPart is Duration.toSecondsPart.
func (d *Duration) ToSecondsPart() int32 { return int32(d.seconds % 60) }

// ToMillisPart is Duration.toMillisPart.
func (d *Duration) ToMillisPart() int32 { return d.nanos / 1_000_000 }

// IsZero is Duration.isZero.
func (d *Duration) IsZero() bool { return d.seconds|int64(d.nanos) == 0 }

// IsNegative is Duration.isNegative.
func (d *Duration) IsNegative() bool { return d.seconds < 0 }

// plus is the duration secs seconds and nanos nanoseconds longer.
func (d *Duration) plus(secs, nanos int64) *Duration {
	if secs|nanos == 0 {
		return d
	}
	sec := addExact(addExact(d.seconds, secs), nanos/nanosPerSecond)
	adj := int64(d.nanos) + nanos%nanosPerSecond // within (-1e9, 2e9): at most one carry
	if adj < 0 {
		sec, adj = addExact(sec, -1), adj+nanosPerSecond
	} else if adj >= nanosPerSecond {
		sec, adj = addExact(sec, 1), adj-nanosPerSecond
	}
	return createDuration(sec, int32(adj))
}

// Plus is Duration.plus(Duration).
func (d *Duration) Plus(o *Duration) *Duration {
	if o == nil {
		panic(NewNullPointerException("duration"))
	}
	return d.plus(o.seconds, int64(o.nanos))
}

// Minus is Duration.minus(Duration).
func (d *Duration) Minus(o *Duration) *Duration {
	if o == nil {
		panic(NewNullPointerException("duration"))
	}
	if o.seconds == math.MinInt64 {
		return d.plus(math.MaxInt64, -int64(o.nanos)).plus(1, 0)
	}
	return d.plus(-o.seconds, -int64(o.nanos))
}

// PlusDays is Duration.plusDays.
func (d *Duration) PlusDays(n int64) *Duration {
	return d.plus(mulExact(n, secondsPerDay), 0)
}

// PlusHours is Duration.plusHours.
func (d *Duration) PlusHours(n int64) *Duration { return d.plus(mulExact(n, 3600), 0) }

// PlusMinutes is Duration.plusMinutes.
func (d *Duration) PlusMinutes(n int64) *Duration { return d.plus(mulExact(n, 60), 0) }

// PlusSeconds is Duration.plusSeconds.
func (d *Duration) PlusSeconds(n int64) *Duration { return d.plus(n, 0) }

// PlusMillis is Duration.plusMillis.
func (d *Duration) PlusMillis(n int64) *Duration { return d.plus(n/1000, n%1000*1_000_000) }

// PlusNanos is Duration.plusNanos.
func (d *Duration) PlusNanos(n int64) *Duration { return d.plus(0, n) }

// MinusDays is Duration.minusDays.
func (d *Duration) MinusDays(n int64) *Duration { return minusVia(n, (*Duration).PlusDays, d) }

// MinusHours is Duration.minusHours.
func (d *Duration) MinusHours(n int64) *Duration { return minusVia(n, (*Duration).PlusHours, d) }

// MinusMinutes is Duration.minusMinutes.
func (d *Duration) MinusMinutes(n int64) *Duration { return minusVia(n, (*Duration).PlusMinutes, d) }

// MinusSeconds is Duration.minusSeconds.
func (d *Duration) MinusSeconds(n int64) *Duration { return minusVia(n, (*Duration).PlusSeconds, d) }

// MinusMillis is Duration.minusMillis.
func (d *Duration) MinusMillis(n int64) *Duration { return minusVia(n, (*Duration).PlusMillis, d) }

// MinusNanos is Duration.minusNanos.
func (d *Duration) MinusNanos(n int64) *Duration { return minusVia(n, (*Duration).PlusNanos, d) }

// Negated is Duration.negated: multiplied by -1.
func (d *Duration) Negated() *Duration { return d.MultipliedBy(-1) }

// Abs is Duration.abs.
func (d *Duration) Abs() *Duration {
	if d.IsNegative() {
		return d.Negated()
	}
	return d
}

// bigNanos is the duration in nanoseconds, exactly.
func bigNanos(sec int64, nano int32) *big.Int {
	t := new(big.Int).Mul(big.NewInt(sec), big.NewInt(nanosPerSecond))
	return t.Add(t, big.NewInt(int64(nano)))
}

// durationOfBigNanos is the duration of t nanoseconds, or an
// ArithmeticException when its seconds do not fit a long.
func durationOfBigNanos(t *big.Int) *Duration {
	q, r := new(big.Int).QuoRem(t, big.NewInt(nanosPerSecond), new(big.Int))
	if !q.IsInt64() {
		panic(NewArithmeticException("Exceeds capacity of Duration: " + t.String()))
	}
	return DurationOfSecondsNanos(q.Int64(), r.Int64())
}

// nanos64 is the duration in nanoseconds when that is well inside an
// int64.
func (d *Duration) nanos64() (int64, bool) {
	if d.seconds < -9_223_372_035 || d.seconds > 9_223_372_035 {
		return 0, false
	}
	return d.seconds*nanosPerSecond + int64(d.nanos), true
}

// durationOfNanos64 is the duration of n nanoseconds.
func durationOfNanos64(n int64) *Duration {
	sec, rem := n/nanosPerSecond, n%nanosPerSecond
	if rem < 0 {
		sec, rem = sec-1, rem+nanosPerSecond
	}
	return createDuration(sec, int32(rem))
}

// MultipliedBy is Duration.multipliedBy: exact, or an ArithmeticException
// when the result's seconds do not fit.
func (d *Duration) MultipliedBy(n int64) *Duration {
	switch n {
	case 0:
		return durationZero
	case 1:
		return d
	}
	if t, ok := d.nanos64(); ok {
		neg := (t < 0) != (n < 0)
		hi, lo := bits.Mul64(absU64(t), absU64(n))
		if hi == 0 && lo <= math.MaxInt64 {
			if neg {
				return durationOfNanos64(-int64(lo))
			}
			return durationOfNanos64(int64(lo))
		}
	}
	return durationOfBigNanos(new(big.Int).Mul(bigNanos(d.seconds, d.nanos), big.NewInt(n)))
}

func absU64(v int64) uint64 {
	if v < 0 {
		return uint64(-v)
	}
	return uint64(v)
}

// DividedBy is Duration.dividedBy(long): the quotient in nanoseconds,
// truncated toward zero.
func (d *Duration) DividedBy(n int64) *Duration {
	switch n {
	case 0:
		panic(NewArithmeticException("Cannot divide by zero"))
	case 1:
		return d
	}
	if t, ok := d.nanos64(); ok {
		return durationOfNanos64(t / n)
	}
	return durationOfBigNanos(new(big.Int).Quo(bigNanos(d.seconds, d.nanos), big.NewInt(n)))
}

// compare orders by seconds, then by the nanos difference.
func (d *Duration) compare(o *Duration) int32 {
	if d.seconds != o.seconds {
		if d.seconds < o.seconds {
			return -1
		}
		return 1
	}
	return d.nanos - o.nanos
}

// CompareTo is Duration.compareTo.
func (d *Duration) CompareTo(other any) int32 {
	o, ok := other.(*Duration)
	if !ok {
		panic(NewNullPointerException(NullString))
	}
	return d.compare(o)
}

// Equals is Duration.equals.
func (d *Duration) Equals(other any) bool {
	o, ok := other.(*Duration)
	return ok && *d == *o
}

// HashCode is Duration.hashCode.
func (d *Duration) HashCode() int32 { return LongHashCode(d.seconds) + 51*d.nanos }

// ToString is Duration.toString: PT, then hours, minutes and seconds
// each with its own sign; the seconds carry the fraction.
func (d *Duration) ToString() string {
	if d.IsZero() {
		return "PT0S"
	}
	eff := d.seconds
	if d.seconds < 0 && d.nanos > 0 {
		eff++
	}
	hours, minutes, secs := eff/3600, eff%3600/60, eff%60
	var buf [64]byte
	b := append(buf[:0], 'P', 'T')
	if hours != 0 {
		b = append(strconv.AppendInt(b, hours, 10), 'H')
	}
	if minutes != 0 {
		b = append(strconv.AppendInt(b, minutes, 10), 'M')
	}
	if secs == 0 && d.nanos == 0 && len(b) > 2 {
		return string(b)
	}
	if d.seconds < 0 && d.nanos > 0 && secs == 0 {
		b = append(b, '-', '0')
	} else {
		b = strconv.AppendInt(b, secs, 10)
	}
	if d.nanos > 0 {
		// The nine digits of the fraction (of the magnitude, for a
		// negative duration), without trailing zeros.
		frac := int64(d.nanos)
		if d.seconds < 0 {
			frac = nanosPerSecond - frac
		}
		b = append(b, '.')
		b = appendPad(b, frac, 9)
		for b[len(b)-1] == '0' {
			b = b[:len(b)-1]
		}
	}
	return string(append(b, 'S'))
}
