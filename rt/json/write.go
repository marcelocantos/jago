// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"encoding/base64"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"sort"
	"strconv"
	"unicode/utf8"
)

// Write returns the JSON text Jackson writes for v as type t.
func (m *Mapper) Write(t *Type, v any) (out []byte, err error) {
	if t.Unwritable != nil {
		return nil, t.Unwritable
	}
	w := &writer{m: m, content: m.cfg.DefaultContent}
	defer m.recoverThrown(func(msg string) { err = &WriteError{Class: ClassMapping, Message: msg, Partial: w.partial()} })
	if err := w.value(t, v, t.Format); err != nil {
		if we, ok := err.(*WriteError); ok && we.Partial == nil {
			we.Partial = w.partial()
		}
		return nil, err
	}
	return w.buf, nil
}

// recoverThrown turns a Java throwable escaping application code into
// Jackson's wrapped exception; any other panic continues.
func (m *Mapper) recoverThrown(report func(msg string)) {
	r := recover()
	if r == nil {
		return
	}
	if m.jdk.Thrown != nil {
		if msg, has, class, ok := m.jdk.Thrown(r); ok {
			if !has {
				msg = "`" + class + "`"
			}
			report(msg)
			return
		}
	}
	panic(r)
}

type writer struct {
	m   *Mapper
	buf []byte
	// scopes are the objects and arrays open at this moment, outermost
	// first: '{' and '['. Their number is the document's nesting depth.
	scopes []byte
	// nesting is DefaultPrettyPrinter's object nesting depth.
	nesting int
	// content is the inclusion rule for map values and Optional
	// contents in the current context.
	content Include
}

func (w *writer) str(s string) { w.buf = append(w.buf, s...) }

// line is the Jackson line the writer reproduces: 2 or 3.
func (w *writer) line() int {
	if w.m.cfg.Jackson == 3 {
		return 3
	}
	return 2
}

// partial is what Jackson's generator has written when a failure
// unwinds it: the text so far, and a closing character for every object
// and array still open (JsonGenerator.Feature.AUTO_CLOSE_JSON_CONTENT,
// which closes the generator on the way out). Tomcat has committed the
// response with that text once more than its output buffer has been
// written, and a 200 with this body is then the answer.
func (w *writer) partial() []byte {
	out := append([]byte{}, w.buf...)
	nesting := w.nesting
	for i := len(w.scopes) - 1; i >= 0; i-- {
		c := byte('}')
		if w.scopes[i] == '[' {
			c = ']'
		}
		if w.m.cfg.IndentOutput && c == '}' {
			nesting--
			out = append(out, '\n')
			for j := 0; j < nesting; j++ {
				out = append(out, ' ', ' ')
			}
		}
		out = append(out, c)
	}
	return out
}

// open starts an object or an array, within StreamWriteConstraints'
// maximum nesting depth (the same as the read limit).
func (w *writer) open(c byte) error {
	if depth := len(w.scopes) + 1; depth > w.m.limits.maxDepth {
		return &WriteError{Class: ClassMapping, Jackson: w.line(), Message: fmt.Sprintf("Document nesting depth (%d) exceeds the maximum allowed (%d, from `StreamWriteConstraints.getMaxNestingDepth()`)", depth, w.m.limits.maxDepth)}
	}
	w.scopes = append(w.scopes, c)
	return nil
}

func (w *writer) shut() { w.scopes = w.scopes[:len(w.scopes)-1] }

func (w *writer) newline() {
	w.buf = append(w.buf, '\n')
	for i := 0; i < w.nesting; i++ {
		w.buf = append(w.buf, ' ', ' ')
	}
}

const hexUpper = "0123456789ABCDEF"

