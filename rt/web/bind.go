// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/marcelocantos/jago/rt/json"
)

// Param describes one bound method parameter: what the annotation says
// and what Spring's messages quote.
type Param struct {
	// Name is the request-side name: the path variable, request
	// parameter, header or cookie.
	Name string
	// Required is the annotation's required attribute; Default its
	// defaultValue (nil when not given), which implies not required.
	Required bool
	Default  *string
	// Type is the parameter's Java type as ClassUtils.getQualifiedName
	// prints it: "int", "java.lang.Integer", "java.util.List", "int[]".
	Type string
	// Descriptor is TypeDescriptor.toString() of the parameter, which
	// includes its annotations; conversion failures of types without a
	// property editor quote it.
	Descriptor string
}

// Converter turns request text into a parameter value, as Spring's
// conversion service does for a target type.
type Converter struct {
	// Primitive marks a Java primitive: null is an error.
	Primitive bool
	// Editor marks a type with a default property editor: when the
	// conversion fails the client sees the editor's exception message.
	Editor bool
	// Integral marks the converters of Byte, Short, Integer and Long.
	Integral bool
	// Service, when set, is the conversion service's own attempt: Convert
	// then also holds the fallback editor's leniency (a text of nothing but
	// whitespace is null), which a conversion of one element of an array does
	// not have.
	Service func(text string) (v any, null bool, fail *string)
	// Convert converts one value. null reports a conversion to null
	// (an empty string, for most types); fail is the failure, with the
	// editor's message when the type has one.
	Convert func(text string) (v any, null bool, fail *string)
	// multi is set for collections, arrays and Optional.
	multi    func(c *Ctx, p *Param, values []string) (any, bool)
	optional bool
	// text marks the String converter: several values are joined.
	text bool
}

func failure(format string, args ...any) *string {
	s := fmt.Sprintf(format, args...)
	return &s
}

func isHexNumber(s string) bool {
	if strings.HasPrefix(s, "-") {
		s = s[1:]
	}
	return strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") || strings.HasPrefix(s, "#")
}

func forInput(s string) *string { return failure("For input string: \"%s\"", s) }

// parseInteger is NumberUtils.parseNumber for the integral types: the
// value, or the NumberFormatException message (numparse.go).
func parseInteger(text string, bits int) (int64, *string) {
	v, msg := parseNumberInteger(text, bits)
	if msg != "" {
		return 0, &msg
	}
	return v, nil
}

// lenient adds the leniency of the fallback property editor: when the
// conversion service fails, the default editors (CustomNumberEditor,
// UUIDEditor, an enum's trimmed empty name) read a text of nothing but
// whitespace as null, unless the parameter is primitive.
func lenient(c *Converter, primitive bool) *Converter {
	service := c.Convert
	c.Service = service
	c.Convert = func(text string) (any, bool, *string) {
		v, null, fail := service(text)
		if fail != nil && !primitive && !hasText(text) {
			return nil, true, nil
		}
		return v, null, fail
	}
	return c
}

func integer(bits int, primitive bool, make func(int64) any) *Converter {
	c := lenient(integerService(bits, primitive, make), primitive)
	c.Integral = true
	return c
}

// plusHex is the text of a hexadecimal number whose sign is a plus, without
// it: Spring 7.1's NumberUtils takes "+0x10" for 16 where Spring 7.0 and 6.2
// fail on it (Integer.decode accepts the plus; isHexNumber did not look past it).
func plusHex(text string) (string, bool) {
	s := trimAllWhitespace(text)
	if strings.HasPrefix(s, "+") && isHexNumber(s[1:]) {
		return s[1:], true
	}
	return "", false
}

func integerService(bits int, primitive bool, make func(int64) any) *Converter {
	return &Converter{Primitive: primitive, Editor: true, Convert: func(text string) (any, bool, *string) {
		if text == "" {
			if primitive {
				return nil, false, forInput("")
			}
			return nil, true, nil
		}
		v, fail := parseInteger(text, bits)
		if fail != nil {
			return nil, false, fail
		}
		return make(v), false, nil
	}}
}

func floating(bits int, primitive bool, make func(float64) any) *Converter {
	return lenient(floatingService(bits, primitive, make), primitive)
}

