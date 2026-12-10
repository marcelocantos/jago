// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
)

// The status table is Spring's own, generated (status_table.go,
// internal/genstatus) from the HttpStatus enum of each Boot line: Spring
// 7 renamed constants and changed reason phrases (422 is "Unprocessable
// Content" there). A process runs one Boot line, which web.New (or
// UseBoot) selects for the members that have no application at hand
// (HttpStatus.getReasonPhrase, ProblemDetail.getTitle).
var boot4Line atomic.Bool

// UseBoot selects the Spring Boot line ("3.5", "4.0") whose HttpStatus
// table the value members consult. New calls it with Config.Boot.
func UseBoot(line string) { boot4Line.Store(strings.HasPrefix(line, "4.")) }

func statusTable() map[int]statusEntry {
	if boot4Line.Load() {
		return statusBoot4
	}
	return statusBoot3
}

// statusName is the name of the constant HttpStatus.resolve answers.
func statusName(code int) (string, bool) {
	e, ok := statusTable()[code]
	return e.name, ok
}

// reasonPhrase is HttpStatus.getReasonPhrase() of the constant for a code.
func reasonPhrase(code int) (string, bool) {
	e, ok := statusTable()[code]
	return e.reason, ok
}

// StatusString is HttpStatusCode.toString(): "404 NOT_FOUND", or the
// bare number for a code HttpStatus has no constant for.
func StatusString(code int) string {
	if name, ok := statusName(code); ok {
		return strconv.Itoa(code) + " " + name
	}
	return strconv.Itoa(code)
}

// StatusValueOf is HttpStatus.valueOf(int): it panics with
// IllegalArgumentException for a code without a constant.
func (a *App) StatusValueOf(code int) int {
	if _, ok := statusName(code); !ok {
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
