// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/web"
)

// View contains a static fragment graph with deferred message and URL slots.
// Message values are already escaped for the witnessed HTML text context.
// A value slot reads a model property and applies the escape table the
// witness measured for that output context.
type View struct {
	Status   int
	Parts    []Part
	Messages map[string]map[string]string
	Escapes  map[string]map[string]string
	// Samples are models the witness rendered through the app's own
	// Thymeleaf engine, with messages and links in canonical form. A view
	// compiled over a loaded graph reproduces every one before it serves.
	Samples  []Sample
	escapers map[string]*strings.Replacer
}

// Part is text, a message, a link, a form value (Value names it), or, in a
// view over a loaded graph: eval writes Expr; each writes Body once for
// every element of Expr, bound to Value, with Sep before every element
// after the first; if writes Body when Expr holds, or with Value "unless"
// when it does not; a link with a Body builds its address from it.
type Part struct {
	Kind, Value, Escape string
	Expr                *Expr
	Body                []Part
	Sep                 string
}

// Expr is an expression over the model, as the witness modelled the SpEL
// that Thymeleaf evaluates: var, prop (null when its base is null, which
// the witness admits only through ?.), str, int, concat (SpEL's string
// concatenation, null reading "null"), text (an entity's toString: its
// name, Value for a null name, null for a null entity), date
// (#temporals.format of an ISO date with the pattern in Value), add and
// sub (int arithmetic, which wraps), eq, ne, gt, lt, ge and le (two ints),
// seq (Thymeleaf's #numbers.sequence) and sorted (a getter that returns a
// set sorted by the text property Value).
type Expr struct {
	Op, Value string
	Args      []*Expr
}

type Sample struct {
	Model  map[string]any
	Output string
}

const localeKey = "org.springframework.web.servlet.i18n.SessionLocaleResolver"

// compile builds one replacer per measured table. Every key is one character.
func (v *View) compile() {
	v.escapers = map[string]*strings.Replacer{}
	for name, table := range v.Escapes {
		var pairs []string
		for from, to := range table {
			pairs = append(pairs, from, to)
		}
		v.escapers[name] = strings.NewReplacer(pairs...)
	}
}

// bundle is ResourceBundleMessageSource's choice for a locale when every
// bundle is a plain language: the root locale reads the base bundle, a
// language with its own bundle reads it, and anything else falls back as
// the witness measured ("*").
func (v *View) bundle(l jlocale) map[string]string {
	if l == (jlocale{}) {
		return v.Messages[""]
	}
	if bundle := v.Messages[l.language]; bundle != nil && l.language != "" && l.language != "*" {
		return bundle
	}
	return v.Messages["*"]
}

func (v *View) render(w http.ResponseWriter, c *web.Ctx, model object) {
	body, tag := v.content(c, model)
	w.Header().Set("Content-Type", "text/html;charset=UTF-8")
	w.Header().Set("Content-Language", tag)
	if _, err := io.WriteString(w, body); err != nil {
		log.Print(err)
	}
}

// writer holds what a render writes besides the parts: the bundle, the
// session suffix of links, and whether messages and links are written in
// the witness's canonical form instead.
type writer struct {
	bundle    map[string]string
	suffix    string
	canonical bool
}

func (v *View) content(c *web.Ctx, model object) (string, string) {
	tag, bundle, suffix := v.locale(c)
	var b strings.Builder
	v.write(&b, v.Parts, model, &writer{bundle: bundle, suffix: suffix})
	return b.String(), tag
}

// locale is the resolved locale's tag and message bundle, and the session
// path parameter that encodeURL adds to a link.
func (v *View) locale(c *web.Ctx) (string, map[string]string, string) {
	request, _ := c.Servlet()
	// The resolver's default locale is Locale.ENGLISH (witnessed).
	tag, bundle, suffix := "en", v.Messages["en"], ""
	if session := request.GetSession(false); session != nil {
		if value, ok := session.GetAttribute(localeKey + ".LOCALE").(string); ok {
			// changeLocale stored only values validLocaleValue accepts.
			l := parseLocale(value)
			tag, bundle = l.tag(), v.bundle(l)
		}
		if !request.IsRequestedSessionIdValid() {
			suffix = ";jsessionid=" + session.GetId()
		}
	}
	return tag, bundle, suffix
}