// quoted writes a JSON string as UTF8JsonGenerator does: control
// characters escaped (upper-case hex), other BMP characters raw, and
// every UTF-16 surrogate as its own \uXXXX escape.
func (w *writer) quoted(s string) {
	b := append(w.buf, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			switch {
			case c == '"':
				b = append(b, '\\', '"')
			case c == '\\':
				b = append(b, '\\', '\\')
			case c >= 0x20:
				b = append(b, c)
			case c == '\b':
				b = append(b, '\\', 'b')
			case c == '\t':
				b = append(b, '\\', 't')
			case c == '\n':
				b = append(b, '\\', 'n')
			case c == '\f':
				b = append(b, '\\', 'f')
			case c == '\r':
				b = append(b, '\\', 'r')
			default:
				b = append(b, '\\', 'u', '0', '0', hexUpper[c>>4], hexUpper[c&0xF])
			}
			continue
		}
		// An unpaired surrogate in WTF-8.
		if c == 0xED && i+2 < len(s) && s[i+1] >= 0xA0 && s[i+1] <= 0xBF && s[i+2]&0xC0 == 0x80 {
			u := rune(c&0x0F)<<12 | rune(s[i+1]&0x3F)<<6 | rune(s[i+2]&0x3F)
			b = escapeUnit(b, u)
			i += 3
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 && !w.m.cfg.CombineSurrogates {
			r -= 0x10000
			b = escapeUnit(b, 0xD800+(r>>10))
			b = escapeUnit(b, 0xDC00+(r&0x3FF))
		} else {
			b = append(b, s[i:i+n]...)
		}
		i += n
	}
	w.buf = append(b, '"')
}

func escapeUnit(b []byte, u rune) []byte {
	return append(b, '\\', 'u', hexUpper[u>>12&0xF], hexUpper[u>>8&0xF], hexUpper[u>>4&0xF], hexUpper[u&0xF])
}

func (w *writer) double(f float64) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		w.quoted(FormatDouble(f))
		return
	}
	w.str(FormatDouble(f))
}

func (w *writer) float(f float32) {
	if f != f || math.IsInf(float64(f), 0) {
		w.quoted(FormatFloat(f))
		return
	}
	w.str(FormatFloat(f))
}

func (w *writer) decimal(d Decimal) error {
	if w.m.cfg.WriteBigDecimalAsPlain {
		if d.Scale < -9999 || d.Scale > 9999 {
			return &WriteError{Class: ClassMapping, Message: fmt.Sprintf("Attempt to write plain `java.math.BigDecimal` (see JsonGenerator.Feature.WRITE_BIGDECIMAL_AS_PLAIN) with illegal scale (%d): needs to be between [-9999, 9999]", d.Scale)}
		}
		w.str(d.PlainString())
		return nil
	}
	w.str(d.String())
	return nil
}

// primitive unwraps the Go forms of a Java primitive or its box.
func unbox[T any](v any) T {
	switch x := v.(type) {
	case T:
		return x
	case *T:
		return *x
	}
	panic(fmt.Sprintf("json: value %T is not a %T or a pointer to one", v, *new(T)))
}

// value writes v as type t. f is the @JsonFormat in effect.
func (w *writer) value(t *Type, v any, f *Format) error {
	m := w.m
	if m.null(v) {
		w.str("null")
		return nil
	}
	asString := f != nil && f.Shape == ShapeString
	switch t.Kind {
	case KindString:
		w.quoted(v.(string))
	case KindBool:
		if unbox[bool](v) {
			w.str("true")
		} else {
			w.str("false")
		}
	case KindByte:
		w.integer(int64(unbox[int8](v)), asString)
	case KindShort:
		w.integer(int64(unbox[int16](v)), asString)
	case KindInt:
		w.integer(int64(unbox[int32](v)), asString)
	case KindLong:
		w.integer(unbox[int64](v), asString)
	case KindChar:
		w.quoted(javaChar(int(unbox[uint16](v))))
	case KindFloat:
		if asString {
			w.quoted(FormatFloat(unbox[float32](v)))
		} else {
			w.float(unbox[float32](v))
		}
	case KindDouble:
		if asString {
			w.quoted(FormatDouble(unbox[float64](v)))
		} else {
			w.double(unbox[float64](v))
		}
	case KindBigInteger:
		s := m.jdk.BigInteger.Parts(v).String()
		if asString {
			w.quoted(s)
		} else {
			w.str(s)
		}
	case KindBigDecimal:
		d := m.jdk.BigDecimal.Parts(v)
		if asString {
			// Shape.STRING writes toString, or toPlainString under
			// WRITE_BIGDECIMAL_AS_PLAIN.
			if m.cfg.WriteBigDecimalAsPlain {
				w.quoted(d.PlainString())
			} else {
				w.quoted(d.String())
			}
			return nil
		}
		return w.decimal(d)
	case KindEnum:
		c := t.Enum.constant(v)
		if c == nil {
			return &WriteError{Class: ClassDefinition, NotImplemented: true, Message: fmt.Sprintf("json: not implemented: value %v is not a constant the mapper knows of %s", v, t.Enum.Class)}
		}
		w.str(c.JSON)
	case KindBean:
		return w.bean(t, v)
	case KindCollection:
		return w.array(t.Class, t.Elem, m.jdk.Elements(v))
	case KindArray:
		n := t.Array.Len(v)
		elems := make([]any, n)
		for i := range elems {
			elems[i] = t.Array.At(v, i)
		}
		return w.array(t.Elem.Class+"[]", t.Elem, elems)
	case KindByteArray:
		src := v.([]int8)
		raw := make([]byte, len(src))
		for i, b := range src {
			raw[i] = byte(b)
		}
		w.buf = append(w.buf, '"')
		w.buf = base64.StdEncoding.AppendEncode(w.buf, raw)
		w.buf = append(w.buf, '"')
	case KindCharArray:
		var b unitBuilder
		for _, u := range v.([]uint16) {
			b.unit(u)
		}
		w.quoted(b.String())
	case KindMap:
		return w.mapValue(t, v)
	case KindOptional:
		inner, present := m.jdk.Optional(v)
		if !present {
			w.str("null")
			return nil
		}
		return w.value(t.Elem, inner, f)
	case KindObject:
		dt, err := m.dynamic(v)
		if err != nil {
			return err
		}
		return w.value(dt, v, f)
	case KindLocalDate, KindLocalTime, KindLocalDateTime, KindInstant, KindOffsetDateTime, KindZonedDateTime, KindDate, KindDuration:
		return w.temporal(t, v, f)
	case KindUUID:
		w.quoted(formatUUID(m.jdk.UUID.Parts(v)))
	default:
		return &WriteError{Class: ClassDefinition, NotImplemented: true, Message: "json: not implemented: writing type " + t.Java}
	}
	return nil
}

