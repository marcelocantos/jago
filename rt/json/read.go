// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// The readers below follow jackson-databind's deserializers
// (BeanDeserializer, CollectionDeserializer, MapDeserializer, the
// number deserializers in StdDeserializer and NumberDeserializers) in
// the order they consume tokens and the points at which they wrap an
// exception with a path element. Both are visible in the messages.

// Read parses data as type t the way the mapper's
// ObjectReader.readValue does behind Spring's converter. A failure
// Jackson would report is an *Error.
func (m *Mapper) Read(t *Type, data []byte) (v any, err error) {
	if t.Unreadable != nil {
		return nil, t.Unreadable
	}
	if utf16Input(data) {
		return nil, ErrEncoding
	}
	defer func() {
		if r := recover(); r == ErrInvalidMemberName || r == ErrCreatorFallback || r == ErrExtendedYear {
			v, err = nil, r.(error)
		} else if e, ok := r.(error); ok {
			// A JDK constructor that still throws is a conversion
			// failure, not a panic out of Read.
			v, err = nil, &Error{
				Class: ClassInvalidFormat, TargetType: t.Java,
				Original:  fmt.Sprintf("Cannot deserialize value of type `%s`: %s", t.Java, e.Error()),
				RootClass: "java.time.DateTimeException", RootMessage: e.Error(),
			}
		} else if r != nil {
			panic(r)
		}
	}()
	r := &reader{m: m, p: newParser(data, m.limits)}
	if m.cfg.ByteOffsetLocations {
		r.p.offsets = &offsets{rowStarts: []int{r.p.rowStart}}
	}
	tok, perr := r.p.nextToken()
	if perr != nil {
		return nil, perr
	}
	if tok == tkNone {
		return nil, &Error{Class: ClassMismatched, Original: "No content to map due to end-of-input", Line: 1, TargetType: t.Java, offsets: r.p.offsets}
	}
	var rerr *Error
	if tok == tkNull {
		v, rerr = r.nullValue(t)
	} else {
		v, rerr = r.read(t, t.Format)
	}
	if rerr != nil {
		return nil, rerr
	}
	if m.cfg.FailOnTrailingTokens {
		tok, perr := r.p.nextToken()
		if perr != nil {
			return nil, perr
		}
		if tok != tkNone {
			return nil, r.at(&Error{Class: ClassMismatched, TargetType: t.Java, Original: fmt.Sprintf(
				"Trailing token (`JsonToken.%s`) found after value (bound as `%s`): not allowed as per `DeserializationFeature.FAIL_ON_TRAILING_TOKENS`", tok, t.Java)})
		}
	}
	return v, nil
}

// ErrInvalidMemberName reports input with a byte that is not UTF-8 inside
// a member name: Jackson reads on (it decodes the name later, from the
// symbol table), and the location of whatever it then reports is counted
// differently from here (found by the generated inputs). The pack
// refuses it by name.
var ErrInvalidMemberName = errors.New("json: not implemented: a byte that is not UTF-8 inside a member name")

// ErrCreatorFallback reports a creator property that comes again after the
// instance was built. Jackson 2 stores it through a field it infers for the
// property (a private final field of a class, not a record's), which the
// witness dump does not record; the pack refuses it by name where it cannot
// tell. Jackson 3 never has that field and reports a definition error.
var ErrCreatorFallback = errors.New("json: not implemented: a creator property repeated after the instance was built (Jackson 2 may set it through a field the witness dump does not record; Jackson 3.1 reads it, and a record takes the later value)")

// ErrEncoding reports input that Jackson's encoding detection would
// read as UTF-16 or UTF-32. This package reads UTF-8 only.
var ErrEncoding = errors.New("json: not implemented: input that is not UTF-8 (Jackson would detect UTF-16 or UTF-32 here)")

type reader struct {
	m *Mapper
	p *parser
}

// ---- error construction (DeserializationContext)

func (r *reader) at(e *Error) *Error {
	e.Line, e.Column = r.p.tokenLocation()
	e.offsets = r.p.offsets
	return e
}

func (r *reader) mismatchMsg(t *Type, msg string) *Error {
	return r.at(&Error{Class: ClassMismatched, Original: msg, TargetType: t.Java})
}

// unexpectedToken is handleUnexpectedToken.
func (r *reader) unexpectedToken(t *Type) *Error {
	tok := r.p.cur
	return r.mismatchMsg(t, fmt.Sprintf("Cannot deserialize value of type `%s` from %s (token `JsonToken.%s`)", t.Java, tok.shape(), tok))
}

const maxErrorStrLen = 500

func descText(s string) string {
	u := []rune(s)
	if len(u) > maxErrorStrLen {
		return string(u[:maxErrorStrLen]) + "]...[" + string(u[len(u)-maxErrorStrLen:])
	}
	return s
}

// weirdString is handleWeirdStringValue.
func (r *reader) weirdString(t *Type, text, msg string) *Error {
	return r.at(&Error{Class: ClassInvalidFormat, TargetType: t.Java,
		Original: fmt.Sprintf("Cannot deserialize value of type `%s` from String \"%s\": %s", t.Java, descText(text), msg)})
}

// weirdNumber is handleWeirdNumberValue.
func (r *reader) weirdNumber(t *Type, number, msg string) *Error {
	return r.at(&Error{Class: ClassInvalidFormat, TargetType: t.Java,
		Original: fmt.Sprintf("Cannot deserialize value of type `%s` from number %s: %s", t.Java, number, msg)})
}

// coercionFail is _checkCoercionFail for an empty or blank String.
func (r *reader) coercionFail(t *Type) *Error {
	target := "`" + t.Class + "` value"
	switch t.Kind {
	case KindCollection, KindMap, KindArray, KindByteArray, KindCharArray:
		target = "element of `" + t.Class + "`"
	}
	return r.at(&Error{Class: ClassInvalidFormat, TargetType: t.Java,
		Original: "Cannot coerce empty String (\"\") to " + target + " (but could if coercion was enabled using `CoercionConfig`)"})
}

// missingInstantiator is handleMissingInstantiator for a class with at
// least one creator; without one (arrays) it is a definition error.
func (r *reader) missingInstantiator(t *Type, msg string) *Error {
	switch t.Kind {
	case KindArray, KindByteArray, KindCharArray:
		return r.at(&Error{Class: ClassDefinition, TargetType: t.Java,
			Original: fmt.Sprintf("Cannot construct instance of `%s`: %s", t.Class, msg)})
	}
	return r.mismatchMsg(t, fmt.Sprintf("Cannot construct instance of `%s` (although at least one Creator exists): %s", t.Class, msg))
}

