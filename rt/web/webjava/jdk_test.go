// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package webjava_test

import (
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// TestJDKBinding writes and reads rt/java's own values through rt/json.
// The JSON pack is held to its fixtures with stand-in value types
// (rt/json/jsontest); this checks that the binding to the real ones
// carries each kind of value across, not Jackson's behaviour again.
func TestJDKBinding(t *testing.T) {
	mapper, err := json.NewMapper(json.BootDefaults(webjava.JDK()))
	if err != nil {
		t.Fatal(err)
	}
	inner := java.NewLinkedHashMap()
	inner.Put("k", "v")
	list := java.NewArrayList()
	list.Add(java.BoxInt(1))
	list.Add("two")
	list.Add(nil)
	m := java.NewLinkedHashMap()
	m.Put("s", "text")
	m.Put("i", java.BoxInt(7))
	m.Put("n", nil)
	m.Put("dec", java.NewBigDecimalString("12.50"))
	m.Put("big", java.NewBigIntegerString("123456789012345678901234567890"))
	m.Put("date", java.LocalDateOf(2024, 2, 29))
	m.Put("time", java.LocalTimeOf(10, 15, 30, 0))
	m.Put("dateTime", java.LocalDateTimeOf(2024, 2, 29, 10, 15, 30, 500000000))
	m.Put("instant", java.InstantOfEpochSecondNanos(1709201730, 123000000))
	m.Put("offset", java.OffsetDateTimeOf(java.LocalDateTimeOf(2024, 2, 29, 10, 15, 30, 0), java.ZoneOffsetOfTotalSeconds(7200)))
	m.Put("legacy", java.NewDateMillis(1709201730123))
	m.Put("duration", java.DurationOfSecondsNanos(90, 0))
	m.Put("uuid", java.NewUUID(0x0123456789abcdef, -0x123456789abcdf0))
	m.Put("list", list)
	m.Put("nested", inner)
	m.Put("some", java.OptionalOf("x"))
	m.Put("none", java.OptionalEmpty())
	out, err := mapper.Write(json.ObjectType, m)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"s":"text","i":7,"n":null,"dec":12.50,"big":123456789012345678901234567890,"date":"2024-02-29","time":"10:15:30",` +
		`"dateTime":"2024-02-29T10:15:30.5","instant":"2024-02-29T10:15:30.123Z","offset":"2024-02-29T10:15:30+02:00",` +
		`"legacy":"2024-02-29T10:15:30.123+00:00","duration":"PT1M30S","uuid":"01234567-89ab-cdef-fedc-ba9876543210",` +
		`"list":[1,"two",null],"nested":{"k":"v"},"some":"x","none":null}`
	if string(out) != want {
		t.Errorf("written\n got %s\nwant %s", out, want)
	}
	// Untyped reading builds rt/java's maps and lists.
	v, err := mapper.Read(json.ObjectType, []byte(`{"a":[1,2.5,"x",null,{"b":true}],"c":null}`))
	if err != nil {
		t.Fatal(err)
	}
	back, ok := v.(java.Map)
	if !ok {
		t.Fatalf("read a %T, want a java.Map", v)
	}
	if _, ok := back.Get("a").(java.List); !ok {
		t.Errorf("an array was read as %T, want a java.List", back.Get("a"))
	}
	again, err := mapper.Write(json.ObjectType, v)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != `{"a":[1,2.5,"x",null,{"b":true}],"c":null}` {
		t.Errorf("round trip: %s", again)
	}
}
