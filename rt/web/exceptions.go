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
		// A request without a Content-Type: the message leaves the
		// type out, the detail says 'null'.
		e.message = "Content-Type is not supported"
		if contentType != "" {
			e.message = "Content-Type '" + contentType + "' is not supported"
		} else {
			contentType = "null"
		}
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
	e.message = "Method parameter '" + name + "': Failed to convert value of type '" + sourceType + "' to required type '" + p.Type + "'; " + cause
	text := fmt.Sprint(value)
	if arr, ok := value.([]string); ok {
		// A String[] prints as Object.toString() does: its class and
		// identity hash, which no two runs share.
		text = fmt.Sprintf("[Ljava.lang.String;@%x", identityHash(arr))
	}
	e.detail = "Failed to convert '" + name + "' with value: '" + text + "'"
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

// newNoResource is the exception the resource handler raises. Spring 7
// names the request path in the message as well; the detail stays.
func newNoResource(method, path, requestPath string, spring7 bool) *NoResourceFoundException {
	e := &NoResourceFoundException{ResourcePath: path}
	e.class = springWeb + "servlet.resource.NoResourceFoundException"
	e.status = http.StatusNotFound
	e.message = "No static resource " + path + "."
	e.detail = e.message
	if spring7 {
		e.message = "No static resource " + path + " for request '" + requestPath + "'."
	}
	return e
}

func newJava(class, message string) *JavaException {
	return &JavaException{base{class: class, message: message}}
}

// GetMostSpecificCause is NestedRuntimeException.getMostSpecificCause:
// the innermost cause, or the exception itself. For a Jackson failure
// it is a *Cause carrying the innermost exception's class and message,
// unless a creator or factory of the application threw, in which case
// it is that throwable.
func (e *HttpMessageNotReadableException) GetMostSpecificCause() any {
	if e.JSON == nil {
		return e
	}
	if e.JSON.Cause != nil {
		return e.JSON.Cause
	}
	class, message := e.JSON.MostSpecific()
	return &Cause{base{class: class, message: message}}
}

// Cause is an exception of a library this package stands in for
// (Jackson, java.time), known by its class and message only.
type Cause struct{ base }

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

// propertiesString is the properties map's toString(): "null" when no
// property was set.
func (p *ProblemDetail) propertiesString() string {
	if len(p.Properties) == 0 {
		return "null"
	}
	parts := make([]string, len(p.Properties))
	for i, prop := range p.Properties {
		parts[i] = prop.Name + "=" + javaToString(prop.Value)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// javaToString is String.valueOf for the values this package can
// print itself: Strings and boxed primitives.
func javaToString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return javaStr(x)
	case *int32:
		return strconv.Itoa(int(*x))
	case *int64:
		return strconv.FormatInt(*x, 10)
	case *bool:
		return strconv.FormatBool(*x)
	case *float64:
		return json.FormatDouble(*x)
	case int32, int64, bool:
		return fmt.Sprint(x)
	case float64:
		return json.FormatDouble(x)
	case fmt.Stringer:
		return x.String()
	}
	return fmt.Sprint(v)
}

// ErrorResponseException is org.springframework.web.ErrorResponseException.
type ErrorResponseException struct {
	Status  int
	Body    *ProblemDetail
	Cause   any
	Headers *HttpHeaders
}

func (e *ErrorResponseException) JavaClass() string  { return springWeb + "ErrorResponseException" }
func (e *ErrorResponseException) GetMessage() string { return e.message(false) }