// javaTrim is String.trim.
func javaTrim(s string) string {
	return strings.TrimFunc(s, func(c rune) bool { return c <= ' ' })
}

func isBlank(s string) bool { return javaTrim(s) == "" }

// ---- null

// primitive reports whether t is a Java primitive type.
func (t *Type) primitive() bool {
	switch t.Kind {
	case KindBool, KindByte, KindShort, KindChar, KindInt, KindLong, KindFloat, KindDouble:
		return !t.Boxed
	}
	return false
}

func zero(t *Type) any {
	switch t.Kind {
	case KindBool:
		return false
	case KindByte:
		return int8(0)
	case KindShort:
		return int16(0)
	case KindChar:
		return uint16(0)
	case KindInt:
		return int32(0)
	case KindLong:
		return int64(0)
	case KindFloat:
		return float32(0)
	case KindDouble:
		return float64(0)
	}
	return nil
}

// nullValue is JsonDeserializer.getNullValue: what a JSON null (or a
// String coerced to null) becomes.
func (r *reader) nullValue(t *Type) (any, *Error) {
	if t.primitive() {
		if r.m.cfg.FailOnNullForPrimitives {
			return nil, r.mismatchMsg(t, fmt.Sprintf("Cannot map `null` into type `%s` (set DeserializationConfig.DeserializationFeature.FAIL_ON_NULL_FOR_PRIMITIVES to 'false' to allow)", t.Java))
		}
		return zero(t), nil
	}
	if t.Kind == KindOptional {
		return r.m.jdk.NewOptional(nil, false), nil
	}
	return nil, nil
}

// emptyNull is what an empty or blank String becomes for a scalar: null,
// which a primitive refuses under FAIL_ON_NULL_FOR_PRIMITIVES
// (_verifyNullForPrimitive).
func (r *reader) emptyNull(t *Type) (any, *Error) {
	if t.primitive() && r.m.cfg.FailOnNullForPrimitives && t.Kind != KindChar {
		return nil, r.mismatchMsg(t, fmt.Sprintf("Cannot coerce `null` to `%s` value (disable `DeserializationFeature.FAIL_ON_NULL_FOR_PRIMITIVES` to allow)", t.Java))
	}
	return r.nullValue(t)
}

// textualNull is the "null" String for a primitive (_verifyNullForPrimitiveCoercion).
func (r *reader) textualNull(t *Type, text string) (any, *Error) {
	if t.primitive() && r.m.cfg.FailOnNullForPrimitives {
		if t.Kind == KindChar {
			return r.nullValue(t)
		}
		return nil, r.mismatchMsg(t, fmt.Sprintf("Cannot coerce String \"null\" to Null value as `%s` value (disable `DeserializationFeature.FAIL_ON_NULL_FOR_PRIMITIVES` to allow)", t.Java))
	}
	if t.primitive() {
		return zero(t), nil
	}
	return nil, nil
}

// readOrNull reads the current token, which may be null.
func (r *reader) readOrNull(t *Type, f *Format) (any, *Error) {
	if r.p.cur == tkNull {
		return r.nullValue(t)
	}
	return r.read(t, f)
}

func box[T any](v T, boxed bool) any {
	if boxed {
		return &v
	}
	return v
}

// read deserializes the value at the current (non-null) token.
func (r *reader) read(t *Type, f *Format) (any, *Error) {
	switch t.Kind {
	case KindString:
		return r.readString(t)
	case KindBool:
		return r.readBool(t)
	case KindByte, KindShort, KindInt, KindLong:
		return r.readInteger(t)
	case KindChar:
		return r.readChar(t)
	case KindFloat, KindDouble:
		return r.readFloating(t)
	case KindBigInteger:
		return r.readBigInteger(t)
	case KindBigDecimal:
		return r.readBigDecimal(t)
	case KindEnum:
		return r.readEnum(t)
	case KindBean:
		return r.readBean(t)
	case KindCollection:
		return r.readCollection(t)
	case KindArray:
		return r.readArray(t)
	case KindByteArray:
		return r.readByteArray(t)
	case KindCharArray:
		return r.readCharArray(t)
	case KindMap:
		return r.readMap(t)
	case KindOptional:
		inner, err := r.readOrNull(t.Elem, f)
		if err != nil {
			return nil, err
		}
		return r.m.jdk.NewOptional(inner, true), nil
	case KindObject:
		return r.readUntyped()
	case KindLocalDate, KindLocalTime, KindLocalDateTime, KindInstant, KindOffsetDateTime, KindZonedDateTime, KindDate, KindDuration:
		return r.readTemporal(t, f)
	case KindUUID:
		return r.readUUID(t)
	}
	return nil, r.at(&Error{Class: ClassDefinition, NotImplemented: true, Original: "json: not implemented: reading type " + t.Java})
}

// ---- scalars

// readString is StringDeserializer: other scalars are taken as their text.
func (r *reader) readString(t *Type) (any, *Error) {
	p := r.p
	switch p.cur {
	case tkString:
		s, err := p.text()
		if err != nil {
			return nil, err
		}
		return s, nil
	case tkInt, tkFloat, tkTrue, tkFalse:
		s, _ := p.text()
		return s, nil
	}
	return nil, r.unexpectedToken(t)
}

func (r *reader) readBool(t *Type) (any, *Error) {
	p := r.p
	var text string
	switch p.cur {
	case tkTrue:
		return box(true, t.Boxed), nil
	case tkFalse:
		return box(false, t.Boxed), nil
	case tkInt:
		if p.numberType() == numInt {
			v, err := p.intValue()
			if err != nil {
				return nil, err
			}
			return box(v != 0, t.Boxed), nil
		}
		return box(p.num != "0", t.Boxed), nil
	case tkString:
		s, err := p.text()
		if err != nil {
			return nil, err
		}
		text = s
	default:
		return nil, r.unexpectedToken(t)
	}
	if isBlank(text) {
		return r.emptyNull(t)
	}
	text = javaTrim(text)
	switch text {
	case "true", "True", "TRUE":
		return box(true, t.Boxed), nil
	case "false", "False", "FALSE":
		return box(false, t.Boxed), nil
	case "null":
		return r.textualNull(t, text)
	}
	if t.Boxed {
		return nil, r.weirdString(t, text, "only \"true\" or \"false\" recognized")
	}
	return nil, r.weirdString(t, text, "only \"true\"/\"True\"/\"TRUE\" or \"false\"/\"False\"/\"FALSE\" recognized")
}

