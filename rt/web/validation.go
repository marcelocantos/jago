// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"math"
	"math/big"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/json"
)

// Bean validation of a @Valid request body: the standard
// jakarta.validation constraints as Hibernate Validator checks them,
// with its default (English) messages, reported the way Spring's
// validator adapter turns violations into field errors.

// Validator checks instances of one class.
type Validator struct {
	Class string
	Props []*ValidProp
	// Now is the clock for @Past and @Future; time.Now when nil.
	Now func() time.Time
	jdk *json.JDK
}

// ValidProp is one constrained or cascaded property.
type ValidProp struct {
	Name string
	// JavaType is the property's raw class ("int", "java.lang.String"),
	// which the error codes carry.
	JavaType string
	Get      func(bean any) any
	// Constraints apply to the property's value.
	Constraints []*Constraint
	// Cascade validates the value itself (@Valid on a bean) or, for a
	// collection, array or map, each of its elements.
	Cascade *Validator
	// Element constraints apply to each element of a container
	// (List<@NotBlank String>); ElementType is the elements' class.
	Element     []*Constraint
	ElementType string
}

// Constraint is one constraint annotation.
type Constraint struct {
	// Annotation is the annotation class: jakarta.validation.constraints.NotNull.
	Annotation string
	// Message is the message template: a literal, or a {key}.
	Message string
	// Attrs are the annotation's attributes (without message, groups
	// and payload): numbers as float64 or int64, strings, booleans.
	Attrs map[string]any
	// Custom is set for a constraint of the application's own: the
	// wrapped isValid of its ConstraintValidator.
	Custom CustomValidator

	pattern *regexp.Regexp
	// exact says pattern matches what the JVM's does; see javaregexp.go.
	exact bool
}

// FieldError is org.springframework.validation.FieldError.
type FieldError struct {
	ObjectName     string
	Field          string
	RejectedValue  any
	Code           string
	Codes          []string
	DefaultMessage string
	// Arguments are the constraint's attribute values in name order.
	Arguments []any
}

// BindingResult is org.springframework.validation.BindingResult.
type BindingResult struct {
	ObjectName string
	Errors     []*FieldError
}

// GetFieldErrors is BindingResult.getFieldErrors.
func (r *BindingResult) GetFieldErrors() []*FieldError { return r.Errors }

// GetBindingResult is MethodArgumentNotValidException.getBindingResult.
func (e *MethodArgumentNotValidException) GetBindingResult() *BindingResult { return e.Result }

// GetErrorCount is getErrorCount.
func (e *MethodArgumentNotValidException) GetErrorCount() int32 { return int32(len(e.Result.Errors)) }

