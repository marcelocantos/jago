// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	stdjson "encoding/json"
	"fmt"
	"os"
	"strings"
)

// MVCDump is what the witness records about an application's handler
// mappings and exception handlers (format 1; README.md, "For the
// witness"). The generator turns it into Route, Controller and Advice
// values; rt/web/webtest does the same at run time for the tests.
type MVCDump struct {
	Format int        `json:"format"`
	Routes []MVCRoute `json:"routes"`
	// Controllers are the @ExceptionHandler methods of each controller
	// class, most specific exception type first.
	Controllers map[string][]MVCHandler `json:"controllers"`
	// ControllerTypes lists, per controller class, the class with its
	// superclasses and interfaces, and its annotation types.
	ControllerTypes map[string]MVCControllerTypes `json:"controllerTypes"`
	Advice          []MVCAdvice                   `json:"advice"`
	// ExceptionTypes gives, for every exception type a handler names,
	// its superclasses, nearest first.
	ExceptionTypes map[string][]string `json:"exceptionTypes"`
}

// MVCControllerTypes is what advice selectors match a controller by.
type MVCControllerTypes struct {
	Assignable  []string `json:"assignable"`
	Annotations []string `json:"annotations"`
}

// MVCRoute is one RequestMappingInfo with its handler method.
type MVCRoute struct {
	Controller string `json:"controller"`
	// Method is Method.toGenericString().
	Method         string         `json:"method"`
	Paths          []string       `json:"paths"`
	Methods        []string       `json:"methods"`
	Params         []string       `json:"params"`
	Headers        []string       `json:"headers"`
	Consumes       []string       `json:"consumes"`
	Produces       []string       `json:"produces"`
	ResponseStatus *MVCStatus     `json:"responseStatus"`
	Parameters     []MVCParameter `json:"parameters"`
	// Returns is the generic return type.
	Returns string `json:"returns"`
	// Cors is the CorsConfiguration registered for the handler method
	// (@CrossOrigin, merged and defaulted), or null.
	Cors *MVCCors `json:"cors"`
	// MethodValidation says how Spring validates the arguments beyond a
	// @Valid body, and with which constraints.
	MethodValidation *MVCMethodValidation `json:"methodValidation"`
}

// MVCCors is a CorsConfiguration.
type MVCCors struct {
	AllowedOrigins        []string `json:"allowedOrigins"`
	AllowedOriginPatterns []string `json:"allowedOriginPatterns"`
	AllowedMethods        []string `json:"allowedMethods"`
	AllowedHeaders        []string `json:"allowedHeaders"`
	ExposedHeaders        []string `json:"exposedHeaders"`
	AllowCredentials      *bool    `json:"allowCredentials"`
	AllowPrivateNetwork   *bool    `json:"allowPrivateNetwork"`
	MaxAge                *int64   `json:"maxAge"`
}

// Config is the dump's configuration as a Route carries it.
func (c *MVCCors) Config() *Cors {
	if c == nil {
		return nil
	}
	return &Cors{
		AllowedOrigins: c.AllowedOrigins, AllowedOriginPatterns: c.AllowedOriginPatterns, AllowedMethods: c.AllowedMethods,
		AllowedHeaders: c.AllowedHeaders, ExposedHeaders: c.ExposedHeaders, AllowCredentials: c.AllowCredentials,
		AllowPrivateNetwork: c.AllowPrivateNetwork, MaxAge: c.MaxAge,
	}
}

// MVCMethodValidation is the method validation of one handler method.
type MVCMethodValidation struct {
	// Mode is "aop" when the controller is @Validated (directly or
	// through an interface) and proxied by the
	// MethodValidationPostProcessor, "builtin" for Spring MVC's own
	// method validation, "none" otherwise.
	Mode        string                `json:"mode"`
	Parameters  []MVCValidatedParam   `json:"parameters"`
	ReturnValue *MVCValidatedReturned `json:"returnValue"`
}

