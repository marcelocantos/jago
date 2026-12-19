// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package form binds a Spring MVC form post to a model object and
// validates it, as Spring's data binder and validators do: a function
// of the object as loaded, the request and the locale.
//
// It implements what Spring PetClinic's forms use and refuses the rest
// with an error that names it; see README.md.
package form

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/view"
	"github.com/marcelocantos/jago/rt/web"
)

// Class is one model class as a form can bind it.
type Class struct {
	// Name is the Java class.
	Name       string
	Properties []*Property
	// Constraints is Bean Validation's view of the class, from
	// web.BuildValidators; nil when it has none.
	Constraints *web.Validator
}

// Property is one property of a Class.
type Property struct {
	Name string
	// JavaType is the property's class, and Descriptor its
	// TypeDescriptor.toString(); both appear in error messages.
	JavaType, Descriptor string
	// Get returns the value; Java null is nil, or for a String also the
	// JDK's NullString. Set stores what the Converter parsed, or nil for
	// null; a property without Set is read-only.
	Get func(bean any) any
	Set func(bean, value any)
	// Convert is nil for a type this package does not convert: a request
	// that would bind it is refused.
	Convert *Converter
}

// Converter is the conversion between a property and form text.
type Converter struct {
	// parse converts one value; value nil is Java null.
	parse func(text, locale string) (value any, ok bool)
	// print is the text a form field shows for a non-null value.
	print func(value any, locale string) string
	// text marks String: several values are joined, not cut to the first.
	text bool
}

// Text converts to String: the text as sent, untrimmed.
func Text() *Converter {
	return &Converter{
		parse: func(s, _ string) (any, bool) { return s, true },
		print: func(v any, _ string) string { s, _ := v.(string); return s },
		text:  true,
	}
}

// Date converts to java.time.LocalDate under
// @DateTimeFormat(pattern = ...). Only "yyyy-MM-dd" is recorded.
func Date(jdk *json.JDK, pattern string) (*Converter, error) {
	if pattern != "yyyy-MM-dd" {
		return nil, notImplemented("@DateTimeFormat(pattern = %q) on a form field", pattern)
	}
	parse := web.Temporal(jdk, json.KindLocalDate, &web.DateFormat{Pattern: pattern}).Convert
	format, err := json.CompilePattern("uuuu-MM-dd")
	if err != nil {
		return nil, err
	}
	return &Converter{
		parse: func(s, _ string) (any, bool) {
			v, null, fail := parse(s)
			switch {
			case fail != nil:
				return nil, false
			case null:
				return nil, true
			}
			return v, true
		},
		print: func(v any, _ string) string {
			s, derr := format.FormatDate(jdk.LocalDate.Parts(v))
			if derr != nil {
				panic(derr)
			}
			return s
		},
	}, nil
}

// Formatted converts with the application's Formatter bean. Text that is
// empty or all white space is null without asking it, as Spring's
// FormattingConversionService does.
func Formatted(parse func(text, locale string) (any, error), print func(value any, locale string) string) *Converter {
	return &Converter{
		parse: func(s, locale string) (any, bool) {
			if !hasText(s) {
				return nil, true
			}
			v, err := parse(s, locale)
			return v, err == nil
		},
		print: print,
	}
}

// hasText is StringUtils.hasText: a character that is not
// Character.isWhitespace.
func hasText(s string) bool {
	return strings.TrimFunc(s, isWhitespace) != ""
}

// isWhitespace is Character.isWhitespace: the space, line and paragraph
// separators other than the no-break spaces, and the control characters
// Java counts.
func isWhitespace(r rune) bool {
	switch {
	case r >= 0x09 && r <= 0x0D, r >= 0x1C && r <= 0x1F:
		return true
	case r == 0xA0 || r == 0x2007 || r == 0x202F:
		return false
	}
	return unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp)
}

// Config is what binding needs from the application.
type Config struct {
	JDK *json.JDK
	// Classpath holds the application's message bundles under Basename
	// ("messages/messages").
	Classpath fs.FS
	Basename  string
	// Validator holds the Hibernate Validator jar's message bundles, and
	// ValidatorVersion is that jar's version.
	Validator        fs.FS
	ValidatorVersion string
	// DefaultLocale is the JVM's default locale ("en_AU").
	DefaultLocale string
}

