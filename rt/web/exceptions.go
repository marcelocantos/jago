// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/json"
)

// NullString is java.NullString: the Go value of a null String.
const NullString = "\xff"

// Exception is a throwable Spring MVC itself raises, or one of Spring's
// exception types that application code throws (ResponseStatusException).
// They are raised with panic, as translated code raises Java throwables.
//
// Until rt/java settles these are plain Go types rather than rt/java
// throwables; see README.md, "Open ends".
type Exception interface {
	error
	// JavaClass is the exception's class name.
	JavaClass() string
	// GetMessage is Throwable.getMessage(); NullString when null.
	GetMessage() string
	// GetCause is Throwable.getCause(): a Java throwable or nil.
	GetCause() any
}

// ErrorResponse is org.springframework.web.ErrorResponse: an exception
// that knows its status, headers and RFC 9457 body.
type ErrorResponse interface {
	Exception
	// StatusCode is getStatusCode().value().
	StatusCode() int
	// Detail is getBody().getDetail(); ok false when null.
	Detail() (detail string, ok bool)
	// ResponseHeaders is getHeaders().
	ResponseHeaders() *HttpHeaders
}

// base carries what every exception here shares.
type base struct {
	class   string
	message string
	cause   any
}

func (b *base) JavaClass() string  { return b.class }
func (b *base) GetMessage() string { return b.message }
func (b *base) GetCause() any      { return b.cause }
func (b *base) Error() string {
	if b.message == NullString {
		return b.class
	}
	return b.class + ": " + b.message
}

// JavaException stands for a JDK exception Spring raises
// (IllegalStateException for an ambiguous mapping, for example) when no
// rt/java binding supplies the real one.
type JavaException struct{ base }

// springError is a Spring MVC exception that implements ErrorResponse.
type springError struct {
	base
	status   int
	detail   string
	noDetail bool
	headers  *HttpHeaders
	// plain makes DefaultHandlerExceptionResolver call sendError without
	// a message, as it does for the exceptions that predate ErrorResponse.
	plain bool
}

func (e *springError) StatusCode() int               { return e.status }
func (e *springError) ResponseHeaders() *HttpHeaders { return e.headers }
func (e *springError) Detail() (string, bool) {
	return e.detail, !e.noDetail
}

const springWeb = "org.springframework.web."

// The exceptions Spring MVC raises while choosing a handler and binding
// its arguments. Each exported type exposes what application code reads
// from the Java class.
type (
	HttpRequestMethodNotSupportedException struct {
		springError
		Method    string
		Supported []string
	}
	HttpMediaTypeNotSupportedException struct {
		springError
		ContentType string
		Supported   []MediaType
	}
	HttpMediaTypeNotAcceptableException struct {
		springError
		Supported []MediaType
	}
	MissingServletRequestParameterException struct {
		springError
		ParameterName string
		ParameterType string
	}
	MissingRequestHeaderException struct {
		springError
		HeaderName string
	}
	MissingRequestCookieException struct {
		springError
		CookieName string
	}
	MissingPathVariableException struct {
		springError
		VariableName string
	}
	UnsatisfiedServletRequestParameterException struct{ springError }
	MethodArgumentTypeMismatchException         struct {
		springError
		Name         string
		Value        any
		RequiredType string
	}
	HttpMessageNotReadableException struct {
		springError
		// JSON is the Jackson failure, when that is the cause.
		JSON *json.Error
	}
	HttpMessageConversionException  struct{ springError }
	HttpMessageNotWritableException struct{ springError }
	NoResourceFoundException        struct {
		springError
		ResourcePath string
	}
	MethodArgumentNotValidException struct {
		springError
		Result *BindingResult
	}
)

func simpleName(javaType string) string {
	if i := strings.LastIndexAny(javaType, ".$"); i >= 0 {
		return javaType[i+1:]
	}
	return javaType
}