func (r *reader) rangeError(what string) *Error {
	return r.p.errCur(ClassInputCoercion, fmt.Sprintf("Numeric value (%s) out of range of Java %s", r.p.num, what))
}

func (r *reader) readInteger(t *Type) (any, *Error) {
	p := r.p
	var text string
	switch p.cur {
	case tkInt, tkFloat:
		switch t.Kind {
		case KindLong:
			v, err := p.longValue()
			if err != nil {
				return nil, err
			}
			return box(v, t.Boxed), nil
		case KindInt:
			v, err := p.intValue()
			if err != nil {
				return nil, err
			}
			return box(v, t.Boxed), nil
		case KindShort:
			v, err := p.intValue()
			if err != nil {
				return nil, err
			}
			if v < math.MinInt16 || v > math.MaxInt16 {
				return nil, r.rangeError("short")
			}
			return box(int16(v), t.Boxed), nil
		default:
			v, err := p.intValue()
			if err != nil {
				return nil, err
			}
			// JsonParser.getByteValue accepts unsigned bytes too.
			if v < math.MinInt8 || v > 255 {
				return nil, r.rangeError("byte")
			}
			return box(int8(v), t.Boxed), nil
		}
	case tkString:
		s, err := p.text()
		if err != nil {
			return nil, err
		}
		text = s
	default:
		return nil, r.unexpectedToken(t)
	}
	if isBlank(text) {
		return r.emptyNull(t)
	}
	text = javaTrim(text)
	if text == "null" {
		return r.textualNull(t, text)
	}
	switch t.Kind {
	case KindInt:
		v, ok := parseJavaInt(text, 64)
		if !ok {
			return nil, r.weirdString(t, text, fmt.Sprintf("not a valid `%s` value", t.Java))
		}
		if v < math.MinInt32 || v > math.MaxInt32 {
			return nil, r.weirdString(t, text, overflowText(text, t))
		}
		return box(int32(v), t.Boxed), nil
	case KindLong:
		v, ok := parseJavaInt(text, 64)
		if !ok {
			return nil, r.weirdString(t, text, fmt.Sprintf("not a valid `%s` value", t.Java))
		}
		return box(v, t.Boxed), nil
	case KindShort:
		v, ok := parseJavaInt(text, 32)
		if !ok {
			if t.Boxed {
				return nil, r.weirdString(t, text, "not a valid Short value")
			}
			return nil, r.weirdString(t, text, "not a valid `short` value")
		}
		if v < math.MinInt16 || v > math.MaxInt16 {
			return nil, r.weirdString(t, text, "overflow, value cannot be represented as 16-bit value")
		}
		return box(int16(v), t.Boxed), nil
	}
	v, ok := parseJavaInt(text, 32)
	if !ok {
		if t.Boxed {
			return nil, r.weirdString(t, text, "not a valid Byte value")
		}
		return nil, r.weirdString(t, text, "not a valid `byte` value")
	}
	if v < math.MinInt8 || v > 255 {
		return nil, r.weirdString(t, text, "overflow, value cannot be represented as 8-bit value")
	}
	return box(int8(v), t.Boxed), nil
}

// overflowText is the int overflow message, whose range is printed
// without a space after the dash.
func overflowText(text string, t *Type) string {
	name := "int"
	if t.Boxed {
		name = "`java.lang.Integer`"
	}
	return fmt.Sprintf("Overflow: numeric value (%s) out of range of %s (%d -%d)", text, name, math.MinInt32, math.MaxInt32)
}

func (r *reader) readChar(t *Type) (any, *Error) {
	p := r.p
	var text string
	switch p.cur {
	case tkInt:
		v, err := p.intValue()
		if err != nil {
			return nil, err
		}
		if v >= 0 && v <= 0xFFFF {
			return box(uint16(v), t.Boxed), nil
		}
		return nil, r.weirdNumber(t, strconv.Itoa(int(v)), "value outside valid Character range (0x0000 - 0xFFFF)")
	case tkString:
		s, err := p.text()
		if err != nil {
			return nil, err
		}
		text = s
	default:
		return nil, r.unexpectedToken(t)
	}
	if u := utf16Units(text); len(u) == 1 {
		return box(u[0], t.Boxed), nil
	}
	if isBlank(text) {
		return r.emptyNull(t)
	}
	text = javaTrim(text)
	if text == "null" {
		return r.textualNull(t, text)
	}
	return nil, r.weirdString(t, text, "Expected either Integer value code or 1-character String")
}

// utf16Units returns the UTF-16 code units of a Java String held as WTF-8.
func utf16Units(s string) []uint16 {
	out := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c < 0x80:
			out = append(out, uint16(c))
			i++
		case c == 0xED && i+2 < len(s) && s[i+1] >= 0xA0 && s[i+1] <= 0xBF:
			out = append(out, uint16(c&0x0F)<<12|uint16(s[i+1]&0x3F)<<6|uint16(s[i+2]&0x3F))
			i += 3
		default:
			rs := []rune(s[i:])
			rn := rs[0]
			n := len(string(rn))
			if rn >= 0x10000 {
				rn -= 0x10000
				out = append(out, uint16(0xD800+(rn>>10)), uint16(0xDC00+(rn&0x3FF)))
			} else {
				out = append(out, uint16(rn))
			}
			i += n
		}
	}
	return out
}

func (r *reader) readFloating(t *Type) (any, *Error) {
	p := r.p
	double := t.Kind == KindDouble
	result := func(f float64) any {
		if double {
			return box(f, t.Boxed)
		}
		return box(float32(f), t.Boxed)
	}
	var text string
	switch p.cur {
	case tkInt, tkFloat:
		if double {
			f, err := p.doubleValue()
			if err != nil {
				return nil, err
			}
			return result(f), nil
		}
		f, err := p.floatValue()
		if err != nil {
			return nil, err
		}
		return box(f, t.Boxed), nil
	case tkString:
		s, err := p.text()
		if err != nil {
			return nil, err
		}
		text = s
	default:
		return nil, r.unexpectedToken(t)
	}
	if r.m.cfg.Jackson == 3 && !r.m.cfg.Jackson31 && text == "+INF" {
		// Jackson 3 no longer takes the signed short form.
		text = "+INF "
	}
	switch text {
	case "Infinity", "INF", "+Infinity", "+INF":
		return result(math.Inf(1)), nil
	case "-Infinity", "-INF":
		return result(math.Inf(-1)), nil
	case "NaN":
		return result(math.NaN()), nil
	}
	if isBlank(text) {
		return r.emptyNull(t)
	}
	text = javaTrim(text)
	if text == "null" {
		return r.textualNull(t, text)
	}
	bits := 64
	if !double {
		bits = 32
	}
	f, ok := parseJavaDouble(text, bits)
	if (!double || t.Boxed || r.m.cfg.Jackson31) && !looksLikeNumber(text) {
		// Every floating deserializer but the one for primitive double
		// checks NumberInput.looksLikeValidNumber first; that one hands
		// the text to Double.parseDouble.
		ok = false
	}
	if !ok {
		switch {
		case double && !t.Boxed:
			return nil, r.weirdString(t, text, "not a valid `double` value (as String to convert)")
		case double:
			return nil, r.weirdString(t, text, "not a valid `Double` value")
		case !t.Boxed:
			return nil, r.weirdString(t, text, "not a valid `float` value")
		}
		return nil, r.weirdString(t, text, "not a valid `Float` value")
	}
	return result(f), nil
}