func newNotValid(c *Ctx, b *BodyArg, result *BindingResult) *MethodArgumentNotValidException {
	e := &MethodArgumentNotValidException{Result: result}
	e.class = springWeb + "bind.MethodArgumentNotValidException"
	e.status = http.StatusBadRequest
	e.detail = "Invalid request content."
	method := ""
	if c.route != nil {
		method = c.route.Method
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Validation failed for argument [%d] in %s", b.Index, method)
	if n := len(result.Errors); n > 1 {
		fmt.Fprintf(&sb, " with %d errors", n)
	}
	sb.WriteString(": ")
	for _, fe := range result.Errors {
		// ObjectUtils.nullSafeToString of the value: "null" for null.
		var value any = "null"
		if !nullRejected(fe.RejectedValue) {
			value = fe.RejectedValue
		}
		fmt.Fprintf(&sb, "[Field error in object '%s' on field '%s': rejected value [%v]; default message [%s]] ", fe.ObjectName, fe.Field, value, fe.DefaultMessage)
	}
	e.message = sb.String()
	return e
}

// argument is a constraint attribute as SpringValidatorAdapter passes
// it on: a String becomes a resolvable message, the rest stay values.
func argument(jdk *json.JDK, a any, jackson3 bool) any {
	switch x := a.(type) {
	case string:
		m := jdk.NewMap("java.util.LinkedHashMap")
		codes := jdk.NewCollection("java.util.ArrayList")
		jdk.Add(codes, x)
		if jackson3 {
			jdk.Put(m, "arguments", nil)
			jdk.Put(m, "codes", codes)
			jdk.Put(m, "defaultMessage", x)
		} else {
			jdk.Put(m, "defaultMessage", x)
			jdk.Put(m, "codes", codes)
			jdk.Put(m, "arguments", nil)
		}
		return m
	case float64:
		if x == float64(int64(x)) {
			n := int64(x)
			return &n
		}
		return &x
	case int64:
		return &x
	case bool:
		return &x
	case []any:
		l := jdk.NewCollection("java.util.ArrayList")
		for _, e := range x {
			if s, ok := e.(string); ok {
				// An enum constant (Pattern.Flag) is written by name.
				jdk.Add(l, s)
				continue
			}
			jdk.Add(l, argument(jdk, e, jackson3))
		}
		return l
	}
	return a
}

// rejected is a rejected value as the error body can carry it: a Java
// array (a Go slice) is written as a list.
func rejected(jdk *json.JDK, v any) any {
	if nullRejected(v) {
		return nil
	}
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || rv.Kind() != reflect.Slice {
		return v
	}
	if _, bytes := v.([]int8); bytes {
		return v
	}
	l := jdk.NewCollection("java.util.ArrayList")
	for i := 0; i < rv.Len(); i++ {
		jdk.Add(l, rv.Index(i).Interface())
	}
	return l
}

// errorAttributes is the "errors" member of Boot's error body.
func (r *BindingResult) errorAttributes(jdk *json.JDK, jackson3 bool) any {
	list := jdk.NewCollection("java.util.ArrayList")
	strs := func(items []string) any {
		l := jdk.NewCollection("java.util.ArrayList")
		for _, s := range items {
			jdk.Add(l, s)
		}
		return l
	}
	for _, fe := range r.Errors {
		m := jdk.NewMap("java.util.LinkedHashMap")
		jdk.Put(m, "objectName", fe.ObjectName)
		jdk.Put(m, "field", fe.Field)
		jdk.Put(m, "rejectedValue", rejected(jdk, fe.RejectedValue))
		jdk.Put(m, "codes", strs(fe.Codes))
		args := jdk.NewCollection("java.util.ArrayList")
		res := jdk.NewMap("java.util.LinkedHashMap")
		codes := strs([]string{fe.ObjectName + "." + fe.Field, fe.Field})
		// Jackson 2 writes a bean's properties as it finds them, Jackson
		// 3 by name: the members of an error come in a different order.
		if jackson3 {
			jdk.Put(res, "arguments", nil)
			jdk.Put(res, "code", fe.Field)
			jdk.Put(res, "codes", codes)
			jdk.Put(res, "defaultMessage", fe.Field)
		} else {
			jdk.Put(res, "codes", codes)
			jdk.Put(res, "arguments", nil)
			jdk.Put(res, "defaultMessage", fe.Field)
			jdk.Put(res, "code", fe.Field)
		}
		jdk.Add(args, res)
		for _, a := range fe.Arguments {
			jdk.Add(args, argument(jdk, a, jackson3))
		}
		jdk.Put(m, "arguments", args)
		f := false
		if jackson3 {
			jdk.Put(m, "bindingFailure", &f)
			jdk.Put(m, "code", fe.Code)
			jdk.Put(m, "defaultMessage", fe.DefaultMessage)
		} else {
			jdk.Put(m, "defaultMessage", fe.DefaultMessage)
			jdk.Put(m, "bindingFailure", &f)
			jdk.Put(m, "code", fe.Code)
		}
		jdk.Add(list, m)
	}
	return list
}

const constraintsPkg = "jakarta.validation.constraints."

// messages are Hibernate Validator's default messages (English).
var messages = map[string]string{
	"AssertFalse": "must be false", "AssertTrue": "must be true",
	"DecimalMax": "must be less than ${inclusive == true ? 'or equal to ' : ''}{value}",
	"DecimalMin": "must be greater than ${inclusive == true ? 'or equal to ' : ''}{value}",
	"Digits":     "numeric value out of bounds (<{integer} digits>.<{fraction} digits> expected)",
	"Email":      "must be a well-formed email address",
	"Future":     "must be a future date", "FutureOrPresent": "must be a date in the present or in the future",
	"Max": "must be less than or equal to {value}", "Min": "must be greater than or equal to {value}",
	"Negative": "must be less than 0", "NegativeOrZero": "must be less than or equal to 0",
	"NotBlank": "must not be blank", "NotEmpty": "must not be empty", "NotNull": "must not be null", "Null": "must be null",
	"Past": "must be a past date", "PastOrPresent": "must be a date in the past or in the present",
	"Pattern":  "must match \"{regexp}\"",
	"Positive": "must be greater than 0", "PositiveOrZero": "must be greater than or equal to 0",
	"Size": "size must be between {min} and {max}",
}

// name is the annotation's simple name: the error code.
func (c *Constraint) name() string {
	return c.Annotation[strings.LastIndexAny(c.Annotation, ".$")+1:]
}

func attrText(v any) string {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e18 {
			return strconv.FormatInt(int64(x), 10)
		}
		return json.FormatDouble(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = attrText(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return fmt.Sprint(v)
}

// message interpolates the constraint's message template.
func (c *Constraint) message() string { return c.interpolate(c.Message) }

// interpolate resolves a message template: a {key} of Hibernate
// Validator's messages, then the constraint's attributes.
func (c *Constraint) interpolate(tmpl string) string {
	for i := 0; i < 5 && strings.HasPrefix(tmpl, "{") && strings.HasSuffix(tmpl, "}"); i++ {
		key := tmpl[1 : len(tmpl)-1]
		short := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(key, constraintsPkg), "javax.validation.constraints."), ".message")
		m, ok := messages[short]
		if !ok || !strings.HasSuffix(key, ".message") {
			break
		}
		tmpl = m
	}
	const el = "${inclusive == true ? 'or equal to ' : ''}"
	if strings.Contains(tmpl, el) {
		repl := ""
		if b, _ := c.Attrs["inclusive"].(bool); b {
			repl = "or equal to "
		}
		tmpl = strings.ReplaceAll(tmpl, el, repl)
	}
	var b strings.Builder
	for i := 0; i < len(tmpl); i++ {
		if tmpl[i] == '{' {
			if j := strings.IndexByte(tmpl[i:], '}'); j > 0 {
				if v, ok := c.Attrs[tmpl[i+1:i+j]]; ok {
					b.WriteString(attrText(v))
					i += j
					continue
				}
			}
		}
		b.WriteByte(tmpl[i])
	}
	return b.String()
}

// ExactPattern reports that the constraint's regular expression is in
// the subset proven to match as the JVM's does.
func (c *Constraint) ExactPattern() bool { return c.exact }

// check compiles what a constraint needs and reports one it does not
// implement.
func (c *Constraint) check() error {
	if strings.Contains(c.Message, "${") {
		return fmt.Errorf("web: not implemented: an expression in the message of %s: %s", c.Annotation, c.Message)
	}
	if c.Custom != nil {
		return nil
	}
	if _, ok := messages[c.name()]; !ok || !strings.HasPrefix(c.Annotation, constraintsPkg) {
		return fmt.Errorf("web: not implemented: constraint %s", c.Annotation)
	}
	switch c.name() {
	case "Pattern", "Email":
		expr, _ := c.Attrs["regexp"].(string)
		if c.name() == "Email" && (expr == "" || expr == ".*") {
			return nil
		}
		if flags, _ := c.Attrs["flags"].([]any); len(flags) > 0 {
			return fmt.Errorf("web: not implemented: flags on %s", c.Annotation)
		}
		re, exact, err := constraintRegexp(expr)
		if err != nil {
			return err
		}
		c.pattern, c.exact = re, exact
	}
	return nil
}

// Validate is Validator.validate as Spring's adapter reports it: one
// field error per violation, in property order.
func (v *Validator) Validate(th any, objectName string, bean any) *BindingResult {
	r := &BindingResult{ObjectName: objectName}
	v.validate(th, r, bean, "", map[any]bool{})
	return r
}

// violations are the messages of the violations of one constraint by
// one value: none, one, or what a custom validator built.
func (v *Validator) violations(th any, c *Constraint, value any, null bool) []string {
	if c.Custom != nil {
		if null {
			value = nil
		}
		return c.custom(th, value)
	}
	if v.valid(c, value, null) {
		return nil
	}
	return []string{c.message()}
}

func (v *Validator) clock() time.Time {
	if v.Now != nil {
		return v.Now()
	}
	return time.Now()
}

func (v *Validator) validate(th any, r *BindingResult, bean any, prefix string, seen map[any]bool) {
	if rv := reflect.ValueOf(bean); rv.Kind() == reflect.Pointer {
		if seen[bean] {
			return
		}
		seen[bean] = true
	}
	for _, p := range v.Props {
		value := p.Get(bean)
		field := prefix + p.Name
		null := v.null(value)
		for _, c := range p.Constraints {
			for _, message := range v.violations(th, c, value, null) {
				r.add(field, p.JavaType, value, c, message)
			}
		}
		if null {
			continue
		}
		if p.Cascade == nil && p.Element == nil {
			continue
		}
		keys, elems, container := v.elements(value)
		if !container {
			if p.Cascade != nil {
				p.Cascade.validate(th, r, value, field+".", seen)
			}
			continue
		}
		for i, e := range elems {
			item := field + "[" + keys[i] + "]"
			enull := v.null(e)
			for _, c := range p.Element {
				for _, message := range v.violations(th, c, e, enull) {
					r.add(item, p.ElementType, e, c, message)
				}
			}
			if p.Cascade != nil && !enull {
				p.Cascade.validate(th, r, e, item+".", seen)
			}
		}
	}
}

func (r *BindingResult) add(field, javaType string, value any, c *Constraint, message string) {
	code := c.name()
	fe := &FieldError{ObjectName: r.ObjectName, Field: field, RejectedValue: value, Code: code, DefaultMessage: message}
	// DefaultMessageCodesResolver: most specific first.
	var paths []string
	paths = append(paths, field)
	plain := regexp.MustCompile(`\[[^\]]*\]`).ReplaceAllString(field, "")
	if plain != field {
		paths = append(paths, plain)
	}
	for _, p := range paths {
		fe.Codes = append(fe.Codes, code+"."+r.ObjectName+"."+p)
	}
	for _, p := range paths {
		fe.Codes = append(fe.Codes, code+"."+p)
	}
	if i := strings.LastIndexByte(plain, '.'); i >= 0 {
		fe.Codes = append(fe.Codes, code+"."+plain[i+1:])
	}
	if javaType != "" {
		fe.Codes = append(fe.Codes, code+"."+javaType)
	}
	fe.Codes = append(fe.Codes, code)
	names := make([]string, 0, len(c.Attrs))
	for n := range c.Attrs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fe.Arguments = append(fe.Arguments, c.Attrs[n])
	}
	r.Errors = append(r.Errors, fe)
}