func newMethodNotSupported(method string, supported []string) *HttpRequestMethodNotSupportedException {
	e := &HttpRequestMethodNotSupportedException{Method: method, Supported: supported}
	e.class = springWeb + "HttpRequestMethodNotSupportedException"
	e.message = "Request method '" + method + "' is not supported"
	e.status = http.StatusMethodNotAllowed
	e.detail = "Method '" + method + "' is not supported."
	if len(supported) > 0 {
		e.headers = NewHttpHeaders()
		e.headers.Set("Allow", strings.Join(supported, ", "))
	}
	return e
}

func newMediaTypeNotSupported(contentType string, parseError bool, supported []MediaType, method string) *HttpMediaTypeNotSupportedException {
	e := &HttpMediaTypeNotSupportedException{ContentType: contentType, Supported: supported}
	e.class = springWeb + "HttpMediaTypeNotSupportedException"
	e.status = http.StatusUnsupportedMediaType
	if parseError {
		e.message = contentType
		e.detail = "Could not parse Content-Type."
	} else {
		e.message = "Content-Type '" + contentType + "' is not supported"
		e.detail = "Content-Type '" + contentType + "' is not supported."
	}
	if len(supported) > 0 {
		e.headers = NewHttpHeaders()
		e.headers.Set("Accept", joinMedia(supported))
		if method == http.MethodPatch {
			e.headers.Set("Accept-Patch", joinMedia(supported))
		}
	}
	return e
}

func newNotAcceptable(supported []MediaType, parseError string) *HttpMediaTypeNotAcceptableException {
	e := &HttpMediaTypeNotAcceptableException{Supported: supported}
	e.class = springWeb + "HttpMediaTypeNotAcceptableException"
	e.status = http.StatusNotAcceptable
	if parseError != "" {
		e.message = parseError
		e.detail = "Could not parse Accept header."
	} else {
		e.message = "No acceptable representation"
		e.detail = "Acceptable representations: [" + joinMedia(supported) + "]."
	}
	if len(supported) > 0 {
		e.headers = NewHttpHeaders()
		e.headers.Set("Accept", joinMedia(supported))
	}
	return e
}

func newMissingParam(name, javaType string, afterConversion bool) *MissingServletRequestParameterException {
	e := &MissingServletRequestParameterException{ParameterName: name, ParameterType: simpleName(javaType)}
	e.class = springWeb + "bind.MissingServletRequestParameterException"
	e.status = http.StatusBadRequest
	e.message = "Required request parameter '" + name + "' for method parameter type " + e.ParameterType + " is " + missingSuffix(afterConversion)
	e.detail = "Required parameter '" + name + "' is not present."
	return e
}

func missingSuffix(afterConversion bool) string {
	if afterConversion {
		return "present but converted to null"
	}
	return "not present"
}

func newMissingHeader(name, javaType string, afterConversion bool) *MissingRequestHeaderException {
	e := &MissingRequestHeaderException{HeaderName: name}
	e.class = springWeb + "bind.MissingRequestHeaderException"
	e.status = http.StatusBadRequest
	e.message = "Required request header '" + name + "' for method parameter type " + simpleName(javaType) + " is " + missingSuffix(afterConversion)
	e.detail = "Required header '" + name + "' is not present."
	return e
}

func newMissingCookie(name, javaType string, afterConversion bool) *MissingRequestCookieException {
	e := &MissingRequestCookieException{CookieName: name}
	e.class = springWeb + "bind.MissingRequestCookieException"
	e.status = http.StatusBadRequest
	e.message = "Required cookie '" + name + "' for method parameter type " + simpleName(javaType) + " is " + missingSuffix(afterConversion)
	e.detail = "Required cookie '" + name + "' is not present."
	return e
}

func newMissingPathVariable(name, javaType string, afterConversion bool) *MissingPathVariableException {
	e := &MissingPathVariableException{VariableName: name}
	e.class = springWeb + "bind.MissingPathVariableException"
	e.status = http.StatusInternalServerError
	if afterConversion {
		e.status = http.StatusBadRequest
	}
	e.message = "Required URI template variable '" + name + "' for method parameter type " + simpleName(javaType) + " is " + missingSuffix(afterConversion)
	e.detail = "Required path variable '" + name + "' is not present."
	return e
}