func (r *reader) readBigInteger(t *Type) (any, *Error) {
	p := r.p
	var text string
	switch p.cur {
	case tkInt:
		v, err := p.bigIntegerValue()
		if err != nil {
			return nil, err
		}
		return r.m.jdk.BigInteger.Make(v), nil
	case tkFloat:
		d, err := p.decimalValue()
		if err != nil {
			return nil, err
		}
		if d.Scale > 100000 || d.Scale < -100000 {
			return nil, p.errCur(ClassStreamConstrain, fmt.Sprintf("BigDecimal scale (%d) magnitude exceeds the maximum allowed (%d)", d.Scale, 100000))
		}
		return r.m.jdk.BigInteger.Make(d.BigInt()), nil
	case tkString:
		s, err := p.text()
		if err != nil {
			return nil, err
		}
		text = s
	default:
		return nil, r.unexpectedToken(t)
	}
	if isBlank(text) {
		return nil, nil
	}
	text = javaTrim(text)
	if text == "null" {
		return nil, nil
	}
	if validBigInteger(text) {
		v, _ := new(big.Int).SetString(strings.TrimPrefix(text, "+"), 10)
		return r.m.jdk.BigInteger.Make(v), nil
	}
	return nil, r.weirdString(t, text, "not a valid representation")
}

// looksLikeNumber is NumberInput.looksLikeValidNumber:
// [+-]?[0-9]*[.]?[0-9]+([eE][+-]?[0-9]+)? or [+-]?[0-9]+[.]
func looksLikeNumber(s string) bool {
	if len(s) == 1 {
		return s[0] >= '0' && s[0] <= '9'
	}
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	intDigits := i - start
	if i == len(s)-1 && s[i] == '.' && intDigits > 0 {
		return true
	}
	fracDigits := 0
	if i < len(s) && s[i] == '.' {
		i++
		fs := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		fracDigits = i - fs
		if fracDigits == 0 {
			return false
		}
	} else if intDigits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		es := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == es {
			return false
		}
	}
	return i == len(s)
}

func validBigInteger(s string) bool {
	if s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (r *reader) readBigDecimal(t *Type) (any, *Error) {
	p := r.p
	var text string
	switch p.cur {
	case tkInt, tkFloat:
		d, err := p.decimalValue()
		if err != nil {
			return nil, err
		}
		return r.m.jdk.BigDecimal.Make(d), nil
	case tkString:
		s, err := p.text()
		if err != nil {
			return nil, err
		}
		text = s
	default:
		return nil, r.unexpectedToken(t)
	}
	if isBlank(text) {
		return nil, nil
	}
	text = javaTrim(text)
	if text == "null" {
		return nil, nil
	}
	d, ok := ParseDecimal(text)
	if !ok {
		return nil, r.weirdString(t, text, "not a valid representation")
	}
	return r.m.jdk.BigDecimal.Make(d), nil
}

func (r *reader) readUUID(t *Type) (any, *Error) {
	p := r.p
	var text string
	switch p.cur {
	case tkString, tkInt, tkFloat, tkTrue, tkFalse:
		s, err := p.text()
		if err != nil {
			return nil, err
		}
		text = s
	default:
		return nil, r.unexpectedToken(t)
	}
	if text == "" {
		return nil, nil
	}
	text = javaTrim(text)
	if text == "" {
		return nil, nil
	}
	bad := func() (any, *Error) {
		return nil, r.weirdString(t, text, "UUID has to be represented by standard 36-char representation")
	}
	var u [16]byte
	if len(text) != 36 {
		if len(text) == 24 {
			raw, err := decodeBase64Text(text)
			if err != "" {
				return nil, r.weirdString(t, text, "not a valid textual representation, problem: "+err)
			}
			if len(raw) != 16 {
				return nil, r.at(&Error{Class: ClassInvalidFormat, TargetType: t.Java,
					Original: fmt.Sprintf("Can only construct UUIDs from byte[16]; got %d bytes", len(raw))})
			}
			copy(u[:], raw)
			return r.m.jdk.UUID.Make(u), nil
		}
		return bad()
	}
	if text[8] != '-' || text[13] != '-' || text[18] != '-' || text[23] != '-' {
		return bad()
	}
	j := 0
	for i := 0; i < 36; {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			i++
			continue
		}
		hi, ok1 := hexVal(text[i])
		lo, ok2 := hexVal(text[i+1])
		if !ok1 || !ok2 {
			c := text[i]
			if ok1 {
				c = text[i+1]
			}
			return nil, r.weirdString(t, text, fmt.Sprintf("Non-hex character '%c' (value 0x%x), not valid for UUID String", c, c))
		}
		u[j] = hi<<4 | lo
		j++
		i += 2
	}
	return r.m.jdk.UUID.Make(u), nil
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// ---- enums

func (e *Enum) find(names []EnumName, text string, insensitive bool) *EnumConstant {
	for i := range names {
		if names[i].Text == text {
			return names[i].Constant
		}
	}
	if insensitive {
		for i := range names {
			if strings.EqualFold(names[i].Text, text) {
				return names[i].Constant
			}
		}
	}
	return nil
}

func enumKeys(names []EnumName) string {
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = n.Text
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func (r *reader) readEnum(t *Type) (any, *Error) {
	p := r.p
	e := t.Enum
	if e.Factory != nil {
		if !p.cur.scalar() {
			if p.cur == tkStartArray {
				return nil, r.mismatchMsg(t, fmt.Sprintf("Input mismatch reading Enum `%s`: properties-based `@JsonCreator` (%s) expects String Value, got %s (`JsonToken.%s`)",
					t.Java, e.FactoryDesc, p.cur.shape(), p.cur))
			}
			return nil, r.unexpectedToken(t)
		}
		text, err := p.text()
		if err != nil {
			return nil, err
		}
		return r.call(t, func() any { return e.Factory(text) })
	}
	numeric := false
	for _, c := range e.Constants {
		if len(c.JSON) > 0 && c.JSON[0] != '"' {
			numeric = true
		}
	}
	switch p.cur {
	case tkString:
		text, err := p.text()
		if err != nil {
			return nil, err
		}
		return r.enumFromString(t, text, numeric)
	case tkInt:
		if numeric {
			return r.enumFromString(t, p.num, numeric)
		}
		index, err := p.intValue()
		if err != nil {
			return nil, err
		}
		if index >= 0 && int(index) < len(e.Constants) {
			return e.Constants[index].Value, nil
		}
		return nil, r.weirdNumber(t, strconv.Itoa(int(index)), fmt.Sprintf("index value outside legal index range [0..%d]", len(e.Constants)-1))
	}
	return nil, r.unexpectedToken(t)
}

func (r *reader) enumFromString(t *Type, text string, numeric bool) (any, *Error) {
	e := t.Enum
	if c := e.find(e.Accept, text, false); c != nil {
		return c.Value, nil
	}
	name := javaTrim(text)
	if name != text {
		if c := e.find(e.Accept, name, false); c != nil {
			return c.Value, nil
		}
	}
	if name == "" {
		return nil, r.coercionFail(t)
	}
	if e.CaseInsensitive {
		if c := e.find(e.Accept, name, true); c != nil {
			return c.Value, nil
		}
	}
	if !numeric {
		if c := name[0]; c >= '0' && c <= '9' && !(c == '0' && len(name) > 1) {
			if index, ok := parseJavaInt(name, 32); ok && index >= 0 && int(index) < len(e.Constants) {
				return e.Constants[index].Value, nil
			}
		}
	}
	return nil, r.weirdString(t, name, "not one of the values accepted for Enum class: "+enumKeys(e.Accept))
}

// call runs application code (a creator or factory) and turns a Java
// throwable it raises into Jackson's ValueInstantiationException.
func (r *reader) call(t *Type, f func() any) (v any, err *Error) {
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}
		thrown := r.m.jdk.Thrown
		if thrown == nil {
			panic(rec)
		}
		msg, has, class, ok := thrown(rec)
		if !ok {
			panic(rec)
		}
		if !has {
			msg = "`" + class + "`"
		}
		err = r.at(&Error{Class: ClassInstantiation, TargetType: t.Java, Cause: rec,
			Original: fmt.Sprintf("Cannot construct instance of `%s`, problem: %s", t.Class, msg)})
	}()
	return f(), nil
}