func (v *Validator) null(value any) bool {
	switch x := value.(type) {
	case nil:
		return true
	case string:
		return x == v.jdk.NullString
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface:
		return rv.IsNil()
	}
	return false
}

// elements lists a container's elements with the text of their index
// or key; container is false for anything else.
func (v *Validator) elements(value any) (keys []string, elems []any, container bool) {
	t, _ := v.classify(value)
	switch {
	case t != nil && t.Kind == json.KindCollection:
		for i, e := range v.jdk.Elements(value) {
			keys = append(keys, strconv.Itoa(i))
			elems = append(elems, e)
		}
		return keys, elems, true
	case t != nil && t.Kind == json.KindMap:
		v.jdk.Entries(value, func(k, e any) {
			keys = append(keys, fmt.Sprint(deref(k)))
			elems = append(elems, e)
		})
		return keys, elems, true
	}
	if rv := reflect.ValueOf(value); rv.Kind() == reflect.Slice {
		for i := 0; i < rv.Len(); i++ {
			keys = append(keys, strconv.Itoa(i))
			elems = append(elems, rv.Index(i).Interface())
		}
		return keys, elems, true
	}
	return nil, nil, false
}

func deref(v any) any {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer && !rv.IsNil() {
		return rv.Elem().Interface()
	}
	return v
}

