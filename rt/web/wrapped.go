// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"net/http"
	"strings"
)

// A servlet filter may hand the next filter, and in the end the
// DispatcherServlet, a wrapper in place of the request and the response
// it received (HttpServletRequestWrapper and HttpServletResponseWrapper:
// Spring Security's firewall and header writers, HiddenHttpMethodFilter,
// an application's own). Everything downstream sees the wrapper: the
// handler mapping chooses by what the wrapper answers, argument binding
// reads through it, the controller is handed it, and what Spring does to
// the response (setStatus, addHeader, setContentType, sendError) goes
// through the response wrapper.
//
// The hook (Config.Filter) passes the request and response the last
// filter passed on. Where a wrapper's answers can be represented they
// are used: the method and the headers (Request is derived from them,
// so that mapping, binding, content negotiation and CORS read what
// Spring would read), a header the wrapper adds or hides, the error
// attributes of an error dispatch. Where they cannot (a different
// request URI, context path, servlet path or query string; a different
// mapping that stays on Java; a parameter the wrapper answers
// differently) the request is refused by name: 501 with
// X-Jago-Not-Converted naming what the wrapper changed.

// fixedHeaders are the request headers the dispatcher reads by name
// whatever the mapping: negotiation, CORS, conditional requests, the
// locale, the session cookie, the forwarded scheme.
var fixedHeaders = []string{
	"Accept", "Content-Type", "Origin", "Cookie", "Accept-Language",
	"If-None-Match", "If-Modified-Since", "X-Forwarded-Proto",
	hACRMethod, hACRHeaders, hACRPrivate, "Transfer-Encoding",
}