// ---- beans

func (b *Bean) find(name string) *Setter {
	if b.lookup == nil {
		lookup := make(map[string]*Setter, len(b.Setters))
		for _, s := range b.Setters {
			for _, n := range append([]string{s.Name}, s.Aliases...) {
				if b.CaseInsensitive {
					n = strings.ToLower(n)
				}
				if _, dup := lookup[n]; !dup {
					lookup[n] = s
				}
			}
		}
		b.lookup = lookup
	}
	if b.CaseInsensitive {
		name = strings.ToLower(name)
	}
	return b.lookup[name]
}

func (b *Bean) ignored(name string) bool {
	for _, n := range b.Ignored {
		if n == name {
			return true
		}
	}
	return false
}

func (r *reader) readBean(t *Type) (any, *Error) {
	p := r.p
	b := t.Bean
	switch p.cur {
	case tkStartObject:
		if _, err := p.nextToken(); err != nil {
			return nil, err
		}
	case tkFieldName, tkEndObject:
	case tkString:
		text, err := p.text()
		if err != nil {
			return nil, err
		}
		if isBlank(text) {
			return nil, r.coercionFail(t)
		}
		return nil, r.missingInstantiator(t, fmt.Sprintf("no String-argument constructor/factory method to deserialize from String value ('%s')", javaTrim(text)))
	case tkInt:
		switch p.numberType() {
		case numInt:
			return nil, r.missingInstantiator(t, fmt.Sprintf("no int/Int-argument constructor/factory method to deserialize from Number value (%s)", integerText(p.num)))
		case numLong:
			return nil, r.missingInstantiator(t, fmt.Sprintf("no long/Long-argument constructor/factory method to deserialize from Number value (%s)", integerText(p.num)))
		}
		return nil, r.missingInstantiator(t, fmt.Sprintf("no BigInteger-argument constructor/factory method to deserialize from Number value (%s)", integerText(p.num)))
	case tkFloat:
		f, err := p.doubleValue()
		if err != nil {
			return nil, err
		}
		return nil, r.missingInstantiator(t, fmt.Sprintf("no double/Double-argument constructor/factory method to deserialize from Number value (%s)", FormatDouble(f)))
	case tkTrue, tkFalse:
		return nil, r.missingInstantiator(t, fmt.Sprintf("no boolean/Boolean-argument constructor/factory method to deserialize from boolean value (%t)", p.cur == tkTrue))
	default:
		return nil, r.unexpectedToken(t)
	}
	if b.Creator != nil {
		return r.readWithCreator(t)
	}
	bean := b.New()
	return bean, r.bindProperties(t, bean)
}

// bindProperties is the loop of BeanDeserializer.vanillaDeserialize:
// the current token is the first FIELD_NAME or the END_OBJECT.
func (r *reader) bindProperties(t *Type, bean any) *Error {
	p := r.p
	b := t.Bean
	for p.cur == tkFieldName {
		name := p.name
		if _, err := p.nextToken(); err != nil {
			return err
		}
		if s := b.find(name); s != nil && s.Set != nil {
			v, err := r.readProperty(t, s, name)
			if err != nil {
				return err
			}
			if err := r.set(t, s, name, bean, v); err != nil {
				return err
			}
		} else if s != nil && s.CreatorIndex >= 0 && (r.m.cfg.Jackson != 3 || r.m.cfg.Jackson31) {
			panic(ErrCreatorFallback)
		} else if s != nil && s.CreatorIndex >= 0 {
			// Jackson 3: a creator property that comes again after the
			// instance was made has no setter or field to go to
			// (CreatorProperty._verifySetter).
			e := &Error{Class: ClassDefinition, TargetType: t.Java,
				Original: fmt.Sprintf("No fallback setter/field defined for creator property '%s' (of `%s`)", name, b.Class)}
			e.Path = []Ref{{From: b.Class, Field: name}}
			return e
		} else if err := r.unknownProperty(t, name); err != nil {
			return err
		}
		if _, err := p.nextToken(); err != nil {
			return err
		}
	}
	return nil
}