// MVCValidatedParam is one parameter's ParameterDescriptor.
type MVCValidatedParam struct {
	Index       int              `json:"index"`
	Name        string           `json:"name"`
	Type        string           `json:"type"`
	Cascaded    bool             `json:"cascaded"`
	Constraints []ConstraintInfo `json:"constraints"`
}

// MVCValidatedReturned is the ReturnValueDescriptor.
type MVCValidatedReturned struct {
	Cascaded    bool             `json:"cascaded"`
	Constraints []ConstraintInfo `json:"constraints"`
}

// MVCStatus is a @ResponseStatus.
type MVCStatus struct {
	Code   int    `json:"code"`
	Reason string `json:"reason"`
}

// MVCParameter is one handler method parameter.
type MVCParameter struct {
	Name string `json:"name"`
	// Type is the generic type; QualifiedType is
	// ClassUtils.getQualifiedName of the raw type; TypeDescriptor is
	// TypeDescriptor.toString() and NestedTypeDescriptor the same for
	// the type argument of an Optional.
	Type                 string          `json:"type"`
	QualifiedType        string          `json:"qualifiedType"`
	TypeDescriptor       string          `json:"typeDescriptor"`
	NestedTypeDescriptor *string         `json:"nestedTypeDescriptor"`
	Annotations          []MVCAnnotation `json:"annotations"`
}

// MVCAnnotation is an annotation with its attribute values.
type MVCAnnotation struct {
	Type       string         `json:"type"`
	Attributes map[string]any `json:"attributes"`
}

// Annotation returns the parameter's annotation of a type, or nil.
func (p *MVCParameter) Annotation(class string) *MVCAnnotation {
	for i := range p.Annotations {
		if p.Annotations[i].Type == class {
			return &p.Annotations[i]
		}
	}
	return nil
}

// String returns a String attribute, "" when absent.
func (a *MVCAnnotation) String(name string) string {
	s, _ := a.Attributes[name].(string)
	return s
}

// Bool returns a boolean attribute.
func (a *MVCAnnotation) Bool(name string) bool {
	b, _ := a.Attributes[name].(bool)
	return b
}

// DefaultNone is ValueConstants.DEFAULT_NONE: the defaultValue of an
// annotation that gives none.
const DefaultNone = "\n\t\t\n\t\t\n\n\t\t\t\t\n"

// MVCHandler is one @ExceptionHandler method.
type MVCHandler struct {
	Method     string   `json:"method"`
	Exceptions []string `json:"exceptions"`
	// Parameters are the method's generic parameter types.
	Parameters     []string   `json:"parameters"`
	ResponseStatus *MVCStatus `json:"responseStatus"`
	Returns        string     `json:"returns"`
}

// MVCAdvice is one @ControllerAdvice bean.
type MVCAdvice struct {
	Class              string       `json:"class"`
	Order              int          `json:"order"`
	BasePackages       []string     `json:"basePackages"`
	BasePackageClasses []string     `json:"basePackageClasses"`
	AssignableTypes    []string     `json:"assignableTypes"`
	Annotations        []string     `json:"annotations"`
	Handlers           []MVCHandler `json:"handlers"`
}

// Packages are the packages the advice selects: basePackages and the
// packages of basePackageClasses.
func (a *MVCAdvice) Packages() []string {
	out := append([]string{}, a.BasePackages...)
	for _, c := range a.BasePackageClasses {
		if i := strings.LastIndexByte(c, '.'); i >= 0 {
			out = append(out, c[:i])
		}
	}
	return out
}

func loadDump(path string, into any, format *int) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := stdjson.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if *format != 1 {
		return fmt.Errorf("%s: witness dump format %d is not supported (want 1)", path, *format)
	}
	return nil
}

// LoadMVCDump reads a dump file.
func LoadMVCDump(path string) (*MVCDump, error) {
	d := &MVCDump{}
	return d, loadDump(path, d, &d.Format)
}

// LoadValidationDump reads a dump file.
func LoadValidationDump(path string) (*ValidationDump, error) {
	d := &ValidationDump{}
	return d, loadDump(path, d, &d.Format)
}
