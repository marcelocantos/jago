// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package recorder is the recorder application's controllers, advice
// beans and exceptions (rt/web/testdata/recorder, package recorder.web)
// written by hand in the shape the translator emits: each method takes
// its bound arguments and returns its Java value. The data classes are
// rt/json/jsontest/recorder. The web pack's tests replay the recorded
// exchanges against it.
package recorder

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/json"
	jt "github.com/marcelocantos/jago/rt/json/jsontest"
	rec "github.com/marcelocantos/jago/rt/json/jsontest/recorder"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webtest"
)

const null = web.NullString

// Throwable is a Java throwable of the application or the JDK.
type Throwable struct {
	Class   string
	Message string
	Cause   any
	// Code is DomainException.code.
	Code string
}

func (t *Throwable) Error() string { return t.Class + ": " + t.Message }

func thrown(class, message string) *Throwable { return &Throwable{Class: class, Message: message} }

const (
	lang    = "java.lang."
	webPkg  = "recorder.web."
	advised = "recorder.web.advised."
)

// superclass is the hierarchy of the throwables the application raises.
var superclass = map[string]string{
	lang + "Exception":                      lang + "Throwable",
	lang + "RuntimeException":               lang + "Exception",
	lang + "IllegalStateException":          lang + "RuntimeException",
	lang + "IllegalArgumentException":       lang + "RuntimeException",
	lang + "NumberFormatException":          lang + "IllegalArgumentException",
	lang + "UnsupportedOperationException":  lang + "RuntimeException",
	lang + "NullPointerException":           lang + "RuntimeException",
	lang + "ArithmeticException":            lang + "RuntimeException",
	lang + "IndexOutOfBoundsException":      lang + "RuntimeException",
	lang + "ArrayIndexOutOfBoundsException": lang + "IndexOutOfBoundsException",
	lang + "SecurityException":              lang + "RuntimeException",
	lang + "ClassCastException":             lang + "RuntimeException",
	// What the container raises (web.Exception's own table has them too).
	"org.apache.tomcat.util.http.InvalidParameterException": lang + "IllegalStateException",
	"org.apache.tomcat.util.http.PostTooLargeException":     lang + "IllegalStateException",
	webPkg + "ItemNotFoundException":                        lang + "RuntimeException",
	webPkg + "DuplicateItemException":                       lang + "RuntimeException",
	advised + "DomainException":                             lang + "RuntimeException",
	advised + "SubDomainException":                          advised + "DomainException",
	advised + "TeapotException":                             lang + "Exception",
}

// InstanceOf is instanceof for a Throwable.
func InstanceOf(ex any, class string) bool {
	t, ok := ex.(*Throwable)
	if !ok {
		return false
	}
	for c := t.Class; c != ""; c = superclass[c] {
		if c == class {
			return true
		}
	}
	return false
}

// Java binds rt/web to these throwables.
func Java() *web.Java {
	return &web.Java{
		Throwable: func(v any) (string, string, any, bool) {
			t, ok := v.(*Throwable)
			if !ok {
				return "", "", nil, false
			}
			return t.Class, t.Message, t.Cause, true
		},
		New:       func(class, message string) any { return thrown(class, message) },
		NewThread: NewThread,
	}
}

// ResponseStatus is the @ResponseStatus of the application's exception classes.
func ResponseStatus(ex any) (int, string, bool) {
	t, ok := ex.(*Throwable)
	if !ok {
		return 0, "", false
	}
	switch t.Class {
	case webPkg + "ItemNotFoundException":
		return 404, "", true
	case webPkg + "DuplicateItemException":
		return 409, "Already exists", true
	case advised + "TeapotException":
		return 418, "", true
	}
	return 0, "", false
}

// ---- what javac does for the application code