// readProperty reads a property's value, wrapping a failure with the
// property's path element.
func (r *reader) readProperty(t *Type, s *Setter, name string) (any, *Error) {
	v, err := r.readOrNull(s.Type, s.Format)
	if err != nil {
		// The path names the property as the input spelled it (an alias,
		// or a case variant), as BeanDeserializer.wrapAndThrow does.
		return nil, err.wrap(Ref{From: t.Bean.Class, Field: name})
	}
	return v, nil
}

func (r *reader) set(t *Type, s *Setter, name string, bean, v any) (err *Error) {
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}
		thrown := r.m.jdk.Thrown
		if thrown == nil {
			panic(rec)
		}
		msg, has, class, ok := thrown(rec)
		if !ok {
			panic(rec)
		}
		if !has {
			msg = "(was " + class + ")"
		}
		err = (&Error{Class: ClassMapping, Original: msg, Cause: rec}).wrap(Ref{From: t.Bean.Class, Field: name})
	}()
	s.Set(bean, v)
	return nil
}

func (r *reader) knownProperties(t *Type) string {
	names := make([]string, 0, len(t.Bean.Setters))
	for _, s := range t.Bean.Setters {
		names = append(names, s.Name)
	}
	if len(names) == 1 {
		return " (one known property: \"" + names[0] + "\")"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, " (%d known properties: ", len(names))
	for i, n := range names {
		sb.WriteString("\"" + n + "\"")
		if sb.Len() > 1000 {
			sb.WriteString(" [truncated]")
			break
		}
		if i < len(names)-1 {
			sb.WriteString(", ")
		}
	}
	sb.WriteString(")")
	return sb.String()
}

// unknownProperty handles a property with no setter: the current token
// is its value.
func (r *reader) unknownProperty(t *Type, name string) *Error {
	b := t.Bean
	if b.ignored(name) || b.IgnoreUnknown || !r.m.cfg.FailOnUnknownProperties {
		return r.p.skipChildren()
	}
	e := r.p.errCur(ClassUnrecognized, fmt.Sprintf("Unrecognized field \"%s\" (class %s), not marked as ignorable", name, b.Class))
	e.Suffix = r.knownProperties(t)
	e.Path = []Ref{{From: b.Class, Field: name}}
	return e
}

// readWithCreator is BeanDeserializer._deserializeUsingPropertyBased.
func (r *reader) readWithCreator(t *Type) (any, *Error) {
	p := r.p
	b := t.Bean
	args := make([]any, len(b.Params))
	seen := make([]bool, len(b.Params))
	needed := len(b.Params)
	type buffered struct {
		s    *Setter
		name string
		v    any
	}
	var pending []buffered
	unknown := ""
	build := func() (any, *Error) {
		for i, s := range b.Params {
			if seen[i] {
				continue
			}
			if s.Required {
				e := r.mismatchMsg(s.Type, fmt.Sprintf("Missing required creator property '%s' (index %d)", s.Name, i))
				e.Path = []Ref{{From: b.Class, Field: s.Name}}
				return nil, e
			}
			absent, err := r.nullValue(s.Type)
			if err != nil {
				err.Path = []Ref{{From: b.Class, Field: s.Name}}
				return nil, err
			}
			if s.Type.Kind == KindOptional {
				// An absent Optional parameter is null, not empty.
				absent = nil
			}
			args[i] = absent
		}
		bean, err := r.call(t, func() any { return b.Creator(args) })
		if err != nil {
			return nil, err
		}
		if unknown != "" {
			// Properties seen before the instance existed were buffered;
			// they are reported once it does, at the parser's position then.
			e := r.p.errCur(ClassUnrecognized, fmt.Sprintf("Unrecognized field \"%s\" (class %s), not marked as ignorable", unknown, b.Class))
			e.Suffix = r.knownProperties(t)
			e.Path = []Ref{{From: b.Class, Field: unknown}}
			return nil, e
		}
		for _, pv := range pending {
			if err := r.set(t, pv.s, pv.name, bean, pv.v); err != nil {
				return nil, err
			}
		}
		return bean, nil
	}
	for p.cur == tkFieldName {
		name := p.name
		if _, err := p.nextToken(); err != nil {
			return nil, err
		}
		s := b.find(name)
		switch {
		case s != nil && s.CreatorIndex >= 0:
			v, err := r.readProperty(t, s, name)
			if err != nil {
				return nil, err
			}
			i := s.CreatorIndex
			args[i] = v
			if !seen[i] {
				seen[i] = true
				needed--
			}
			if needed == 0 {
				if _, err := p.nextToken(); err != nil {
					return nil, err
				}
				bean, err := build()
				if err != nil {
					return nil, err
				}
				return bean, r.bindProperties(t, bean)
			}
		case s != nil && s.Set != nil:
			v, err := r.readProperty(t, s, name)
			if err != nil {
				return nil, err
			}
			pending = append(pending, buffered{s, name, v})
		case b.ignored(name) || b.IgnoreUnknown || !r.m.cfg.FailOnUnknownProperties:
			if err := p.skipChildren(); err != nil {
				return nil, err
			}
		default:
			if unknown == "" {
				unknown = name
			}
			if err := p.skipChildren(); err != nil {
				return nil, err
			}
		}
		if _, err := p.nextToken(); err != nil {
			return nil, err
		}
	}
	return build()
}

// ---- collections, arrays and maps

func (r *reader) readCollection(t *Type) (any, *Error) {
	p := r.p
	jdk := r.m.jdk
	if p.cur != tkStartArray {
		return r.collectionFromNonArray(t)
	}
	coll := jdk.NewCollection(t.Class)
	ref := func() Ref { return Ref{From: t.Class, Index: len(jdk.Elements(coll)), IsIndex: true} }
	if t.StringElements {
		// StringCollectionDeserializer: the whole loop is inside the try.
		for {
			tok, err := p.nextToken()
			if err != nil {
				return nil, err.wrap(ref())
			}
			if tok == tkEndArray {
				return coll, nil
			}
			v, err := r.readOrNull(t.Elem, nil)
			if err != nil {
				return nil, err.wrap(ref())
			}
			jdk.Add(coll, v)
		}
	}
	for {
		tok, err := p.nextToken()
		if err != nil {
			return nil, err
		}
		if tok == tkEndArray {
			return coll, nil
		}
		v, err := r.readOrNull(t.Elem, nil)
		if err != nil {
			return nil, err.wrap(ref())
		}
		jdk.Add(coll, v)
	}
}

