package main

import (
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/web"
)

// Throwable is an application or JDK exception, the shape the
// generator's rt/java binding has. The web pack's own exceptions are
// their Go types.
type Throwable struct {
	Class   string
	Message string
	Cause   any
}

func (t *Throwable) Error() string {
	if t.Message == "" || t.Message == web.NullString {
		return t.Class
	}
	return t.Class + ": " + t.Message
}

func thrown(class, message string) *Throwable {
	return &Throwable{Class: class, Message: message}
}

const lang = "java.lang."

var superclass = map[string]string{
	lang + "Exception":                lang + "Throwable",
	lang + "RuntimeException":         lang + "Exception",
	lang + "IllegalStateException":    lang + "RuntimeException",
	lang + "IllegalArgumentException": lang + "RuntimeException",
	lang + "NullPointerException":     lang + "RuntimeException",
	lang + "ArithmeticException":      lang + "RuntimeException",
	"java.io.IOException":             lang + "Exception",
	"review.ex.BaseException":         lang + "RuntimeException",
	"review.ex.ChildException":        "review.ex.BaseException",
	"review.ex.StatusException":       lang + "RuntimeException",
	"review.ex.GoneException":         lang + "RuntimeException",
	"review.ex.PkgException":          lang + "RuntimeException",
	"review.ex.AnnException":          lang + "RuntimeException",
	"review.ex.TypeException":         lang + "RuntimeException",
	"review.ex.BoomException":         lang + "RuntimeException",
}

func instanceOf(ex any, class string) bool {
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

func reviewJava() *web.Java {
	return &web.Java{
		Throwable: func(v any) (string, string, any, bool) {
			t, ok := v.(*Throwable)
			if !ok {
				return "", "", nil, false
			}
			return t.Class, t.Message, t.Cause, true
		},
		New: func(class, message string) any { return thrown(class, message) },
	}
}

func reviewStatus(ex any) (int, string, bool) {
	t, ok := ex.(*Throwable)
	if !ok {
		return 0, "", false
	}
	switch t.Class {
	case "review.ex.StatusException":
		return 409, "conflicted", true
	case "review.ex.GoneException":
		return 410, "", true
	}
	return 0, "", false
}

func messageOf(ex any) string {
	switch x := ex.(type) {
	case *Throwable:
		if x.Message == web.NullString {
			return "null"
		}
		return x.Message
	case web.Exception:
		m := x.GetMessage()
		if m == web.NullString {
			return "null"
		}
		return m
	default:
		return ""
	}
}

func classOf(ex any) string {
	switch x := ex.(type) {
	case *Throwable:
		return x.Class
	case web.Exception:
		return x.JavaClass()
	default:
		return ""
	}
}

func simpleOf(ex any) string {
	class := classOf(ex)
	if i := strings.LastIndexAny(class, ".$"); i >= 0 {
		return class[i+1:]
	}
	return class
}

func jstr(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		if x == web.NullString {
			return "null"
		}
		return x
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case int16:
		return strconv.Itoa(int(x))
	case int8:
		return strconv.Itoa(int(x))
	case bool:
		return strconv.FormatBool(x)
	case *Color:
		if x == nil {
			return "null"
		}
		return x.Name
	default:
		return ""
	}
}

func colorName(v any) string {
	if v == nil {
		return "null"
	}
	c, ok := v.(*Color)
	if !ok || c == nil {
		return "null"
	}
	return c.Name
}
