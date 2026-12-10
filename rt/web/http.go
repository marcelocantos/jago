// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"net/http"
	"strconv"
	"strings"
)

// statusNames are the constants of org.springframework.http.HttpStatus
// that HttpStatus.valueOf resolves each code to.
var statusNames = map[int]string{
	100: "CONTINUE", 101: "SWITCHING_PROTOCOLS", 102: "PROCESSING", 103: "EARLY_HINTS",
	200: "OK", 201: "CREATED", 202: "ACCEPTED", 203: "NON_AUTHORITATIVE_INFORMATION", 204: "NO_CONTENT", 205: "RESET_CONTENT",
	206: "PARTIAL_CONTENT", 207: "MULTI_STATUS", 208: "ALREADY_REPORTED", 226: "IM_USED",
	300: "MULTIPLE_CHOICES", 301: "MOVED_PERMANENTLY", 302: "FOUND", 303: "SEE_OTHER", 304: "NOT_MODIFIED", 305: "USE_PROXY",
	307: "TEMPORARY_REDIRECT", 308: "PERMANENT_REDIRECT",
	400: "BAD_REQUEST", 401: "UNAUTHORIZED", 402: "PAYMENT_REQUIRED", 403: "FORBIDDEN", 404: "NOT_FOUND", 405: "METHOD_NOT_ALLOWED",
	406: "NOT_ACCEPTABLE", 407: "PROXY_AUTHENTICATION_REQUIRED", 408: "REQUEST_TIMEOUT", 409: "CONFLICT", 410: "GONE",
	411: "LENGTH_REQUIRED", 412: "PRECONDITION_FAILED", 413: "PAYLOAD_TOO_LARGE", 414: "URI_TOO_LONG", 415: "UNSUPPORTED_MEDIA_TYPE",
	416: "REQUESTED_RANGE_NOT_SATISFIABLE", 417: "EXPECTATION_FAILED", 418: "I_AM_A_TEAPOT", 419: "INSUFFICIENT_SPACE_ON_RESOURCE",
	420: "METHOD_FAILURE", 421: "DESTINATION_LOCKED", 422: "UNPROCESSABLE_ENTITY", 423: "LOCKED", 424: "FAILED_DEPENDENCY",
	425: "TOO_EARLY", 426: "UPGRADE_REQUIRED", 428: "PRECONDITION_REQUIRED", 429: "TOO_MANY_REQUESTS",
	431: "REQUEST_HEADER_FIELDS_TOO_LARGE", 451: "UNAVAILABLE_FOR_LEGAL_REASONS",
	500: "INTERNAL_SERVER_ERROR", 501: "NOT_IMPLEMENTED", 502: "BAD_GATEWAY", 503: "SERVICE_UNAVAILABLE", 504: "GATEWAY_TIMEOUT",
	505: "HTTP_VERSION_NOT_SUPPORTED", 506: "VARIANT_ALSO_NEGOTIATES", 507: "INSUFFICIENT_STORAGE", 508: "LOOP_DETECTED",
	509: "BANDWIDTH_LIMIT_EXCEEDED", 510: "NOT_EXTENDED", 511: "NETWORK_AUTHENTICATION_REQUIRED",
}

// reasonPhrases are HttpStatus.getReasonPhrase().
var reasonPhrases = map[int]string{
	100: "Continue", 101: "Switching Protocols", 102: "Processing", 103: "Early Hints",
	200: "OK", 201: "Created", 202: "Accepted", 203: "Non-Authoritative Information", 204: "No Content", 205: "Reset Content",
	206: "Partial Content", 207: "Multi-Status", 208: "Already Reported", 226: "IM Used",
	300: "Multiple Choices", 301: "Moved Permanently", 302: "Found", 303: "See Other", 304: "Not Modified", 305: "Use Proxy",
	307: "Temporary Redirect", 308: "Permanent Redirect",
	400: "Bad Request", 401: "Unauthorized", 402: "Payment Required", 403: "Forbidden", 404: "Not Found", 405: "Method Not Allowed",
	406: "Not Acceptable", 407: "Proxy Authentication Required", 408: "Request Timeout", 409: "Conflict", 410: "Gone",
	411: "Length Required", 412: "Precondition Failed", 413: "Payload Too Large", 414: "URI Too Long", 415: "Unsupported Media Type",
	416: "Requested range not satisfiable", 417: "Expectation Failed", 418: "I'm a teapot", 419: "Insufficient Space On Resource",
	420: "Method Failure", 421: "Destination Locked", 422: "Unprocessable Entity", 423: "Locked", 424: "Failed Dependency",
	425: "Too Early", 426: "Upgrade Required", 428: "Precondition Required", 429: "Too Many Requests",
	431: "Request Header Fields Too Large", 451: "Unavailable For Legal Reasons",
	500: "Internal Server Error", 501: "Not Implemented", 502: "Bad Gateway", 503: "Service Unavailable", 504: "Gateway Timeout",
	505: "HTTP Version not supported", 506: "Variant Also Negotiates", 507: "Insufficient Storage", 508: "Loop Detected",
	509: "Bandwidth Limit Exceeded", 510: "Not Extended", 511: "Network Authentication Required",
}