func (r *reader) collectionFromNonArray(t *Type) (any, *Error) {
	p := r.p
	jdk := r.m.jdk
	wrap := r.m.cfg.AcceptSingleValueAsArray
	if p.cur == tkString {
		text, err := p.text()
		if err != nil {
			return nil, err
		}
		if t.StringElements && !wrap {
			if isBlank(text) {
				return nil, r.coercionFail(t)
			}
			return nil, r.missingInstantiator(t, fmt.Sprintf("no String-argument constructor/factory method to deserialize from String value ('%s')", javaTrim(text)))
		}
	}
	if !wrap {
		return nil, r.unexpectedToken(t)
	}
	coll := jdk.NewCollection(t.Class)
	v, err := r.readOrNull(t.Elem, nil)
	if err != nil {
		// The path element names the collection for a collection of
		// Strings and the element's declared class otherwise.
		from := t.Elem.Declared
		if from == "" {
			from = t.Elem.Class
		}
		if t.StringElements {
			from = t.Class
		}
		return nil, err.wrap(Ref{From: from, Index: 0, IsIndex: true})
	}
	jdk.Add(coll, v)
	return coll, nil
}

func (r *reader) readArray(t *Type) (any, *Error) {
	p := r.p
	if p.cur != tkStartArray {
		if r.m.cfg.AcceptSingleValueAsArray {
			// The single value is the array's only element; no path
			// element is added for it.
			v, err := r.readOrNull(t.Elem, nil)
			if err != nil {
				return nil, err
			}
			return t.Array.Make([]any{v}), nil
		}
		if p.cur == tkString {
			text, err := p.text()
			if err != nil {
				return nil, err
			}
			if isBlank(text) {
				return nil, r.coercionFail(t)
			}
			return nil, r.missingInstantiator(t, fmt.Sprintf("no String-argument constructor/factory method to deserialize from String value ('%s')", javaTrim(text)))
		}
		return nil, r.unexpectedToken(t)
	}
	// Object arrays are accumulated in an Object[]; primitive arrays in
	// an array of the primitive type. The path element names that class.
	from := "java.lang.Object[]"
	if t.Elem.primitive() {
		from = t.Class
	}
	var elems []any
	for {
		tok, err := p.nextToken()
		if err != nil {
			return nil, err.wrap(Ref{From: from, Index: len(elems), IsIndex: true})
		}
		if tok == tkEndArray {
			return t.Array.Make(elems), nil
		}
		var v any
		if tok == tkNull && t.Elem.primitive() && r.m.cfg.FailOnNullForPrimitives {
			err = r.mismatchMsg(t, fmt.Sprintf("Cannot coerce `null` to element of `%s` (disable `DeserializationFeature.FAIL_ON_NULL_FOR_PRIMITIVES` to allow)", t.Class))
		} else {
			v, err = r.readOrNull(t.Elem, nil)
		}
		if err != nil {
			return nil, err.wrap(Ref{From: from, Index: len(elems), IsIndex: true})
		}
		elems = append(elems, v)
	}
}

func (r *reader) readCharArray(t *Type) (any, *Error) {
	p := r.p
	switch p.cur {
	case tkString:
		text, err := p.text()
		if err != nil {
			return nil, err
		}
		return utf16Units(text), nil
	case tkStartArray:
		var out []uint16
		for {
			tok, err := p.nextToken()
			if err != nil {
				return nil, err
			}
			if tok == tkEndArray {
				if out == nil {
					out = []uint16{}
				}
				return out, nil
			}
			var u []uint16
			switch tok {
			case tkString:
				text, err := p.text()
				if err != nil {
					return nil, err
				}
				u = utf16Units(text)
			case tkNull:
				if r.m.cfg.FailOnNullForPrimitives {
					return nil, r.mismatchMsg(t, "Cannot coerce `null` to element of `char[]` (disable `DeserializationFeature.FAIL_ON_NULL_FOR_PRIMITIVES` to allow)")
				}
				u = []uint16{0}
			default:
				return nil, r.unexpectedToken(&Type{Kind: KindChar, Java: "char"})
			}
			if len(u) != 1 {
				return nil, r.mismatchMsg(t, fmt.Sprintf("Cannot convert a JSON String of length %d into a char element of char array", len(u)))
			}
			out = append(out, u[0])
		}
	}
	return nil, r.unexpectedToken(t)
}

var byteElem = &Type{Kind: KindByte, Java: "byte", Class: "byte"}

func (r *reader) readByteArray(t *Type) (any, *Error) {
	p := r.p
	switch p.cur {
	case tkString:
		raw, rest, msg, err := p.binaryValue()
		if err != nil {
			return nil, err
		}
		if msg != "" {
			return nil, r.weirdString(t, rest, msg)
		}
		out := make([]int8, len(raw))
		for i, b := range raw {
			out[i] = int8(b)
		}
		return out, nil
	case tkStartArray:
		out := []int8{}
		for {
			tok, err := p.nextToken()
			if err != nil {
				return nil, err.wrap(Ref{From: "byte[]", Index: len(out), IsIndex: true})
			}
			if tok == tkEndArray {
				return out, nil
			}
			var v any
			if tok == tkNull && r.m.cfg.FailOnNullForPrimitives {
				err = r.mismatchMsg(t, "Cannot coerce `null` to element of `byte[]` (disable `DeserializationFeature.FAIL_ON_NULL_FOR_PRIMITIVES` to allow)")
			} else {
				v, err = r.readOrNull(byteElem, nil)
			}
			if err != nil {
				// The array deserializer's own type is the one a failed text
				// coercion names (PrimitiveArrayDeserializers: _valueClass).
				err.Original = strings.Replace(err.Original, "Cannot deserialize value of type `byte` from String", "Cannot deserialize value of type `byte[]` from String", 1)
				return nil, err.wrap(Ref{From: "byte[]", Index: len(out), IsIndex: true})
			}
			out = append(out, v.(int8))
		}
	}
	if r.m.cfg.AcceptSingleValueAsArray {
		if p.cur != tkInt {
			return nil, r.unexpectedToken(byteElem)
		}
		v, err := r.read(byteElem, nil)
		if err != nil {
			return nil, err
		}
		return []int8{v.(int8)}, nil
	}
	return nil, r.unexpectedToken(t)
}