// message is getMessage() on a Spring line: Spring 7's ProblemDetail
// has no default type and prints null for an unset one.
func (e *ErrorResponseException) message(spring7 bool) string {
	typ := problemType(e.Body)
	if spring7 && e.Body.Type == "" {
		typ = "null"
	}
	return StatusString(e.Status) + ", ProblemDetail[type='" + typ + "', title='" + javaStr(problemTitle(e.Body)) +
		"', status=" + strconv.Itoa(e.Body.Status) + ", detail='" + javaStr(e.Body.Detail) + "', instance='" + javaStr(e.Body.Instance) + "', properties='" + e.Body.propertiesString() + "']"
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
	if phrase, ok := reasonPhrase(p.Status); ok {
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

// ---- the class hierarchy of the exceptions above

const invalidParameter = "org.apache.tomcat.util.http.InvalidParameterException"

const (
	servletException  = "jakarta.servlet.ServletException"
	bindingException  = springWeb + "bind.ServletRequestBindingException"
	missingValue      = springWeb + "bind.MissingRequestValueException"
	mediaTypeEx       = springWeb + "HttpMediaTypeException"
	nestedRuntime     = "org.springframework.core.NestedRuntimeException"
	conversionEx      = "org.springframework.http.converter.HttpMessageConversionException"
	errorResponseEx   = springWeb + "ErrorResponseException"
	responseStatusEx  = springWeb + "server.ResponseStatusException"
	javaException     = "java.lang.Exception"
	javaRuntime       = "java.lang.RuntimeException"
	javaThrowable     = "java.lang.Throwable"
	errorResponseType = springWeb + "ErrorResponse"
)

// superclass is the direct superclass of each Spring exception class
// this package raises, and of the classes between them and the JDK's.
var superclass = map[string]string{
	springWeb + "HttpRequestMethodNotSupportedException": servletException,
	springWeb + "HttpMediaTypeNotSupportedException":     mediaTypeEx,
	springWeb + "HttpMediaTypeNotAcceptableException":    mediaTypeEx,
	mediaTypeEx: servletException,
	springWeb + "bind.MissingServletRequestParameterException": missingValue,
	springWeb + "bind.MissingRequestHeaderException":           missingValue,
	springWeb + "bind.MissingRequestCookieException":           missingValue,
	springWeb + "bind.MissingPathVariableException":            missingValue,
	missingValue: bindingException,
	springWeb + "bind.UnsatisfiedServletRequestParameterException": bindingException,
	bindingException: servletException,
	springWeb + "servlet.resource.NoResourceFoundException": servletException,
	servletException: javaException,
	springWeb + "method.annotation.MethodArgumentTypeMismatchException":  "org.springframework.beans.TypeMismatchException",
	"org.springframework.beans.TypeMismatchException":                    "org.springframework.beans.PropertyAccessException",
	"org.springframework.beans.PropertyAccessException":                  "org.springframework.beans.BeansException",
	"org.springframework.beans.BeansException":                           nestedRuntime,
	"org.springframework.http.converter.HttpMessageNotReadableException": conversionEx,
	"org.springframework.http.converter.HttpMessageNotWritableException": conversionEx,
	conversionEx: nestedRuntime,
	springWeb + "bind.MethodArgumentNotValidException": "org.springframework.validation.BindException",
	"org.springframework.validation.BindException":     javaException,
	responseStatusEx: errorResponseEx,
	errorResponseEx:  nestedRuntime,
	nestedRuntime:    javaRuntime,
	"jakarta.validation.ConstraintViolationException": "jakarta.validation.ValidationException",
	"jakarta.validation.ValidationException":          javaRuntime,
	// Tomcat 11's refusal of a parameter it cannot decode.
	invalidParameter: "java.lang.IllegalStateException",
	postTooLarge:     "java.lang.IllegalStateException",
	// The JDK exceptions this package raises itself (JavaException).
	"java.time.DateTimeException":        javaRuntime,
	"java.lang.IllegalStateException":    javaRuntime,
	"java.lang.IllegalArgumentException": javaRuntime,
	javaRuntime:                          javaException,
	javaException:                        javaThrowable,
}

// InstanceOf reports whether ex is one of this package's exceptions and
// an instance of the named class (or, for ErrorResponse, implements
// it). The generator's Matches for an @ExceptionHandler type is
// web.InstanceOf(ex, T) or the Java runtime's own test.
func InstanceOf(ex any, class string) bool {
	x, ok := ex.(Exception)
	if !ok {
		return false
	}
	if class == errorResponseType {
		_, is := ex.(ErrorResponse)
		return is
	}
	for c := x.JavaClass(); c != ""; c = superclass[c] {
		if c == class {
			return true
		}
	}
	return false
}

// identityHash stands in for System.identityHashCode of an array.
func identityHash(arr []string) uint32 {
	h := uint32(2166136261)
	for _, s := range arr {
		for i := 0; i < len(s); i++ {
			h = (h ^ uint32(s[i])) * 16777619
		}
		h = (h ^ 0xff) * 16777619
	}
	return h & 0x7fffffff
}