func (v *View) write(b *strings.Builder, parts []Part, model object, r *writer) {
	bundle, suffix := r.bundle, r.suffix
	for _, part := range parts {
		switch part.Kind {
		case "text":
			b.WriteString(part.Value)
		case "link":
			switch {
			case r.canonical:
				b.WriteString("\x00link\x00" + v.address(part, model, r) + "\x00")
			case len(part.Body) > 0:
				b.WriteString(sessionURL(v.address(part, model, r), suffix))
			default:
				b.WriteString(sessionURL(part.Value, suffix))
			}
		case "message":
			if r.canonical {
				b.WriteString("\x00message\x00" + part.Value + "\x00")
				continue
			}
			b.WriteString(bundle[part.Value])
		case "eval":
			if value := eval(part.Expr, model); value != nil {
				v.writeValue(b, value, part.Escape)
			}
		case "if":
			if eval(part.Expr, model).(bool) != (part.Value == "unless") {
				v.write(b, part.Body, model, r)
			}
		case "each":
			for i, element := range elements(eval(part.Expr, model)) {
				if i > 0 {
					b.WriteString(part.Sep)
				}
				scope := maps.Clone(model)
				scope[part.Value] = element
				v.write(b, part.Body, scope, r)
			}
		case "value":
			name, property, _ := strings.Cut(part.Value, ".")
			switch value := model[name].(object)[property].(type) {
			case nil:
			case string:
				b.WriteString(v.escapers[part.Escape].Replace(value))
			default:
				panic("unresolved view value " + part.Value)
			}
		default:
			panic("unresolved template expression")
		}
	}
}

// address is a link's address: its Value, or its Body written out.
func (v *View) address(part Part, model object, r *writer) string {
	if len(part.Body) == 0 {
		return part.Value
	}
	var b strings.Builder
	v.write(&b, part.Body, model, r)
	return b.String()
}

func (v *View) writeValue(b *strings.Builder, value any, escape string) {
	switch value := value.(type) {
	case string:
		b.WriteString(v.escapers[escape].Replace(value))
	case int32:
		b.WriteString(strconv.Itoa(int(value)))
	case int:
		b.WriteString(strconv.Itoa(value))
	case int64:
		b.WriteString(strconv.FormatInt(value, 10))
	default:
		panic(fmt.Sprintf("jpa: unwritable view value %T", value))
	}
}

func eval(e *Expr, model object) any {
	switch e.Op {
	case "var":
		return model[e.Value]
	case "prop":
		base := eval(e.Args[0], model)
		if base == nil {
			return nil
		}
		return base.(object)[e.Value]
	case "str":
		return e.Value
	case "int":
		n, err := strconv.ParseInt(e.Value, 10, 32)
		if err != nil {
			panic("jpa: invalid view integer " + e.Value)
		}
		return int32(n)
	case "concat":
		return javaString(eval(e.Args[0], model)) + javaString(eval(e.Args[1], model))
	case "text":
		if eval(e.Args[0], model) == nil {
			return nil
		}
		if name := eval(e.Args[1], model); name != nil {
			return name
		}
		return e.Value
	case "add":
		return intValue(eval(e.Args[0], model)) + intValue(eval(e.Args[1], model))
	case "sub":
		return intValue(eval(e.Args[0], model)) - intValue(eval(e.Args[1], model))
	case "eq", "ne", "gt", "lt", "ge", "le":
		a, b := intValue(eval(e.Args[0], model)), intValue(eval(e.Args[1], model))
		switch e.Op {
		case "eq":
			return a == b
		case "ne":
			return a != b
		case "gt":
			return a > b
		case "lt":
			return a < b
		case "ge":
			return a >= b
		}
		return a <= b
	case "seq":
		// NumberUtils.sequence: from to to inclusive, by one, counting
		// down when from is greater. Java's int loop never ends for a to
		// of Integer.MAX_VALUE; this one does.
		from, to := int64(intValue(eval(e.Args[0], model))), int64(intValue(eval(e.Args[1], model)))
		step := int64(1)
		if from > to {
			step = -1
		}
		list := []any{}
		for i := from; i*step <= to*step; i += step {
			list = append(list, int32(i))
		}
		return list
	case "sorted":
		// stream().sorted(Comparator.comparing(getter)): String.compareTo,
		// stable; a null key fails the comparison, which a single element
		// never reaches. Only the key is readable, so the set's own order
		// among equal keys does not show.
		list := slices.Clone(eval(e.Args[0], model).([]object))
		if len(list) > 1 {
			for _, element := range list {
				if element[e.Value] == nil {
					panic(nullPointer{"sort key " + e.Value})
				}
			}
			slices.SortStableFunc(list, func(a, b object) int {
				return int(java.StringCompareTo(a[e.Value].(string), b[e.Value].(string)))
			})
		}
		return list
	case "date":
		value := eval(e.Args[0], model)
		if value == nil {
			return nil
		}
		// An ISO date of a four-digit year (decodeNode refuses others):
		// the pattern's fields are its zero-padded parts.
		iso := value.(string)
		return strings.NewReplacer("yyyy", iso[0:4], "MM", iso[5:7], "dd", iso[8:10]).Replace(e.Value)
	}
	panic("jpa: unresolved view expression " + e.Op)
}