func (r *reader) readMap(t *Type) (any, *Error) {
	p := r.p
	jdk := r.m.jdk
	switch p.cur {
	case tkStartObject:
		if _, err := p.nextToken(); err != nil {
			return nil, err
		}
	case tkFieldName, tkEndObject:
	case tkString:
		text, err := p.text()
		if err != nil {
			return nil, err
		}
		if isBlank(text) {
			return nil, r.coercionFail(t)
		}
		return nil, r.missingInstantiator(t, fmt.Sprintf("no String-argument constructor/factory method to deserialize from String value ('%s')", javaTrim(text)))
	default:
		return nil, r.unexpectedToken(t)
	}
	m := jdk.NewMap(t.Class)
	for p.cur == tkFieldName {
		name := p.name
		key, err := r.readKey(t.Key, name)
		if err != nil {
			return nil, err
		}
		if _, err := p.nextToken(); err != nil {
			return nil, err
		}
		v, err := r.readOrNull(t.Elem, nil)
		if err != nil {
			// MapDeserializer adds its key to mapping exceptions only;
			// a parser's exception passes through as it is.
			if err.mapping() {
				err = err.wrap(Ref{From: t.Class, Field: name})
			}
			return nil, err
		}
		jdk.Put(m, key, v)
		if _, err := p.nextToken(); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// weirdKey is handleWeirdKey.
func (r *reader) weirdKey(t *Type, key, msg string) *Error {
	return r.at(&Error{Class: ClassInvalidFormat, TargetType: t.Java,
		Original: fmt.Sprintf("Cannot deserialize Map key of type `%s` from String \"%s\": %s", t.Java, descText(key), msg)})
}

// readKey is KeyDeserializer.deserializeKey for the standard key types.
func (r *reader) readKey(t *Type, key string) (any, *Error) {
	problem := func(class, msg string) *Error {
		return r.weirdKey(t, key, fmt.Sprintf("not a valid representation, problem: (%s) %s", class, msg))
	}
	nfe := func() *Error {
		if key == "" {
			return problem("java.lang.StringIndexOutOfBoundsException", "Index 0 out of bounds for length 0")
		}
		return problem("java.lang.NumberFormatException", "For input string: \""+key+"\"")
	}
	switch t.Kind {
	case KindString, KindObject:
		return key, nil
	case KindInt:
		v, ok := parseJavaInt(key, 32)
		if !ok {
			return nil, nfe()
		}
		return box(int32(v), true), nil
	case KindLong:
		v, ok := parseJavaInt(key, 64)
		if !ok {
			return nil, nfe()
		}
		return box(v, true), nil
	case KindShort:
		v, ok := parseJavaInt(key, 32)
		if !ok {
			return nil, nfe()
		}
		if v < math.MinInt16 || v > math.MaxInt16 {
			return nil, r.weirdKey(t, key, "overflow, value cannot be represented as 16-bit value")
		}
		return box(int16(v), true), nil
	case KindByte:
		v, ok := parseJavaInt(key, 32)
		if !ok {
			return nil, nfe()
		}
		if v < math.MinInt8 || v > 255 {
			return nil, r.weirdKey(t, key, "overflow, value cannot be represented as 8-bit value")
		}
		return box(int8(v), true), nil
	case KindLocalDate:
		if key == "" {
			return nil, nil
		}
		res, derr := ISOLocalDate.Parse(key)
		if derr != nil {
			err := r.weirdKey(t, key, fmt.Sprintf("Failed to deserialize %s: (%s) %s", t.Class, derr.Class(), derr.Message))
			err.RootClass, err.RootMessage = derr.Class(), derr.Message
			return nil, err
		}
		return r.m.jdk.LocalDate.Make(res.Date), nil
	case KindEnum:
		e := t.Enum
		if c := e.find(e.KeyAccept, key, e.CaseInsensitive); c != nil {
			return c.Value, nil
		}
		inner := fmt.Sprintf("Cannot deserialize Map key of type `%s` from String \"%s\": not one of the values accepted for Enum class: %s", t.Java, descText(key), enumKeys(e.KeyAccept))
		return nil, problem(ClassInvalidFormat, inner)
	}
	return nil, r.at(&Error{Class: ClassDefinition, NotImplemented: true, Original: "json: not implemented: a map key of type " + t.Java})
}

// readUntyped is UntypedObjectDeserializer: what Jackson builds for
// java.lang.Object.
func (r *reader) readUntyped() (any, *Error) {
	p := r.p
	jdk := r.m.jdk
	switch p.cur {
	case tkStartObject:
		m := jdk.NewMap("java.util.LinkedHashMap")
		for {
			tok, err := p.nextToken()
			if err != nil {
				return nil, err
			}
			if tok != tkFieldName {
				return m, nil
			}
			name := p.name
			if _, err := p.nextToken(); err != nil {
				return nil, err
			}
			v, err := r.readUntypedOrNull()
			if err != nil {
				return nil, err
			}
			jdk.Put(m, name, v)
		}
	case tkStartArray:
		coll := jdk.NewCollection("java.util.ArrayList")
		for {
			tok, err := p.nextToken()
			if err != nil {
				return nil, err
			}
			if tok == tkEndArray {
				return coll, nil
			}
			v, err := r.readUntypedOrNull()
			if err != nil {
				return nil, err
			}
			jdk.Add(coll, v)
		}
	case tkString:
		s, err := p.text()
		if err != nil {
			return nil, err
		}
		return s, nil
	case tkInt:
		switch p.numberType() {
		case numInt:
			v, _ := p.intValue()
			return &v, nil
		case numLong:
			v, _ := p.longValue()
			return &v, nil
		}
		v, err := p.bigIntegerValue()
		if err != nil {
			return nil, err
		}
		return jdk.BigInteger.Make(v), nil
	case tkFloat:
		if r.m.cfg.UseBigDecimalForFloats {
			d, err := p.decimalValue()
			if err != nil {
				return nil, err
			}
			return jdk.BigDecimal.Make(d), nil
		}
		f, err := p.doubleValue()
		if err != nil {
			return nil, err
		}
		return &f, nil
	case tkTrue:
		v := true
		return &v, nil
	case tkFalse:
		v := false
		return &v, nil
	}
	return nil, r.unexpectedToken(ObjectType)
}

func (r *reader) readUntypedOrNull() (any, *Error) {
	if r.p.cur == tkNull {
		return nil, nil
	}
	return r.readUntyped()
}

// integerText is how an integer token prints as a number value: its
// digits, a minus sign only on a non-zero value.
func integerText(num string) string {
	if n, ok := new(big.Int).SetString(num, 10); ok {
		return n.String()
	}
	return num
}