func floatingService(bits int, primitive bool, make func(float64) any) *Converter {
	return &Converter{Primitive: primitive, Editor: true, Convert: func(text string) (any, bool, *string) {
		if text == "" {
			if primitive {
				return nil, false, failure("empty String")
			}
			return nil, true, nil
		}
		s := trimAllWhitespace(text)
		f, ok := json.ParseJavaDouble(s, bits)
		if !ok {
			if s == "" {
				return nil, false, failure("empty String")
			}
			return nil, false, forInput(s)
		}
		return make(f), false, nil
	}}
}

func boolean(primitive bool) *Converter {
	return &Converter{Primitive: primitive, Editor: true, Convert: func(text string) (any, bool, *string) {
		switch strings.ToLower(javaTrim(text)) {
		case "true", "on", "yes", "1":
			return box(true, primitive), false, nil
		case "false", "off", "no", "0":
			return box(false, primitive), false, nil
		case "":
			if !primitive {
				return nil, true, nil
			}
		}
		return nil, false, failure("Invalid boolean value [%s]", text)
	}}
}

func box[T any](v T, primitive bool) any {
	if primitive {
		return v
	}
	return &v
}

// The converters of the types that need nothing from the Java runtime.
var (
	// String leaves the text as it is.
	String = &Converter{text: true, Convert: func(text string) (any, bool, *string) { return text, false, nil }}

	Int       = integer(32, true, func(v int64) any { return int32(v) })
	IntBox    = integer(32, false, func(v int64) any { x := int32(v); return &x })
	Long      = integer(64, true, func(v int64) any { return v })
	LongBox   = integer(64, false, func(v int64) any { return &v })
	Short     = integer(16, true, func(v int64) any { return int16(v) })
	ShortBox  = integer(16, false, func(v int64) any { x := int16(v); return &x })
	Byte      = integer(8, true, func(v int64) any { return int8(v) })
	ByteBox   = integer(8, false, func(v int64) any { x := int8(v); return &x })
	Double    = floating(64, true, func(f float64) any { return f })
	DoubleBox = floating(64, false, func(f float64) any { return &f })
	Float     = floating(32, true, func(f float64) any { return float32(f) })
	FloatBox  = floating(32, false, func(f float64) any { x := float32(f); return &x })
	Bool      = boolean(true)
	BoolBox   = boolean(false)
)

// bigDecimalError is the NumberFormatException message of
// new BigDecimal(String) for text it rejects.
func bigDecimalError(s string) string {
	const missingExp = "Character array is missing \"exponent\" mark 'e' or 'E'."
	i := 0
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		i++
	}
	if i >= len(s) {
		return "Index " + strconv.Itoa(i) + " out of bounds for length " + strconv.Itoa(len(s))
	}
	digits, dot := 0, false
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c == '.':
			if dot {
				return "Character array contains more than one decimal point."
			}
			dot = true
		case c == 'e' || c == 'E':
			i++
			if i >= len(s) {
				return missingExp
			}
			if s[i] == '-' || s[i] == '+' {
				i++
			}
			if i >= len(s) {
				return "No exponent digits."
			}
			rest := strings.TrimLeft(s[i:], "0")
			if len(rest) > 10 {
				return "Too many nonzero exponent digits."
			}
			for ; i < len(s); i++ {
				if s[i] < '0' || s[i] > '9' {
					return "Not a digit."
				}
			}
			if digits == 0 {
				return "No digits found."
			}
			return "Exponent overflow."
		default:
			return "Character " + string(rune(c)) + " is neither a decimal digit number, decimal point, nor \"e\" notation exponential mark."
		}
	}
	return "No digits found."
}

// BigDecimal converts to java.math.BigDecimal.
func BigDecimal(jdk *json.JDK) *Converter {
	return lenient(bigDecimalService(jdk), false)
}

func bigDecimalService(jdk *json.JDK) *Converter {
	return &Converter{Editor: true, Convert: func(text string) (any, bool, *string) {
		if text == "" {
			return nil, true, nil
		}
		s := trimAllWhitespace(text)
		d, ok := json.ParseDecimal(asciiDigits(s))
		if !ok {
			return nil, false, failure("%s", bigDecimalError(s))
		}
		return jdk.BigDecimal.Make(d), false, nil
	}}
}

// BigInteger converts to java.math.BigInteger.
func BigInteger(jdk *json.JDK) *Converter {
	return lenient(bigIntegerService(jdk), false)
}