func (w *writer) integer(v int64, asString bool) {
	if asString {
		w.buf = append(w.buf, '"')
		w.buf = strconv.AppendInt(w.buf, v, 10)
		w.buf = append(w.buf, '"')
		return
	}
	w.buf = strconv.AppendInt(w.buf, v, 10)
}

func formatUUID(u [16]byte) string {
	const hexLower = "0123456789abcdef"
	out := make([]byte, 0, 36)
	for i, b := range u {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out = append(out, '-')
		}
		out = append(out, hexLower[b>>4], hexLower[b&0xF])
	}
	return string(out)
}

func (e *Enum) constant(v any) *EnumConstant {
	if e.byValue == nil {
		byValue := make(map[any]*EnumConstant, len(e.Constants))
		for _, c := range e.Constants {
			byValue[c.Value] = c
		}
		e.byValue = byValue
	}
	return e.byValue[v]
}

// array writes the elements of a collection or array; from is the
// class a reference chain names for it.
func (w *writer) array(from string, elem *Type, elems []any) error {
	pretty := w.m.cfg.IndentOutput
	if err := w.open('['); err != nil {
		return err
	}
	w.buf = append(w.buf, '[')
	for i, e := range elems {
		if i > 0 {
			w.buf = append(w.buf, ',')
		}
		if pretty {
			w.buf = append(w.buf, ' ')
		}
		if err := w.value(elem, e, nil); err != nil {
			return through(err, Ref{From: from, Index: i, IsIndex: true})
		}
	}
	if pretty {
		w.buf = append(w.buf, ' ')
	}
	w.shut()
	w.buf = append(w.buf, ']')
	return nil
}

// field writes the separator before an object entry and its name.
func (w *writer) field(first bool, name string) {
	pretty := w.m.cfg.IndentOutput
	if !first {
		w.buf = append(w.buf, ',')
	}
	if pretty {
		w.newline()
	}
	w.quoted(name)
	if pretty {
		w.str(" : ")
	} else {
		w.buf = append(w.buf, ':')
	}
}

func (w *writer) openObject() error {
	if err := w.open('{'); err != nil {
		return err
	}
	w.buf = append(w.buf, '{')
	w.nesting++
	return nil
}

func (w *writer) closeObject(entries int) {
	w.shut()
	w.nesting--
	if w.m.cfg.IndentOutput {
		if entries > 0 {
			w.newline()
		} else {
			w.buf = append(w.buf, ' ')
		}
	}
	w.buf = append(w.buf, '}')
}