func newUnsatisfiedParams(conditions [][]string, actual string) *UnsatisfiedServletRequestParameterException {
	e := &UnsatisfiedServletRequestParameterException{}
	e.class = springWeb + "bind.UnsatisfiedServletRequestParameterException"
	e.status = http.StatusBadRequest
	var b strings.Builder
	b.WriteString("Parameter conditions ")
	for i, c := range conditions {
		if i > 0 {
			b.WriteString(" OR ")
		}
		b.WriteString("\"" + strings.Join(c, ", ") + "\"")
	}
	b.WriteString(" not met for actual request parameters: " + actual)
	e.message = b.String()
	e.detail = "Invalid request parameters."
	return e
}

func newTypeMismatch(p *Param, value any, sourceType, cause string) *MethodArgumentTypeMismatchException {
	e := &MethodArgumentTypeMismatchException{Name: p.Name, Value: value, RequiredType: p.Type}
	e.class = springWeb + "method.annotation.MethodArgumentTypeMismatchException"
	e.status = http.StatusBadRequest
	e.plain = true
	name := p.Name
	if p.JavaName != "" {
		name = p.JavaName
	}
	e.Name = name
	e.message = "Method parameter '" + name + "': Failed to convert value of type '" + sourceType + "' to required type '" + p.Type + "'; " + cause
	e.detail = "Failed to convert '" + name + "' with value: '" + fmt.Sprint(value) + "'"
	return e
}

func newNotReadable(message string, jerr *json.Error) *HttpMessageNotReadableException {
	e := &HttpMessageNotReadableException{JSON: jerr}
	e.class = "org.springframework.http.converter.HttpMessageNotReadableException"
	e.status = http.StatusBadRequest
	e.plain = true
	e.message = message
	e.detail = "Failed to read request"
	if jerr != nil {
		e.cause = jerr
	}
	return e
}

func newConversion(message string, cause any) *HttpMessageConversionException {
	e := &HttpMessageConversionException{}
	e.class = "org.springframework.http.converter.HttpMessageConversionException"
	e.status = http.StatusInternalServerError
	e.message = message
	e.cause = cause
	return e
}

func newNotWritable(message string, cause any) *HttpMessageNotWritableException {
	e := &HttpMessageNotWritableException{}
	e.class = "org.springframework.http.converter.HttpMessageNotWritableException"
	e.status = http.StatusInternalServerError
	e.plain = true
	e.message = message
	e.detail = "Failed to write request"
	e.cause = cause
	return e
}

func newNoResource(method, path string) *NoResourceFoundException {
	e := &NoResourceFoundException{ResourcePath: path}
	e.class = springWeb + "servlet.resource.NoResourceFoundException"
	e.status = http.StatusNotFound
	e.message = "No static resource " + path + "."
	e.detail = e.message
	return e
}

func newJava(class, message string) *JavaException {
	return &JavaException{base{class: class, message: message}}
}

// GetMostSpecificCause is NestedRuntimeException.getMostSpecificCause:
// the innermost cause, or the exception itself.
func (e *HttpMessageNotReadableException) GetMostSpecificCause() any {
	if e.JSON != nil {
		return e.JSON
	}
	return e
}

// ---- ResponseStatusException and ErrorResponseException

// ResponseStatusException is
// org.springframework.web.server.ResponseStatusException.
type ResponseStatusException struct {
	Status int
	// Reason is the reason given; NullString when none was.
	Reason  string
	Cause   any
	Headers *HttpHeaders
}

// NewResponseStatusException is ResponseStatusException(status, reason, cause).
func NewResponseStatusException(status int, reason string, cause any) *ResponseStatusException {
	return &ResponseStatusException{Status: status, Reason: reason, Cause: cause}
}

func (e *ResponseStatusException) JavaClass() string {
	return springWeb + "server.ResponseStatusException"
}