func (v *Validator) classify(value any) (*json.Type, bool) {
	if v.jdk.Classify == nil {
		return nil, false
	}
	t := v.jdk.Classify(value)
	return t, t != nil
}

// size is the length of a string (in UTF-16 units), collection, map or array.
func (v *Validator) size(value any) (int, bool) {
	switch x := value.(type) {
	case string:
		n := 0
		for _, r := range x {
			n++
			if r >= 0x10000 {
				n++
			}
		}
		return n, true
	}
	if _, elems, ok := v.elements(value); ok {
		return len(elems), true
	}
	return 0, false
}

// decimal is the value as a BigDecimal, for the numeric constraints.
func (v *Validator) decimal(value any) (json.Decimal, float64, bool) {
	fromInt := func(n int64) (json.Decimal, float64, bool) {
		return json.Decimal{Unscaled: big.NewInt(n)}, float64(n), true
	}
	switch x := deref(value).(type) {
	case int8:
		return fromInt(int64(x))
	case int16:
		return fromInt(int64(x))
	case int32:
		return fromInt(int64(x))
	case int64:
		return fromInt(x)
	case float32:
		d, _ := json.ParseDecimal(json.FormatFloat(x))
		return d, float64(x), !math.IsNaN(float64(x))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return json.Decimal{}, x, false
		}
		d, _ := json.ParseDecimal(strconv.FormatFloat(x, 'f', -1, 64))
		return d, x, true
	case string:
		d, ok := json.ParseDecimal(x)
		f, _ := strconv.ParseFloat(x, 64)
		return d, f, ok
	}
	if t, ok := v.classify(value); ok {
		switch t.Kind {
		case json.KindBigDecimal:
			d := v.jdk.BigDecimal.Parts(value)
			return d, 0, true
		case json.KindBigInteger:
			return json.Decimal{Unscaled: v.jdk.BigInteger.Parts(value)}, 0, true
		}
	}
	return json.Decimal{}, 0, false
}