func bigIntegerService(jdk *json.JDK) *Converter {
	return &Converter{Editor: true, Convert: func(text string) (any, bool, *string) {
		if text == "" {
			return nil, true, nil
		}
		v, msg := parseJavaBigInteger(trimAllWhitespace(text))
		if msg != "" {
			return nil, false, &msg
		}
		return jdk.BigInteger.Make(v), false, nil
	}}
}

// parseUUID is java.util.UUID.fromString (JDK 21): the five dash-separated
// groups read by Long.parseLong over a range, with its messages.
func parseUUID(name string) ([16]byte, *string) {
	var u [16]byte
	if len(utf16.Encode([]rune(name))) > 36 {
		return u, failure("UUID string too large")
	}
	invalid := failure("Invalid UUID string: %s", name)
	dashes := make([]int, 0, 5)
	from := 0
	for k := 0; k < 5; k++ {
		i := strings.IndexByte(name[from:], '-')
		if i < 0 {
			break
		}
		dashes = append(dashes, from+i)
		from += i + 1
	}
	if len(dashes) < 4 || len(dashes) >= 5 {
		return u, invalid
	}
	parts := []string{name[:dashes[0]], name[dashes[0]+1 : dashes[1]], name[dashes[1]+1 : dashes[2]], name[dashes[2]+1 : dashes[3]], name[dashes[3]+1:]}
	widths := []int{4, 2, 2, 2, 6}
	pos := 0
	var vals [5]int64
	for i, part := range parts {
		v, fail := parseLongRange(part, 16)
		if fail != nil {
			return u, fail
		}
		if i == 0 {
			v &= 0xffffffff
		}
		vals[i] = v
	}
	// mostSigBits = (v0 << 32) | ((v1 & 0xffff) << 16) | (v2 & 0xffff);
	// leastSigBits = ((v3 & 0xffff) << 48) | (v4 & 0xffffffffffff).
	most := vals[0]<<32 | (vals[1]&0xffff)<<16 | vals[2]&0xffff
	least := (vals[3]&0xffff)<<48 | vals[4]&0xffffffffffff
	_ = widths
	_ = pos
	for k := 0; k < 8; k++ {
		u[k] = byte(most >> (56 - 8*k))
		u[8+k] = byte(least >> (56 - 8*k))
	}
	return u, nil
}

// UUID converts to java.util.UUID.
func UUID(jdk *json.JDK) *Converter {
	return &Converter{Editor: true, Convert: func(text string) (any, bool, *string) {
		if !hasText(text) {
			return nil, true, nil
		}
		u, fail := parseUUID(javaTrim(text))
		if fail != nil {
			return nil, false, fail
		}
		return jdk.UUID.Make(u), false, nil
	}}
}

// Enum converts to an enum constant by name.
func Enum(constants map[string]any) *Converter {
	return lenient(enumService(constants), false)
}

func enumService(constants map[string]any) *Converter {
	return &Converter{Convert: func(text string) (any, bool, *string) {
		if text == "" {
			return nil, true, nil
		}
		v, ok := constants[javaTrim(text)]
		if !ok {
			return nil, false, new(string)
		}
		return v, false, nil
	}}
}

// DateFormat is a parameter's @DateTimeFormat: one of the ISO forms
// ("DATE", "TIME", "DATE_TIME") or a pattern.
type DateFormat struct {
	ISO     string
	Pattern string
}

func (f *DateFormat) formatter(kind json.Kind) (*json.Formatter, error) {
	if f == nil {
		return nil, fmt.Errorf("web: not implemented: a java.time parameter without @DateTimeFormat (Spring then parses in a locale's short style)")
	}
	if f.Pattern != "" {
		// Spring builds a strict formatter, with y read as the year.
		fm, err := json.CompilePattern(strings.ReplaceAll(f.Pattern, "yy", "uu"))
		if err != nil {
			return nil, err
		}
		return fm.Strict(), nil
	}
	switch f.ISO {
	case "DATE":
		return json.ISODate, nil
	case "TIME":
		return json.ISOTime, nil
	case "DATE_TIME":
		return json.ISODateTime, nil
	}
	return nil, fmt.Errorf("web: not implemented: @DateTimeFormat(iso = %s)", f.ISO)
}

