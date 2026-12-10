// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"net/http"
	"strings"
	"time"
)

// This file is ServletWebRequest.checkNotModified of Spring 6.2 and 7.0
// (the two are the same), as HttpEntityMethodProcessor calls it for a
// ResponseEntity with status 200 to a GET or HEAD, with
// org.springframework.http.ETag and the date parsing of the request
// headers (Tomcat's Request.getDateHeader, then Spring's own fallback).
// Preconditions of any other method are not evaluated for a
// ResponseEntity.

// eTag is org.springframework.http.ETag.
type eTag struct {
	tag      string
	weak     bool
	wildcard bool
}

// createETag is ETag.create.
func createETag(raw string) eTag {
	weak := strings.HasPrefix(raw, "W/")
	if weak {
		raw = raw[2:]
	}
	if len(raw) > 2 && strings.HasPrefix(raw, "\"") && strings.HasSuffix(raw, "\"") {
		raw = raw[1 : len(raw)-1]
	}
	return eTag{tag: raw, weak: weak}
}

// parseETags is ETag.parse of an If-Match or If-None-Match value.
func parseETags(source string) []eTag {
	const (
		beforeQuotes = iota
		inQuotes
		afterQuotes
	)
	// Java indexes the String by UTF-16 unit; every character that
	// matters here is ASCII, and a tag is copied whole.
	var out []eTag
	state := beforeQuotes
	start := -1
	weak := false
	for i := 0; i < len(source); i++ {
		c := source[i]
		if state == inQuotes {
			if c == '"' {
				if tag := source[start:i]; hasText(tag) {
					out = append(out, eTag{tag: tag, weak: weak})
				}
				state = afterQuotes
				start = -1
				weak = false
			}
			continue
		}
		if c < 0x80 && javaWhitespace(rune(c)) {
			continue
		}
		if c == ',' {
			state = beforeQuotes
			continue
		}
		if state == beforeQuotes {
			if c == '*' {
				out = append(out, eTag{tag: "*", wildcard: true})
				state = afterQuotes
				continue
			}
			if c == '"' {
				state = inQuotes
				start = i + 1
				continue
			}
			if c == 'W' && len(source) > i+2 && source[i+1] == '/' && source[i+2] == '"' {
				state = inQuotes
				i += 2
				start = i + 1
				weak = true
				continue
			}
		}
	}
	return out
}

// compare is ETag.compare.
func (e eTag) compare(o eTag, strong bool) bool {
	if e.tag == "" || o.tag == "" {
		return false
	}
	if strong && (e.weak || o.weak) {
		return false
	}
	return e.tag == o.tag
}

// quoteETagIfNecessary is ETag.quoteETagIfNecessary.
func quoteETagIfNecessary(tag string) string {
	if strings.HasPrefix(tag, "W/\"") {
		if len(tag) > 3 && strings.HasSuffix(tag, "\"") {
			return tag
		}
	} else if strings.HasPrefix(tag, "\"") {
		if len(tag) > 1 && strings.HasSuffix(tag, "\"") {
			return tag
		}
	}
	return "\"" + tag + "\""
}

// webRequest is a ServletWebRequest made for one checkNotModified.
type webRequest struct {
	c           *Ctx
	notModified bool
}

func isSafeMethod(m string) bool { return m == http.MethodGet || m == http.MethodHead }

// checkNotModified is ServletWebRequest.checkNotModified(etag,
// lastModifiedTimestamp): etag is "" when absent, lastModified is -1 when
// absent. It sets the response's status (304 or 412) and caching headers.
func (c *Ctx) checkNotModified(etag string, lastModified int64) bool {
	w := &webRequest{c: c}
	if c.res.status != http.StatusOK {
		return false
	}
	// Evaluate conditions in order of precedence (RFC 9110, 13.2.2).
	if w.validateIfMatch(etag) {
		w.updateResponseStateChanging(etag, lastModified)
		return w.notModified
	}
	if w.validateIfUnmodifiedSince(lastModified) {
		w.updateResponseStateChanging(etag, lastModified)
		return w.notModified
	}
	if !w.validateIfNoneMatch(etag) {
		w.validateIfModifiedSince(lastModified)
	}
	w.updateResponseIdempotent(etag, lastModified)
	return w.notModified
}

