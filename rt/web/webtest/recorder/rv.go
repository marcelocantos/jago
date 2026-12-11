// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder

import (
	"strings"

	jt "github.com/marcelocantos/jago/rt/json/jsontest"
	rec "github.com/marcelocantos/jago/rt/json/jsontest/recorder"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webtest"
)

// The controllers of recorder.rv (profiles views, bodyadvice, async,
// rvbind, rvjson), written in the shape the translator emits. The ones
// the pack refuses (the view-returning controller, the advice that
// returns a view name, the asynchronous results) have no Go body: they
// are refused at registration, before anything calls them.

const rvPkg = "recorder.rv."

func rvMethods() map[string]webtest.Method {
	out := map[string]webtest.Method{}
	add := func(class string, methods map[string]m) {
		for name, impl := range methods {
			out[rvPkg+class+"."+name] = impl
		}
	}
	add("ViewOkController", map[string]m{
		"body":       text("body"),
		"entity":     func(*c, []any) any { return web.EntityStatus(200).Body("entity") },
		"problem":    func(*c, []any) any { return web.ProblemForStatusAndDetail(409, "problem") },
		"voidStatus": func(*c, []any) any { return nil },
		"voidResponse": func(_ *c, a []any) any {
			res := a[0].(*web.ServletResponse)
			res.SetStatus(206)
			res.SetContentType("text/plain")
			res.GetWriter().Write("direct")
			return nil
		},
		"state": raise(thrown(lang+"IllegalStateException", "ok-boom")),
		"arith": raise(thrown(lang+"ArithmeticException", "ok-arith")),
	})
	add("Advice$Controller", map[string]m{
		"ok":      text("ok"),
		"state":   raise(thrown(lang+"IllegalStateException", "boom")),
		"arith":   raise(thrown(lang+"ArithmeticException", "div")),
		"illegal": raise(thrown(lang+"IllegalArgumentException", "arg")),
	})
	add("AsyncController", map[string]m{"plain": text("plain")})
	add("PathNameController", map[string]m{
		"hyphen":       func(_ *c, a []any) any { return cat("hyphen:", a[0]) },
		"underscore":   func(_ *c, a []any) any { return cat("underscore:", a[0]) },
		"camel":        func(_ *c, a []any) any { return cat("camel:", a[0]) },
		"upper":        func(_ *c, a []any) any { return cat("upper:", a[0]) },
		"unicode":      func(_ *c, a []any) any { return cat("unicode:", a[0]) },
		"regex":        func(_ *c, a []any) any { return a[0].(int32) + 1 },
		"two":          func(_ *c, a []any) any { return cat(a[0], " ", a[1]) },
		"mismatch":     func(_ *c, a []any) any { return cat("mismatch:", a[0]) },
		"mismatchName": func(_ *c, a []any) any { return cat("mismatch-name:", a[0]) },
		"star":         func(_ *c, a []any) any { return cat("star:", a[0]) },
		"dollar":       func(_ *c, a []any) any { return cat("dollar:", a[0]) },
	})
	const lastModified = "Wed, 01 Jan 2020 00:00:00 GMT"
	add("CondController", map[string]m{
		"strong": func(*c, []any) any {
			return web.EntityStatus(200).ETag("\"rev,7\"").Header("Last-Modified", lastModified).Header("X-Other", "kept").Body("edition")
		},
		"weak": func(*c, []any) any {
			return web.EntityStatus(200).ETag("W/\"rev,7\"").Header("Last-Modified", lastModified).Body("edition")
		},
		"etag": func(*c, []any) any { return web.EntityStatus(200).ETag("\"v1\"").Body("edition") },
		"lm": func(*c, []any) any {
			return web.EntityStatus(200).Header("Last-Modified", lastModified).Body("edition")
		},
		"none": func(*c, []any) any { return web.EntityStatus(200).Body("edition") },
		"bare": func(*c, []any) any {
			return web.EntityStatus(200).ETag("bare").Header("Last-Modified", lastModified).Body("edition")
		},
		"badlm": func(*c, []any) any {
			return web.EntityStatus(200).ETag("\"v1\"").Header("Last-Modified", "garbage").Body("edition")
		},
		"obsolete": func(*c, []any) any {
			return web.EntityStatus(200).ETag("\"v1\"").Header("Last-Modified", "Wednesday, 01-Jan-20 00:00:00 GMT").Body("edition")
		},
		"empty": func(*c, []any) any {
			return web.EntityStatus(200).ETag("\"v1\"").Header("Last-Modified", lastModified).Build()
		},
		"created": func(*c, []any) any {
			return web.EntityStatus(201).ETag("\"v1\"").Header("Last-Modified", lastModified).Body("edition")
		},
	})
	out["recorder.conv.ConvController.text"] = text("hello")
	for _, name := range []string{"person", "personJson", "personYaml", "personEither"} {
		out["recorder.conv.ConvController."+name] = func(*c, []any) any { return sample() }
	}
	out["recorder.conv.ConvController.bytes"] = func(*c, []any) any { return []int8{1, 2, 3} }
	out["recorder.conv.ConvController.nothing"] = func(*c, []any) any { return nil }
	out["recorder.conv.ConvController.personIn"] = func(_ *c, a []any) any { return cat("in:", a[0].(*rec.Person).Name) }
	out["recorder.conv.ConvController.personInJson"] = func(_ *c, a []any) any { return cat("json:", a[0].(*rec.Person).Name) }
	out["recorder.conv.ConvController.textIn"] = func(_ *c, a []any) any { return cat("text:", a[0]) }
	out["recorder.conv.ConvController.noBody"] = text("ok")
	out["recorder.conv.ConvController.textJson"] = text("hello")
	boom := func(*c, []any) any { panic(web.NewResponseStatusException(400, "boom", nil)) }
	out["recorder.conv.ConvController.boom"] = boom
	out["recorder.conv.ConvController.boomJson"] = boom
	out["recorder.conv.ConvController.personInEither"] = func(_ *c, a []any) any { return cat("either:", a[0].(*rec.Person).Name) }
	out["recorder.conv.ConvController.personInYaml"] = func(_ *c, a []any) any { return cat("yaml:", a[0].(*rec.Person).Name) }
	out["recorder.conv.ConvController.personEcho"] = func(_ *c, a []any) any { return a[0] }
	out["recorder.conv.ConvController.personEchoEither"] = func(_ *c, a []any) any { return a[0] }
	add("XmlRouteController", map[string]m{
		"consJson":        text("json"),
		"consXml":         text("xml"),
		"consText":        text("text"),
		"consTwo":         text("two"),
		"consPlus":        text("plus-xml"),
		"consPlusSibling": text("plus-json"),
		"prodJson":        text("{\"p\":1}"),
		"prodXml":         text("<p/>"),
		"prodText":        text("p"),
		"mixed":           text("mixed"),
		"onlyXml":         text("<x/>"),
		"bean":            func(*c, []any) any { return jt.LinkedMap("a", jt.Ptr(int32(1))) },
		"plain":           text("plain"),
	})
	add("SessionController", map[string]m{
		"create": func(_ *c, a []any) any {
			s := a[0].(*web.ServletRequest).GetSession(true)
			return cat("new=", s.IsNew(), " max=", s.GetMaxInactiveInterval())
		},
		"peek": func(_ *c, a []any) any {
			s := a[0].(*web.ServletRequest).GetSession(false)
			if s == nil {
				return "none"
			}
			attr := "null"
			if v, ok := s.GetAttribute("v").(string); ok {
				attr = v
			}
			return cat("have max=", s.GetMaxInactiveInterval(), " attr=", attr)
		},
		"set": func(_ *c, a []any) any {
			a[0].(*web.ServletRequest).GetSession(true).SetAttribute("v", a[1])
			return "set"
		},
		"invalidate": func(_ *c, a []any) any {
			s := a[0].(*web.ServletRequest).GetSession(false)
			if s == nil {
				return "none"
			}
			s.Invalidate()
			return "invalidated"
		},
		"change": func(_ *c, a []any) any {
			r := a[0].(*web.ServletRequest)
			r.GetSession(true)
			r.ChangeSessionId()
			return "changed"
		},
		"redirect": func(_ *c, a []any) any {
			a[0].(*web.ServletResponse).SendRedirect(a[1].(string))
			return nil
		},
		"cookie": func(_ *c, a []any) any {
			r := a[0].(*web.ServletRequest)
			return cat("id-length=", int32(len(r.GetSession(true).GetId())), " secure=", r.IsSecure())
		},
	})
	add("JsonController", map[string]m{
		"cycle": func(*c, []any) any {
			n := &rec.Cyc{Name: "a"}
			n.Self = n
			return n
		},
		"twoCycle": func(*c, []any) any {
			a, b := &rec.Cyc{Name: "a"}, &rec.Cyc{Name: "b"}
			a.Next, b.Next = b, a
			return a
		},
		"mapCycle": func(*c, []any) any {
			mp := jt.LinkedMap("k", jt.Ptr(int32(1)))
			mp.Put("self", mp)
			return mp
		},
		"padCycle": func(_ *c, a []any) any {
			mp := jt.LinkedMap("k", jt.Ptr(int32(1)))
			mp.Put("self", mp)
			outer := jt.LinkedMap("pad", strings.Repeat("x", int(a[0].(int32))))
			outer.Put("m", mp)
			return outer
		},
		"padSelf": func(_ *c, a []any) any {
			n := &rec.Cyc{Name: strings.Repeat("x", int(a[0].(int32)))}
			n.Self = n
			return n
		},
		"chain": func(_ *c, a []any) any {
			var head *rec.Cyc
			for i := a[0].(int32); i >= 1; i-- {
				head = &rec.Cyc{Name: cat("n", i), Next: head}
			}
			return head
		},
		"init":     func(_ *c, a []any) any { return a[0] },
		"computed": func(_ *c, a []any) any { return a[0] },
		"tag":      func(_ *c, a []any) any { return a[0] },
		"holder":   func(_ *c, a []any) any { return a[0] },
	})
	return out
}

func rvHandlers() map[string]webtest.Handler {
	return map[string]webtest.Handler{
		rvPkg + "ViewOkController.onState": func(_ *c, ex any) any { return cat("handled:", message(ex)) },
		rvPkg + "ViewOkController.onArith": func(_ *c, ex any) any {
			return web.EntityStatus(418).Body(cat("arith:", message(ex)))
		},
		rvPkg + "Advice$Annotated.onState": func(_ *c, ex any) any { return cat("annotated:", message(ex)) },
		rvPkg + "Advice$Rest.onArith":      func(_ *c, ex any) any { return cat("rest:", message(ex)) },
		rvPkg + "Advice$Rest.onIllegal": func(_ *c, ex any) any {
			return web.EntityStatus(409).Body(jt.LinkedMap("handledBy", "Rest.onIllegal", "message", message(ex)))
		},
	}
}