// valueOf is String.valueOf(Object) and string concatenation's conversion.
func valueOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		if x == null {
			return "null"
		}
		return x
	case int32:
		return strconv.Itoa(int(x))
	case *int32:
		if x == nil {
			return "null"
		}
		return strconv.Itoa(int(*x))
	case int64:
		return strconv.FormatInt(x, 10)
	case *int64:
		if x == nil {
			return "null"
		}
		return strconv.FormatInt(*x, 10)
	case int16:
		return strconv.Itoa(int(x))
	case bool:
		return strconv.FormatBool(x)
	case *bool:
		if x == nil {
			return "null"
		}
		return strconv.FormatBool(*x)
	case float64:
		return json.FormatDouble(x)
	case *rec.Color:
		if x == nil {
			return "null"
		}
		return x.Name
	case *jt.Collection:
		if x == nil {
			return "null"
		}
		parts := make([]string, len(x.Elems))
		for i, e := range x.Elems {
			parts[i] = valueOf(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	panic(fmt.Sprintf("valueOf: %T", v))
}

func cat(parts ...any) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(valueOf(p))
	}
	return b.String()
}

func decimal(text string) *jt.BigDecimal {
	d, ok := json.ParseDecimal(text)
	if !ok {
		panic("bad decimal " + text)
	}
	return &jt.BigDecimal{Decimal: d}
}

