// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"reflect"
	"strconv"
)

// What translated application code calls: the members
// packs/models/spring-web.yaml and validation.yaml map Spring's and
// Jakarta Validation's API to, beyond the constructors and builders in
// http.go, exceptions.go and uri.go.

// HttpStatus is org.springframework.http.HttpStatus, and
// HttpStatusCode: the status code. HttpStatus.CREATED is HttpStatus(201).
type HttpStatus int32

// Value is value().
func (s HttpStatus) Value() int32 { return int32(s) }

// Name is the enum constant's name(), "" for a code without one.
func (s HttpStatus) Name() string { n, _ := statusName(int(s)); return n }

// GetReasonPhrase is getReasonPhrase().
func (s HttpStatus) GetReasonPhrase() string { r, _ := reasonPhrase(int(s)); return r }

// ToString is toString(): "201 CREATED".
func (s HttpStatus) ToString() string { return StatusString(int(s)) }

func (s HttpStatus) series() int { return int(s) / 100 }

// The is<Series>() tests of HttpStatusCode.
func (s HttpStatus) Is1xxInformational() bool { return s.series() == 1 }
func (s HttpStatus) Is2xxSuccessful() bool    { return s.series() == 2 }
func (s HttpStatus) Is3xxRedirection() bool   { return s.series() == 3 }
func (s HttpStatus) Is4xxClientError() bool   { return s.series() == 4 }
func (s HttpStatus) Is5xxServerError() bool   { return s.series() == 5 }
func (s HttpStatus) IsError() bool            { return s.series() == 4 || s.series() == 5 }

// HttpStatusValueOf is HttpStatus.valueOf(int).
func HttpStatusValueOf(code int32) HttpStatus {
	if _, ok := statusName(int(code)); !ok {
		panic(newJava("java.lang.IllegalArgumentException", "No matching constant for ["+strconv.Itoa(int(code))+"]"))
	}
	return HttpStatus(code)
}

// GetStatusCode is ResponseEntity.getStatusCode(); GetBody is getBody();
// GetHeaders is getHeaders().
func (e *ResponseEntity) GetStatusCode() HttpStatus { return HttpStatus(e.Status) }
func (e *ResponseEntity) GetBody() any              { return e.Body }
func (e *ResponseEntity) GetHeaders() *HttpHeaders  { return e.Headers }

// The setters and getters of ProblemDetail. A URI is given as its text.
func (p *ProblemDetail) SetType(uri string)   { p.Type = uri }
func (p *ProblemDetail) SetTitle(s string)    { p.Title = s }
func (p *ProblemDetail) SetDetail(s string)   { p.Detail = s }
func (p *ProblemDetail) SetStatus(code int32) { p.Status = int(code) }
func (p *ProblemDetail) SetInstance(uri string) {
	p.Instance = uri
}
func (p *ProblemDetail) GetTitle() string  { return problemTitle(p) }
func (p *ProblemDetail) GetDetail() string { return p.Detail }
func (p *ProblemDetail) GetStatus() int32  { return int32(p.Status) }

// HasErrors is BindingResult.hasErrors(); GetErrorCount is
// getErrorCount(); GetObjectName is getObjectName().
func (r *BindingResult) HasErrors() bool       { return len(r.Errors) > 0 }
func (r *BindingResult) GetErrorCount() int32  { return int32(len(r.Errors)) }
func (r *BindingResult) GetObjectName() string { return r.ObjectName }

// The getters of FieldError.
func (e *FieldError) GetField() string          { return e.Field }
func (e *FieldError) GetDefaultMessage() string { return e.DefaultMessage }
func (e *FieldError) GetObjectName() string     { return e.ObjectName }
func (e *FieldError) GetCode() string           { return e.Code }

// GetRejectedValue is getRejectedValue(): null where the pack holds a
// null of the property's Go type (the null String, a nil pointer).
func (e *FieldError) GetRejectedValue() any {
	if nullRejected(e.RejectedValue) {
		return nil
	}
	return e.RejectedValue
}

// nullRejected reports whether a rejected value is Java's null as the
// pack holds it (Validator.null, with the pack's own null String).
func nullRejected(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == NullString
	}
	switch rv := reflect.ValueOf(v); rv.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface:
		return rv.IsNil()
	}
	return false
}

// ConstraintValidator is jakarta.validation.ConstraintValidator as an
// application class implements it: its isValid, by the erased
// signature. The generator turns one into a CustomValidator with
// Custom.
type ConstraintValidator interface {
	IsValid(value any, context *ConstraintValidatorContext) bool
}

// Custom wraps a translated ConstraintValidator for ValidatorArgs.Custom.
func Custom(v ConstraintValidator) CustomValidator {
	return func(_ any, value any, context *ConstraintValidatorContext) bool { return v.IsValid(value, context) }
}

// urlParts is what RequestURL reads of a servlet request.
type urlParts interface {
	GetScheme() string
	GetServerName() string
	GetServerPort() int32
	GetRequestURI() string
}

// RequestURL is HttpServletRequest.getRequestURL() as text: scheme,
// host, the port unless it is the scheme's default, and the request URI.
func RequestURL(request urlParts) string {
	url := request.GetScheme() + "://" + request.GetServerName()
	if port := int(request.GetServerPort()); port != portOf(request.GetScheme(), 0) {
		url += ":" + strconv.Itoa(port)
	}
	return url + request.GetRequestURI()
}