// Temporal converts to a java.time type (json.KindLocalDate,
// KindLocalDateTime, KindLocalTime or KindInstant). It panics on a
// format this package does not implement: converters are built at startup.
func Temporal(jdk *json.JDK, kind json.Kind, format *DateFormat) *Converter {
	if kind == json.KindInstant && format == nil {
		return &Converter{Convert: func(text string) (any, bool, *string) {
			if !hasText(text) {
				return nil, true, nil
			}
			if ms, msg := parseJavaInteger(text, 10, 64); msg == "" {
				return jdk.Instant.Make(json.InstantParts{Seconds: floorDiv(ms, 1000), Nanos: int(floorMod(ms, 1000)) * 1e6}), false, nil
			}
			res, derr := json.ISOInstant.Parse(text)
			if derr != nil || !res.HasInst {
				return nil, false, new(string)
			}
			return jdk.Instant.Make(res.Instant), false, nil
		}}
	}
	fm, err := format.formatter(kind)
	if err != nil {
		panic(err)
	}
	fallback := map[json.Kind]*json.Formatter{
		json.KindLocalDate: json.ISOLocalDate, json.KindLocalTime: json.ISOLocalTime,
		json.KindLocalDateTime: json.ISOLocalDateTime, json.KindInstant: json.ISOInstant,
	}[kind]
	return &Converter{Convert: func(text string) (any, bool, *string) {
		if !hasText(text) {
			return nil, true, nil
		}
		// gives reports that a parse yielded the type asked for: the
		// JDK's LocalTime.parse and the rest throw where it did not.
		gives := func(res *json.Resolved) bool {
			switch kind {
			case json.KindLocalDate:
				return res.HasDate
			case json.KindLocalTime:
				return res.HasTime
			case json.KindLocalDateTime:
				return res.HasDate && res.HasTime
			}
			return res.HasInst
		}
		res, derr := fm.Parse(text)
		if derr != nil || !gives(res) {
			// TemporalAccessorParser falls back to the type's own
			// parse method: the ISO form.
			if res, derr = fallback.Parse(text); derr != nil || !gives(res) {
				return nil, false, new(string)
			}
		}
		switch kind {
		case json.KindLocalDate:
			return jdk.LocalDate.Make(res.Date), false, nil
		case json.KindLocalTime:
			return jdk.LocalTime.Make(res.Time), false, nil
		case json.KindLocalDateTime:
			return jdk.LocalDateTime.Make(json.DateTimeParts{DateParts: res.Date, TimeParts: res.Time}), false, nil
		case json.KindInstant:
			return jdk.Instant.Make(res.Instant), false, nil
		}
		return nil, false, new(string)
	}}
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int64) int64 { return a - floorDiv(a, b)*b }

// ListOf converts to a collection: the elements as a Go slice, which
// the generated adapter wraps in the Java collection the parameter
// declares. One value is split at commas; several are taken one each.
func ListOf(elem *Converter) *Converter {
	return &Converter{multi: func(c *Ctx, p *Param, values []string) (any, bool) {
		source := "java.lang.String"
		fields := values
		if len(values) == 1 {
			fields = splitCommas(values[0])
		} else {
			source = "java.lang.String[]"
		}
		out := make([]any, 0, len(fields))
		for _, f := range fields {
			if len(values) == 1 {
				// StringToCollectionConverter trims each field; an array's
				// elements are converted as they are.
				f = javaTrim(f)
			}
			v, _, fail := elem.Convert(f)
			if fail != nil {
				cause := *fail
				if len(values) == 1 && elem.Editor {
					// The fallback editor is given the whole text.
					_, _, whole := elem.Convert(values[0])
					if whole != nil {
						cause = *whole
					}
				}
				var value any = strings.Join(values, ",")
				if len(values) > 1 {
					value = append([]string{}, values...)
				}
				panic(c.mismatch(p, elem, value, source, cause, f))
			}
			out = append(out, v)
		}
		return out, false
	}}
}

// ArrayOf converts to a Java array, built by make from the elements.
func ArrayOf(elem *Converter, make func(elems []any) any) *Converter {
	list := ListOf(elem)
	return &Converter{multi: func(c *Ctx, p *Param, values []string) (any, bool) {
		v, _ := list.multi(c, p, values)
		return make(v.([]any)), false
	}}
}