func (w *writer) bean(t *Type, v any) error {
	m := w.m
	// A property declared as a supertype is written as what it holds.
	if gt := reflect.TypeOf(v); t.GoType != nil && gt != t.GoType {
		dt := m.byGo[gt]
		if dt == nil {
			return &WriteError{Class: ClassDefinition, NotImplemented: true, Message: fmt.Sprintf("json: not implemented: a value of Go type %v was found where %s is declared, and the mapper has no description of it (name its class in the manifest's describe list and witness again)", gt, t.Java)}
		}
		if dt.Kind != KindBean {
			return &WriteError{Class: ClassDefinition, NotImplemented: true, Message: fmt.Sprintf("json: not implemented: a value of Go type %v (%s, not a bean) was found where the bean %s is declared", gt, dt.Java, t.Java)}
		}
		t = dt
	}
	if t.Unwritable != nil {
		return t.Unwritable
	}
	saved := w.content
	defer func() { w.content = saved }()
	if err := w.openObject(); err != nil {
		return err
	}
	n := 0
	for _, p := range t.Bean.Props {
		pv := p.Get(v)
		if p.AnyGetter {
			// @JsonAnyGetter: the map's entries are fields of the bean;
			// a null map adds none.
			if !m.null(pv) {
				w.content = p.Content
				var err error
				if n, err = w.mapEntries(p.Type, pv, n); err != nil {
					return err
				}
			}
			continue
		}
		if m.null(pv) {
			if p.Include != Always {
				continue
			}
			w.field(n == 0, p.Name)
			w.str("null")
			n++
			continue
		}
		w.content = p.Content
		ref := Ref{From: t.Class, Field: p.Name}
		switch p.Include {
		case NonEmpty, NonAbsent:
			empty, err := w.empty(p.Type, pv, p.Include == NonAbsent)
			if err != nil {
				return through(err, ref)
			}
			if empty {
				continue
			}
		case NonDefault:
			if p.Default == "" {
				// A container or reference: NON_DEFAULT means NON_EMPTY.
				empty, err := w.empty(p.Type, pv, false)
				if err != nil {
					return through(err, ref)
				}
				if empty {
					continue
				}
				break
			}
			mark := len(w.buf)
			if err := w.value(p.Type, pv, p.Format); err != nil {
				return through(err, ref)
			}
			text := string(w.buf[mark:])
			w.buf = w.buf[:mark]
			if text == p.Default {
				continue
			}
		}
		if (p.Type.Kind == KindBean || p.Type.Kind == KindObject) && selfReference(pv, v) {
			// BeanPropertyWriter._handleSelfReference: a property that holds
			// the bean it belongs to cannot be written
			// (SerializationFeature.FAIL_ON_SELF_REFERENCES, on by default):
			// an InvalidDefinitionException about the property's type, whose
			// reference chain ends with this property.
			return through(&WriteError{Class: ClassDefinition, Jackson: w.line(),
				Message: "[simple type, class " + p.Type.Class + "]", Original: "Direct self-reference leading to cycle"}, ref)
		}
		w.field(n == 0, p.Name)
		if err := w.value(p.Type, pv, p.Format); err != nil {
			return through(err, ref)
		}
		n++
	}
	w.closeObject(n)
	return nil
}

// selfReference reports whether a property's value is the very object
// that holds the property.
func selfReference(value, bean any) bool {
	vt := reflect.TypeOf(value)
	if vt == nil || vt.Kind() != reflect.Pointer || vt != reflect.TypeOf(bean) {
		return false
	}
	return reflect.ValueOf(value).Pointer() == reflect.ValueOf(bean).Pointer()
}

