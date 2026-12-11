// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder

import (
	"time"

	"github.com/marcelocantos/jago/rt/json"
	jt "github.com/marcelocantos/jago/rt/json/jsontest"
	rec "github.com/marcelocantos/jago/rt/json/jsontest/recorder"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webtest"
)

// ProblemNegController and ProblemNegAdvice (profile problemneg), in the
// shape the translator emits. The values are the ones the Java methods
// return; rt/web writes them.

func problemNegMethods() map[string]webtest.Method {
	const class = rvPkg + "ProblemNegController."
	out := map[string]webtest.Method{}
	add := func(name string, impl m) { out[class+name] = impl }
	add("dto", func(*c, []any) any { return problemNegPerson() })
	add("dtoJson", func(*c, []any) any { return problemNegPerson() })
	add("problemReturn", func(*c, []any) any { return problemNegDetail() })
	add("problemJson", func(*c, []any) any { return problemNegDetail() })
	add("entityReturn", func(*c, []any) any { return problemNegEntity() })
	add("entityJson", func(*c, []any) any { return problemNegEntity() })
	add("ere", func(*c, []any) any { panic(problemNegErrorResponse()) })
	add("ereJson", func(*c, []any) any { panic(problemNegErrorResponse()) })
	add("advice", raise(thrown(lang+"IllegalArgumentException", "bad argument")))
	add("adviceJson", raise(thrown(lang+"IllegalArgumentException", "bad argument")))
	add("adviceProduced", raise(thrown(lang+"IllegalStateException", "bad state")))
	add("missing", func(_ *c, a []any) any { return a[0] })
	add("missingJson", func(_ *c, a []any) any { return a[0] })
	add("boom", raise(thrown(lang+"RuntimeException", "boom")))
	add("boomJson", raise(thrown(lang+"RuntimeException", "boom")))
	add("times", func(*c, []any) any { return problemNegTimes() })
	add("props", func(*c, []any) any { return problemNegProps() })
	add("propsJson", func(*c, []any) any { return problemNegProps() })
	return out
}

func problemNegHandlers() map[string]webtest.Handler {
	const class = rvPkg + "ProblemNegAdvice."
	return map[string]webtest.Handler{
		class + "onArgument": func(_ *c, ex any) any {
			pd := web.ProblemForStatusAndDetail(400, message(ex))
			pd.Title = "argument"
			return web.EntityStatus(400).Body(pd)
		},
		class + "onState": func(_ *c, ex any) any {
			pd := web.ProblemForStatusAndDetail(409, message(ex))
			pd.Title = "state"
			return web.EntityStatus(409).Body(pd)
		},
	}
}

func problemNegPerson() *rec.Person {
	p := newPerson()
	p.Id = jt.Ptr(int64(7))
	p.Name = "Ada"
	p.Age = 36
	return p
}

func problemNegDetail() *web.ProblemDetail {
	pd := web.ProblemForStatusAndDetail(409, "version clash")
	pd.Title = "clash"
	return pd
}

func problemNegEntity() *web.ResponseEntity {
	return web.EntityStatus(410).Body(web.ProblemForStatus(410))
}

func problemNegErrorResponse() *web.ErrorResponseException {
	pd := web.ProblemForStatusAndDetail(402, "pay first")
	pd.Title = "Payment needed"
	return &web.ErrorResponseException{Status: 402, Body: pd}
}

func problemNegProps() *web.ProblemDetail {
	pd := web.ProblemForStatusAndDetail(400, "when")
	pd.Title = "when"
	times := problemNegTimes()
	for i, key := range times.Keys {
		pd.SetProperty(key.(string), times.Vals[i])
	}
	return pd
}

func at(text string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		panic(err)
	}
	return t
}

func inst(text string) *jt.Instant {
	t := at(text)
	return &jt.Instant{InstantParts: json.InstantParts{Seconds: t.Unix(), Nanos: t.Nanosecond()}}
}

func ldt(year, month, day, hour, min, sec, nano int) *jt.LocalDateTime {
	return &jt.LocalDateTime{DateTimeParts: json.DateTimeParts{
		DateParts: json.DateParts{Year: year, Month: month, Day: day},
		TimeParts: json.TimeParts{Hour: hour, Minute: min, Second: sec, Nano: nano},
	}}
}

func lt(hour, min, sec, nano int) *jt.LocalTime {
	return &jt.LocalTime{TimeParts: json.TimeParts{Hour: hour, Minute: min, Second: sec, Nano: nano}}
}

func odt(text string, off int) *jt.OffsetDateTime {
	t := at(text)
	local := t.In(time.FixedZone("", off))
	return &jt.OffsetDateTime{OffsetParts: json.OffsetParts{
		DateTimeParts: json.DateTimeParts{
			DateParts: json.DateParts{Year: local.Year(), Month: int(local.Month()), Day: local.Day()},
			TimeParts: json.TimeParts{Hour: local.Hour(), Minute: local.Minute(), Second: local.Second(), Nano: local.Nanosecond()},
		},
		Offset: off,
	}}
}

func zdt(hour, min, sec, nano, off int, zone string) *jt.ZonedDateTime {
	return &jt.ZonedDateTime{OffsetParts: json.OffsetParts{
		DateTimeParts: json.DateTimeParts{
			DateParts: json.DateParts{Year: 2020, Month: 1, Day: 2},
			TimeParts: json.TimeParts{Hour: hour, Minute: min, Second: sec, Nano: nano},
		},
		Offset: off,
		Zone:   zone,
	}}
}

func problemNegTimes() *jt.Map {
	return jt.LinkedMap(
		"instant0", inst("2020-01-02T03:04:05Z"),
		"instant3", inst("2020-01-02T03:04:05.123Z"),
		"instant6", inst("2020-01-02T03:04:05.123456Z"),
		"instant9", inst("2020-01-02T03:04:05.123456789Z"),
		"offset0", odt("2020-01-02T03:04:05Z", 0),
		"offset3", odt("2020-01-02T03:04:05.123+01:00", 3600),
		"offset6", odt("2020-01-02T03:04:05.123456+01:00", 3600),
		"offset9", odt("2020-01-02T03:04:05.123456789+01:00", 3600),
		"zoned0", zdt(3, 4, 5, 0, 3600, "Europe/Paris"),
		"zoned3", zdt(3, 4, 5, 123000000, 3600, "Europe/Paris"),
		"zoned6", zdt(3, 4, 5, 123456000, 3600, "Europe/Paris"),
		"zoned9", zdt(3, 4, 5, 123456789, 3600, "Europe/Paris"),
		"ldt0", ldt(2020, 1, 2, 3, 4, 5, 0),
		"ldt3", ldt(2020, 1, 2, 3, 4, 5, 123000000),
		"ldt6", ldt(2020, 1, 2, 3, 4, 5, 123456000),
		"ldt9", ldt(2020, 1, 2, 3, 4, 5, 123456789),
		"lt0", lt(3, 4, 0, 0),
		"ltSec", lt(3, 4, 5, 0),
		"lt3", lt(3, 4, 5, 123000000),
		"lt6", lt(3, 4, 5, 123456000),
		"lt9", lt(3, 4, 5, 123456789),
		"date", &jt.Date{Millis: at("2020-01-02T03:04:05.123Z").UnixMilli()},
	)
}
