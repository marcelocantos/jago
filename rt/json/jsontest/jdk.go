// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package jsontest holds stand-ins for the JDK value types and the
// binding (json.JDK) that connects them to rt/json. The pack's tests
// use it so that they do not depend on the state of rt/java; generated
// code uses rt/java's own binding instead. The stand-ins follow rt/java's
// conventions: collections hold elements as any, a null String is the
// one-byte string "\xff", boxed primitives are pointers.
package jsontest

import (
	"math/big"
	"reflect"
	"sort"

	"github.com/marcelocantos/jago/rt/json"
)

// NullString is java.NullString.
const NullString = "\xff"

// The JDK value types.
type (
	BigDecimal     struct{ json.Decimal }
	LocalDate      struct{ json.DateParts }
	LocalTime      struct{ json.TimeParts }
	LocalDateTime  struct{ json.DateTimeParts }
	Instant        struct{ json.InstantParts }
	OffsetDateTime struct{ json.OffsetParts }
	ZonedDateTime  struct{ json.OffsetParts }
	Date           struct{ Millis int64 }
	Duration       struct{ json.DurationParts }
	UUID           struct{ Bytes [16]byte }
	// Optional is java.util.Optional.
	Optional struct {
		Value   any
		Present bool
	}
)

// Collection is every java.util.Collection class: Class says which.
type Collection struct {
	Class string
	Elems []any
}

// Map is every java.util.Map class.
type Map struct {
	Class string
	Keys  []any
	Vals  []any
}

var collectionClasses = map[string]bool{
	"java.util.ArrayList": true, "java.util.LinkedList": true, "java.util.HashSet": true,
	"java.util.LinkedHashSet": true, "java.util.TreeSet": true, "java.util.ArrayDeque": true,
}

var mapClasses = map[string]bool{
	"java.util.LinkedHashMap": true, "java.util.HashMap": true, "java.util.TreeMap": true,
	"java.util.concurrent.ConcurrentHashMap": true,
}

func isSet(class string) bool {
	return class == "java.util.HashSet" || class == "java.util.LinkedHashSet" || class == "java.util.TreeSet"
}

// List builds an ArrayList.
func List(elems ...any) *Collection {
	return &Collection{Class: "java.util.ArrayList", Elems: elems}
}

// LinkedMap builds a LinkedHashMap from alternating keys and values.
func LinkedMap(kv ...any) *Map {
	m := &Map{Class: "java.util.LinkedHashMap"}
	for i := 0; i+1 < len(kv); i += 2 {
		m.Put(kv[i], kv[i+1])
	}
	return m
}

func equal(a, b any) bool {
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		return ok && x == y
	case *int32:
		y, ok := b.(*int32)
		return ok && *x == *y
	case *int64:
		y, ok := b.(*int64)
		return ok && *x == *y
	case *int16:
		y, ok := b.(*int16)
		return ok && *x == *y
	case *int8:
		y, ok := b.(*int8)
		return ok && *x == *y
	case *bool:
		y, ok := b.(*bool)
		return ok && *x == *y
	case *float64:
		y, ok := b.(*float64)
		return ok && *x == *y
	}
	if ra, rb := reflect.ValueOf(a), reflect.ValueOf(b); ra.IsValid() && rb.IsValid() && ra.Type() == rb.Type() && ra.Kind() == reflect.Pointer && ra.Type().Elem().Kind() == reflect.Struct {
		// A value type's equals(): the java.time values and the like, which
		// the stand-in makes as pointers to structs.
		return reflect.DeepEqual(a, b)
	}
	return a == b
}

// Add is Collection.add.
func (c *Collection) Add(e any) {
	if isSet(c.Class) {
		for _, x := range c.Elems {
			if equal(x, e) {
				return
			}
		}
	}
	c.Elems = append(c.Elems, e)
}

// Put is Map.put: a repeated key keeps its first position.
func (m *Map) Put(k, v any) {
	for i, x := range m.Keys {
		if equal(x, k) {
			m.Vals[i] = v
			return
		}
	}
	m.Keys = append(m.Keys, k)
	m.Vals = append(m.Vals, v)
}

// Get is Map.get.
func (m *Map) Get(k any) any {
	for i, x := range m.Keys {
		if equal(x, k) {
			return m.Vals[i]
		}
	}
	return nil
}