// Env binds forms for one application.
type Env struct {
	jdk           *json.JDK
	app, provider *view.Messages
}

// New reads the bundles.
func New(cfg Config) (*Env, error) {
	// NotBlank is String.isBlank from 9.x and trim() before it, and only
	// the 9.1 line is recorded.
	if !strings.HasPrefix(cfg.ValidatorVersion, "9.1.") {
		return nil, notImplemented("form validation with Hibernate Validator %q (only the 9.1 line is recorded)", cfg.ValidatorVersion)
	}
	if m, _ := fs.Glob(cfg.Classpath, "ValidationMessages*.properties"); len(m) > 0 {
		return nil, notImplemented("the application's own %s", m[0])
	}
	app, err := view.LoadMessages(cfg.Classpath, cfg.Basename, cfg.DefaultLocale)
	if err != nil {
		return nil, err
	}
	provider, err := view.LoadMessages(cfg.Validator, "org/hibernate/validator/ValidationMessages", cfg.DefaultLocale)
	if err != nil {
		return nil, err
	}
	if _, ok := provider.Lookup("jakarta.validation.constraints.NotBlank.message", ""); !ok {
		return nil, errors.New("form: Hibernate Validator's ValidationMessages.properties is missing")
	}
	return &Env{jdk: cfg.JDK, app: app, provider: provider}, nil
}

// Binder is what the handler and its @InitBinder say about one model
// attribute.
type Binder struct {
	// Name is the object name ("owner").
	Name  string
	Class *Class
	// Allowed is setAllowedFields; empty allows every field.
	Allowed []string
	// Valid is @Valid on the handler's parameter.
	Valid bool
	// Validator is setValidator: the translated Validator.validate, which
	// then replaces Bean Validation.
	Validator func(target any, errors *Result)
}

// Header is one request header as received: its name spelled as the
// client sent it, since Spring binds headers by that spelling, and its
// value's bytes, which the binder reads as ISO-8859-1 as Tomcat does.
type Header struct{ Name, Value string }

// latin1 is a header's value as the servlet container decodes it.
func latin1(s string) string {
	r := make([]rune, len(s))
	for i := range len(s) {
		r[i] = rune(s[i])
	}
	return string(r)
}

// Input is what a request offers the binder.
type Input struct {
	// Params are the decoded parameters, the query's values of a name
	// before the body's.
	Params url.Values
	// URIVars are the path variables.
	URIVars map[string]string
	// Headers are all of the request's headers, in order.
	Headers []Header
	// ContentType is the request's, to refuse multipart.
	ContentType string
}

// pv is Spring's PropertyValue: values is nil for a null.
type pv struct {
	name   string
	values []string
	// list marks a repeated header: an ArrayList rather than a String[].
	list bool
}

type pvs []pv

func (p pvs) has(name string) bool {
	return slices.ContainsFunc(p, func(v pv) bool { return v.name == name })
}

// unbound are the request headers Spring never binds.
var unbound = []string{"accept", "authorization", "connection", "cookie", "from", "host", "origin", "priority", "range", "referer", "upgrade"}