// GetMessage is ResponseStatusException.getMessage: the status and the
// quoted reason.
func (e *ResponseStatusException) GetMessage() string {
	msg := StatusString(e.Status)
	if e.Reason != NullString {
		msg += " \"" + e.Reason + "\""
	}
	return msg
}
func (e *ResponseStatusException) GetCause() any   { return e.Cause }
func (e *ResponseStatusException) Error() string   { return e.JavaClass() + ": " + e.GetMessage() }
func (e *ResponseStatusException) StatusCode() int { return e.Status }
func (e *ResponseStatusException) Detail() (string, bool) {
	return e.Reason, e.Reason != NullString
}
func (e *ResponseStatusException) ResponseHeaders() *HttpHeaders { return e.Headers }

// GetReason is getReason(); GetStatusCode is getStatusCode().value().
func (e *ResponseStatusException) GetReason() string { return e.Reason }

// ProblemDetail is org.springframework.http.ProblemDetail.
type ProblemDetail struct {
	// Type is the type URI; "" means about:blank.
	Type string
	// Title, Detail and Instance are NullString when null.
	Title    string
	Status   int
	Detail   string
	Instance string
	// Properties are the extension members, in insertion order.
	Properties []ProblemProperty
}

// ProblemProperty is one extension member of a ProblemDetail.
type ProblemProperty struct {
	Name  string
	Value any
}

// ProblemForStatus is ProblemDetail.forStatus.
func ProblemForStatus(status int) *ProblemDetail {
	return &ProblemDetail{Status: status, Title: NullString, Detail: NullString, Instance: NullString}
}

// ProblemForStatusAndDetail is ProblemDetail.forStatusAndDetail.
func ProblemForStatusAndDetail(status int, detail string) *ProblemDetail {
	p := ProblemForStatus(status)
	p.Detail = detail
	return p
}

// SetProperty is ProblemDetail.setProperty.
func (p *ProblemDetail) SetProperty(name string, value any) {
	for i := range p.Properties {
		if p.Properties[i].Name == name {
			p.Properties[i].Value = value
			return
		}
	}
	p.Properties = append(p.Properties, ProblemProperty{name, value})
}

// ErrorResponseException is org.springframework.web.ErrorResponseException.
type ErrorResponseException struct {
	Status  int
	Body    *ProblemDetail
	Cause   any
	Headers *HttpHeaders
}

func (e *ErrorResponseException) JavaClass() string { return springWeb + "ErrorResponseException" }
func (e *ErrorResponseException) GetMessage() string {
	return StatusString(e.Status) + ", ProblemDetail[type='" + problemType(e.Body) + "', title='" + javaStr(problemTitle(e.Body)) +
		"', status=" + strconv.Itoa(e.Body.Status) + ", detail='" + javaStr(e.Body.Detail) + "', instance='" + javaStr(e.Body.Instance) + "', properties='" + "null" + "']"
}
func (e *ErrorResponseException) GetCause() any                 { return e.Cause }
func (e *ErrorResponseException) Error() string                 { return e.JavaClass() + ": " + e.GetMessage() }
func (e *ErrorResponseException) StatusCode() int               { return e.Status }
func (e *ErrorResponseException) ResponseHeaders() *HttpHeaders { return e.Headers }
func (e *ErrorResponseException) Detail() (string, bool) {
	return e.Body.Detail, e.Body.Detail != NullString
}

func javaStr(s string) string {
	if s == NullString {
		return "null"
	}
	return s
}

func problemType(p *ProblemDetail) string {
	if p.Type == "" {
		return "about:blank"
	}
	return p.Type
}

// problemTitle is ProblemDetail.getTitle: the reason phrase when unset.
func problemTitle(p *ProblemDetail) string {
	if p.Title != NullString {
		return p.Title
	}
	if phrase, ok := reasonPhrases[p.Status]; ok {
		return phrase
	}
	return NullString
}

// problem is ErrorResponse.getBody for an exception.
func problem(e ErrorResponse) *ProblemDetail {
	switch x := e.(type) {
	case *ErrorResponseException:
		return x.Body
	}
	p := ProblemForStatus(e.StatusCode())
	if d, ok := e.Detail(); ok {
		p.Detail = d
	}
	return p
}