// StatusString is HttpStatusCode.toString(): "404 NOT_FOUND", or the
// bare number for a code HttpStatus has no constant for.
func StatusString(code int) string {
	if name, ok := statusNames[code]; ok {
		return strconv.Itoa(code) + " " + name
	}
	return strconv.Itoa(code)
}

// StatusValueOf is HttpStatus.valueOf(int): it panics with
// IllegalArgumentException for a code without a constant.
func (a *App) StatusValueOf(code int) int {
	if _, ok := statusNames[code]; !ok {
		panic(a.javaException("java.lang.IllegalArgumentException", "No matching constant for ["+strconv.Itoa(code)+"]"))
	}
	return code
}

// HttpHeaders is org.springframework.http.HttpHeaders: an ordered,
// case-insensitive multi-map.
type HttpHeaders struct {
	names  []string
	values map[string][]string
}

// NewHttpHeaders is new HttpHeaders().
func NewHttpHeaders() *HttpHeaders { return &HttpHeaders{values: map[string][]string{}} }

func (h *HttpHeaders) key(name string) string { return strings.ToLower(name) }

// Add is HttpHeaders.add.
func (h *HttpHeaders) Add(name, value string) {
	k := h.key(name)
	if _, ok := h.values[k]; !ok {
		h.names = append(h.names, name)
	}
	h.values[k] = append(h.values[k], value)
}

// Set is HttpHeaders.set.
func (h *HttpHeaders) Set(name, value string) {
	k := h.key(name)
	if _, ok := h.values[k]; !ok {
		h.names = append(h.names, name)
	}
	h.values[k] = []string{value}
}

// Get returns the values of a header.
func (h *HttpHeaders) Get(name string) []string {
	if h == nil {
		return nil
	}
	return h.values[h.key(name)]
}

// GetFirst is HttpHeaders.getFirst; NullString when absent.
func (h *HttpHeaders) GetFirst(name string) string {
	if v := h.Get(name); len(v) > 0 {
		return v[0]
	}
	return NullString
}

// Each visits the headers in insertion order.
func (h *HttpHeaders) Each(visit func(name string, values []string)) {
	if h == nil {
		return
	}
	for _, n := range h.names {
		visit(n, h.values[h.key(n)])
	}
}

// ResponseEntity is org.springframework.http.ResponseEntity.
type ResponseEntity struct {
	Status  int
	Headers *HttpHeaders
	// Body is the body in the encoding's form; nil for none.
	Body any
}

// EntityBuilder is ResponseEntity.BodyBuilder (and HeadersBuilder).
type EntityBuilder struct {
	status  int
	headers *HttpHeaders
}

// EntityStatus is ResponseEntity.status(int).
func EntityStatus(code int) *EntityBuilder {
	if code < 100 || code > 999 {
		// HttpStatusCode.valueOf.
		panic(newJava("java.lang.IllegalArgumentException", "Status code '"+strconv.Itoa(code)+"' should be a three-digit positive integer"))
	}
	return &EntityBuilder{status: code, headers: NewHttpHeaders()}
}

// EntityOf is new ResponseEntity<>(body, headers, status).
func EntityOf(body any, headers *HttpHeaders, status int) *ResponseEntity {
	if headers == nil {
		headers = NewHttpHeaders()
	}
	return &ResponseEntity{Status: status, Headers: headers, Body: body}
}

// Header is BodyBuilder.header(name, values...).
func (b *EntityBuilder) Header(name string, values ...string) *EntityBuilder {
	for _, v := range values {
		b.headers.Add(name, v)
	}
	return b
}

// Location is BodyBuilder.location(URI), given the URI's text.
func (b *EntityBuilder) Location(uri string) *EntityBuilder {
	b.headers.Set("Location", uri)
	return b
}

// ContentType is BodyBuilder.contentType, given the media type's text.
func (b *EntityBuilder) ContentType(mediaType string) *EntityBuilder {
	b.headers.Set("Content-Type", mediaType)
	return b
}

// CacheControl is BodyBuilder.cacheControl, given CacheControl.getHeaderValue().
func (b *EntityBuilder) CacheControl(value string) *EntityBuilder {
	if value != "" && value != NullString {
		b.headers.Set("Cache-Control", value)
	}
	return b
}

// ETag is BodyBuilder.eTag: a value without quotes gets them.
func (b *EntityBuilder) ETag(tag string) *EntityBuilder {
	if tag != NullString {
		if !strings.HasPrefix(tag, "\"") && !strings.HasPrefix(tag, "W/\"") {
			tag = "\"" + tag
		}
		if !strings.HasSuffix(tag, "\"") {
			tag += "\""
		}
		b.headers.Set("ETag", tag)
	}
	return b
}

// Body is BodyBuilder.body.
func (b *EntityBuilder) Body(body any) *ResponseEntity {
	return &ResponseEntity{Status: b.status, Headers: b.headers, Body: body}
}

// Build is HeadersBuilder.build.
func (b *EntityBuilder) Build() *ResponseEntity {
	return &ResponseEntity{Status: b.status, Headers: b.headers}
}

// statusAllowsBody reports whether a response with the status may
// carry a body.
func statusAllowsBody(code int) bool {
	return !(code >= 100 && code < 200) && code != http.StatusNoContent && code != http.StatusNotModified
}