// Optional is a parameter declared java.util.Optional<T>: its value is
// the converted T or nil, which the generated adapter wraps.
func Optional(elem *Converter) *Converter {
	return &Converter{optional: true, multi: func(c *Ctx, p *Param, values []string) (any, bool) {
		if len(values) == 0 {
			return nil, true
		}
		// ObjectToOptionalConverter: one value is converted whole; several
		// arrive as an array, whose first element is the Optional's.
		text := values[0]
		var original any = text
		source := "java.lang.String"
		if len(values) > 1 {
			original = append([]string{}, values...)
			source = "java.lang.String[]"
		}
		convert := elem.Convert
		if elem.Service != nil {
			convert = elem.Service
		}
		v, null, fail := convert(text)
		if fail != nil {
			// The conversion service converts to Optional: no property
			// editor's message, whatever the element type.
			panic(newTypeMismatch(p, original, source,
				"Failed to convert from type [java.lang.String] to type ["+p.Descriptor+"] for value ["+text+"]"))
		}
		return v, null
	}}
}

func splitCommas(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// mismatch builds the MethodArgumentTypeMismatchException for a failed
// conversion.
func (c *Ctx) mismatch(p *Param, conv *Converter, value any, sourceType, editorMessage string, failed string) *MethodArgumentTypeMismatchException {
	cause := editorMessage
	if !conv.Editor {
		cause = "Failed to convert from type [java.lang.String] to type [" + p.Descriptor + "] for value [" + failed + "]"
	}
	return newTypeMismatch(p, value, sourceType, cause)
}

type source struct {
	missing      func(name, javaType string, afterConversion bool) any
	optionalWhat string
}

// bind is AbstractNamedValueMethodArgumentResolver.resolveArgument.
func (c *Ctx) bind(p *Param, conv *Converter, values []string, present bool, src *source) any {
	if present && len(values) == 1 && values[0] == "" && p.Default != nil {
		present = false
	}
	if !present {
		switch {
		case p.Default != nil:
			values, present = []string{*p.Default}, true
		case conv.optional:
			// An absent Optional<T> is Optional.empty().
			return nil
		case p.Required:
			panic(src.missing(p.Name, p.Type, false))
		case conv.Primitive:
			panic(c.app.javaException("java.lang.IllegalStateException", "Optional "+simpleName(p.Type)+" parameter '"+p.Name+
				"' is present but cannot be translated into a null value due to being declared as a primitive type. Consider declaring it as object wrapper for the corresponding primitive type."))
		default:
			return nil
		}
	}
	if conv.multi != nil {
		v, null := conv.multi(c, p, values)
		if null && p.Required && p.Default == nil && !conv.optional {
			panic(src.missing(p.Name, p.Type, true))
		}
		return v
	}
	// Several values for a single-valued parameter are joined, as
	// Spring converts the String[] to a String.
	text := strings.Join(values, ",")
	sourceType := "java.lang.String"
	var value any = text
	if len(values) > 1 {
		sourceType, value = "java.lang.String[]", append([]string{}, values...)
	}
	v, null, fail := conv.Convert(text)
	if fail != nil && conv.Integral && c.app.boot42() {
		if plain, ok := plusHex(text); ok {
			v, null, fail = conv.Convert(plain)
		}
	}
	if len(values) > 1 && !conv.text {
		// ArrayToObjectConverter converts the first element; when that
		// fails, the property editor is given the joined text.
		service := conv.Convert
		if conv.Service != nil {
			service = conv.Service
		}
		if first, firstNull, firstFail := service(values[0]); firstFail == nil {
			v, null, fail = first, firstNull, nil
		}
	}
	if fail != nil {
		panic(c.mismatch(p, conv, value, sourceType, *fail, text))
	}
	if null {
		if p.Required && p.Default == nil {
			panic(src.missing(p.Name, p.Type, true))
		}
		return nil
	}
	return v
}

// PathVariable binds a @PathVariable.
func PathVariable(c *Ctx, p *Param, conv *Converter) any {
	v, ok := c.vars[p.Name]
	var values []string
	if ok {
		values = []string{v}
	}
	return c.bind(p, conv, values, ok, &source{missing: func(n, t string, after bool) any { return newMissingPathVariable(n, t, after) }})
}

// RequestParam binds a @RequestParam from the query string and, for a
// form post, the body.
func RequestParam(c *Ctx, p *Param, conv *Converter) any {
	values, ok := c.param(p.Name)
	return c.bind(p, conv, values, ok, &source{missing: func(n, t string, after bool) any { return newMissingParam(n, t, after) }})
}

// RequestHeader binds a @RequestHeader.
func RequestHeader(c *Ctx, p *Param, conv *Converter) any {
	values := c.headers(p.Name)
	return c.bind(p, conv, values, len(values) > 0, &source{missing: func(n, t string, after bool) any { return newMissingHeader(n, t, after) }})
}

// CookieValue binds a @CookieValue.
func CookieValue(c *Ctx, p *Param, conv *Converter) any {
	var values []string
	if v, ok := c.cookie(p.Name); ok {
		values = []string{v}
	}
	return c.bind(p, conv, values, len(values) > 0, &source{missing: func(n, t string, after bool) any { return newMissingCookie(n, t, after) }})
}

// ParamMap is a @RequestParam Map<String, String>: every parameter's
// first value, in the order the names first appear.
func ParamMap(c *Ctx) [][2]string {
	c.loadForm()
	if c.badParam != nil {
		// getParameterMap reads every parameter: Tomcat 11 raises its
		// InvalidParameterException for a query that does not decode.
		panic(c.badParam)
	}
	out := make([][2]string, 0, len(c.paramNames))
	for _, n := range c.paramNames {
		out = append(out, [2]string{n, c.params[n][0]})
	}
	return out
}

// BodyArg describes a @RequestBody parameter.
type BodyArg struct {
	// Type is the parameter's type; nil for a String parameter, which
	// takes the body as text.
	Type *json.Type
	// Required is the annotation's attribute; an Optional<T> parameter
	// is never required.
	Required bool
	// Valid checks the value when the parameter is annotated @Valid or
	// @Validated; Name is the object name binding errors carry (the
	// class's simple name, first letter lower-cased) and Index the
	// parameter's position.
	Valid *Validator
	Name  string
	Index int
}

// RequestBody binds a @RequestBody: the value read as b.Type, or nil
// when the body is absent and not required.
func RequestBody(c *Ctx, b *BodyArg) any {
	r := c.Request
	body := c.readBody()
	if fb, ok := c.formPostBody(); ok {
		body = fb
	}
	ctHeader := r.Header.Get("Content-Type")
	noContentType := ctHeader == ""
	ct := MediaOctet
	if !noContentType {
		m, err := ParseMediaType(ctHeader)
		if err != nil {
			// The types the converters read for the parameter's type, sorted by
			// specificity: a String is read by StringHttpMessageConverter
			// (text/plain, */*) as well as by the JSON converter.
			supported := []MediaType{MediaJSON, MediaJSONPlus}
			if b.Type == nil {
				supported = []MediaType{MediaTextPlain, MediaJSON, MediaJSONPlus, MediaAll}
			}
			panic(newMediaTypeNotSupported(err.Error(), true, supported, r.Method))
		}
		ct = m
	}
	if _, has := ct.Param("charset"); !has && !noContentType && !ct.Concrete() && !c.app.boot42() {
		// ServletServerHttpRequest re-sets the Content-Type with the
		// request's character encoding, and HttpHeaders refuses a wildcard.
		what := "subtype"
		if ct.Type == "*" {
			what = "type"
		}
		panic(c.app.javaException("java.lang.IllegalArgumentException", "Content-Type cannot contain wildcard "+what+" '*'"))
	}
	var value any
	read := false
	if c.app.boot42() && ct.EqualsTypeAndSubtype(MediaForm) && b.Type != nil && b.Type.Kind == json.KindMap && b.Type.Key != nil && b.Type.Key.Kind == json.KindString {
		// Spring 7.1 reads a form into a Map<String, ...>: the first value of each
		// name, as text (MultiValueMap.toSingleValueMap).
		jdk := c.app.cfg.JSON.Config().JDK
		m := jdk.NewMap("java.util.LinkedHashMap")
		seen := map[string]bool{}
		parseQuery(string(body), func(name, value string) {
			if !seen[name] {
				seen[name] = true
				jdk.Put(m, name, value)
			}
		})
		return m
	}
	switch {
	case b.Type == nil:
		// StringHttpMessageConverter reads any media type.
		read = true
		if len(body) > 0 {
			cs, _ := ct.Param("charset")
			value = decodeText(body, cs)
		}
	case MediaJSON.Includes(ct) || MediaJSONPlus.Includes(ct):
		read = true
		if len(body) > 0 {
			if cs, ok := ct.Param("charset"); ok && !strings.HasPrefix(strings.ToUpper(strings.Trim(cs, "\"")), "UTF-") {
				body = []byte(decodeText(body, cs))
			}
			v, err := c.app.cfg.JSON.Read(b.Type, body)
			if err != nil {
				panic(readFailure(b.Type, err))
			}
			value = v
		}
	}
	if !read {
		supported := r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch
		if supported && !(noContentType && len(body) == 0) {
			panic(newMediaTypeNotSupported(ctHeader0(ctHeader, ct), false, []MediaType{MediaJSON, MediaJSONPlus}, r.Method))
		}
	}
	if value == nil || c.app.cfg.JSON.IsNull(value) {
		if b.Required {
			method := ""
			if c.route != nil {
				method = c.route.Method
			}
			panic(newNotReadable("Required request body is missing: "+method, nil))
		}
		return nil
	}
	if b.Valid != nil {
		if result := b.Valid.Validate(c.Thread, b.Name, value); len(result.Errors) > 0 {
			panic(newNotValid(c, b, result))
		}
	}
	return value
}

// ctHeader0 is the request's content type as ServletServerHttpRequest
// reports it: with the request's character encoding (which Boot's
// CharacterEncodingFilter sets to UTF-8) when it names none.
func ctHeader0(header string, ct MediaType) string {
	if header == "" {
		return ct.String()
	}
	if m, err := ParseMediaType(header); err == nil {
		if _, has := m.Param("charset"); !has {
			m = m.WithCharset("UTF-8")
		}
		return m.String()
	}
	return header
}

// decodeText decodes a body in the given charset (UTF-8 when none).
func decodeText(body []byte, charset string) string {
	switch strings.ToUpper(strings.Trim(charset, "\"")) {
	case "ISO-8859-1", "US-ASCII", "LATIN1":
		var b strings.Builder
		for _, c := range body {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	return strings.ToValidUTF8(string(body), "�")
}

// readFailure is what Spring's Jackson converter raises for a failed read.
func readFailure(t *json.Type, err error) any {
	jerr, ok := err.(*json.Error)
	if !ok {
		// A type or input this pack refuses (Type.Unreadable, an
		// encoding or a member name it does not read): the pack's gap,
		// not an exception of Jackson's.
		return packRefusal{err.Error()}
	}
	if jerr.NotImplemented {
		// The JSON pack's own gap: refused by name, not raised as an
		// exception the application could handle.
		return packRefusal{jerr.Original}
	}
	if jerr.Raw {
		// A Java exception no Jackson code wraps escapes the converter.
		return newJava(jerr.RootClass, jerr.RootMessage)
	}
	if jerr.Definition() {
		return newConversion("Type definition error: [simple type, class "+t.Class+"]", jerr)
	}
	return newNotReadable("JSON parse error: "+jerr.Original, jerr)
}

// formPostBody is ServletServerHttpRequest.getBody for a form post with no
// query string: the container has read the body as parameters, and what a
// reader of the body sees is the parameters encoded again (URLEncoder, the
// request's charset or UTF-8), not the bytes that were sent.
func (c *Ctx) formPostBody() ([]byte, bool) {
	r := c.Request
	if r.Method != http.MethodPost || !strings.Contains(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || c.req.hasQuery {
		return nil, false
	}
	c.loadForm()
	charset := "UTF-8"
	if c.q.contentType != nil {
		if cs, ok := c.q.contentType.Param("charset"); ok {
			charset = strings.ToUpper(strings.Trim(cs, "\""))
		}
	}
	var out []byte
	for i, name := range c.paramNames {
		values := c.params[name]
		for j, v := range values {
			out = append(out, javaURLEncode(name, charset)...)
			out = append(out, '=')
			out = append(out, javaURLEncode(v, charset)...)
			if j < len(values)-1 {
				out = append(out, '&')
			}
		}
		if i < len(c.paramNames)-1 {
			out = append(out, '&')
		}
	}
	return out, true
}

// javaURLEncode is java.net.URLEncoder.encode(s, charset): letters, digits
// and ".-*_" as they are, a space as '+', every other byte of the text in the
// charset as %XX.
func javaURLEncode(s, charset string) string {
	var bytes []byte
	if charset == "ISO-8859-1" || charset == "US-ASCII" {
		bytes = latin1(s)
	} else {
		bytes = []byte(s)
	}
	var b strings.Builder
	for _, c := range bytes {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '-', c == '*', c == '_':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
