// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package form

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/rt/web"
)

const constraints = "jakarta.validation.constraints."

// validate is Bean Validation of the target as SpringValidatorAdapter
// reports it. The JVM lists violations in no fixed order (Hibernate
// Validator collects them in a set); here they are by property, then
// constraint.
func (r *Result) validate(v *web.Validator) error {
	if v == nil {
		return nil
	}
	for _, p := range v.Props {
		// Spring drops the violations of a field that failed to convert;
		// only String fields, which cannot, are recorded with constraints.
		if f := r.class.property(p.Name); f == nil || f.Convert == nil || !f.Convert.text {
			return notImplemented("a constraint on the converted form field %s.%s", v.Class, p.Name)
		}
		if p.Cascade != nil || len(p.Element) > 0 {
			return notImplemented("cascaded validation of %s.%s in a form", v.Class, p.Name)
		}
		for _, c := range p.Constraints {
			switch c.Annotation {
			case constraints + "NotBlank", constraints + "Size", constraints + "Pattern":
			default:
				return notImplemented("constraint %s on the form field %s.%s", c.Annotation, v.Class, p.Name)
			}
			if c.Custom != nil {
				return notImplemented("a custom validator for %s on %s.%s in a form", c.Annotation, v.Class, p.Name)
			}
			if c.Annotation == constraints+"Pattern" && !c.ExactPattern() {
				expr, _ := c.Attrs["regexp"].(string)
				return notImplemented("the @Pattern expression %q on the form field %s.%s, which is not proven to match as Java's does",
					expr, v.Class, p.Name)
			}
			if !r.violated(v, p, c) {
				continue
			}
			message, err := r.env.interpolate(c, r.locale)
			if err != nil {
				return err
			}
			code := strings.TrimPrefix(c.Annotation, constraints)
			r.Errors = append(r.Errors, &Error{
				Field: p.Name, Rejected: r.env.get(p.Get, r.target), Code: code, Codes: r.codes(code, p.Name, p.JavaType),
				Default: &message, args: true,
			})
		}
	}
	return nil
}

// violated asks rt/web's validator about one constraint of one property.
func (r *Result) violated(v *web.Validator, p *web.ValidProp, c *web.Constraint) bool {
	if c.Annotation == constraints+"NotBlank" {
		// Hibernate Validator 9 asks String.isBlank; rt/web's is the older
		// trim().
		s, ok := r.env.get(p.Get, r.target).(string)
		return !ok || !hasText(s)
	}
	one := *v
	one.Props = []*web.ValidProp{{Name: p.Name, JavaType: p.JavaType, Get: p.Get, Constraints: []*web.Constraint{c}}}
	return len(one.Validate(nil, "", r.target).Errors) > 0
}

// interpolate is Spring's MessageSourceMessageInterpolator in front of
// Hibernate Validator's: {keys} from the application's bundles, then the
// provider's, then the constraint's attributes.
func (e *Env) interpolate(c *web.Constraint, locale string) (string, error) {
	text := c.Message
	for _, lookup := range []func(string, string) (string, bool){e.app.Lookup, e.provider.Lookup} {
		var err error
		if text, err = expand(text, locale, lookup, 0); err != nil {
			return "", err
		}
	}
	if strings.Contains(text, "${") || strings.Contains(text, `\`) {
		return "", notImplemented("an expression or escape in the message of %s: %s", c.Annotation, text)
	}
	return replace(text, func(name string) (string, bool) {
		v, ok := c.Attrs[name]
		if !ok {
			return "", false
		}
		if f, ok := v.(float64); ok {
			return fmt.Sprintf("%.0f", f), true
		}
		return fmt.Sprint(v), true
	}), nil
}

func expand(text, locale string, lookup func(string, string) (string, bool), depth int) (string, error) {
	if depth > 5 {
		return "", notImplemented("a validation message that refers to itself: %s", text)
	}
	var failed error
	out := replace(text, func(name string) (string, bool) {
		m, ok := lookup(name, locale)
		if !ok {
			return "", false
		}
		m, err := expand(m, locale, lookup, depth+1)
		if err != nil {
			failed = err
		}
		return m, true
	})
	return out, failed
}

// replace substitutes each {name} that value knows.
func replace(text string, value func(string) (string, bool)) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(text, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(text[i:], '}')
		if j < 0 {
			break
		}
		if v, ok := value(text[i+1 : i+j]); ok {
			b.WriteString(text[:i])
			b.WriteString(v)
			text = text[i+j+1:]
			continue
		}
		b.WriteString(text[:i+1])
		text = text[i+1:]
	}
	b.WriteString(text)
	return b.String()
}