func attrDecimal(a any) json.Decimal {
	switch x := a.(type) {
	case float64:
		d, _ := json.ParseDecimal(strconv.FormatFloat(x, 'f', -1, 64))
		return d
	case int64:
		return json.Decimal{Unscaled: big.NewInt(x)}
	case string:
		d, _ := json.ParseDecimal(x)
		return d
	}
	return json.Decimal{Unscaled: new(big.Int)}
}

func attrInt(a any) int {
	switch x := a.(type) {
	case float64:
		return int(x)
	case int64:
		return int(x)
	}
	return 0
}

// instant is the value's position in time for @Past and @Future, in
// nanoseconds since the epoch, and now on the same scale: a local date
// or date-time is compared as if in UTC, as is the clock.
func (v *Validator) instant(value any) (then, now *big.Int, ok bool) {
	t, known := v.classify(value)
	if !known {
		return nil, nil, false
	}
	clock := v.clock().UTC()
	nano := func(sec int64, n int) *big.Int {
		x := new(big.Int).Mul(big.NewInt(sec), big.NewInt(1e9))
		return x.Add(x, big.NewInt(int64(n)))
	}
	nowInstant := nano(clock.Unix(), clock.Nanosecond())
	jdk := v.jdk
	switch t.Kind {
	case json.KindLocalDate:
		d := jdk.LocalDate.Parts(value)
		today := json.DateParts{Year: clock.Year(), Month: int(clock.Month()), Day: clock.Day()}
		return big.NewInt(d.EpochDay()), big.NewInt(today.EpochDay()), true
	case json.KindLocalDateTime:
		dt := jdk.LocalDateTime.Parts(value)
		return nano(dt.EpochSecond(0), dt.Nano), nowInstant, true
	case json.KindInstant:
		in := jdk.Instant.Parts(value)
		return nano(in.Seconds, in.Nanos), nowInstant, true
	case json.KindOffsetDateTime:
		o := jdk.OffsetDateTime.Parts(value)
		return nano(o.EpochSecond(o.Offset), o.Nano), nowInstant, true
	case json.KindZonedDateTime:
		o := jdk.ZonedDateTime.Parts(value)
		return nano(o.EpochSecond(o.Offset), o.Nano), nowInstant, true
	case json.KindDate:
		ms := jdk.Date.Parts(value)
		return big.NewInt(ms), big.NewInt(clock.UnixMilli()), true
	}
	return nil, nil, false
}

