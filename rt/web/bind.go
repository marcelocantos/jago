// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"strings"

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

// trimAllWhitespace is StringUtils.trimAllWhitespace.
func trimAllWhitespace(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || (r >= '\t' && r <= '\r') || (r >= 0x1C && r <= 0x1F) {
			return -1
		}
		return r
	}, s)
}

func isHexNumber(s string) bool {
	if strings.HasPrefix(s, "-") {
		s = s[1:]
	}
	return strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") || strings.HasPrefix(s, "#")
}

func forInput(s string) *string { return failure("For input string: \"%s\"", s) }

// parseInteger is NumberUtils.parseNumber for the integral types: the
// value, or the NumberFormatException message.
func parseInteger(text string, bits int) (int64, *string) {
	s := trimAllWhitespace(text)
	if isHexNumber(s) {
		neg := strings.HasPrefix(s, "-")
		rest := strings.TrimPrefix(s, "-")
		rest = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(rest, "0x"), "0X"), "#")
		if rest == "" {
			return 0, failure("Zero length string")
		}
		if strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "+") {
			return 0, failure("Sign character in wrong position")
		}
		v, err := strconv.ParseInt(rest, 16, 64)
		if neg {
			v = -v
		}
		lo, hi := int64(-1)<<(bits-1), int64(1)<<(bits-1)-1
		if err != nil || v < lo || v > hi {
			return 0, failure("For input string: \"%s\" under radix 16", rest)
		}
		return v, nil
	}
	body := strings.TrimLeft(s, "+-")
	valid := body != "" && len(s)-len(body) <= 1
	for i := 0; valid && i < len(body); i++ {
		valid = body[i] >= '0' && body[i] <= '9'
	}
	if !valid {
		return 0, forInput(s)
	}
	v, err := strconv.ParseInt(s, 10, 64)
	switch {
	case bits == 64 && err != nil:
		return 0, forInput(s)
	case bits == 32 && (err != nil || v < math.MinInt32 || v > math.MaxInt32):
		return 0, forInput(s)
	case bits < 32 && (err != nil || v < -1<<(bits-1) || v > 1<<(bits-1)-1):
		// Short.parseShort and Byte.parseByte parse an int, then check the range.
		if err != nil || v < math.MinInt32 || v > math.MaxInt32 {
			return 0, forInput(s)
		}
		return 0, failure("Value out of range. Value:\"%s\" Radix:10", s)
	}
	return v, nil
}

