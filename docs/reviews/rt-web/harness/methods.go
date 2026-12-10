package main

import (
	"math"

	jt "github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webtest"
)

func reviewMethods() map[string]webtest.Method {
	m := map[string]webtest.Method{}
	text := func(key, s string) {
		m[key] = func(*web.Ctx, []any) any { return s }
	}
	call := func(key string, f func(a []any) any) {
		m[key] = func(_ *web.Ctx, a []any) any { return f(a) }
	}
	echo := func(key string) {
		call(key, func(a []any) any {
			if len(a) == 0 {
				return nil
			}
			return a[0]
		})
	}
	raise := func(key, class, msg string, cause any) {
		m[key] = func(*web.Ctx, []any) any {
			panic(&Throwable{Class: class, Message: msg, Cause: cause})
		}
	}
	rc := "review.web.RouteController."
	for _, kv := range [][2]string{
		{"lit", "lit"}, {"litSlash", "lit-slash"}, {"caseExact", "Case"},
		{"itemSpecial", "special"}, {"wildExact", "exact"}, {"leaf", "leaf"},
		{"one", "one"}, {"many", "many"}, {"mid", "mid"}, {"qmark", "qmark"},
		{"glob", "glob"}, {"emptyLit", "empty-lit"}, {"getOnly", "get"},
		{"postOnly", "post"}, {"putPatch", "put-patch"}, {"headGet", "head-body"},
		{"headGetToo", "get-for-head"}, {"optExplicit", "opt"},
		{"paramsA", "a"}, {"paramsB", "b"}, {"paramsBExtra", "b-extra"},
		{"paramsNone", "none"}, {"paramsNot", "not-x"},
		{"hdr1", "h1"}, {"hdr2", "h2"}, {"hdrPresent", "tok"}, {"hdrNot", "open"},
		{"consJson", "json"}, {"consText", "text"}, {"consXml", "xml"},
		{"consStar", "text-star"}, {"consNot", "not-text"},
		{"prodJson", `{"k":1}`}, {"prodText", "text"}, {"neg", "neg"},
		{"prodCharset", "café"}, {"alias", "alias"}, {"both", "both"},
		{"cors", "cors"}, {"onlyJson", `{"ok":true}`}, {"onlyJsonPost", `{"posted":true}`},
	} {
		text(rc+kv[0], kv[1])
	}
	m[rc+"headOnly"] = func(*web.Ctx, []any) any { return nil }
	call(rc+"item", func(a []any) any { return "item:" + jstr(a[0]) })
	call(rc+"itemParts", func(a []any) any { return jstr(a[0]) + ":" + jstr(a[1]) })
	call(rc+"num", func(a []any) any { return "num:" + jstr(a[0]) })
	call(rc+"word", func(a []any) any { return "word:" + jstr(a[0]) })
	call(rc+"pair", func(a []any) any { return jstr(a[0]) + "-" + jstr(a[1]) })
	call(rc+"twig", func(a []any) any { return "twig:" + jstr(a[0]) })
	call(rc+"rest", func(a []any) any { return "rest:" + jstr(a[0]) })
	call(rc+"ext", func(a []any) any { return jstr(a[0]) + "|" + jstr(a[1]) })
	call(rc+"fileJson", func(a []any) any { return "json:" + jstr(a[0]) })
	call(rc+"fileVar", func(a []any) any { return "var:" + jstr(a[0]) })
	call(rc+"twoSeg", func(a []any) any { return jstr(a[0]) + "/" + jstr(a[1]) })
	call(rc+"twoDigits", func(a []any) any { return "two:" + jstr(a[0]) })
	call(rc+"dotPlus", func(a []any) any { return "dot:" + jstr(a[0]) })
	call(rc+"ambiguousA", func(a []any) any { return "a:" + jstr(a[0]) })
	call(rc+"ambiguousB", func(a []any) any { return "b:" + jstr(a[0]) })

	bc := "review.web.BindController."
	for _, name := range []string{
		"pathStr", "pathInt", "pathLong", "pathShort", "pathByte", "pathFloat", "pathDouble",
		"pathBool", "pathInteger", "pathDec", "pathBig", "pathUuid", "pathDate", "pathTime",
		"pathDt", "pathInst", "pathPat", "req", "def", "defStr", "named", "pint", "plong",
		"pshort", "pbyte", "pfloat", "pdouble", "pbool", "pBoolean", "pinteger", "pdec",
		"pbig", "puuid", "pdate", "ptime", "pdt", "ppat", "list", "ints", "optional",
		"optInt", "map", "hdr", "hdrDef", "hdrInt", "hdrList", "hdrName", "ck", "ckDef",
	} {
		echo(bc + name)
	}
	call(bc+"pathEnum", func(a []any) any { return colorName(a[0]) })
	call(bc+"pathChar", func(a []any) any { return string(rune(a[0].(uint16))) })
	call(bc+"pathStyle", func(a []any) any { return jstr(a[0]) })
	call(bc+"pathOdt", func(a []any) any { return jstr(a[0]) })
	call(bc+"pathPlain", func(a []any) any { return jstr(a[0]) })
	call(bc+"pathOpt", func(a []any) any { return nilWord(a[0]) })
	call(bc+"opt", func(a []any) any { return nilWord(a[0]) })
	call(bc+"defEmpty", func(a []any) any { return "[" + rawStr(a[0]) + "]" })
	call(bc+"penum", func(a []any) any { return colorName(a[0]) })
	call(bc+"penumOpt", func(a []any) any { return colorName(a[0]) })
	call(bc+"primOpt", func(a []any) any { return jstr(a[0]) })
	call(bc+"two", func(a []any) any { return jstr(a[0]) + ":" + jstr(a[1]) })
	call(bc+"form", func(a []any) any { return jstr(a[0]) + ":" + jstr(a[1]) })
	call(bc+"hdrOpt", func(a []any) any { return nilWord(a[0]) })
	call(bc+"ckOpt", func(a []any) any { return nilWord(a[0]) })

	body := "review.web.BodyController."
	for _, name := range []string{"form", "str", "opt", "loose", "bodyInt", "cycle"} {
		echo(body + name)
	}
	val := "review.web.ValidController."
	for _, name := range []string{"form", "checked", "raw", "pair"} {
		echo(val + name)
	}
	call("review.web.MethodController.get", func(a []any) any {
		return jstr(a[0]) + ":" + jstr(a[1]) + ":" + jstr(a[2])
	})
	call("review.web.GroupController.create", func(a []any) any {
		it, _ := a[0].(*Item)
		if it == nil || it.Name == "" || it.Name == web.NullString {
			return "null"
		}
		return it.Name
	})
	call("review.web.ModelController.model", func(a []any) any {
		it, _ := a[0].(*Item)
		if it == nil || it.Name == "" || it.Name == web.NullString {
			return "null"
		}
		return it.Name
	})

	ec := "review.web.ErrController."
	raise(ec+"runtime", lang+"ArithmeticException", "div", nil)
	raise(ec+"runtimeEmpty", lang+"ArithmeticException", web.NullString, nil)
	raise(ec+"state", lang+"IllegalStateException", "boom", nil)
	raise(ec+"npe", lang+"NullPointerException", "missing", nil)
	raise(ec+"checked", "java.io.IOException", "disk", nil)
	raise(ec+"child", "review.ex.ChildException", "kid", nil)
	raise(ec+"base", "review.ex.BaseException", "parent", nil)
	child := thrown("review.ex.ChildException", "inner")
	raise(ec+"wrapped", lang+"IllegalArgumentException", child.Error(), child)
	deepChild := thrown("review.ex.ChildException", "deep")
	deepState := &Throwable{Class: lang + "IllegalStateException", Message: deepChild.Error(), Cause: deepChild}
	raise(ec+"deep", lang+"RuntimeException", deepState.Error(), deepState)
	raise(ec+"status", "review.ex.StatusException", "nope", nil)
	raise(ec+"gone", "review.ex.GoneException", "gone", nil)
	m[ec+"rse"] = func(*web.Ctx, []any) any { panic(web.NewResponseStatusException(400, "because", nil)) }
	m[ec+"rsePlain"] = func(*web.Ctx, []any) any { panic(web.NewResponseStatusException(400, web.NullString, nil)) }
	m[ec+"rseUnauth"] = func(*web.Ctx, []any) any { panic(web.NewResponseStatusException(401, "nope", nil)) }
	m[ec+"problemThrow"] = func(*web.Ctx, []any) any {
		pd := web.ProblemForStatusAndDetail(422, "nope")
		pd.Title = "Unprocessable"
		pd.SetProperty("extra", "x")
		panic(&web.ErrorResponseException{Status: 422, Body: pd})
	}
	raise(ec+"pkg", "review.ex.PkgException", "pkg", nil)
	raise(ec+"boom", "review.ex.BoomException", "blast", nil)
	raise(ec+"typeHere", "review.ex.TypeException", "not-marked", nil)
	m[ec+"voidAccepted"] = func(*web.Ctx, []any) any { return nil }

	raise("review.web.MarkedController.ann", "review.ex.AnnException", "marked", nil)
	raise("review.web.MarkedController.type", "review.ex.TypeException", "marked", nil)
	raise("review.other.OtherController.pkg", "review.ex.PkgException", "other", nil)
	raise("review.broad.BroadController.state", lang+"IllegalStateException", "broad-state", nil)
	raise("review.broad.BroadController.runtime", lang+"IllegalArgumentException", "broad-arg", nil)
	echo("review.broad.BroadController.form")

	rp := "review.web.RespController."
	text(rp+"str", "hello")
	text(rp+"uni", "café 😀")
	m[rp+"strNull"] = func(*web.Ctx, []any) any { return web.NullString }
	text(rp+"strEmpty", "")
	m[rp+"empty"] = func(*web.Ctx, []any) any { return nil }
	m[rp+"void204"] = func(*web.Ctx, []any) any { return nil }
	text(rp+"voidReason", "ignored")
	m[rp+"number"] = func(*web.Ctx, []any) any { return int32(7) }
	m[rp+"integerNull"] = func(*web.Ctx, []any) any { return (*int32)(nil) }
	m[rp+"flag"] = func(*web.Ctx, []any) any { return true }
	m[rp+"dbl"] = func(*web.Ctx, []any) any { return 0.1 }
	m[rp+"color"] = func(*web.Ctx, []any) any { return colorGreen }
	m[rp+"none"] = func(*web.Ctx, []any) any { return &jt.Optional{} }
	m[rp+"some"] = func(*web.Ctx, []any) any { return &jt.Optional{Value: "x", Present: true} }
	m[rp+"bytes"] = func(*web.Ctx, []any) any { return []int8{0, 1, 127, -1, 32} }
	m[rp+"list"] = func(*web.Ctx, []any) any { return jt.List("a", "b") }
	m[rp+"listEmpty"] = func(*web.Ctx, []any) any { return jt.List() }
	m[rp+"map"] = func(*web.Ctx, []any) any { return jt.LinkedMap("b", "2", "a", "1") }
	m[rp+"nums"] = func(*web.Ctx, []any) any {
		return &Nums{F: 0.1, D: math.Copysign(0, -1), Dec: dec("10.00"), Big: bigInt("9223372036854775808"), Ch: 1, Raw: []int8{0, -1, 32}}
	}
	m[rp+"ordered"] = func(*web.Ctx, []any) any {
		return &Ordered{Alpha: "a", Zeta: "z", Original: "o", Secret: "s3cret", Extra: jt.LinkedMap("k", "v")}
	}
	m[rp+"problem"] = func(*web.Ctx, []any) any {
		pd := web.ProblemForStatusAndDetail(409, "busy")
		pd.Title = "Conflict"
		pd.Type = "https://example.test/conflict"
		pd.Instance = "/rv/resp/problem"
		pd.SetProperty("retry", jt.Ptr(int32(3)))
		return pd
	}
	m[rp+"ok"] = func(*web.Ctx, []any) any { return web.EntityStatus(200).Body("yes") }
	m[rp+"created"] = func(*web.Ctx, []any) any {
		return web.EntityStatus(201).Location("http://recorder.test/rv/resp/1").Header("X-Custom", "a", "b").Body("made")
	}
	m[rp+"noContent"] = func(*web.Ctx, []any) any { return web.EntityStatus(204).Header("X-Empty", "1").Build() }
	m[rp+"notFound"] = func(*web.Ctx, []any) any { return web.EntityStatus(404).Body(web.NullString) }
	m[rp+"status"] = func(*web.Ctx, []any) any { return web.EntityStatus(299).Header("X-Odd", "z").Body("odd") }
	m[rp+"auth"] = func(*web.Ctx, []any) any {
		return web.EntityStatus(401).Header("WWW-Authenticate", `Bearer realm="rv"`).Header("Cache-Control", "no-store").Build()
	}
	m[rp+"redirect"] = func(*web.Ctx, []any) any { return web.EntityStatus(302).Location("/rv/resp/string").Build() }
	m[rp+"etag"] = func(*web.Ctx, []any) any { return web.EntityStatus(200).ETag("v1").Body("body") }
	m[rp+"families"] = func(*web.Ctx, []any) any { return web.EntityStatus(503).Body("down") }
	text(rp+"charset", "café")

	m["review.web.JsonController.cycle"] = func(*web.Ctx, []any) any {
		n := &Node{Name: "a"}
		n.Self = n
		return n
	}
	return m
}

func nilWord(v any) string {
	if v == nil || v == web.NullString {
		return "null"
	}
	return v.(string)
}

func rawStr(v any) string {
	if v == nil || v == web.NullString {
		return ""
	}
	return v.(string)
}

func reviewHandlers() map[string]webtest.Handler {
	pref := func(p string) webtest.Handler {
		return func(_ *web.Ctx, ex any) any { return p + messageOf(ex) }
	}
	return map[string]webtest.Handler{
		"review.web.ErrController.onChild": pref("child:"),
		"review.web.ErrController.onBase":  pref("base:"),
		"review.web.ErrController.onBoom": func(*web.Ctx, any) any {
			panic(thrown(lang+"IllegalStateException", "from-handler"))
		},
		"review.advice.HighAdvice.onState": pref("high:"),
		"review.advice.LowAdvice.onState":  pref("low:"),
		"review.advice.PkgAdvice.onPkg":    pref("pkg:"),
		"review.advice.AnnAdvice.onAnn":    pref("ann:"),
		"review.advice.TypeAdvice.onType":  pref("type:"),
		"review.advice.BroadAdvice.onAny": func(_ *web.Ctx, ex any) any {
			return "broad:" + simpleOf(ex)
		},
	}
}