var (
	emailLocal  = regexp.MustCompile("(?i)^(?:[a-z0-9!#$%&'*+/=?^_`{|}~\u0080-￿-]+|\"(?:[a-z0-9!#$%&'*.(),<>\\[\\]:;  @+/=?^_`{|}~\u0080-￿-]|\\\\\\\\|\\\\\")+\")(?:\\.(?:[a-z0-9!#$%&'*+/=?^_`{|}~\u0080-￿-]+|\"(?:[a-z0-9!#$%&'*.(),<>\\[\\]:;  @+/=?^_`{|}~\u0080-￿-]|\\\\\\\\|\\\\\")+\"))*$")
	emailDomain = regexp.MustCompile("(?i)^(?:(?:(?:[a-z\u0080-￿0-9!#$%&'*+/=?^_`{|}~]-*)*[a-z\u0080-￿0-9!#$%&'*+/=?^_`{|}~]+)(?:\\.(?:[a-z\u0080-￿0-9!#$%&'*+/=?^_`{|}~]-*)*[a-z\u0080-￿0-9!#$%&'*+/=?^_`{|}~]+)*|[0-9]{1,3}\\.[0-9]{1,3}\\.[0-9]{1,3}\\.[0-9]{1,3})$")
)

func validEmail(s string) bool {
	if s == "" {
		return true
	}
	at := strings.LastIndexByte(s, '@')
	if at < 0 {
		return false
	}
	local, domain := s[:at], s[at+1:]
	if len(local) > 64 || !emailLocal.MatchString(local) {
		return false
	}
	if strings.HasSuffix(domain, ".") || len(domain) > 255 {
		return false
	}
	return emailDomain.MatchString(domain)
}