// nullPointer is a NullPointerException that fails a render.
type nullPointer struct{ what string }

// intValue is an Integer the view reads: a loaded int column or literal,
// or the size of a set.
func intValue(value any) int32 {
	switch value := value.(type) {
	case int32:
		return value
	case int:
		return int32(value)
	}
	panic(fmt.Sprintf("jpa: non-integer view value %T", value))
}

// elements is what th:each iterates: a loaded list or a sequence.
func elements(value any) []any {
	switch value := value.(type) {
	case []object:
		list := make([]any, len(value))
		for i, element := range value {
			list[i] = element
		}
		return list
	case []any:
		return value
	}
	panic(fmt.Sprintf("jpa: non-list view value %T", value))
}

// sessionURL is Tomcat's Response.toEncoded: the session path parameter
// goes after the path, before any anchor and query.
func sessionURL(url, suffix string) string {
	path, query, anchor := url, "", ""
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path, query = path[:i], path[i:]
	}
	if i := strings.IndexByte(path, '#'); i >= 0 {
		path, anchor = path[:i], path[i:]
	}
	if path == "" {
		return url
	}
	return path + suffix + anchor + query
}

// javaString is String.valueOf for the values a view reads.
func javaString(value any) string {
	if value == nil {
		return "null"
	}
	switch value := value.(type) {
	case string:
		return value
	case int32:
		return strconv.Itoa(int(value))
	case int:
		return strconv.Itoa(value)
	case int64:
		return strconv.FormatInt(value, 10)
	}
	panic(fmt.Sprintf("jpa: unconcatenable view value %T", value))
}

// verify renders every sample in canonical form and requires the output
// the witness recorded from the app's own engine.
func (v *View) verify(model string, root *GraphNode) error {
	if len(v.Samples) == 0 {
		return fmt.Errorf("jpa: view over %s has no samples", model)
	}
	for i, sample := range v.Samples {
		var b strings.Builder
		v.write(&b, v.Parts, object{model: sampleObject(sample.Model, root)}, &writer{canonical: true})
		if got := b.String(); got != sample.Output {
			at := 0
			for at < len(got) && at < len(sample.Output) && got[at] == sample.Output[at] {
				at++
			}
			return fmt.Errorf("jpa: view over %s differs from witnessed sample %d at byte %d: %q, want %q",
				model, i, at, got[at:min(len(got), at+60)], sample.Output[at:min(len(sample.Output), at+60)])
		}
	}
	return nil
}

// sampleObject builds the values graphRead.load would hold for a sample.
func sampleObject(m map[string]any, n *GraphNode) object {
	value := object{"id": int32(m["id"].(float64))}
	for _, a := range n.Attrs {
		raw := m[a.Property]
		switch {
		case raw == nil:
			value[a.Property] = nil
		case a.Join != nil:
			value[a.Property] = sampleObject(raw.(map[string]any), a.Join)
		case a.Type == "java.lang.Integer":
			value[a.Property] = int32(raw.(float64))
		default:
			value[a.Property] = raw.(string)
		}
	}
	if n.Plural != nil {
		list := []object{}
		for _, e := range m[n.Plural.Property].([]any) {
			list = append(list, sampleObject(e.(map[string]any), &n.Plural.Element))
		}
		value[n.Plural.Property] = list
	}
	return value
}