// empty is JsonSerializer.isEmpty for a non-null value. absentOnly
// limits it to NON_ABSENT, which only looks into references.
func (w *writer) empty(t *Type, v any, absentOnly bool) (bool, error) {
	m := w.m
	switch t.Kind {
	case KindOptional:
		inner, present := m.jdk.Optional(v)
		if !present || m.null(inner) {
			return true, nil
		}
		if absentOnly {
			if t.Elem.Kind == KindOptional {
				return w.empty(t.Elem, inner, true)
			}
			return false, nil
		}
		if w.content == NonEmpty || w.content == NonDefault {
			return w.empty(t.Elem, inner, false)
		}
		return false, nil
	}
	if absentOnly {
		return false, nil
	}
	switch t.Kind {
	case KindString:
		return v.(string) == "", nil
	case KindUUID:
		// UUIDSerializer: the nil UUID is empty.
		return m.jdk.UUID.Parts(v) == [16]byte{}, nil
	case KindCollection:
		return len(m.jdk.Elements(v)) == 0, nil
	case KindArray:
		return t.Array.Len(v) == 0, nil
	case KindByteArray:
		return len(v.([]int8)) == 0, nil
	case KindCharArray:
		return len(v.([]uint16)) == 0, nil
	case KindMap:
		empty := true
		var err error
		m.jdk.Entries(v, func(_, val any) {
			if !empty || err != nil {
				return
			}
			var skip bool
			skip, err = w.suppressed(t.Elem, val)
			if !skip {
				empty = false
			}
		})
		return empty, err
	case KindObject:
		dt, err := m.dynamic(v)
		if err != nil {
			return false, err
		}
		if dt.Kind == KindObject {
			return false, nil
		}
		return w.empty(dt, v, false)
	}
	return false, nil
}

// suppressed reports whether a map value is left out under the content
// inclusion in effect.
func (w *writer) suppressed(t *Type, v any) (bool, error) {
	if w.content == Always {
		return false, nil
	}
	if w.m.null(v) {
		return true, nil
	}
	switch w.content {
	case NonEmpty:
		return w.empty(t, v, false)
	case NonAbsent:
		if t.Kind == KindOptional {
			return w.empty(t, v, true)
		}
	}
	return false, nil
}

type mapEntry struct {
	key  string
	sort any
	val  any
}

func (w *writer) mapValue(t *Type, v any) error {
	if err := w.openObject(); err != nil {
		return err
	}
	n, err := w.mapEntries(t, v, 0)
	if err != nil {
		return err
	}
	w.closeObject(n)
	return nil
}

// mapEntries writes a map's entries as fields of the object that is
// open, after the n fields it already has, and returns the new count.
func (w *writer) mapEntries(t *Type, v any, n int) (int, error) {
	m := w.m
	var entries []mapEntry
	var err error
	m.jdk.Entries(v, func(k, val any) {
		if err != nil {
			return
		}
		var e mapEntry
		e.key, e.sort, err = w.key(t.Key, k)
		e.val = val
		entries = append(entries, e)
	})
	if err != nil {
		return n, err
	}
	if t.SortKeys || (m.cfg.OrderMapEntriesByKeys && t.Class != "java.util.TreeMap") {
		sort.SliceStable(entries, func(i, j int) bool { return lessKey(entries[i].sort, entries[j].sort) })
	}
	for _, e := range entries {
		skip, err := w.suppressed(t.Elem, e.val)
		if err != nil {
			return n, err
		}
		if skip {
			continue
		}
		w.field(n == 0, e.key)
		if err := w.value(t.Elem, e.val, nil); err != nil {
			return n, through(err, Ref{From: t.Class, Field: e.key})
		}
		n++
	}
	return n, nil
}

// lessKey orders map keys as their natural (Comparable) order does.
func lessKey(a, b any) bool {
	switch x := a.(type) {
	case string:
		if y, ok := b.(string); ok {
			return compareUTF16(x, y) < 0
		}
	case int64:
		if y, ok := b.(int64); ok {
			return x < y
		}
	case *big.Int:
		if y, ok := b.(*big.Int); ok {
			return x.Cmp(y) < 0
		}
	}
	return false
}

// compareUTF16 is String.compareTo: by UTF-16 code unit.
func compareUTF16(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		ra, na := utf8.DecodeRuneInString(a)
		rb, nb := utf8.DecodeRuneInString(b)
		if ra != rb {
			ua, ub := firstUnit(ra), firstUnit(rb)
			if ua != ub {
				return int(ua) - int(ub)
			}
			return int(ra) - int(rb)
		}
		a, b = a[na:], b[nb:]
	}
	return len(a) - len(b)
}

func firstUnit(r rune) rune {
	if r >= 0x10000 {
		return 0xD800 + (r-0x10000)>>10
	}
	return r
}