func integer(bits int, primitive bool, make func(int64) any) *Converter {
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
		switch strings.ToLower(strings.TrimSpace(text)) {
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
	return &Converter{Editor: true, Convert: func(text string) (any, bool, *string) {
		if text == "" {
			return nil, true, nil
		}
		s := trimAllWhitespace(text)
		d, ok := json.ParseDecimal(s)
		if !ok {
			return nil, false, failure("%s", bigDecimalError(s))
		}
		return jdk.BigDecimal.Make(d), false, nil
	}}
}

// BigInteger converts to java.math.BigInteger.
func BigInteger(jdk *json.JDK) *Converter {
	return &Converter{Editor: true, Convert: func(text string) (any, bool, *string) {
		if text == "" {
			return nil, true, nil
		}
		s := trimAllWhitespace(text)
		v, ok := new(big.Int).SetString(strings.TrimPrefix(s, "+"), 10)
		if !ok || s == "" {
			if s == "" {
				return nil, false, failure("Zero length BigInteger")
			}
			return nil, false, forInput(s)
		}
		return jdk.BigInteger.Make(v), false, nil
	}}
}

// parseUUID is java.util.UUID.fromString, with its messages.
func parseUUID(name string) ([16]byte, *string) {
	var u [16]byte
	invalid := failure("Invalid UUID string: %s", name)
	if len(name) > 36 {
		return u, failure("UUID string too large")
	}
	parts := strings.Split(name, "-")
	if len(parts) != 5 {
		return u, invalid
	}
	widths := []int{4, 2, 2, 2, 6}
	pos := 0
	for i, part := range parts {
		if part == "" {
			return u, failure("")
		}
		v, err := strconv.ParseUint(part, 16, 64)
		if err != nil {
			if strings.HasPrefix(part, "+") {
				if v2, err2 := strconv.ParseUint(part[1:], 16, 64); err2 == nil {
					v, err = v2, nil
				}
			}
			if err != nil {
				for j := 0; j < len(part); j++ {
					if _, ok := unhex(part[j]); !ok && !(j == 0 && (part[j] == '+' || part[j] == '-')) {
						return u, failure("Error at index %d in: \"%s\"", j, part)
					}
				}
				return u, forInput(part)
			}
		}
		for k := widths[i] - 1; k >= 0; k-- {
			u[pos+k] = byte(v)
			v >>= 8
		}
		pos += widths[i]
	}
	return u, nil
}

// UUID converts to java.util.UUID.
func UUID(jdk *json.JDK) *Converter {
	return &Converter{Editor: true, Convert: func(text string) (any, bool, *string) {
		if strings.TrimSpace(text) == "" {
			return nil, true, nil
		}
		u, fail := parseUUID(strings.TrimSpace(text))
		if fail != nil {
			return nil, false, fail
		}
		return jdk.UUID.Make(u), false, nil
	}}
}

// Enum converts to an enum constant by name.
func Enum(constants map[string]any) *Converter {
	return &Converter{Convert: func(text string) (any, bool, *string) {
		if text == "" {
			return nil, true, nil
		}
		v, ok := constants[strings.TrimSpace(text)]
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
			if strings.TrimSpace(text) == "" {
				return nil, true, nil
			}
			if ms, err := strconv.ParseInt(text, 10, 64); err == nil {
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
		if strings.TrimSpace(text) == "" {
			return nil, true, nil
		}
		res, derr := fm.Parse(text)
		if derr != nil {
			// TemporalAccessorParser falls back to the type's own
			// parse method: the ISO form.
			if res, derr = fallback.Parse(text); derr != nil {
				return nil, false, new(string)
			}
		}
		switch kind {
		case json.KindLocalDate:
			if res.HasDate {
				return jdk.LocalDate.Make(res.Date), false, nil
			}
		case json.KindLocalTime:
			if res.HasTime {
				return jdk.LocalTime.Make(res.Time), false, nil
			}
		case json.KindLocalDateTime:
			if res.HasDate && res.HasTime {
				return jdk.LocalDateTime.Make(json.DateTimeParts{DateParts: res.Date, TimeParts: res.Time}), false, nil
			}
		case json.KindInstant:
			if res.HasInst {
				return jdk.Instant.Make(res.Instant), false, nil
			}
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
			v, _, fail := elem.Convert(strings.TrimSpace(f))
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
		text := strings.Join(values, ",")
		v, null, fail := elem.Convert(text)
		if fail != nil {
			// The conversion service converts to Optional: no property
			// editor's message, whatever the element type.
			panic(newTypeMismatch(p, text, "java.lang.String",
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
	if len(values) > 1 && !conv.text {
		// ArrayToObjectConverter converts the first element; when that
		// fails, the property editor is given the joined text.
		if first, firstNull, firstFail := conv.Convert(values[0]); firstFail == nil {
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
	if ck, err := c.Request.Cookie(p.Name); err == nil {
		values = []string{ck.Value}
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
	if _, has := ct.Param("charset"); !has && !noContentType && !ct.Concrete() {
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
		// A type or input this pack refuses.
		return newConversion(err.Error(), err)
	}
	if jerr.Definition() {
		return newConversion("Type definition error: [simple type, class "+t.Class+"]", jerr)
	}
	return newNotReadable("JSON parse error: "+jerr.Original, jerr)
}