// valid is the constraint's isValid.
func (v *Validator) valid(c *Constraint, value any, null bool) bool {
	name := c.name()
	switch name {
	case "NotNull":
		return !null
	case "Null":
		return null
	case "NotBlank":
		s, ok := value.(string)
		return !null && ok && strings.TrimFunc(s, func(r rune) bool { return r <= ' ' }) != ""
	case "NotEmpty":
		if null {
			return false
		}
		n, ok := v.size(value)
		return !ok || n > 0
	}
	if null {
		return true
	}
	switch name {
	case "Size":
		n, ok := v.size(value)
		return !ok || (n >= attrInt(c.Attrs["min"]) && n <= attrInt(c.Attrs["max"]))
	case "AssertTrue", "AssertFalse":
		b, ok := deref(value).(bool)
		return !ok || b == (name == "AssertTrue")
	case "Email":
		s, ok := value.(string)
		if !ok {
			return true
		}
		return validEmail(s) && (c.pattern == nil || c.pattern.MatchString(s))
	case "Pattern":
		s, ok := value.(string)
		return !ok || c.pattern.MatchString(s)
	case "Min", "Max", "DecimalMin", "DecimalMax", "Positive", "PositiveOrZero", "Negative", "NegativeOrZero", "Digits":
		d, f, ok := v.decimal(value)
		if !ok {
			// Infinity and NaN compare as Hibernate's helpers do.
			switch {
			case math.IsInf(f, 1):
				return name == "Min" || name == "DecimalMin" || name == "Positive" || name == "PositiveOrZero"
			case math.IsInf(f, -1):
				return name == "Max" || name == "DecimalMax" || name == "Negative" || name == "NegativeOrZero"
			}
			return false
		}
		sign := d.Unscaled.Sign()
		switch name {
		case "Positive":
			return sign > 0
		case "PositiveOrZero":
			return sign >= 0
		case "Negative":
			return sign < 0
		case "NegativeOrZero":
			return sign <= 0
		case "Min":
			return d.Cmp(attrDecimal(c.Attrs["value"])) >= 0
		case "Max":
			return d.Cmp(attrDecimal(c.Attrs["value"])) <= 0
		case "DecimalMin", "DecimalMax":
			cmp := d.Cmp(attrDecimal(c.Attrs["value"]))
			inclusive, _ := c.Attrs["inclusive"].(bool)
			if name == "DecimalMin" {
				return cmp > 0 || (inclusive && cmp == 0)
			}
			return cmp < 0 || (inclusive && cmp == 0)
		}
		// Digits: a BigDecimal as it is; other numbers with trailing zeros stripped.
		if t, known := v.classify(value); !known || t.Kind != json.KindBigDecimal {
			for d.Scale > 0 && new(big.Int).Rem(d.Unscaled, big.NewInt(10)).Sign() == 0 && d.Unscaled.Sign() != 0 {
				d.Unscaled = new(big.Int).Quo(d.Unscaled, big.NewInt(10))
				d.Scale--
			}
		}
		precision := len(new(big.Int).Abs(d.Unscaled).String())
		integer := precision - int(d.Scale)
		fraction := int(d.Scale)
		if fraction < 0 {
			fraction = 0
		}
		return attrInt(c.Attrs["integer"]) >= integer && attrInt(c.Attrs["fraction"]) >= fraction
	case "Past", "PastOrPresent", "Future", "FutureOrPresent":
		then, now, ok := v.instant(value)
		if !ok {
			return true
		}
		cmp := then.Cmp(now)
		switch name {
		case "Past":
			return cmp < 0
		case "PastOrPresent":
			return cmp <= 0
		case "Future":
			return cmp > 0
		}
		return cmp >= 0
	}
	return true
}

// ---- building validators from the witness's constraint metadata

// ValidationDump is the witness's record of the constraints Hibernate
// Validator resolved (format 1); see README.md, "For the witness".
type ValidationDump struct {
	Format int                        `json:"format"`
	Types  map[string]*ValidatedClass `json:"types"`
}

// ValidatedClass is one class's BeanDescriptor.
type ValidatedClass struct {
	Constrained      bool                          `json:"constrained"`
	ClassConstraints []ConstraintInfo              `json:"classConstraints"`
	Properties       map[string]*ValidatedProperty `json:"properties"`
}

// ValidatedProperty is one PropertyDescriptor.
type ValidatedProperty struct {
	// Type is the property's generic type name.
	Type string `json:"type"`
	// Readable says whether Spring's BeanWrapper can read the property
	// (it has a getter); only then do error codes carry its type. Null
	// in a dump that predates the field means readable.
	Readable    *bool            `json:"readable"`
	Cascaded    bool             `json:"cascaded"`
	Constraints []ConstraintInfo `json:"constraints"`
	Elements    []ElementInfo    `json:"elements"`
}

// ElementInfo is a ContainerElementTypeDescriptor.
type ElementInfo struct {
	Container    string           `json:"container"`
	TypeArgument int              `json:"typeArgument"`
	Cascaded     bool             `json:"cascaded"`
	Constraints  []ConstraintInfo `json:"constraints"`
	Elements     []ElementInfo    `json:"elements"`
}

