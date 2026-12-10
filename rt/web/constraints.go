// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/rt/json"
)

// ---- custom constraints: the application's ConstraintValidator classes

// CustomValidator is the isValid of a translated ConstraintValidator,
// as the generator wraps it: th is the logical thread, value the
// validated value (nil for null).
type CustomValidator func(th any, value any, context *ConstraintValidatorContext) bool

// ConstraintValidatorContext is jakarta.validation.ConstraintValidatorContext
// as far as this package implements it: the default violation, turning
// it off, and violations with a message template of the validator's own.
type ConstraintValidatorContext struct {
	defaultTemplate string
	disabled        bool
	templates       []string
}

// DisableDefaultConstraintViolation is disableDefaultConstraintViolation().
func (c *ConstraintValidatorContext) DisableDefaultConstraintViolation() { c.disabled = true }

// GetDefaultConstraintMessageTemplate is getDefaultConstraintMessageTemplate().
func (c *ConstraintValidatorContext) GetDefaultConstraintMessageTemplate() string {
	return c.defaultTemplate
}

// BuildConstraintViolationWithTemplate is buildConstraintViolationWithTemplate(template).
func (c *ConstraintValidatorContext) BuildConstraintViolationWithTemplate(template string) *ConstraintViolationBuilder {
	return &ConstraintViolationBuilder{context: c, template: template}
}

// ConstraintViolationBuilder is
// ConstraintValidatorContext.ConstraintViolationBuilder. A violation
// is reported at the validated property: the node builders
// (addPropertyNode and the rest) are not implemented, and are not in
// the model, so code that uses them does not convert.
type ConstraintViolationBuilder struct {
	context  *ConstraintValidatorContext
	template string
}

// AddConstraintViolation is addConstraintViolation().
func (b *ConstraintViolationBuilder) AddConstraintViolation() *ConstraintValidatorContext {
	b.context.templates = append(b.context.templates, b.template)
	return b.context
}

// custom runs a custom validator and returns the messages of the
// violations it leaves.
func (c *Constraint) custom(th any, value any) []string {
	ctx := &ConstraintValidatorContext{defaultTemplate: c.Message}
	if c.Custom(th, value, ctx) {
		return nil
	}
	templates := ctx.templates
	if !ctx.disabled {
		templates = append([]string{c.Message}, templates...)
	}
	if len(templates) == 0 {
		panic(newJava("jakarta.validation.ValidationException",
			"HV000033: At least one custom message must be created if the default error message gets disabled."))
	}
	out := make([]string, len(templates))
	for i, t := range templates {
		out[i] = c.interpolate(t)
	}
	return out
}

// ValidatorArgs is what building validators needs besides the dump.
type ValidatorArgs struct {
	JDK *json.JDK
	// Getter returns the accessor of a class's property (what a
	// generator emits as a closure), or nil.
	Getter func(class, property string) func(bean any) any
	// Custom returns the wrapped isValid of an application
	// ConstraintValidator class, or nil when it is not translated.
	Custom func(validatorClass string) CustomValidator
}

// ---- method validation: constraints on handler method parameters

// MethodValidation is what the MethodValidationInterceptor does around
// a handler method of a controller under @Validated: constraints on the
// parameters themselves (@Min on a @PathVariable). A @Valid body is not
// its business: the argument resolver has validated it by then.
type MethodValidation struct {
	// Method is the method's simple name; violations are reported as
	// "<method>.<parameter>: <message>".
	Method string
	Params []*ValidatedParam
	v      *Validator
}

// ValidatedParam is one constrained parameter.
type ValidatedParam struct {
	Index       int
	Name        string
	Constraints []*Constraint
}

// BuildMethodValidation turns the witness's record of one handler
// method into the check to run before it. It returns nil when there is
// nothing to check, and an error for what this package does not
// implement.
func BuildMethodValidation(method string, info *MVCMethodValidation, args *ValidatorArgs) (*MethodValidation, error) {
	if info == nil || info.Mode == "none" || info.Mode == "" {
		return nil, nil
	}
	if info.Mode != "aop" {
		return nil, notImplemented("Spring MVC's built-in method validation (constraints on the parameters of a controller that is not @Validated): " + method)
	}
	if info.ReturnValue != nil && len(info.ReturnValue.Constraints) > 0 {
		return nil, notImplemented("constraints on a handler method's return value: " + method)
	}
	mv := &MethodValidation{Method: method, v: &Validator{jdk: args.JDK}}
	for i := range info.Parameters {
		p := &info.Parameters[i]
		if len(p.Constraints) == 0 {
			continue
		}
		cs, err := convertConstraints(method, p.Constraints, args)
		if err != nil {
			return nil, err
		}
		mv.Params = append(mv.Params, &ValidatedParam{Index: p.Index, Name: p.Name, Constraints: cs})
	}
	if len(mv.Params) == 0 {
		return nil, nil
	}
	return mv, nil
}

// Check validates the bound arguments and raises
// ConstraintViolationException when one violates a constraint.
func (m *MethodValidation) Check(c *Ctx, args []any) {
	var violations []string
	for _, p := range m.Params {
		value := args[p.Index]
		null := m.v.null(value)
		for _, constraint := range p.Constraints {
			for _, message := range m.v.violations(c.Thread, constraint, value, null) {
				violations = append(violations, m.Method+"."+p.Name+": "+message)
			}
		}
	}
	if len(violations) > 0 {
		panic(newConstraintViolation(violations))
	}
}

// ConstraintViolationException is jakarta.validation.ConstraintViolationException.
type ConstraintViolationException struct {
	base
	// Violations are "<path>: <message>" for each violation.
	Violations []string
}

func newConstraintViolation(violations []string) *ConstraintViolationException {
	e := &ConstraintViolationException{Violations: violations}
	e.class = "jakarta.validation.ConstraintViolationException"
	e.message = strings.Join(violations, ", ")
	return e
}

func convertConstraints(where string, in []ConstraintInfo, args *ValidatorArgs) ([]*Constraint, error) {
	var cs []*Constraint
	for _, ci := range in {
		if len(ci.Composing) > 0 {
			return nil, fmt.Errorf("web: not implemented: composed constraint %s on %s", ci.Annotation, where)
		}
		attrs := map[string]any{}
		for k, v := range ci.Attributes {
			if k != "message" && k != "groups" && k != "payload" {
				attrs[k] = v
			}
		}
		if g, _ := ci.Attributes["groups"].([]any); len(g) > 0 {
			return nil, fmt.Errorf("web: not implemented: validation groups (%s on %s)", ci.Annotation, where)
		}
		c := &Constraint{Annotation: ci.Annotation, Message: ci.Message, Attrs: attrs}
		if len(ci.ValidatedBy) > 0 {
			if len(ci.ValidatedBy) > 1 {
				return nil, fmt.Errorf("web: not implemented: constraint %s on %s has several validators", ci.Annotation, where)
			}
			if args.Custom != nil {
				c.Custom = args.Custom(ci.ValidatedBy[0])
			}
			if c.Custom == nil {
				return nil, fmt.Errorf("web: the constraint validator %s (for %s on %s) is not translated", ci.ValidatedBy[0], ci.Annotation, where)
			}
		}
		if err := c.check(); err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
		cs = append(cs, c)
	}
	return cs, nil
}