// values is ServletRequestDataBinder's MutablePropertyValues: the
// parameters by name, then path variables, then headers, each only
// where an earlier source has not the name.
func values(in Input) pvs {
	names := make([]string, 0, len(in.Params))
	for n, v := range in.Params {
		if len(v) > 0 {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	var out pvs
	for _, n := range names {
		out = append(out, pv{name: n, values: in.Params[n]})
	}
	vars := make([]string, 0, len(in.URIVars))
	for n := range in.URIVars {
		vars = append(vars, n)
	}
	slices.Sort(vars)
	for _, n := range vars {
		if !out.has(n) {
			out = append(out, pv{name: n, values: []string{in.URIVars[n]}})
		}
	}
	for i, h := range in.Headers {
		same := func(o Header) bool { return strings.EqualFold(o.Name, h.Name) }
		if slices.ContainsFunc(in.Headers[:i], same) || slices.Contains(unbound, strings.ToLower(h.Name)) {
			continue
		}
		name := strings.ReplaceAll(h.Name, "-", "")
		if r, n := utf8.DecodeRuneInString(name); n > 0 {
			name = string(unicode.ToLower(r)) + name[n:]
		}
		if out.has(name) {
			continue
		}
		v := pv{name: name}
		for _, o := range in.Headers[i:] {
			if same(o) {
				v.values = append(v.values, latin1(o.Value))
			}
		}
		v.list = len(v.values) > 1
		out = append(out, v)
	}
	return out
}

// special applies one of WebDataBinder's three spellings: a name that
// match recognises stands for field when field is allowed, writable and
// not otherwise present; the special name itself is dropped. Spring asks
// the allowed fields here about the field as sent, not its canonical
// form, and so does this.
//
// What is left of a name may be a property path ("address[][]" leaves
// "address[]"), which Spring would bind where it is allowed: refused.
func (b *Binder) special(in pvs, match func(string) (string, bool), value func(pv) pv) (pvs, error) {
	out := slices.Clone(in)
	for _, v := range in {
		field, ok := match(v.name)
		if !ok {
			continue
		}
		if isPath(field) && b.allows(field) {
			return nil, notImplemented("binding the nested property %q of %s (sent as %q)", field, b.Class.Name, v.name)
		}
		if p := b.Class.property(field); b.allows(field) && p != nil && p.Set != nil && !out.has(field) {
			n := value(v)
			n.name = field
			out = append(out, n)
		}
		out = slices.DeleteFunc(out, func(o pv) bool { return o.name == v.name })
	}
	return out, nil
}

func (b *Binder) allows(name string) bool {
	return len(b.Allowed) == 0 || slices.Contains(b.Allowed, name)
}

func (c *Class) property(name string) *Property {
	for _, p := range c.Properties {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// screen refuses a name, in any of its marked spellings, that Spring may
// bind and this package does not: a property path the allowed-fields
// list permits, and a property named with its first letter's case
// changed, which Spring's introspection also finds. What the list does
// not permit passes, to be suppressed.
func (b *Binder) screen(name string) error {
	core := name
	for {
		bare := strings.TrimSuffix(strings.TrimLeft(core, "!_"), "[]")
		if bare == core {
			break
		}
		core = bare
	}
	if isPath(core) {
		if path := canonicalName(core); b.allows(path) {
			return notImplemented("binding the nested property %q of %s (sent as %q)", path, b.Class.Name, name)
		}
		return nil
	}
	if core == "" || b.Class.property(core) != nil || !b.allows(core) {
		return nil
	}
	first, n := utf8.DecodeRuneInString(core)
	for _, r := range []rune{unicode.ToLower(first), unicode.ToUpper(first)} {
		if p := b.Class.property(string(r) + core[n:]); p != nil && p.Set != nil {
			return notImplemented("binding %q, which Spring takes for the property %q of %s", core, p.Name, b.Class.Name)
		}
	}
	return nil
}

// isPath reports a name Spring reads as more than one property's name.
func isPath(name string) bool { return strings.ContainsAny(name, ".[]") }

// get is a property's value with either spelling of null as nil.
func (e *Env) get(get func(any) any, bean any) any {
	v := get(bean)
	if s, ok := v.(string); ok && s == e.jdk.NullString {
		return nil
	}
	return v
}

// Bind binds the request onto target, the model attribute as it was
// loaded or constructed, and validates it. An error is a refusal: what
// the request or the binder asks of Spring that is not implemented.
// target may then be partly bound.
func (e *Env) Bind(b Binder, target any, in Input, locale string) (*Result, error) {
	if strings.HasPrefix(strings.ToLower(in.ContentType), "multipart/") {
		return nil, notImplemented("binding a %s request", in.ContentType)
	}
	// As setAllowedFields does: what is compared with a canonical name
	// must be canonical too.
	allowed := make([]string, len(b.Allowed))
	for i, a := range b.Allowed {
		if strings.Contains(a, "*") {
			return nil, notImplemented("the allowed-fields pattern %q", a)
		}
		allowed[i] = canonicalName(a)
	}
	b.Allowed = allowed
	for name, value := range in.URIVars {
		if !utf8.ValidString(value) {
			return nil, notImplemented("binding path variable %q, which is not valid UTF-8", name)
		}
	}
	// The JVM answers 400 before any handler; that is the web pack's to do.
	for name, list := range in.Params {
		if !utf8.ValidString(name) || slices.ContainsFunc(list, func(s string) bool { return !utf8.ValidString(s) }) {
			return nil, notImplemented("binding parameter %q, which is not valid UTF-8", name)
		}
	}
	r := &Result{Name: b.Name, env: e, class: b.Class, target: target, locale: locale}
	asIs := func(v pv) pv { return v }
	all := values(in)
	// Before any spelling is rewritten: what Spring could bind that this
	// package would not is refused.
	for _, v := range all {
		if err := b.screen(v.name); err != nil {
			return nil, err
		}
	}
	// checkFieldDefaults, checkFieldMarkers, adaptEmptyArrayIndices.
	for _, rewrite := range []struct {
		match func(string) (string, bool)
		value func(pv) pv
	}{
		{func(n string) (string, bool) { return strings.CutPrefix(n, "!") }, asIs},
		// A field marker without its field stands for the empty value,
		// which for the types converted here is null.
		{func(n string) (string, bool) { return strings.CutPrefix(n, "_") }, func(pv) pv { return pv{} }},
		{func(n string) (string, bool) { return strings.CutSuffix(n, "[]") }, asIs},
	} {
		var err error
		if all, err = b.special(all, rewrite.match, rewrite.value); err != nil {
			return nil, err
		}
	}

	for _, v := range all {
		// checkAllowedFields compares, and records, the canonical name;
		// what is no property path it drops unrecorded.
		path, ok := propertyPath(v.name)
		if !ok {
			continue
		}
		if !b.allows(path) {
			r.suppressed = append(r.suppressed, path) // neither bound nor an error
			continue
		}
		p := b.Class.property(v.name)
		if p == nil || p.Set == nil {
			continue // ignoreUnknownFields
		}
		if p.Convert == nil {
			return nil, notImplemented("binding property %s.%s of type %s", b.Class.Name, p.Name, p.JavaType)
		}
		r.bind(p, v)
	}
	if b.Valid {
		if b.Validator != nil {
			b.Validator(target, r)
		} else if err := r.validate(b.Class.Constraints); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// bind converts and stores one property, or records why it cannot.
func (r *Result) bind(p *Property, v pv) {
	if v.values == nil {
		p.Set(r.target, nil)
		return
	}
	first := v.values[0]
	text := first
	if p.Convert.text && len(v.values) > 1 {
		text = strings.Join(v.values, ",")
	}
	value, ok := p.Convert.parse(text, r.locale)
	if ok {
		p.Set(r.target, value)
		return
	}
	// The property keeps its value; the text is what the form shows.
	var rejected any = first
	source := "java.lang.String"
	switch {
	case v.list:
		rejected, source = slices.Clone(v.values), "java.util.ArrayList"
	case len(v.values) > 1:
		rejected, source = strings.Join(v.values, ","), "java.lang.String[]"
	}
	message := fmt.Sprintf("Failed to convert property value of type '%s' to required type '%s' for property '%s'; "+
		"Failed to convert from type [java.lang.String] to type [%s] for value [%s]",
		source, p.JavaType, p.Name, p.Descriptor, concise(first))
	r.Errors = append(r.Errors, &Error{
		Field: p.Name, Rejected: rejected, Code: "typeMismatch", Codes: r.codes("typeMismatch", p.Name, p.JavaType),
		Default: &message, BindingFailure: true, args: true,
	})
}

// concise is ObjectUtils.nullSafeConciseToString of a String: cut after
// 100 UTF-16 units. Half a surrogate pair is written "?", as Java
// encodes it.
func concise(s string) string {
	u := utf16.Encode([]rune(s))
	if len(u) <= 100 {
		return s
	}
	head := string(utf16.Decode(u[:100]))
	if utf16.IsSurrogate(rune(u[99])) && u[99] < 0xDC00 {
		head = strings.TrimSuffix(head, "\uFFFD") + "?"
	}
	return head + " (truncated)..."
}

// NotImplementedError is a refusal: it names what Spring would do here
// that this package does not.
type NotImplementedError struct{ What string }

func (e *NotImplementedError) Error() string { return "form: not implemented: " + e.What }

func notImplemented(format string, args ...any) error {
	for i, a := range args {
		if s, ok := a.(string); ok && len(s) > 200 {
			args[i] = s[:200] + "... (" + strconv.Itoa(len(s)) + " bytes)"
		}
	}
	return &NotImplementedError{fmt.Sprintf(format, args...)}
}