// ConstraintInfo is a ConstraintDescriptor.
type ConstraintInfo struct {
	Annotation string         `json:"annotation"`
	Message    string         `json:"message"`
	Attributes map[string]any `json:"attributes"`
	// ValidatedBy are the application's ConstraintValidator classes of
	// a custom constraint; empty for the standard ones.
	ValidatedBy    []string         `json:"validatedBy"`
	ReportAsSingle bool             `json:"reportAsSingle"`
	Composing      []ConstraintInfo `json:"composing"`
}

func rawType(generic string) string {
	if i := strings.IndexByte(generic, '<'); i >= 0 {
		return generic[:i]
	}
	return generic
}

func typeArgs(generic string) []string {
	i := strings.IndexByte(generic, '<')
	if i < 0 || !strings.HasSuffix(generic, ">") {
		return nil
	}
	var out []string
	depth, start := 0, i+1
	for j := i + 1; j < len(generic)-1; j++ {
		switch generic[j] {
		case '<':
			depth++
		case '>':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(generic[start:j]))
				start = j + 1
			}
		}
	}
	return append(out, strings.TrimSpace(generic[start:len(generic)-1]))
}

// BuildValidators turns a dump into validators, one per class. A
// constraint this package does not implement is an error.
func BuildValidators(d *ValidationDump, args *ValidatorArgs) (map[string]*Validator, error) {
	jdk, getter := args.JDK, args.Getter
	out := map[string]*Validator{}
	for class := range d.Types {
		out[class] = &Validator{Class: class, jdk: jdk}
	}
	convert := func(class string, in []ConstraintInfo) ([]*Constraint, error) {
		return convertConstraints(class, in, args)
	}
	classes := make([]string, 0, len(d.Types))
	for c := range d.Types {
		classes = append(classes, c)
	}
	sort.Strings(classes)
	for _, class := range classes {
		info := d.Types[class]
		if len(info.ClassConstraints) > 0 {
			return nil, fmt.Errorf("web: not implemented: class-level constraints on %s", class)
		}
		names := make([]string, 0, len(info.Properties))
		for n := range info.Properties {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, name := range names {
			pi := info.Properties[name]
			get := getter(class, name)
			if get == nil {
				return nil, fmt.Errorf("web: no accessor for %s.%s", class, name)
			}
			p := &ValidProp{Name: name, JavaType: rawType(pi.Type), Get: get}
			readable := pi.Readable == nil || *pi.Readable
			var err error
			if p.Constraints, err = convert(class, pi.Constraints); err != nil {
				return nil, err
			}
			cascadeTo := p.JavaType
			for _, el := range pi.Elements {
				if len(el.Elements) > 0 {
					return nil, fmt.Errorf("web: not implemented: nested container element constraints on %s.%s", class, name)
				}
				args := typeArgs(pi.Type)
				if el.TypeArgument < len(args) && readable {
					p.ElementType = rawType(args[el.TypeArgument])
				}
				if p.Element, err = convert(class, el.Constraints); err != nil {
					return nil, err
				}
				if el.Cascaded {
					pi.Cascaded = true
				}
			}
			if pi.Cascaded {
				if args := typeArgs(pi.Type); len(args) > 0 {
					cascadeTo = rawType(args[len(args)-1])
				} else if strings.HasSuffix(cascadeTo, "[]") {
					cascadeTo = strings.TrimSuffix(cascadeTo, "[]")
				}
				p.Cascade = out[cascadeTo]
				// @Valid on a JDK type (a LocalDate, a String) cascades
				// into a class without constraints: nothing to do.
				if p.Cascade == nil && !strings.HasPrefix(cascadeTo, "java.") {
					return nil, fmt.Errorf("web: %s.%s cascades into %s, which the dump does not describe", class, name, cascadeTo)
				}
			}
			if !readable {
				// No getter: Spring cannot tell the field's type, and the
				// error codes leave it out.
				p.JavaType = ""
			}
			out[class].Props = append(out[class].Props, p)
		}
	}
	return out, nil
}
