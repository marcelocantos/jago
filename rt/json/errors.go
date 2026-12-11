// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"strconv"
	"strings"
)

// Jackson's exception classes, as far as a reader of the result can
// tell them apart: Spring turns every one of them into an
// HttpMessageNotReadableException except Definition, which becomes an
// HttpMessageConversionException (a 500, not a 400).
const (
	ClassParse           = "com.fasterxml.jackson.core.JsonParseException"
	ClassEOF             = "com.fasterxml.jackson.core.io.JsonEOFException"
	ClassInputCoercion   = "com.fasterxml.jackson.core.exc.InputCoercionException"
	ClassStreamConstrain = "com.fasterxml.jackson.core.exc.StreamConstraintsException"
	ClassMapping         = "com.fasterxml.jackson.databind.JsonMappingException"
	ClassMismatched      = "com.fasterxml.jackson.databind.exc.MismatchedInputException"
	ClassInvalidFormat   = "com.fasterxml.jackson.databind.exc.InvalidFormatException"
	ClassUnrecognized    = "com.fasterxml.jackson.databind.exc.UnrecognizedPropertyException"
	ClassIgnored         = "com.fasterxml.jackson.databind.exc.IgnoredPropertyException"
	ClassInstantiation   = "com.fasterxml.jackson.databind.exc.ValueInstantiationException"
	ClassDefinition      = "com.fasterxml.jackson.databind.exc.InvalidDefinitionException"
)

// Error is a failure to read JSON, carrying what Jackson's exception
// would: its class, its original message, where in the input it
// happened and the reference chain that led there.
type Error struct {
	// Class is the Jackson exception class name.
	Class string
	// Original is JsonProcessingException.getOriginalMessage(): the
	// text Spring puts after "JSON parse error: ".
	Original string
	// Suffix is text Jackson appends to the original message in
	// getMessage() only (the known properties of an unrecognized field).
	Suffix string
	// Line and Column locate the error; Line is 0 when Jackson gives
	// no location and Column is 0 when it gives a line only.
	Line, Column int
	// Path is the reference chain, outermost first.
	Path []Ref
	// Cause is the throwable a creator or factory method raised
	// (ValueInstantiationException), when there was one.
	Cause any
	// TargetType is the Java type the failing value was being read as,
	// when Jackson records one (MismatchedInputException.getTargetType).
	TargetType string
	// RootClass and RootMessage are the innermost cause of Jackson's
	// exception when that is another exception (what Spring's
	// getMostSpecificCause returns): the java.time exception behind a
	// failed date, or the parser's exception behind the
	// JsonMappingException a reference chain wraps it in. Empty when
	// the exception is its own root, or when Cause is.
	RootClass, RootMessage string
	// Raw is set when the failure is a Java exception that no Jackson
	// code wraps (a DateTimeException read as the root value): Spring does
	// not turn it into an HttpMessageNotReadableException, it propagates
	// as RootClass with message RootMessage. A property or element that
	// holds it wraps it (the path then starts), and Raw is cleared.
	Raw bool
	// NotImplemented says the failure is this pack's and not Jackson's
	// (a type it does not read): the caller refuses by name.
	NotImplemented bool

	// offsets is set for input read as Jackson 3 reads it: a location is
	// then a byte offset, found from the line and column.
	offsets *offsets
}

// offsets maps a line to the byte offset its first column has.
type offsets struct{ rowStarts []int }

// unknownOffset is how Jackson 3 prints a location it has no offset for.
const unknownOffset = sourceDesc + "byte offset: #UNKNOWN]"

func (o *offsets) desc(line, col int) string {
	if line < 1 || line > len(o.rowStarts) || col < 1 {
		return unknownOffset
	}
	return sourceDesc + "byte offset: #" + strconv.Itoa(o.rowStarts[line-1]+col-1) + "]"
}

// MostSpecific is the class and message of the innermost cause this
// error knows: its root, or itself.
func (e *Error) MostSpecific() (class, message string) {
	if e.RootClass != "" {
		return e.RootClass, e.RootMessage
	}
	return e.Class, e.Error()
}

// Ref is one link of a reference chain: a property of a class, or an
// index into a collection or array.
type Ref struct {
	// From is the class description: "recorder.web.Person",
	// "java.util.ArrayList", "byte[]".
	From string
	// Field is the property name or map key; Index applies when
	// IsIndex is set.
	Field   string
	Index   int
	IsIndex bool
}

// sourceDesc is how Jackson describes the input when
// StreamReadFeature.INCLUDE_SOURCE_IN_LOCATION is disabled (the default).
const sourceDesc = "[Source: REDACTED (`StreamReadFeature.INCLUDE_SOURCE_IN_LOCATION` disabled); "

func locationDesc(line, col int) string {
	if col > 0 {
		return sourceDesc + "line: " + strconv.Itoa(line) + ", column: " + strconv.Itoa(col) + "]"
	}
	return sourceDesc + "line: " + strconv.Itoa(line) + "]"
}

// Error is JsonProcessingException.getMessage(): the original message,
// the location, then the reference chain.
func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.Original)
	b.WriteString(e.Suffix)
	if e.Line > 0 {
		b.WriteString("\n at ")
		if e.offsets != nil {
			b.WriteString(e.offsets.desc(e.Line, e.Column))
		} else {
			b.WriteString(locationDesc(e.Line, e.Column))
		}
	}
	if len(e.Path) > 0 {
		b.WriteString(" (through reference chain: ")
		b.WriteString(e.PathString())
		b.WriteByte(')')
	}
	return b.String()
}

