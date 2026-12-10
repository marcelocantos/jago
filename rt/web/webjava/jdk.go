// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package webjava

import (
	"math/big"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
)

// JDK is the json.JDK of rt/java: how rt/json makes and reads the JDK
// value types, collections and maps a translated application holds.
// rt/java has no ZonedDateTime; a type that needs one is refused by the
// witness build (json/witness), by name.
func JDK() *json.JDK {
	scalar := func(kind json.Kind, class string) *json.Type {
		return &json.Type{Kind: kind, Boxed: true, Java: class, Class: class}
	}
	bigDecimal := scalar(json.KindBigDecimal, "java.math.BigDecimal")
	bigInteger := scalar(json.KindBigInteger, "java.math.BigInteger")
	localDate := scalar(json.KindLocalDate, "java.time.LocalDate")
	localTime := scalar(json.KindLocalTime, "java.time.LocalTime")
	localDateTime := scalar(json.KindLocalDateTime, "java.time.LocalDateTime")
	instant := scalar(json.KindInstant, "java.time.Instant")
	offsetDateTime := scalar(json.KindOffsetDateTime, "java.time.OffsetDateTime")
	date := scalar(json.KindDate, "java.util.Date")
	duration := scalar(json.KindDuration, "java.time.Duration")
	uuid := scalar(json.KindUUID, "java.util.UUID")
	collection := func(class string) *json.Type {
		return &json.Type{Kind: json.KindCollection, Java: class + "<java.lang.Object>", Class: class, Elem: json.ObjectType}
	}
	mapType := func(class string) *json.Type {
		return &json.Type{Kind: json.KindMap, Java: class + "<java.lang.Object,java.lang.Object>", Class: class, Key: json.ObjectType, Elem: json.ObjectType}
	}
	optional := &json.Type{Kind: json.KindOptional, Java: "java.util.Optional<java.lang.Object>", Class: "java.util.Optional", Elem: json.ObjectType}
	collections := map[string]*json.Type{}
	maps := map[string]*json.Type{}

	bigOf := func(b *java.BigInteger) *big.Int {
		v, _ := new(big.Int).SetString(b.ToString(), 10)
		return v
	}
	date3 := func(d *java.LocalDate) json.DateParts {
		return json.DateParts{Year: int(d.GetYear()), Month: int(d.GetMonthValue()), Day: int(d.GetDayOfMonth())}
	}
	time4 := func(t *java.LocalTime) json.TimeParts {
		return json.TimeParts{Hour: int(t.GetHour()), Minute: int(t.GetMinute()), Second: int(t.GetSecond()), Nano: int(t.GetNano())}
	}
	makeDate := func(p json.DateParts) *java.LocalDate {
		return java.LocalDateOf(int32(p.Year), int32(p.Month), int32(p.Day))
	}
	makeTime := func(p json.TimeParts) *java.LocalTime {
		return java.LocalTimeOf(int32(p.Hour), int32(p.Minute), int32(p.Second), int32(p.Nano))
	}
	dateTime := func(d *java.LocalDateTime) json.DateTimeParts {
		return json.DateTimeParts{DateParts: date3(d.ToLocalDate()), TimeParts: time4(d.ToLocalTime())}
	}
	makeDateTime := func(p json.DateTimeParts) *java.LocalDateTime {
		return java.LocalDateTimeOfParts(makeDate(p.DateParts), makeTime(p.TimeParts))
	}
	return &json.JDK{
		NullString: java.NullString,
		BigInteger: json.Adapter[*big.Int]{
			Parts: func(v any) *big.Int { return bigOf(v.(*java.BigInteger)) },
			Make:  func(p *big.Int) any { return java.NewBigIntegerString(p.String()) },
		},
		BigDecimal: json.Adapter[json.Decimal]{
			Parts: func(v any) json.Decimal {
				d := v.(*java.BigDecimal)
				return json.Decimal{Unscaled: bigOf(d.UnscaledValue()), Scale: d.Scale()}
			},
			Make: func(p json.Decimal) any {
				return java.NewBigDecimalBigIntegerScale(java.NewBigIntegerString(p.Unscaled.String()), p.Scale)
			},
		},
		LocalDate: json.Adapter[json.DateParts]{
			Parts: func(v any) json.DateParts { return date3(v.(*java.LocalDate)) },
			Make:  func(p json.DateParts) any { return makeDate(p) },
		},
		LocalTime: json.Adapter[json.TimeParts]{
			Parts: func(v any) json.TimeParts { return time4(v.(*java.LocalTime)) },
			Make:  func(p json.TimeParts) any { return makeTime(p) },
		},
		LocalDateTime: json.Adapter[json.DateTimeParts]{
			Parts: func(v any) json.DateTimeParts { return dateTime(v.(*java.LocalDateTime)) },
			Make:  func(p json.DateTimeParts) any { return makeDateTime(p) },
		},
		Instant: json.Adapter[json.InstantParts]{
			Parts: func(v any) json.InstantParts {
				i := v.(*java.Instant)
				return json.InstantParts{Seconds: i.GetEpochSecond(), Nanos: int(i.GetNano())}
			},
			Make: func(p json.InstantParts) any { return java.InstantOfEpochSecondNanos(p.Seconds, int64(p.Nanos)) },
		},
		OffsetDateTime: json.Adapter[json.OffsetParts]{
			Parts: func(v any) json.OffsetParts {
				o := v.(*java.OffsetDateTime)
				return json.OffsetParts{DateTimeParts: dateTime(o.ToLocalDateTime()), Offset: int(o.GetOffset().GetTotalSeconds())}
			},
			Make: func(p json.OffsetParts) any {
				return java.OffsetDateTimeOf(makeDateTime(p.DateTimeParts), java.ZoneOffsetOfTotalSeconds(int32(p.Offset)))
			},
		},
		Date: json.Adapter[int64]{
			Parts: func(v any) int64 { return v.(*java.Date).GetTime() },
			Make:  func(p int64) any { return java.NewDateMillis(p) },
		},
		Duration: json.Adapter[json.DurationParts]{
			Parts: func(v any) json.DurationParts {
				d := v.(*java.Duration)
				return json.DurationParts{Seconds: d.GetSeconds(), Nanos: int(d.GetNano())}
			},
			Make: func(p json.DurationParts) any { return java.DurationOfSecondsNanos(p.Seconds, int64(p.Nanos)) },
		},
		UUID: json.Adapter[[16]byte]{
			Parts: func(v any) [16]byte {
				u := v.(*java.UUID)
				var out [16]byte
				msb, lsb := uint64(u.GetMostSignificantBits()), uint64(u.GetLeastSignificantBits())
				for i := 0; i < 8; i++ {
					out[i] = byte(msb >> (56 - 8*i))
					out[8+i] = byte(lsb >> (56 - 8*i))
				}
				return out
			},
			Make: func(p [16]byte) any {
				var msb, lsb uint64
				for i := 0; i < 8; i++ {
					msb = msb<<8 | uint64(p[i])
					lsb = lsb<<8 | uint64(p[8+i])
				}
				return java.NewUUID(int64(msb), int64(lsb))
			},
		},
		NewCollection: func(class string) any {
			switch class {
			case "java.util.ArrayList":
				return java.NewArrayList()
			case "java.util.LinkedList":
				return java.NewLinkedList()
			case "java.util.HashSet":
				return java.NewHashSet()
			case "java.util.LinkedHashSet":
				return java.NewLinkedHashSet()
			case "java.util.TreeSet":
				return java.NewTreeSet()
			}
			return nil
		},
		Add: func(c any, e any) { c.(java.Collection).Add(e) },
		Elements: func(c any) []any {
			var out []any
			for it := c.(java.Collection).Iterator(); it.HasNext(); {
				out = append(out, it.Next())
			}
			return out
		},
		NewMap: func(class string) any {
			switch class {
			case "java.util.LinkedHashMap":
				return java.NewLinkedHashMap()
			case "java.util.HashMap":
				return java.NewHashMap()
			case "java.util.TreeMap":
				return java.NewTreeMap()
			}
			return nil
		},
		Put: func(m any, k, v any) { m.(java.Map).Put(k, v) },
		Entries: func(m any, visit func(k, v any)) {
			for it := m.(java.Map).EntrySet().Iterator(); it.HasNext(); {
				e := it.Next().(java.MapEntry)
				visit(e.GetKey(), e.GetValue())
			}
		},
		NewOptional: func(v any, present bool) any {
			if !present || v == nil {
				return java.OptionalEmpty()
			}
			return java.OptionalOf(v)
		},
		Optional: func(o any) (any, bool) {
			op := o.(*java.Optional)
			if !op.IsPresent() {
				return nil, false
			}
			return op.Get(), true
		},
		Classify: func(v any) *json.Type {
			switch x := v.(type) {
			case *java.BigDecimal:
				return bigDecimal
			case *java.BigInteger:
				return bigInteger
			case *java.LocalDate:
				return localDate
			case *java.LocalTime:
				return localTime
			case *java.LocalDateTime:
				return localDateTime
			case *java.Instant:
				return instant
			case *java.OffsetDateTime:
				return offsetDateTime
			case *java.Date:
				return date
			case *java.Duration:
				return duration
			case *java.UUID:
				return uuid
			case *java.Optional:
				return optional
			case java.Map:
				name := java.GetClass(x).GetName()
				if maps[name] == nil {
					maps[name] = mapType(name)
				}
				return maps[name]
			case java.Collection:
				name := java.GetClass(x).GetName()
				if collections[name] == nil {
					collections[name] = collection(name)
				}
				return collections[name]
			}
			return nil
		},
		Thrown: func(r any) (string, bool, string, bool) {
			t := java.Caught(r)
			if t == nil {
				return "", false, "", false
			}
			message := t.GetMessage()
			return message, message != java.NullString, java.GetClass(t).GetName(), true
		},
	}
}