// key is the text of a map key and a value to sort it by.
func (w *writer) key(t *Type, k any) (string, any, error) {
	m := w.m
	if m.null(k) {
		return "", nil, &WriteError{Class: ClassMapping, Message: "Null key for a Map not allowed in JSON (use a converting NullKeySerializer?)"}
	}
	if t.Kind == KindObject {
		dt, err := m.dynamic(k)
		if err != nil {
			return "", nil, err
		}
		t = dt
	}
	switch t.Kind {
	case KindString:
		return k.(string), k, nil
	case KindByte:
		n := int64(unbox[int8](k))
		return strconv.FormatInt(n, 10), n, nil
	case KindShort:
		n := int64(unbox[int16](k))
		return strconv.FormatInt(n, 10), n, nil
	case KindInt:
		n := int64(unbox[int32](k))
		return strconv.FormatInt(n, 10), n, nil
	case KindLong:
		n := unbox[int64](k)
		return strconv.FormatInt(n, 10), n, nil
	case KindBool:
		if unbox[bool](k) {
			return "true", int64(1), nil
		}
		return "false", int64(0), nil
	case KindEnum:
		c := t.Enum.constant(k)
		if c == nil {
			return "", nil, &WriteError{Class: ClassDefinition, NotImplemented: true, Message: fmt.Sprintf("json: not implemented: map key %v is not a constant the mapper knows of %s", k, t.Enum.Class)}
		}
		ordinal := int64(0)
		for i, x := range t.Enum.Constants {
			if x == c {
				ordinal = int64(i)
			}
		}
		return c.Key, ordinal, nil
	case KindUUID:
		s := formatUUID(m.jdk.UUID.Parts(k))
		return s, s, nil
	case KindLocalDate:
		s := formatLocalDate(m.jdk.LocalDate.Parts(k))
		return s, s, nil
	case KindBigInteger:
		n := m.jdk.BigInteger.Parts(k)
		return n.String(), n, nil
	}
	return "", nil, &WriteError{Class: ClassDefinition, NotImplemented: true, Message: "json: not implemented: a map key of type " + t.Java}
}

// The types of values that arrive as Object and need no registration.
var (
	typeString  = &Type{Kind: KindString, Java: "java.lang.String", Class: "java.lang.String"}
	typeBoolean = &Type{Kind: KindBool, Boxed: true, Java: "java.lang.Boolean", Class: "java.lang.Boolean"}
	typeByte    = &Type{Kind: KindByte, Boxed: true, Java: "java.lang.Byte", Class: "java.lang.Byte"}
	typeShort   = &Type{Kind: KindShort, Boxed: true, Java: "java.lang.Short", Class: "java.lang.Short"}
	typeChar    = &Type{Kind: KindChar, Boxed: true, Java: "java.lang.Character", Class: "java.lang.Character"}
	typeInteger = &Type{Kind: KindInt, Boxed: true, Java: "java.lang.Integer", Class: "java.lang.Integer"}
	typeLong    = &Type{Kind: KindLong, Boxed: true, Java: "java.lang.Long", Class: "java.lang.Long"}
	typeFloat   = &Type{Kind: KindFloat, Boxed: true, Java: "java.lang.Float", Class: "java.lang.Float"}
	typeDouble  = &Type{Kind: KindDouble, Boxed: true, Java: "java.lang.Double", Class: "java.lang.Double"}
)

// ObjectType is java.lang.Object: written as what the value is, read as
// Jackson's untyped default (LinkedHashMap, ArrayList, String, Integer,
// Long, BigInteger, Double, Boolean).
var ObjectType = &Type{Kind: KindObject, Java: "java.lang.Object", Class: "java.lang.Object"}

// dynamic finds the type to write a value of static type Object as.
func (m *Mapper) dynamic(v any) (*Type, error) {
	switch v.(type) {
	case string:
		return typeString, nil
	case bool, *bool:
		return typeBoolean, nil
	case int8, *int8:
		return typeByte, nil
	case int16, *int16:
		return typeShort, nil
	case uint16, *uint16:
		return typeChar, nil
	case int32, *int32:
		return typeInteger, nil
	case int64, *int64:
		return typeLong, nil
	case float32, *float32:
		return typeFloat, nil
	case float64, *float64:
		return typeDouble, nil
	}
	if t := m.byGo[reflect.TypeOf(v)]; t != nil {
		return t, nil
	}
	if m.jdk.Classify != nil {
		if t := m.jdk.Classify(v); t != nil {
			return t, nil
		}
	}
	return nil, &WriteError{Class: ClassDefinition, NotImplemented: true, Message: fmt.Sprintf("json: not implemented: a value of Go type %T was found where java.lang.Object is declared, and the mapper has no description of it (name its class in the manifest's describe list and witness again)", v)}
}