// javaHash is Object.hashCode for the key types whose hash the JDK defines.
func javaHash(k any) (int32, bool) {
	switch x := k.(type) {
	case nil:
		return 0, true
	case string:
		var h int32
		for _, r := range x {
			if r >= 0x10000 {
				r -= 0x10000
				h = 31*h + int32(0xD800+(r>>10))
				h = 31*h + int32(0xDC00+(r&0x3FF))
			} else {
				h = 31*h + int32(r)
			}
		}
		return h, true
	case *int32:
		return *x, true
	case *int16:
		return int32(*x), true
	case *int8:
		return int32(*x), true
	case *int64:
		return int32(*x ^ int64(uint64(*x)>>32)), true
	case *bool:
		if *x {
			return 1231, true
		}
		return 1237, true
	}
	return 0, false
}

// hashOrder is the iteration order of a java.util.HashMap built by
// inserting keys in order: by bucket, then by insertion.
func hashOrder(keys []any) []int {
	n := 16
	for len(keys) > n*3/4 {
		n *= 2
	}
	idx := make([]int, len(keys))
	for i := range idx {
		idx[i] = i
	}
	bucket := make([]int, len(keys))
	for i, k := range keys {
		h, ok := javaHash(k)
		if !ok {
			// Identity hash codes are not reproducible; keep insertion order.
			return idx
		}
		u := uint32(h)
		bucket[i] = int((u ^ u>>16) & uint32(n-1))
	}
	sort.SliceStable(idx, func(a, b int) bool { return bucket[idx[a]] < bucket[idx[b]] })
	return idx
}

func lessNatural(a, b any) bool {
	switch x := a.(type) {
	case string:
		return x < b.(string)
	case *int32:
		return *x < *b.(*int32)
	case *int64:
		return *x < *b.(*int64)
	case *float64:
		return *x < *b.(*float64)
	}
	return false
}

func order(class string, keys []any) []int {
	idx := make([]int, len(keys))
	for i := range idx {
		idx[i] = i
	}
	switch class {
	case "java.util.HashSet", "java.util.HashMap":
		return hashOrder(keys)
	case "java.util.TreeSet", "java.util.TreeMap":
		sort.SliceStable(idx, func(a, b int) bool { return lessNatural(keys[idx[a]], keys[idx[b]]) })
	}
	return idx
}

// Iter lists the elements in the class's iteration order.
func (c *Collection) Iter() []any {
	out := make([]any, len(c.Elems))
	for i, j := range order(c.Class, c.Elems) {
		out[i] = c.Elems[j]
	}
	return out
}

// Throwable is a stand-in for a Java throwable raised by application code.
type Throwable struct {
	Class   string
	Message string
	Cause   *Throwable
}

func (t *Throwable) Error() string { return t.Class + ": " + t.Message }

