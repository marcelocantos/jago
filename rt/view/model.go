// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"strings"
)

// The model. A view reads nil, string, bool, the integer types,
// LocalDate, []any (any Java collection), Object (any other Java
// object) and, under BindingResultPrefix, a form's errors.

// Object is a Java object of the model: a translated class in a built
// program, a recorded one in tests.
type Object interface {
	// Property is the bean property as SpEL and Spring's BeanWrapper
	// read it; false when the class has no such property.
	Property(name string) (any, bool)
	// String is toString().
	String() string
}

// DateProperties is an Object with @DateTimeFormat on some properties:
// the pattern th:field formats that property with.
type DateProperties interface {
	DatePattern(property string) (string, bool)
}

// Printed is an Object whose class the application has a Formatter
// for: the text th:field shows for it.
type Printed interface {
	Print() (string, bool)
}

// LocalDate is java.time.LocalDate.
type LocalDate struct{ Year, Month, Day int }

// String is toString(): ISO-8601.
func (d LocalDate) String() string {
	s, err := formatDate(d, "yyyy-MM-dd")
	if err != nil {
		return fmt.Sprintf("%d-%02d-%02d", d.Year, d.Month, d.Day)
	}
	return s
}

// formatDate is DateTimeFormatter.ofPattern(pattern).format(date) for
// patterns of yyyy, MM, dd and separators.
func formatDate(d LocalDate, pattern string) (string, error) {
	if d.Year < 1 {
		return "", unsupported("a date before year 1")
	}
	var b strings.Builder
	for rest := pattern; rest != ""; {
		switch {
		case strings.HasPrefix(rest, "yyyy") && !strings.HasPrefix(rest, "yyyyy"):
			if d.Year > 9999 {
				b.WriteByte('+')
			}
			fmt.Fprintf(&b, "%04d", d.Year)
			rest = rest[4:]
		case strings.HasPrefix(rest, "MM") && !strings.HasPrefix(rest, "MMM"):
			fmt.Fprintf(&b, "%02d", d.Month)
			rest = rest[2:]
		case strings.HasPrefix(rest, "dd") && !strings.HasPrefix(rest, "ddd"):
			fmt.Fprintf(&b, "%02d", d.Day)
			rest = rest[2:]
		case strings.IndexByte("-./: ", rest[0]) >= 0:
			b.WriteByte(rest[0])
			rest = rest[1:]
		default:
			return "", unsupported("date pattern %q", pattern)
		}
	}
	return b.String(), nil
}

// BindingResultPrefix is the model key prefix under which Spring puts
// an object's BindingResult.
const BindingResultPrefix = "org.springframework.validation.BindingResult."

// Errors is one object's BindingResult as a template reads it.
// *BindingResult is it for errors held as data; a form binder's own
// result may implement it instead.
type Errors interface {
	HasErrors() bool
	HasFieldErrors(field string) bool
	// Messages are the field's error messages, resolved, in order.
	Messages(field string) ([]string, error)
	// AllMessages are those of every error, global ones included.
	AllMessages() ([]string, error)
	// Rejected is the value the field's first error rejected; ok is
	// false when the field has none. unconverted marks a conversion
	// failure, whose value is the text as sent.
	Rejected(field string) (value any, unconverted, ok bool)
}

// BindingResult is a BindingResult held as data, its messages still to
// be resolved from their codes.
type BindingResult struct {
	Errors []BindingError
}

// BindingError is a FieldError, or a global ObjectError when Field is
// "".
type BindingError struct {
	Field          string
	Rejected       any
	BindingFailure bool
	Codes          []string
	// Arguments counts the message arguments.
	Arguments int
	// Default is the default message; nil when there is none.
	Default *string
}

// resolved is a BindingResult with the messages of one request.
type resolved struct {
	r      *BindingResult
	m      *messages
	locale string
}

func (e resolved) HasErrors() bool { return len(e.r.Errors) > 0 }

func (e resolved) first(field string) *BindingError {
	for i := range e.r.Errors {
		if e.r.Errors[i].Field == field {
			return &e.r.Errors[i]
		}
	}
	return nil
}

func (e resolved) HasFieldErrors(field string) bool { return e.first(field) != nil }

func (e resolved) Rejected(field string) (any, bool, bool) {
	if f := e.first(field); f != nil {
		return f.Rejected, f.BindingFailure, true
	}
	return nil, false, false
}

// message is Spring's MessageSource.getMessage(error): the first code
// a bundle has, else the default message.
func (e resolved) message(err *BindingError) (string, error) {
	for _, code := range err.Codes {
		for _, b := range e.m.chain(e.locale) {
			if v, ok := b[code]; ok {
				if err.Arguments > 0 && strings.ContainsAny(v, "'{") {
					return "", unsupported("MessageFormat syntax in message %q", code)
				}
				return v, nil
			}
		}
	}
	if err.Default == nil {
		return "", fmt.Errorf("no message for %s in locale %q", strings.Join(err.Codes, ", "), e.locale)
	}
	if err.Arguments > 0 && strings.Contains(*err.Default, "{") {
		return "", unsupported("MessageFormat syntax in the default message %q", *err.Default)
	}
	return *err.Default, nil
}

func (e resolved) messages(keep func(*BindingError) bool) ([]string, error) {
	if _, err := candidates(e.locale); err != nil {
		return nil, err
	}
	var out []string
	for i := range e.r.Errors {
		if keep(&e.r.Errors[i]) {
			m, err := e.message(&e.r.Errors[i])
			if err != nil {
				return nil, err
			}
			out = append(out, m)
		}
	}
	return out, nil
}

func (e resolved) Messages(field string) ([]string, error) {
	return e.messages(func(b *BindingError) bool { return b.Field == field })
}

func (e resolved) AllMessages() ([]string, error) {
	return e.messages(func(*BindingError) bool { return true })
}