func dateString(d json.DateParts) string {
	if d.Year > 9999 {
		return fmt.Sprintf("+%d-%02d-%02d", d.Year, d.Month, d.Day)
	}
	if d.Year < 0 {
		return fmt.Sprintf("-%04d-%02d-%02d", -d.Year, d.Month, d.Day)
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

func nanoString(nano int) string {
	switch {
	case nano == 0:
		return ""
	case nano%1e6 == 0:
		return fmt.Sprintf(".%03d", nano/1e6)
	case nano%1e3 == 0:
		return fmt.Sprintf(".%06d", nano/1e3)
	}
	return fmt.Sprintf(".%09d", nano)
}

func timeString(t json.TimeParts) string {
	s := fmt.Sprintf("%02d:%02d", t.Hour, t.Minute)
	if t.Second != 0 || t.Nano != 0 {
		s += fmt.Sprintf(":%02d", t.Second) + nanoString(t.Nano)
	}
	return s
}

func instantString(i json.InstantParts) string {
	dt := json.DateTimeOfEpochSecond(i.Seconds, i.Nanos, 0)
	return dateString(dt.DateParts) + "T" + fmt.Sprintf("%02d:%02d:%02d", dt.Hour, dt.Minute, dt.Second) + nanoString(dt.Nano) + "Z"
}

func uuidString(u [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}

func newPerson() *rec.Person {
	p := &rec.Person{}
	jt.InitNulls(p)
	return p
}

func sample() *rec.Person {
	return &rec.Person{
		Id: jt.Ptr(int64(7)), Name: "Ada", Age: 36, Active: jt.Ptr(true), Balance: decimal("12.50"),
		Born:      &jt.LocalDate{DateParts: json.DateParts{Year: 1815, Month: 12, Day: 10}},
		Favourite: rec.ColorGREEN, Address: &rec.Address{Street: "1 Main St", City: "London", Postcode: "N1"},
		Tags: jt.List("a", "b"),
	}
}

func str(v any) string { return jt.Str(v) }

func strings2(c *jt.Collection) []string {
	out := make([]string, len(c.Elems))
	for i, e := range c.Elems {
		out[i] = valueOf(e)
	}
	return out
}

func optional(v any, some func(any) string) string {
	if o := v.(*jt.Optional); o.Present {
		return some(o.Value)
	}
	return "none"
}

func ok(body any) *web.ResponseEntity { return web.EntityStatus(200).Body(body) }

func handled(by string, kv ...any) *jt.Map {
	return jt.LinkedMap(append([]any{"handledBy", by}, kv...)...)
}

func message(ex any) string {
	switch x := ex.(type) {
	case *Throwable:
		return x.Message
	case web.Exception:
		return x.GetMessage()
	}
	panic(fmt.Sprintf("message: %T", ex))
}

func className(ex any) string {
	switch x := ex.(type) {
	case *Throwable:
		return x.Class
	case web.Exception:
		return x.JavaClass()
	}
	panic(fmt.Sprintf("className: %T", ex))
}

func simpleName(class string) string { return class[strings.LastIndexAny(class, ".$")+1:] }

type (
	m = webtest.Method
	c = web.Ctx
)

func text(s string) m { return func(*c, []any) any { return s } }

func raise(t *Throwable) m { return func(*c, []any) any { panic(t) } }

// Methods are the handler methods, keyed as webtest.Key keys them.
func Methods() map[string]webtest.Method {
	routing := map[string]m{
		"root": text("root"), "literal": text("literal"), "trailing": text("declared-with-slash"),
		"item":      func(_ *c, a []any) any { return cat("item:", a[0]) },
		"special":   text("special"),
		"part":      func(_ *c, a []any) any { return cat("part:", a[0], ":", a[1]) },
		"regexNum":  func(_ *c, a []any) any { return cat("num:", a[0]) },
		"regexName": func(_ *c, a []any) any { return cat("name:", a[0]) },
		"version":   func(_ *c, a []any) any { return cat("v:", a[0], ":", a[1]) },
		"oneStar":   text("one-star"), "twoStar": text("two-star"), "wildExact": text("exact"), "starLeaf": text("star-leaf"),
		"varTwig":  func(_ *c, a []any) any { return cat("var-twig:", a[0]) },
		"rest":     func(_ *c, a []any) any { return cat("rest:", a[0]) },
		"ext":      func(_ *c, a []any) any { return cat(a[0], "|", a[1]) },
		"globStar": text("glob-star"), "globQuestion": text("glob-question"),
		"globVar":   func(_ *c, a []any) any { return cat("glob-var:", a[0]) },
		"methodGet": text("get"), "methodPost": text("post"), "methodPutPatch": text("put-or-patch"), "any": text("any"),
		"headOnly": func(*c, []any) any { return nil }, "headOnlyGet": text("get-for-headonly"),
		"paramsA": text("a"), "paramsB": text("b"), "paramsBExtra": text("b-extra"), "paramsNone": text("no-mode"), "paramsNotX": text("not-x"),
		"headers1": text("v1"), "headers2": text("v2"), "headersBoth": text("api-and-extra"), "headersNot": text("not-blocked"),
		"consumesJson":    func(_ *c, a []any) any { return cat("json:", int32(javaLength(a[0].(string)))) },
		"consumesText":    func(_ *c, a []any) any { return cat("text:", int32(javaLength(a[0].(string)))) },
		"consumesAnyText": func(_ *c, a []any) any { return cat("anytext:", int32(javaLength(a[0].(string)))) },
		"consumesNot":     text("not-text"),
		"producesJson":    func(*c, []any) any { return jt.LinkedMap("kind", "json") },
		"producesText":    text("text"), "producesCsv": text("a,b\n1,2\n"), "alias": text("alias"),
		"ambiguousA": text("a"), "ambiguousB": text("b"),
	}
	bind := map[string]m{
		"pathString":  func(_ *c, a []any) any { return cat("[", a[0], "]") },
		"pathInt":     func(_ *c, a []any) any { return valueOf(a[0]) },
		"pathLong":    func(_ *c, a []any) any { return valueOf(a[0]) },
		"pathInteger": func(_ *c, a []any) any { return valueOf(a[0]) },
		"pathShort":   func(_ *c, a []any) any { return valueOf(a[0]) },
		"pathBool":    func(_ *c, a []any) any { return valueOf(a[0]) },
		"pathDouble":  func(_ *c, a []any) any { return valueOf(a[0]) },
		"pathDecimal": func(_ *c, a []any) any {
			d := a[0].(*jt.BigDecimal)
			return d.String() + "/" + strconv.Itoa(int(d.Scale))
		},
		"pathUuid":      func(_ *c, a []any) any { return uuidString(a[0].(*jt.UUID).Bytes) },
		"pathEnum":      func(_ *c, a []any) any { return a[0].(*rec.Color).Name },
		"pathDate":      func(_ *c, a []any) any { return dateString(a[0].(*jt.LocalDate).DateParts) },
		"pathNamed":     func(_ *c, a []any) any { return valueOf(a[0]) },
		"pathOptional":  func(_ *c, a []any) any { return valueOf(a[0]) },
		"pathMissing":   func(_ *c, a []any) any { return a[0] },
		"paramRequired": func(_ *c, a []any) any { return cat("[", a[0], "]") },
		"paramOptional": func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramDefault":  func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramDefaultString": func(_ *c, a []any) any {
			return cat("[", a[0], "]")
		},
		"paramNamed":             func(_ *c, a []any) any { return cat(a[0], "/", a[1]) },
		"paramInt":               func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramInteger":           func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramIntegerRequired":   func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramPrimitiveOptional": func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramLong":              func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramDouble":            func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramBool":              func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramBooleanBox":        func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramDecimal": func(_ *c, a []any) any {
			d := a[0].(*jt.BigDecimal)
			return d.String() + "/" + strconv.Itoa(int(d.Scale))
		},
		"paramUuid":         func(_ *c, a []any) any { return uuidString(a[0].(*jt.UUID).Bytes) },
		"paramEnum":         func(_ *c, a []any) any { return a[0].(*rec.Color).Name },
		"paramEnumOptional": func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramDate":         func(_ *c, a []any) any { return dateString(a[0].(*jt.LocalDate).DateParts) },
		"paramDateTime": func(_ *c, a []any) any {
			dt := a[0].(*jt.LocalDateTime)
			return dateString(dt.DateParts) + "T" + timeString(dt.TimeParts)
		},
		"paramDatePattern": func(_ *c, a []any) any { return dateString(a[0].(*jt.LocalDate).DateParts) },
		"paramDatePlain":   func(_ *c, a []any) any { return dateString(a[0].(*jt.LocalDate).DateParts) },
		"paramInstant":     func(_ *c, a []any) any { return instantString(a[0].(*jt.Instant).InstantParts) },
		"paramList": func(_ *c, a []any) any {
			tag := a[0].(*jt.Collection)
			return cat(int32(len(tag.Elems)), ":", strings.Join(strings2(tag), "|"))
		},
		"paramListOptional": func(_ *c, a []any) any { return valueOf(a[0]) },
		"paramIntList": func(_ *c, a []any) any {
			id := a[0].(*jt.Collection)
			sum := int32(0)
			for _, e := range id.Elems {
				sum += *e.(*int32)
			}
			return cat(int32(len(id.Elems)), ":", sum)
		},
		"paramArray": func(_ *c, a []any) any {
			tag := a[0].([]string)
			return cat(int32(len(tag)), ":", strings.Join(tag, "|"))
		},
		"paramIntArray": func(_ *c, a []any) any {
			id := a[0].([]int32)
			sum := int32(0)
			for _, e := range id {
				sum += e
			}
			return cat(int32(len(id)), ":", sum)
		},
		"paramOptionalType": func(_ *c, a []any) any {
			return optional(a[0], func(v any) string { return cat("some:", v) })
		},
		"paramMap": func(_ *c, a []any) any {
			all := a[0].(*jt.Map)
			var b strings.Builder
			for i, k := range all.Keys {
				b.WriteString(cat(k, "=", all.Vals[i], ";"))
			}
			return b.String()
		},
		"paramMulti":     func(_ *c, a []any) any { return cat(a[0], "/", a[1], "/", a[2], "/", a[3]) },
		"paramForm":      func(_ *c, a []any) any { return cat(a[0], "x", a[1]) },
		"headerRequired": func(_ *c, a []any) any { return cat("[", a[0], "]") },
		"headerOptional": func(_ *c, a []any) any { return valueOf(a[0]) },
		"headerDefault":  func(_ *c, a []any) any { return valueOf(a[0]) },
		"headerInt":      func(_ *c, a []any) any { return valueOf(a[0]) },
		"headerList": func(_ *c, a []any) any {
			tags := a[0].(*jt.Collection)
			return cat(int32(len(tags.Elems)), ":", strings.Join(strings2(tags), "|"))
		},
		"headerImplicit": func(_ *c, a []any) any { return a[0] },
		"cookie":         func(_ *c, a []any) any { return cat(a[0], "/", a[1]) },
		"cookieRequired": func(_ *c, a []any) any { return a[0] },
		"bodyPerson":     func(_ *c, a []any) any { return a[0] },
		"bodyPersonPut": func(_ *c, a []any) any {
			p := a[1].(*rec.Person)
			p.Id = jt.Ptr(a[0].(int64))
			return p
		},
		"bodyList": func(_ *c, a []any) any { return a[0] },
		"bodyMap":  func(_ *c, a []any) any { return a[0] },
		"bodyString": func(_ *c, a []any) any {
			s := a[0].(string)
			return cat(int32(javaLength(s)), ":", s)
		},
		"bodyOptional": func(_ *c, a []any) any {
			if a[0] == nil {
				return "none"
			}
			return valueOf(a[0].(*rec.Person).Name)
		},
		"bodyOptionalType": func(_ *c, a []any) any {
			return optional(a[0], func(v any) string { return cat("some:", v.(*rec.Person).Name) })
		},
		"bodyInt":     func(_ *c, a []any) any { return valueOf(a[0]) },
		"bodyStrings": func(_ *c, a []any) any { return valueOf(a[0]) },
	}
	resp := map[string]m{
		"string": text("hello"), "stringUnicode": text("héllo 世界 😀"), "stringNull": text(null), "stringEmpty": text(""),
		"voidReturn": func(*c, []any) any { return nil }, "voidStatus": func(*c, []any) any { return nil },
		"created": func(_ *c, a []any) any {
			p := a[0].(*rec.Person)
			p.Id = jt.Ptr(int64(100))
			return p
		},
		"statusReason":   text("ignored"),
		"statusAccepted": func(*c, []any) any { return jt.LinkedMap("queued", jt.Ptr(true)) },
		"person":         func(*c, []any) any { return sample() },
		"personNull":     func(*c, []any) any { return nil },
		"list":           func(*c, []any) any { return jt.List(sample(), newPerson()) },
		"listEmpty":      func(*c, []any) any { return jt.List() },
		"map": func(*c, []any) any {
			return jt.LinkedMap("s", "text", "i", jt.Ptr(int32(1)), "l", jt.Ptr(int64(5000000000)), "d", jt.Ptr(1.5),
				"b", jt.Ptr(false), "n", nil, "dec", decimal("1.10"), "list", jt.List(jt.Ptr(int32(1)), "two", nil),
				"nested", jt.LinkedMap("k", "v"), "person", sample(), "color", rec.ColorBLUE)
		},
		"intValue":        func(*c, []any) any { return int32(42) },
		"integerNull":     func(*c, []any) any { return nil },
		"bool":            func(*c, []any) any { return true },
		"doubleValue":     func(*c, []any) any { return 0.1 },
		"decimal":         func(*c, []any) any { return decimal("1E+3") },
		"enumValue":       func(*c, []any) any { return rec.ColorRED },
		"optionalEmpty":   func(*c, []any) any { return &jt.Optional{} },
		"optionalPresent": func(*c, []any) any { return &jt.Optional{Value: sample(), Present: true} },
		"bytes":           func(*c, []any) any { return []int8{0, 1, 2, -1, 'A'} },
		"producesText":    text("plain"), "producesJsonString": text(`{"raw":true}`), "producesCharset": text("café"),
		"producesTwo": func(*c, []any) any { return sample() },
		"entityOk":    func(*c, []any) any { return ok(sample()) },
		"entityCreated": func(_ *c, a []any) any {
			p := a[0].(*rec.Person)
			p.Id = jt.Ptr(int64(8))
			return web.EntityStatus(201).Location("/resp/person/8").Body(p)
		},
		"entityCreatedBuilder": func(_ *c, a []any) any {
			return web.EntityStatus(201).Location(a[0].(string) + "/resp/person/9").Build()
		},
		"entityNoContent": func(*c, []any) any { return web.EntityStatus(204).Build() },
		"entityNotFound":  func(*c, []any) any { return web.EntityStatus(404).Build() },
		"entityStatus": func(_ *c, a []any) any {
			code := a[0].(int32)
			return web.EntityStatus(int(code)).Body(jt.LinkedMap("code", jt.Ptr(code)))
		},
		"entityStatusEmpty": func(_ *c, a []any) any { return web.EntityStatus(int(a[0].(int32))).Build() },
		"entityHeaders": func(*c, []any) any {
			return web.EntityStatus(200).Header("X-Custom", "one", "two").Header("X-Other", "z").
				CacheControl("max-age=60, public").ETag("abc").Body(sample())
		},
		"entityNoCache":     func(*c, []any) any { return web.EntityStatus(200).CacheControl("no-store").Body("fresh") },
		"entityContentType": func(*c, []any) any { return web.EntityStatus(200).ContentType("text/html").Body("<p>hi</p>") },
		"entityString":      func(*c, []any) any { return ok("text body") },
		"entityBadRequest":  func(*c, []any) any { return web.EntityStatus(400).Body("bad") },
		"entityAccepted":    func(*c, []any) any { return web.EntityStatus(202).Build() },
		"entityOfEmpty":     func(*c, []any) any { return web.EntityStatus(404).Build() },
		"entityOfPresent":   func(*c, []any) any { return ok(sample()) },
		"entityConstructor": func(*c, []any) any { return web.EntityOf(sample(), nil, 206) },
		"entityConstructorHeaders": func(*c, []any) any {
			h := web.NewHttpHeaders()
			h.Add("X-Made", "by-constructor")
			h.Set("Location", "https://example.com/next")
			return web.EntityOf("moved", h, 302)
		},
		"entityNull": func(*c, []any) any { return (*web.ResponseEntity)(nil) },
		"entityWildcard": func(_ *c, a []any) any {
			if a[0].(bool) {
				return web.EntityStatus(422).Body(jt.LinkedMap("error", "failed"))
			}
			return ok(sample())
		},
		"entityUnknownStatus": func(*c, []any) any { return web.EntityStatus(299).Body("odd") },
	}
	errs := map[string]m{
		"runtime":          raise(thrown(lang+"RuntimeException", "boom")),
		"runtimeNoMessage": raise(thrown(lang+"RuntimeException", null)),
		"checked":          raise(thrown(lang+"Exception", "checked")),
		"npe":              raise(thrown(lang+"NullPointerException", `Cannot invoke "String.length()" because "s" is null`)),
		"arith": func(_ *c, a []any) any {
			d := a[0].(int32)
			if d == 0 {
				panic(thrown(lang+"ArithmeticException", "/ by zero"))
			}
			return valueOf(10 / d)
		},
		"illegalState": raise(thrown(lang+"IllegalStateException", "bad state")),
		"unsupported":  raise(thrown(lang+"UnsupportedOperationException", "not yet")),
		"notFound":     raise(thrown(webPkg+"ItemNotFoundException", "item 5 not found")),
		"duplicate":    raise(thrown(webPkg+"DuplicateItemException", "item 5 exists")),
		"wrappedNotFound": raise(&Throwable{Class: lang + "RuntimeException", Message: "wrapper",
			Cause: thrown(webPkg+"ItemNotFoundException", "inner")}),
		"rse": func(ctx *c, a []any) any {
			panic(web.NewResponseStatusException(ctx.App().StatusValueOf(int(a[0].(int32))), str(a[1]), nil))
		},
		"rsePlain": func(*c, []any) any { panic(web.NewResponseStatusException(403, null, nil)) },
		"rseCause": func(*c, []any) any {
			panic(web.NewResponseStatusException(502, "upstream failed", thrown(lang+"IllegalStateException", "io")))
		},
		"errorResponse": func(*c, []any) any {
			pd := web.ProblemForStatusAndDetail(402, "pay first")
			pd.Title = "Payment needed"
			pd.SetProperty("balance", jt.Ptr(int32(3)))
			panic(&web.ErrorResponseException{Status: 402, Body: pd})
		},
		"problemReturn": func(*c, []any) any {
			pd := web.ProblemForStatusAndDetail(409, "version clash")
			pd.SetProperty("expected", jt.Ptr(int32(4)))
			return pd
		},
		"problemEntity": func(*c, []any) any { return web.EntityStatus(410).Body(web.ProblemForStatus(410)) },
	}
	adv := map[string]m{
		"domain":        raise(&Throwable{Class: advised + "DomainException", Message: "domain failure", Code: "D1"}),
		"subDomain":     raise(&Throwable{Class: advised + "SubDomainException", Message: "sub failure", Code: "sub"}),
		"illegalArg":    raise(thrown(lang+"IllegalArgumentException", "bad argument")),
		"illegalState":  raise(thrown(lang+"IllegalStateException", "bad state")),
		"runtime":       raise(thrown(lang+"RuntimeException", "plain runtime")),
		"checked":       raise(thrown(lang+"Exception", "plain checked")),
		"wrappedDomain": raise(&Throwable{Class: lang + "RuntimeException", Message: "wrapper", Cause: &Throwable{Class: advised + "DomainException", Message: "inner domain", Code: "D2"}}),
		"wrappedState":  raise(&Throwable{Class: lang + "UnsupportedOperationException", Message: "outer", Cause: thrown(lang+"IllegalStateException", "inner state")}),
		"annotated":     raise(thrown(webPkg+"ItemNotFoundException", "annotated but advised")),
		"teapot":        raise(thrown(advised+"TeapotException", "tea")),
		"rse":           func(*c, []any) any { panic(web.NewResponseStatusException(406, "rse in advised", nil)) },
		"numberFormat":  raise(thrown(lang+"NumberFormatException", `For input string: "x1"`)),
		"handlerThrows": raise(thrown(lang+"ArrayIndexOutOfBoundsException", "trigger")),
		"item":          func(_ *c, a []any) any { return cat(a[0], "x", a[1]) },
		"person":        func(_ *c, a []any) any { return a[0] },
		"order":         func(_ *c, a []any) any { return a[0] },
		"voidStatus":    raise(thrown(lang+"SecurityException", "denied")),
		"stringHandler": raise(thrown(lang+"ClassCastException", "cast")),
	}
	val := map[string]m{
		"order": func(_ *c, a []any) any { return a[0] }, "orderValidated": func(_ *c, a []any) any { return a[0] },
		"orderUnchecked": func(_ *c, a []any) any { return a[0] }, "misc": text("valid"), "line": func(_ *c, a []any) any { return a[0] },
	}
	out := map[string]webtest.Method{}
	for key, impl := range pilotMethods() {
		out[key] = impl
	}
	for key, impl := range rvMethods() {
		out[key] = impl
	}
	for key, impl := range problemNegMethods() {
		out[key] = impl
	}
	for class, methods := range map[string]map[string]m{
		webPkg + "RoutingController": routing, webPkg + "BindController": bind, webPkg + "ResponseController": resp,
		webPkg + "ErrorsController": errs, advised + "AdvisedController": adv, webPkg + "ValidationController": val,
	} {
		for name, impl := range methods {
			out[class+"."+name] = impl
		}
	}
	return out
}

// javaLength is String.length(): UTF-16 code units.
func javaLength(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}

// Handlers are the @ExceptionHandler methods.
func Handlers() map[string]webtest.Handler {
	type h = webtest.Handler
	state := func(by string) h {
		return func(_ *c, ex any) any {
			return web.EntityStatus(409).Body(handled(by, "message", message(ex)))
		}
	}
	out := pilotHandlers()
	for key, impl := range rvHandlers() {
		out[key] = impl
	}
	for key, impl := range advisedHandlers(state) {
		out[key] = impl
	}
	for key, impl := range problemNegHandlers() {
		out[key] = impl
	}
	return out
}

func advisedHandlers(state func(by string) webtest.Handler) map[string]webtest.Handler {
	return map[string]webtest.Handler{
		webPkg + "ErrorsController.onIllegalState":   state("ErrorsController"),
		advised + "AdvisedController.onIllegalState": state("AdvisedController"),
		advised + "AdvisedController.onSecurity":     func(*c, any) any { return nil },
		advised + "AdvisedController.onCast":         func(_ *c, ex any) any { return cat("cast:", message(ex)) },
		webPkg + "CatchAllAdvice.onAny": func(ctx *c, ex any) any {
			return web.EntityStatus(500).Body(handled("CatchAllAdvice.onAny", "type", className(ex), "message", ctx.App().MessageOf(ex)))
		},
		webPkg + "CatchAllAdvice.onNoResource": func(_ *c, ex any) any {
			return web.EntityStatus(404).Body(handled("CatchAllAdvice.onNoResource", "message", message(ex)))
		},
		advised + "FirstAdvice.onDomain": func(_ *c, ex any) any {
			return web.EntityStatus(422).Body(handled("FirstAdvice.onDomain", "code", ex.(*Throwable).Code, "message", message(ex)))
		},
		advised + "FirstAdvice.onSubDomain": func(_ *c, ex any) any {
			return handled("FirstAdvice.onSubDomain", "message", message(ex))
		},
		advised + "FirstAdvice.onInvalid": func(_ *c, ex any) any {
			e := ex.(*web.MethodArgumentNotValidException)
			errors := jt.List()
			for _, fe := range e.GetBindingResult().GetFieldErrors() {
				errors.Add(jt.LinkedMap("field", fe.Field, "message", fe.DefaultMessage, "rejected", fe.RejectedValue, "code", fe.Code))
			}
			return web.EntityStatus(400).Body(handled("FirstAdvice.onInvalid", "object", e.GetBindingResult().ObjectName,
				"count", jt.Ptr(e.GetErrorCount()), "errors", errors))
		},
		advised + "FirstAdvice.onUnreadable": func(_ *c, ex any) any {
			e := ex.(*web.HttpMessageNotReadableException)
			specific := message(e.GetMostSpecificCause())
			return web.EntityStatus(400).Body(handled("FirstAdvice.onUnreadable", "message", e.GetMessage(), "specific", specific))
		},
		advised + "FirstAdvice.onMissingParam": func(_ *c, ex any) any {
			e := ex.(*web.MissingServletRequestParameterException)
			return web.EntityStatus(400).Body(handled("FirstAdvice.onMissingParam", "name", e.ParameterName, "type", e.ParameterType, "message", e.GetMessage()))
		},
		advised + "FirstAdvice.onMismatch": func(_ *c, ex any) any {
			e := ex.(*web.MethodArgumentTypeMismatchException)
			value := e.Value
			if arr, ok := value.([]string); ok {
				// A String[] is written by Jackson as a JSON array.
				elems := make([]any, len(arr))
				for i, s := range arr {
					elems[i] = s
				}
				value = jt.List(elems...)
			}
			return web.EntityStatus(400).Body(handled("FirstAdvice.onMismatch", "name", e.Name, "value", value,
				"required", simpleName(e.RequiredType), "message", e.GetMessage()))
		},
		advised + "FirstAdvice.onNumberFormat": func(_ *c, ex any) any {
			pd := web.ProblemForStatusAndDetail(400, message(ex))
			pd.Title = "Not a number"
			return pd
		},
		advised + "FirstAdvice.onIndex": func(*c, any) any {
			panic(thrown(lang+"IllegalStateException", "handler failed"))
		},
		advised + "SecondAdvice.onIllegalArgument": func(_ *c, ex any) any {
			return web.EntityStatus(400).Body(handled("SecondAdvice.onIllegalArgument", "message", message(ex)))
		},
		advised + "SecondAdvice.onRuntime": func(_ *c, ex any) any {
			return web.EntityStatus(500).Body(handled("SecondAdvice.onRuntime", "type", simpleName(className(ex)), "message", message(ex)))
		},
		advised + "SecondAdvice.onSubDomainLate": func(*c, any) any { return web.EntityStatus(226).Body("never reached") },
	}
}