// JDK is the binding of the stand-ins.
func JDK() *json.JDK {
	typeOf := map[string]*json.Type{}
	scalar := func(kind json.Kind, class string) *json.Type {
		t := &json.Type{Kind: kind, Boxed: true, Java: class, Class: class}
		typeOf[class] = t
		return t
	}
	bigDecimal := scalar(json.KindBigDecimal, "java.math.BigDecimal")
	bigInteger := scalar(json.KindBigInteger, "java.math.BigInteger")
	localDate := scalar(json.KindLocalDate, "java.time.LocalDate")
	localTime := scalar(json.KindLocalTime, "java.time.LocalTime")
	localDateTime := scalar(json.KindLocalDateTime, "java.time.LocalDateTime")
	instant := scalar(json.KindInstant, "java.time.Instant")
	offsetDateTime := scalar(json.KindOffsetDateTime, "java.time.OffsetDateTime")
	zonedDateTime := scalar(json.KindZonedDateTime, "java.time.ZonedDateTime")
	date := scalar(json.KindDate, "java.util.Date")
	duration := scalar(json.KindDuration, "java.time.Duration")
	uuid := scalar(json.KindUUID, "java.util.UUID")
	collection := map[string]*json.Type{}
	maps := map[string]*json.Type{}
	for class := range collectionClasses {
		collection[class] = &json.Type{Kind: json.KindCollection, Java: class + "<java.lang.Object>", Class: class, Elem: json.ObjectType}
	}
	for class := range mapClasses {
		maps[class] = &json.Type{Kind: json.KindMap, Java: class + "<java.lang.Object,java.lang.Object>", Class: class, Key: json.ObjectType, Elem: json.ObjectType}
	}
	optional := &json.Type{Kind: json.KindOptional, Java: "java.util.Optional<java.lang.Object>", Class: "java.util.Optional", Elem: json.ObjectType}
	return &json.JDK{
		NullString: NullString,
		BigInteger: json.Adapter[*big.Int]{
			Parts: func(v any) *big.Int { return v.(*big.Int) },
			Make:  func(p *big.Int) any { return p },
		},
		BigDecimal: json.Adapter[json.Decimal]{
			Parts: func(v any) json.Decimal { return v.(*BigDecimal).Decimal },
			Make:  func(p json.Decimal) any { return &BigDecimal{p} },
		},
		LocalDate: json.Adapter[json.DateParts]{
			Parts: func(v any) json.DateParts { return v.(*LocalDate).DateParts },
			Make:  func(p json.DateParts) any { return &LocalDate{p} },
		},
		LocalTime: json.Adapter[json.TimeParts]{
			Parts: func(v any) json.TimeParts { return v.(*LocalTime).TimeParts },
			Make:  func(p json.TimeParts) any { return &LocalTime{p} },
		},
		LocalDateTime: json.Adapter[json.DateTimeParts]{
			Parts: func(v any) json.DateTimeParts { return v.(*LocalDateTime).DateTimeParts },
			Make:  func(p json.DateTimeParts) any { return &LocalDateTime{p} },
		},
		Instant: json.Adapter[json.InstantParts]{
			Parts: func(v any) json.InstantParts { return v.(*Instant).InstantParts },
			Make:  func(p json.InstantParts) any { return &Instant{p} },
		},
		OffsetDateTime: json.Adapter[json.OffsetParts]{
			Parts: func(v any) json.OffsetParts { return v.(*OffsetDateTime).OffsetParts },
			Make:  func(p json.OffsetParts) any { return &OffsetDateTime{p} },
		},
		ZonedDateTime: json.Adapter[json.OffsetParts]{
			Parts: func(v any) json.OffsetParts { return v.(*ZonedDateTime).OffsetParts },
			Make:  func(p json.OffsetParts) any { return &ZonedDateTime{p} },
		},
		Date: json.Adapter[int64]{
			Parts: func(v any) int64 { return v.(*Date).Millis },
			Make:  func(p int64) any { return &Date{p} },
		},
		Duration: json.Adapter[json.DurationParts]{
			Parts: func(v any) json.DurationParts { return v.(*Duration).DurationParts },
			Make:  func(p json.DurationParts) any { return &Duration{p} },
		},
		UUID: json.Adapter[[16]byte]{
			Parts: func(v any) [16]byte { return v.(*UUID).Bytes },
			Make:  func(p [16]byte) any { return &UUID{p} },
		},
		NewCollection: func(class string) any {
			if !collectionClasses[class] {
				return nil
			}
			return &Collection{Class: class}
		},
		Add:      func(c any, e any) { c.(*Collection).Add(e) },
		Elements: func(c any) []any { return c.(*Collection).Iter() },
		NewMap: func(class string) any {
			if !mapClasses[class] {
				return nil
			}
			return &Map{Class: class}
		},
		Put: func(m any, k, v any) { m.(*Map).Put(k, v) },
		Entries: func(mv any, visit func(k, v any)) {
			m := mv.(*Map)
			for _, i := range order(m.Class, m.Keys) {
				visit(m.Keys[i], m.Vals[i])
			}
		},
		NewOptional: func(v any, present bool) any {
			return &Optional{Value: v, Present: present && v != nil}
		},
		Optional: func(o any) (any, bool) {
			op := o.(*Optional)
			return op.Value, op.Present
		},
		Classify: func(v any) *json.Type {
			switch x := v.(type) {
			case *BigDecimal:
				return bigDecimal
			case *big.Int:
				return bigInteger
			case *LocalDate:
				return localDate
			case *LocalTime:
				return localTime
			case *LocalDateTime:
				return localDateTime
			case *Instant:
				return instant
			case *OffsetDateTime:
				return offsetDateTime
			case *ZonedDateTime:
				return zonedDateTime
			case *Date:
				return date
			case *Duration:
				return duration
			case *UUID:
				return uuid
			case *Collection:
				return collection[x.Class]
			case *Map:
				return maps[x.Class]
			case *Optional:
				return optional
			}
			return nil
		},
		Thrown: func(r any) (string, bool, string, bool) {
			t, ok := r.(*Throwable)
			if !ok {
				return "", false, "", false
			}
			return t.Message, t.Message != NullString, t.Class, true
		},
	}
}