// PathString is the reference chain as Jackson prints it:
// recorder.web.Person["tags"]->java.util.ArrayList[1].
func (e *Error) PathString() string { return pathString(e.Path) }

func pathString(path []Ref) string {
	var b strings.Builder
	for i, r := range path {
		if i > 0 {
			b.WriteString("->")
		}
		b.WriteString(r.From)
		b.WriteByte('[')
		if r.IsIndex {
			b.WriteString(strconv.Itoa(r.Index))
		} else {
			b.WriteByte('"')
			b.WriteString(r.Field)
			b.WriteByte('"')
		}
		b.WriteByte(']')
	}
	return b.String()
}

// Definition reports whether Spring treats the failure as a type
// definition error (HttpMessageConversionException, status 500) rather
// than an unreadable message (status 400).
func (e *Error) Definition() bool { return e.Class == ClassDefinition }

// wrap is JsonMappingException.wrapWithPath: a mapping exception keeps
// its class and gains a path element; anything else becomes a plain
// JsonMappingException with the same message and location.
func (e *Error) wrap(r Ref) *Error {
	if !e.mapping() {
		if e.RootClass == "" {
			e.RootClass, e.RootMessage = e.Class, e.Error()
		}
		e.Class = ClassMapping
	}
	e.Path = append([]Ref{r}, e.Path...)
	e.Raw = false
	return e
}

func (e *Error) mapping() bool {
	switch e.Class {
	case ClassMapping, ClassMismatched, ClassInvalidFormat, ClassUnrecognized, ClassIgnored, ClassInstantiation, ClassDefinition:
		return true
	}
	return false
}

// WriteError is a failure to write a value: Jackson's
// JsonMappingException or InvalidDefinitionException on serialization,
// which Spring turns into HttpMessageNotWritableException (or
// HttpMessageConversionException for a definition problem).
type WriteError struct {
	Class   string
	Message string
	// Partial is the text the generator had written when the failure
	// unwound it, with every open object and array closed (nil when the
	// failure is not from the middle of a write). Spring has already
	// handed those bytes to the container, which commits the response
	// once more than its output buffer has been written.
	Partial []byte
	// Original is the exception's original message
	// (JsonProcessingException.getOriginalMessage()) where Message is
	// not it: for a definition error Message is what Spring appends to
	// "Type definition error: " (the type), Original what Jackson says.
	Original string
	// Path is the reference chain, outermost first: each bean property,
	// map entry or collection element the failure unwound through.
	Path []Ref
	// Jackson is the line that wrote it: 3 for Jackson 3.
	Jackson int
	// NotImplemented says the failure is this pack's and not Jackson's:
	// a type it has no description of, or does not write. Jackson would
	// have written the value, so no exception of Jackson's stands for
	// it; the caller refuses by name (rt/web answers 501).
	NotImplemented bool
}

func (e *WriteError) Error() string { return e.Message }

// original is the exception's own message, without location or chain.
func (e *WriteError) original() string {
	if e.Original != "" {
		return e.Original
	}
	return e.Message
}

// definition reports whether this is an InvalidDefinitionException.
func (e *WriteError) definition() bool { return e.Class == ClassDefinition }

// JacksonClass is the class of the exception Jackson throws: on Jackson 2
// a JsonMappingException (or InvalidDefinitionException) whose root cause
// is the StreamConstraintsException of the nesting limit; on Jackson 3 the
// StreamConstraintsException itself.
func (e *WriteError) JacksonClass() string {
	switch {
	case e.Jackson == 3 && e.definition():
		return "tools.jackson.databind.exc.InvalidDefinitionException"
	case e.Jackson == 3 && e.constraints():
		return "tools.jackson.core.exc.StreamConstraintsException"
	case e.Jackson == 3:
		return "tools.jackson.databind.DatabindException"
	}
	return e.Class
}

// constraints reports whether the failure is the generator's nesting limit.
func (e *WriteError) constraints() bool {
	return strings.HasPrefix(e.Message, "Document nesting depth (")
}

// JacksonMessage is Throwable.getMessage() of the exception Jackson
// throws: the original message, on Jackson 3 a location (there is none to
// give), then the reference chain.
func (e *WriteError) JacksonMessage() string {
	var b strings.Builder
	b.WriteString(e.original())
	if e.Jackson == 3 && e.definition() {
		b.WriteString("\n at [No location information]")
	}
	if len(e.Path) > 0 {
		b.WriteString(" (through reference chain: ")
		b.WriteString(pathString(e.Path))
		b.WriteByte(')')
	}
	return b.String()
}

// RootClass is the class of the innermost cause.
func (e *WriteError) RootClass() string {
	if e.constraints() && e.Jackson != 3 {
		return "com.fasterxml.jackson.core.exc.StreamConstraintsException"
	}
	return e.JacksonClass()
}

// RootMessage is that cause's message: on Jackson 2 the nesting limit's
// own, without a chain; otherwise the exception's.
func (e *WriteError) RootMessage() string {
	if e.constraints() && e.Jackson != 3 {
		return e.original()
	}
	return e.JacksonMessage()
}

// through is JsonMappingException.wrapWithPath / prependPath for a write:
// the failure passes the bean property, map entry or element r on its
// way out.
func through(err error, r Ref) error {
	if we, ok := err.(*WriteError); ok {
		we.Path = append([]Ref{r}, we.Path...)
	}
	return err
}