func (w *webRequest) validateIfMatch(etag string) bool {
	if isSafeMethod(w.c.Request.Method) {
		return false
	}
	values := w.c.headers("If-Match")
	if len(values) == 0 {
		return false
	}
	w.notModified = w.matchRequestedETags(values, etag, false)
	return true
}

func (w *webRequest) validateIfNoneMatch(etag string) bool {
	values := w.c.headers("If-None-Match")
	if len(values) == 0 {
		return false
	}
	w.notModified = !w.matchRequestedETags(values, etag, true)
	return true
}

// matchRequestedETags is true when nothing in the header matches.
func (w *webRequest) matchRequestedETags(requested []string, tag string, weakCompare bool) bool {
	if tag != "" {
		etag := createETag(tag)
		notSafe := !isSafeMethod(w.c.Request.Method)
		for _, value := range requested {
			for _, r := range parseETags(value) {
				// Only unsafe methods take part in the lost-update check.
				if r.wildcard && notSafe {
					return false
				}
				if r.compare(etag, !weakCompare) {
					return false
				}
			}
		}
	}
	return true
}

func (w *webRequest) updateResponseStateChanging(etag string, lastModified int64) {
	if w.notModified {
		w.c.setStatus(http.StatusPreconditionFailed)
	} else {
		w.addCachingResponseHeaders(etag, lastModified)
	}
}

func (w *webRequest) validateIfUnmodifiedSince(lastModified int64) bool {
	if lastModified < 0 {
		return false
	}
	since := w.parseDateHeader("If-Unmodified-Since")
	if since == -1 {
		return false
	}
	w.notModified = since < lastModified/1000*1000
	return true
}

func (w *webRequest) validateIfModifiedSince(lastModified int64) {
	if lastModified < 0 {
		return
	}
	since := w.parseDateHeader("If-Modified-Since")
	if since != -1 {
		w.notModified = since >= lastModified/1000*1000
	}
}

func (w *webRequest) updateResponseIdempotent(etag string, lastModified int64) {
	if w.notModified {
		if isSafeMethod(w.c.Request.Method) {
			w.c.setStatus(http.StatusNotModified)
		} else {
			w.c.setStatus(http.StatusPreconditionFailed)
		}
	}
	w.addCachingResponseHeaders(etag, lastModified)
}

func (w *webRequest) addCachingResponseHeaders(etag string, lastModified int64) {
	if !isSafeMethod(w.c.Request.Method) {
		return
	}
	h := w.c.res.header
	if lastModified > 0 && parseSpringDateValue(h.Get("Last-Modified")) == -1 {
		// HttpServletResponse.setDateHeader: whole seconds, in GMT.
		h.Set("Last-Modified", time.UnixMilli(lastModified/1000*1000).UTC().Format(http.TimeFormat))
	}
	if etag != "" && len(h.Values("Etag")) == 0 {
		h.Set("ETag", quoteETagIfNecessary(etag))
	}
}

// parseDateHeader is ServletWebRequest.parseDateHeader: Tomcat's
// getDateHeader of the first value, and for a value it cannot parse
// ("Wed, 09 Apr 2014 09:57:42 GMT; length=13774") Spring's own parsing of
// the part before a semicolon.
func (w *webRequest) parseDateHeader(name string) int64 {
	values := w.c.headers(name)
	if len(values) == 0 {
		return -1
	}
	if ms := parseTomcatDate(values[0]); ms != -1 {
		return ms
	}
	if i := strings.IndexByte(values[0], ';'); i != -1 {
		return parseSpringDateValue(values[0][:i])
	}
	return -1
}

// lastModifiedOf is HttpHeaders.getLastModified of the entity's
// Last-Modified: -1 when it is absent or none of the three formats
// parses it.
func lastModifiedOf(value string) int64 {
	if value == "" {
		return -1
	}
	for _, layout := range []string{http.TimeFormat, "Monday, 02-Jan-06 15:04:05 GMT", "Mon Jan _2 15:04:05 2006"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UnixMilli()
		}
	}
	return -1
}
