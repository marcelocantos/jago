// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"strings"
)

// Spring's form binding in a template: th:object, *{...}, th:field,
// th:errors and #fields, following thymeleaf-spring6's processors and
// Spring's BindStatus.

// selection is what th:object selected.
type selection struct {
	name  string // the model attribute's name
	value any
	// local marks an object held in a template variable: Spring binds
	// only a model attribute, and throws for a field of any other.
	local bool
}

// bound is a BindStatus: one field of the selected object.
type bound struct {
	field   string
	actual  any    // the property's value as the object now has it
	text    string // what a form control shows
	printed string // the object's Formatter text, when it has one
}

func (sc *scope) selected() (*selection, error) {
	for s := sc; s != nil; s = s.parent {
		if s.sel != nil {
			return s.sel, nil
		}
	}
	return nil, unsupported("a selection or field expression outside th:object")
}

// errorsOf is the BindingResult of the selected object, nil when it
// has none.
func (sc *scope) errorsOf(sel *selection) (Errors, error) {
	v, _ := sc.lookup(BindingResultPrefix + sel.name)
	switch v := v.(type) {
	case nil:
		return nil, nil
	case *BindingResult:
		return resolved{r: v, m: sc.r.eng.messages, locale: sc.r.rc.Locale}, nil
	case Errors:
		return v, nil
	}
	return nil, fmt.Errorf("the binding result of %q is a %T", sel.name, v)
}

// property reads a property of v as SpEL does.
func property(v any, name string) (any, error) {
	o, ok := v.(Object)
	if !ok {
		return nil, unsupported("property %q of %s", name, kind(v))
	}
	p, ok := o.Property(name)
	if !ok {
		return nil, fmt.Errorf("no property %q on %s", name, o.String())
	}
	return value(p)
}

// bind is the BindStatus of a field of the selected object.
func (sc *scope) bind(field string) (*bound, error) {
	sel, err := sc.selected()
	if err != nil {
		return nil, err
	}
	if sel.local {
		return nil, unsupported("a form field of %q, which is not a model attribute", sel.name)
	}
	actual, err := property(sel.value, field)
	if err != nil {
		return nil, err
	}
	b := &bound{field: field, actual: actual}
	if o, ok := actual.(Printed); ok {
		b.printed, _ = o.Print()
	}
	errs, err := sc.errorsOf(sel)
	if err != nil {
		return nil, err
	}
	// A field in error shows the value that was rejected, not the one
	// the object holds (AbstractBindingResult.getFieldValue); one that
	// did not convert, as it was sent.
	shown := actual
	if errs != nil {
		if rejected, unconverted, ok := errs.Rejected(field); ok {
			if unconverted {
				switch v := rejected.(type) {
				case nil:
				case string:
					b.text = v
				default:
					return nil, unsupported("a rejected value of Go type %T", rejected)
				}
				return b, nil
			}
			if shown, err = value(rejected); err != nil {
				return nil, err
			}
		}
	}
	switch v := shown.(type) {
	case nil:
	case string, bool, int64:
		b.text, err = toString(v)
	case LocalDate:
		var pattern string
		if o, ok := sel.value.(DateProperties); ok {
			pattern, _ = o.DatePattern(field)
		}
		if pattern == "" {
			// Without a pattern the format follows the locale.
			return nil, unsupported("field %q: a date without a @DateTimeFormat pattern", field)
		}
		b.text, err = formatDate(v, pattern)
	case Object:
		o, ok := v.(Printed)
		if ok {
			b.text, ok = o.Print()
		}
		if !ok {
			return nil, unsupported("field %q: an object with no Formatter", field)
		}
	default:
		return nil, unsupported("field %q: %s", field, kind(v))
	}
	return b, err
}

// selects is SpringSelectedValueComparator for an option's value
// against one value.
func (b *bound) selects(candidate string) (bool, error) {
	if b.text == candidate {
		return true, nil
	}
	switch v := b.actual.(type) {
	case nil:
		return false, nil
	case Object:
		return v.String() == candidate || b.printed == candidate, nil
	case string, int64, bool:
		s, err := toString(v)
		return s == candidate, err
	}
	return false, unsupported("selecting among options for %s", kind(b.actual))
}

// inputField is th:field on an <input>: id, name and value.
func (r *render) inputField(tag *tagBuf, field string, sc *scope) error {
	b, err := sc.bind(field)
	if err != nil {
		return err
	}
	tag.identify(field)
	tag.set("name", field)
	tag.set("value", springEscape(b.text))
	return nil
}

