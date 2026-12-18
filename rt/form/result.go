// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package form

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Result is the BindingResult of one model attribute, and what the
// form's template reads of it.
type Result struct {
	// Name is the object name.
	Name string
	// Errors are in the order found: conversion failures by field name,
	// then the validator's, then the handler's.
	Errors []*Error

	env    *Env
	class  *Class
	target any
	locale string

	// suppressed are the names the allowed-fields list dropped.
	suppressed []string
}

// Error is a FieldError.
type Error struct {
	Field string
	// Rejected is the text that failed to convert (a []string for a
	// repeated header), or else the property's value when rejected.
	Rejected any
	Code     string
	Codes    []string
	// Default is the default message; nil when there is none.
	Default        *string
	BindingFailure bool

	// args marks an error with message arguments, whose bundle message
	// Spring passes through MessageFormat.
	args bool
}

// codes is DefaultMessageCodesResolver for a property of the object.
func (r *Result) codes(code, field, javaType string) []string {
	out := []string{code + "." + r.Name + "." + field, code + "." + field}
	if javaType != "" {
		out = append(out, code+"."+javaType)
	}
	return append(out, code)
}

// RejectValue is BindingResult.rejectValue(field, code[, default]). It
// panics on a field the class does not have, as Spring throws.
func (r *Result) RejectValue(field, code string, defaultMessage ...string) {
	p := r.property(field)
	e := &Error{Field: field, Rejected: r.env.get(p.Get, r.target), Code: code, Codes: r.codes(code, field, p.JavaType)}
	if len(defaultMessage) > 0 {
		e.Default = &defaultMessage[0]
	}
	r.Errors = append(r.Errors, e)
}

func (r *Result) property(field string) *Property {
	p := r.class.property(field)
	if p == nil {
		panic(fmt.Sprintf("form: NotReadablePropertyException: %s has no property %q", r.class.Name, field))
	}
	return p
}

// plainPath is a property path Spring records as sent: names joined by
// dots, each with plain indexes.
var plainPath = regexp.MustCompile(`^\w+(\[\w+\])*(\.\w+(\[\w+\])*)*$`)

// SuppressedFields is BindingResult.getSuppressedFields, sorted (Spring's
// order is a hash set's). A dropped path of another shape is refused:
// Spring rewrites some (['a'] to [a]) and omits others (a. or a[).
func (r *Result) SuppressedFields() ([]string, error) {
	for _, n := range r.suppressed {
		if isPath(n) && !plainPath.MatchString(n) {
			return nil, notImplemented("the suppressed field %q of %s", n, r.class.Name)
		}
	}
	out := slices.Clone(r.suppressed)
	slices.Sort(out)
	return slices.Compact(out), nil
}

// Rejected is the value the field's first error rejected, as rt/view asks
// it; unconverted marks a conversion failure, whose value is the text as
// sent.
func (r *Result) Rejected(field string) (value any, unconverted, ok bool) {
	if e := r.first(field); e != nil {
		return e.Rejected, e.BindingFailure, true
	}
	return nil, false, false
}

// HasErrors is BindingResult.hasErrors, and #fields.hasAnyErrors().
func (r *Result) HasErrors() bool { return len(r.Errors) > 0 }

// HasFieldErrors is #fields.hasErrors(field).
func (r *Result) HasFieldErrors(field string) bool { return r.first(field) != nil }

func (r *Result) first(field string) *Error {
	i := slices.IndexFunc(r.Errors, func(e *Error) bool { return e.Field == field })
	if i < 0 {
		return nil
	}
	return r.Errors[i]
}

// Message is the text a template shows for an error: the first of its
// codes the application's bundles have, else its default message.
func (r *Result) Message(e *Error) (string, error) {
	for _, code := range e.Codes {
		if m, ok := r.env.app.Lookup(code, r.locale); ok {
			if e.args && strings.ContainsAny(m, "'{") {
				return "", notImplemented("MessageFormat syntax in message %q: %s", code, m)
			}
			return m, nil
		}
	}
	if e.Default == nil {
		return "", fmt.Errorf("form: NoSuchMessageException: no message for %s in locale %q", strings.Join(e.Codes, ", "), r.locale)
	}
	return *e.Default, nil
}

// Messages is #fields.errors(field), which th:errors joins with <br />.
func (r *Result) Messages(field string) ([]string, error) {
	return r.messages(func(e *Error) bool { return e.Field == field })
}

// AllMessages is #fields.allErrors().
func (r *Result) AllMessages() ([]string, error) {
	return r.messages(func(*Error) bool { return true })
}

func (r *Result) messages(keep func(*Error) bool) ([]string, error) {
	var out []string
	for _, e := range r.Errors {
		if !keep(e) {
			continue
		}
		m, err := r.Message(e)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// FieldValue is the text th:field writes into an input: the rejected
// text where conversion failed, else the value as its formatter prints
// it, "" for null.
func (r *Result) FieldValue(field string) string {
	p := r.property(field)
	var v any
	if e := r.first(field); e == nil {
		v = r.env.get(p.Get, r.target)
	} else if v = e.Rejected; e.BindingFailure {
		if list, ok := v.([]string); ok {
			return "[" + strings.Join(list, ", ") + "]"
		}
		s, _ := v.(string)
		return s
	}
	return r.print(p, v)
}

// ActualValue is the property as it now stands, printed: what th:field
// compares a select's options with, errors or not.
func (r *Result) ActualValue(field string) string {
	p := r.property(field)
	return r.print(p, r.env.get(p.Get, r.target))
}

func (r *Result) print(p *Property, v any) string {
	if v == nil {
		return ""
	}
	if p.Convert == nil {
		return fmt.Sprint(v)
	}
	return p.Convert.print(v, r.locale)
}