// readHeaders are the names whose values a wrapper may answer
// differently from the container: those the request has, the fixed
// ones, and those a mapping's headers condition names.
func (a *App) readHeaders(r *http.Request) []string {
	seen := map[string]bool{}
	var names []string
	add := func(n string) {
		n = http.CanonicalHeaderKey(n)
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	for n := range r.Header {
		add(n)
	}
	for _, n := range fixedHeaders {
		add(n)
	}
	for n := range a.conditionHeaders {
		add(n)
	}
	return names
}

// headerValues is what a request wrapper answers for a header: its
// getHeaders if it has one, else its getHeader, which is the first
// value; the container's own values stand when the wrapper agrees with
// the first of them.
func headerValues(in any, name string, orig []string) []string {
	if g, ok := in.(interface{ GetHeaders(string) []string }); ok {
		return g.GetHeaders(name)
	}
	g, ok := in.(interface{ GetHeader(string) string })
	if !ok {
		return orig
	}
	v := g.GetHeader(name)
	if v == NullString {
		return nil
	}
	if len(orig) > 0 && v == strings.ToValidUTF8(orig[0], "�") {
		return orig
	}
	return []string{v}
}

// headers is the request's values for a header as the dispatcher
// reads them: through the wrapper when a filter passed one on.
func (c *Ctx) headers(name string) []string {
	vs := latin1Values(c.Request.Header.Values(name))
	if c.in != nil {
		return headerValues(c.in, name, vs)
	}
	return vs
}

// latin1Values are header values as Tomcat reads them: each byte a
// character (see latin1String).
func latin1Values(vs []string) []string {
	var out []string
	for i, v := range vs {
		if l := latin1String(v); l != v {
			if out == nil {
				out = append([]string{}, vs...)
			}
			out[i] = l
		}
	}
	if out != nil {
		return out
	}
	return vs
}

func equalValues(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// wrapped takes in what the request a filter passed on answers: the
// method and the headers become the Request the dispatcher reads, the
// mapping is chosen again, and what cannot be represented is refused.
func (c *Ctx) wrapped(in any) {
	a := c.app
	if g, ok := in.(interface{ GetRequestURI() string }); ok && g.GetRequestURI() != c.req.uri {
		c.refuseWrapped("getRequestURI answers " + g.GetRequestURI() + ", the container's is " + c.req.uri)
		return
	}
	if g, ok := in.(interface{ GetContextPath() string }); ok && g.GetContextPath() != a.cfg.ContextPath {
		c.refuseWrapped("getContextPath answers " + g.GetContextPath() + ", the container's is " + a.cfg.ContextPath)
		return
	}
	if g, ok := in.(interface{ GetServletPath() string }); ok && g.GetServletPath() != c.req.path {
		c.refuseWrapped("getServletPath answers " + g.GetServletPath() + ", the container's is " + c.req.path)
		return
	}
	if g, ok := in.(interface{ GetQueryString() string }); ok && g.GetQueryString() != c.req.GetQueryString() {
		c.refuseWrapped("getQueryString answers " + g.GetQueryString() + ", the container's is " + c.req.GetQueryString())
		return
	}
	r := c.orig
	derived := *r
	derived.Header = r.Header.Clone()
	if derived.Header == nil {
		derived.Header = http.Header{}
	}
	changed := false
	if g, ok := in.(interface{ GetMethod() string }); ok {
		if m := g.GetMethod(); m != r.Method {
			derived.Method, changed = m, true
		}
	}
	for _, name := range a.readHeaders(r) {
		orig := r.Header.Values(name)
		values := headerValues(in, name, orig)
		if equalValues(values, orig) {
			continue
		}
		changed = true
		if len(values) == 0 {
			derived.Header.Del(name)
		} else {
			derived.Header[name] = append([]string{}, values...)
		}
	}
	if !changed {
		return
	}
	c.Request = &derived
	q := c.q
	q.method, q.header = derived.Method, derived.Header
	readConditions(q, &derived)
	q.preflight = isPreFlight(&derived)
	if c.lk == nil {
		return
	}
	lk := a.find(q)
	was := c.lk.match == nil || c.lk.match.route.Handler != nil
	now := lk.match == nil || lk.match.route.Handler != nil
	if was && !now {
		c.refuseWrapped("with what it answers Spring chooses " + lk.match.route.Method + ", which stays on Java, after the filters have run here")
		return
	}
	c.lk = lk
}

// wrapperRefusal is what a read through a request wrapper panics with when
// the wrapper answers differently from the container (checkParameter): the
// request is then refused by name (filtered).
type wrapperRefusal struct{ what string }

// refuseWrapped answers a request whose wrapper changes what this
// package reads from the container's request, by name.
func (c *Ctx) refuseWrapped(what string) {
	c.refused = true
	c.res.status = http.StatusNotImplemented
	c.res.header = http.Header{}
	c.res.header.Set(NotConvertedHeader, "a filter's request wrapper")
	c.res.header.Set("Content-Type", "text/plain;charset=UTF-8")
	c.res.body = []byte("jago: not implemented: a filter's request wrapper changes what the dispatcher reads: " + what)
}

// refuseForeign answers a request whose answer an unmodelled converter would
// write, after the handler has run (so it cannot be handed to Java), by name.
func (c *Ctx) refuseForeign(why string) {
	c.refused = true
	c.res.status = http.StatusNotImplemented
	c.res.header = http.Header{}
	c.res.header.Set(NotConvertedHeader, c.foreignHeader())
	c.res.header.Set("Content-Type", "text/plain;charset=UTF-8")
	c.res.body = []byte("jago: not implemented: " + why + ", and the handler has run, so the request cannot be handed to the Java service")
	c.res.error, c.res.flushed, c.res.explicitLength, c.res.committed = false, false, false, false
}

// packRefusal is what reading or writing a body panics with when a pack
// this one uses reports a gap of its own (rt/json: a type the mapper has
// no description of). It is not a Java throwable, so no exception
// handler or filter of the application answers for it.
type packRefusal struct{ what string }

// refusePack answers a request a pack's gap stopped part-way: 501, by
// name. The handler may have run, so the request is not handed on.
func (c *Ctx) refusePack(what string) {
	c.refused = true
	c.res.status = http.StatusNotImplemented
	c.res.header = http.Header{}
	c.res.header.Set(NotConvertedHeader, c.foreignHeader())
	c.res.header.Set("Content-Type", "text/plain;charset=UTF-8")
	c.res.body = []byte("jago: " + what)
	c.res.error, c.res.flushed, c.res.explicitLength, c.res.committed = false, false, false, false
}

func (c *Ctx) foreignHeader() string {
	if c.route != nil {
		return c.route.Method
	}
	return "a message converter this pack does not model"
}

// checkParameter refuses a request parameter a wrapper answers
// differently from the container's.
func (c *Ctx) checkParameter(name string, values []string, ok bool) {
	if c.in == nil || c.req == nil || c.req.dispatch != DispatchRequest {
		return
	}
	g, has := c.in.(interface{ GetParameter(string) string })
	if !has {
		return
	}
	want := NullString
	if ok && len(values) > 0 {
		want = values[0]
	}
	if got := g.GetParameter(name); got != want {
		panic(wrapperRefusal{fmt.Sprintf("getParameter(%q) answers %q, the container's request has %q", name, got, want)})
	}
}

// ---- the response a filter passed on

// setStatus is response.setStatus, through the wrapper a filter passed on.
func (c *Ctx) setStatus(code int) {
	if o, ok := c.out.(interface{ SetStatus(sc int32) }); ok {
		o.SetStatus(int32(code))
		return
	}
	c.res.status = code
}

// addResponseHeader is response.addHeader, through the wrapper.
func (c *Ctx) addResponseHeader(name, value string) {
	if o, ok := c.out.(interface{ AddHeader(name, value string) }); ok {
		o.AddHeader(name, value)
		return
	}
	c.res.header.Add(name, value)
}

// setContentType is response.setContentType, through the wrapper.
func (c *Ctx) setContentType(ct string) {
	if o, ok := c.out.(interface{ SetContentType(string) }); ok {
		o.SetContentType(ct)
		return
	}
	c.res.header.Set("Content-Type", ct)
}

// ---- the error attributes, as the error mapping reads them

// errorAttribute is request.getAttribute for an error attribute, as
// Boot's error mapping reads it: through the wrapper of the error
// dispatch.
func (c *Ctx) errorAttribute(name string) any {
	if g, ok := c.in.(interface{ GetAttribute(string) any }); ok && c.in != nil {
		return g.GetAttribute(name)
	}
	return c.req.attributes[name]
}

// ServletIn is the request the filters passed on to the dispatcher when
// it is a wrapper (nil otherwise: the container's own request, Servlet),
// and ServletOut the response likewise. A controller is handed these.
func (c *Ctx) ServletIn() any  { return c.in }
func (c *Ctx) ServletOut() any { return c.out }