// identify sets id as computeId does: the element's own, else the
// field's name.
func (t *tagBuf) identify(field string) {
	if i := t.index("id"); i >= 0 && strings.TrimSpace((*t)[i].value) != "" {
		t.set("id", (*t)[i].value)
		return
	}
	t.set("id", field)
}

// option is th:field on the <option>s of a bound <select>.
func (r *render) option(tag *tagBuf, b *bound) error {
	i := tag.index("value")
	if i < 0 {
		return fmt.Errorf("an <option> of a bound <select> without a value")
	}
	written := (*tag)[i].value
	candidate, err := decodeAttr(written)
	if err != nil {
		return err
	}
	selected, err := b.selects(candidate)
	if err != nil {
		return err
	}
	tag.set("value", written)
	if selected {
		tag.set("selected", "selected")
	} else {
		tag.remove("selected")
	}
	return nil
}

// fieldErrors is th:errors: the field's messages, or nothing at all.
func (r *render) fieldErrors(field string, sc *scope) (body string, any bool, err error) {
	sel, err := sc.selected()
	if err != nil {
		return "", false, err
	}
	errs, err := sc.errorsOf(sel)
	if err != nil || errs == nil || !errs.HasFieldErrors(field) {
		return "", false, err
	}
	msgs, err := errs.Messages(field)
	if err != nil {
		return "", false, err
	}
	for i := range msgs {
		msgs[i] = escapeHTML(msgs[i])
	}
	return strings.Join(msgs, "<br />"), true, nil
}

// function is one of the expression objects' methods.
type function struct {
	args int
	call func(sc *scope, args []any) (any, error)
}

var functions = map[string]function{
	"fields.hasErrors": {1, func(sc *scope, a []any) (any, error) {
		field, ok := a[0].(string)
		if !ok {
			return nil, unsupported("#fields.hasErrors of %s", kind(a[0]))
		}
		sel, err := sc.selected()
		if err != nil {
			return nil, err
		}
		// Spring reads the property to bind it, errors or none.
		if _, err := property(sel.value, field); err != nil {
			return nil, err
		}
		errs, err := sc.errorsOf(sel)
		return errs != nil && errs.HasFieldErrors(field), err
	}},
	"fields.hasAnyErrors": {0, func(sc *scope, _ []any) (any, error) {
		sel, err := sc.selected()
		if err != nil {
			return nil, err
		}
		errs, err := sc.errorsOf(sel)
		return errs != nil && errs.HasErrors(), err
	}},
	"fields.allErrors": {0, func(sc *scope, _ []any) (any, error) {
		sel, err := sc.selected()
		if err != nil {
			return nil, err
		}
		out := []any{}
		errs, err := sc.errorsOf(sel)
		if err != nil || errs == nil {
			return out, err
		}
		msgs, err := errs.AllMessages()
		for _, m := range msgs {
			out = append(out, m)
		}
		return out, err
	}},
	"temporals.format": {2, func(_ *scope, a []any) (any, error) {
		pattern, ok := a[1].(string)
		if !ok {
			return nil, unsupported("#temporals.format with a pattern of %s", kind(a[1]))
		}
		switch d := a[0].(type) {
		case nil:
			return nil, nil
		case LocalDate:
			return formatDate(d, pattern)
		}
		return nil, unsupported("#temporals.format of %s", kind(a[0]))
	}},
	"numbers.sequence": {2, func(_ *scope, a []any) (any, error) {
		from, ok1 := a[0].(int64)
		to, ok2 := a[1].(int64)
		if !ok1 || !ok2 || to < from || to-from >= 10000 {
			return nil, unsupported("#numbers.sequence(%v, %v)", a[0], a[1])
		}
		out := []any{}
		for i := from; i <= to; i++ {
			out = append(out, i)
		}
		return out, nil
	}},
	"strings.listJoin": {2, func(_ *scope, a []any) (any, error) {
		list, ok1 := a[0].([]any)
		separator, ok2 := a[1].(string)
		if !ok1 || !ok2 {
			return nil, unsupported("#strings.listJoin(%s, %s)", kind(a[0]), kind(a[1]))
		}
		parts := make([]string, len(list))
		for i, v := range list {
			v, err := value(v)
			if err != nil {
				return nil, err
			}
			if parts[i], err = toString(v); err != nil {
				return nil, err
			}
		}
		return strings.Join(parts, separator), nil
	}},
}

// integers is the two operands of an arithmetic or order operator.
func integers(l, r any, op string) (int64, int64, error) {
	ln, ok1 := l.(int64)
	rn, ok2 := r.(int64)
	if !ok1 || !ok2 {
		return 0, 0, unsupported("%q between %s and %s", op, kind(l), kind(r))
	}
	return ln, rn, nil
}
