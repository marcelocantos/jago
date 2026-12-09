// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbctest

import (
	"fmt"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
)

// JavaValue stands in, in the tests, for a JDK value type that rt/java
// does not have yet (java.time, java.util.UUID, java.util.Date): its
// class and the text Java's toString prints. The packs only ever use
// those two things of such a value, and build one through the
// constructors registered below.
type JavaValue struct {
	class *java.Class
	text  string
	// millis is getTime() for a java.util.Date.
	millis int64
}

func (v *JavaValue) Class_() *java.Class { return v.class }
func (v *JavaValue) ToString() string    { return v.text }
func (v *JavaValue) GetTime() int64      { return v.millis }
func (v *JavaValue) HashCode() int32     { return java.HashCode(v.text) }
func (v *JavaValue) Equals(o any) bool {
	other, ok := o.(*JavaValue)
	return ok && other.class == v.class && other.text == v.text
}

func value(class, text string) *JavaValue { return &JavaValue{class: java.JDKClass(class), text: text} }

// javaTime prints a time of day as LocalTime.toString does: seconds
// only when needed, the fraction in groups of three digits.
func javaTime(hour, minute, second, nanos int, alwaysSeconds bool) string {
	s := fmt.Sprintf("%02d:%02d", hour, minute)
	if second == 0 && nanos == 0 && !alwaysSeconds {
		return s
	}
	s += fmt.Sprintf(":%02d", second)
	switch {
	case nanos == 0:
	case nanos%1000000 == 0:
		s += fmt.Sprintf(".%03d", nanos/1000000)
	case nanos%1000 == 0:
		s += fmt.Sprintf(".%06d", nanos/1000)
	default:
		s += fmt.Sprintf(".%09d", nanos)
	}
	return s
}

func parse(layouts []string, text string) time.Time {
	for _, layout := range layouts {
		if t, err := time.Parse(layout, text); err == nil {
			return t
		}
	}
	panic(java.Throw(java.NewIllegalArgumentException("jdbctest: cannot parse "+text), ""))
}

// LocalDate is LocalDate.parse(text).
func LocalDate(text string) *JavaValue { return value("java.time.LocalDate", text) }

// LocalTime is LocalTime.parse(text).
func LocalTime(text string) *JavaValue {
	t := parse([]string{"15:04:05.999999999", "15:04"}, text)
	return value("java.time.LocalTime", javaTime(t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), false))
}

// LocalDateTime is LocalDateTime.parse(text).
func LocalDateTime(text string) *JavaValue {
	date, clock, _ := strings.Cut(text, "T")
	return value("java.time.LocalDateTime", date+"T"+LocalTime(clock).text)
}

// OffsetDateTime is OffsetDateTime.parse(text).
func OffsetDateTime(text string) *JavaValue {
	i := strings.LastIndexAny(text, "Z+-")
	return value("java.time.OffsetDateTime", LocalDateTime(text[:i]).text+text[i:])
}

// Instant is Instant.parse(text).
func Instant(text string) *JavaValue {
	t := parse([]string{time.RFC3339Nano}, text).UTC()
	return value("java.time.Instant", t.Format("2006-01-02")+"T"+javaTime(t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), true)+"Z")
}

// ZonedDateTime carries only its class and text.
func ZonedDateTime(text string) *JavaValue { return value("java.time.ZonedDateTime", text) }

// UUID is UUID.fromString(text).
func UUID(text string) *JavaValue { return value("java.util.UUID", strings.ToLower(text)) }

// UtilDate is new java.util.Date(millis).
func UtilDate(millis int64) *JavaValue {
	v := value("java.util.Date", time.UnixMilli(millis).In(jdbc.DefaultZone).Format("Mon Jan 02 15:04:05 MST 2006"))
	v.millis = millis
	return v
}

// Colour is the recorder's enum TypeScenarios.Colour.
type Colour struct{ java.Enum }

// ColourClass is Colour.class.
var ColourClass = java.NewEnumClass("jago.recorder.TypeScenarios$Colour", "Colour", func() []any {
	return []any{ColourRed, ColourGreen}
})

func (c *Colour) Class_() *java.Class { return ColourClass }

// The enum's constants.
var (
	ColourRed   = newColour("RED", 0)
	ColourGreen = newColour("GREEN", 1)
)

func newColour(name string, ordinal int32) *Colour {
	c := &Colour{}
	c.SetSelf(c)
	c.InitEnum(name, ordinal)
	return c
}

func init() {
	jdbc.RegisterValueType("java.time.LocalDate", func(s string) any { return LocalDate(s) })
	jdbc.RegisterValueType("java.time.LocalTime", func(s string) any { return LocalTime(s) })
	jdbc.RegisterValueType("java.time.LocalDateTime", func(s string) any { return LocalDateTime(s) })
	jdbc.RegisterValueType("java.time.OffsetDateTime", func(s string) any { return OffsetDateTime(s) })
	jdbc.RegisterValueType("java.time.Instant", func(s string) any { return Instant(s) })
	jdbc.RegisterValueType("java.util.UUID", func(s string) any { return UUID(s) })
}
