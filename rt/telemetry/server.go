// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package telemetry

import (
	"context"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// Request is what the span reads of the request: the servlet request's
// view, as Tomcat gives it.
type Request struct {
	// Method is getMethod().
	Method string
	// Scheme is getScheme().
	Scheme string
	// Path is getRequestURI(): the path as sent, undecoded.
	Path string
	// Query is getQueryString(); HasQuery is false for a null one, which
	// differs from the empty query of a bare "?".
	Query    string
	HasQuery bool
	// Protocol is getProtocol(): "HTTP/1.1".
	Protocol string
	// PeerAddr and PeerPort are getRemoteAddr() and getRemotePort().
	PeerAddr string
	PeerPort int
	// Header is getHeader(name): the first value of a header, or "" when
	// there is none. The first of repeated headers is the one read, as
	// in Tomcat.
	Header func(name string) string
}

// Result is how the request ended.
type Result struct {
	// Status is the response's status.
	Status int
	// Route is the mapped template of the handler that took the request
	// (Spring's best matching pattern, context path included), or "" when
	// no handler did.
	Route string
	// Thrown is what escaped the filter chain. The servlet container sees
	// the exception Thrown describes.
	Thrown *Thrown
}

// Thrown is the throwable the filter saw leave the chain, as the servlet
// container hands it over: Spring's FrameworkServlet wraps whatever is
// not a ServletException or an IOException in a ServletException whose
// message is "Request processing failed: " and the cause's toString().
type Thrown struct {
	Class, Message, Stack string
}

// Server is a request's span, until End.
type Server struct {
	t    *Telemetry
	span trace.Span
	req  Request
}

// Context is the context carrying the span, for what runs under it.
func (s *Server) Context() context.Context {
	return trace.ContextWithSpan(context.Background(), s.span)
}

// knownMethods are the methods of http.request.method; any other is
// "_OTHER" with the original in http.request.method_original.
var knownMethods = map[string]bool{
	"CONNECT": true, "DELETE": true, "GET": true, "HEAD": true, "OPTIONS": true,
	"PATCH": true, "POST": true, "PUT": true, "TRACE": true,
}

type carrier func(name string) string

func (c carrier) Get(key string) string { return c(key) }
func (c carrier) Set(string, string)    {}
func (c carrier) Keys() []string        { return nil }

var _ propagation.TextMapCarrier = carrier(nil)

// Start begins the server span of a request, continuing the trace the
// request carries when the propagators find one. It returns nil when the
// filter is not active.
func (t *Telemetry) Start(ctx context.Context, r Request) *Server {
	if !t.Active() {
		return nil
	}
	ctx = t.prop.Extract(ctx, carrier(r.Header))
	method, original := r.Method, ""
	if !knownMethods[method] {
		method, original = "_OTHER", r.Method
	}
	attrs := []attribute.KeyValue{attribute.String("http.request.method", method)}
	if original != "" {
		attrs = append(attrs, attribute.String("http.request.method_original", original))
	}
	attrs = append(attrs,
		attribute.String("url.scheme", scheme(r)),
		attribute.String("url.path", r.Path),
		attribute.String("client.address", clientAddress(r)),
		attribute.String("network.peer.address", r.PeerAddr),
		attribute.Int("network.peer.port", r.PeerPort),
	)
	if r.HasQuery {
		attrs = append(attrs, attribute.String("url.query", r.Query))
	}
	if ua := r.Header("User-Agent"); ua != "" {
		attrs = append(attrs, attribute.String("user_agent.original", ua))
	}
	if v := strings.TrimPrefix(r.Protocol, "HTTP/"); v != r.Protocol && v != "" {
		attrs = append(attrs, attribute.String("network.protocol.version", v))
	}
	host, port := serverAddress(r)
	if host != "" {
		attrs = append(attrs, attribute.String("server.address", host))
	}
	if port != 0 {
		attrs = append(attrs, attribute.Int("server.port", port))
	}
	_, span := t.tracer.Start(ctx, spanName(method, ""), trace.WithSpanKind(trace.SpanKindServer), trace.WithAttributes(attrs...))
	return &Server{t: t, span: span, req: r}
}

// spanName is HttpSpanNameExtractor's: the method and, when a handler is
// known, its route; "HTTP" stands for a method the convention does not
// know.
func spanName(method, route string) string {
	if method == "_OTHER" {
		method = "HTTP"
	}
	if route == "" {
		return method
	}
	return method + " " + route
}

// End finishes the span with the outcome.
func (s *Server) End(res Result) {
	if s == nil {
		return
	}
	status := res.Status
	if res.Thrown != nil && status == 200 {
		// The container answers 500 for what the chain threw; the response
		// has not been given that status yet.
		status = 500
	}
	method := s.req.Method
	if !knownMethods[method] {
		method = "_OTHER"
	}
	s.span.SetName(spanName(method, res.Route))
	attrs := []attribute.KeyValue{attribute.Int("http.response.status_code", status)}
	if res.Route != "" {
		attrs = append(attrs, attribute.String("http.route", res.Route))
	}
	if status >= 500 {
		attrs = append(attrs, attribute.String("error.type", strconv.Itoa(status)))
	}
	s.span.SetAttributes(attrs...)
	if res.Thrown != nil {
		s.span.AddEvent("exception", trace.WithAttributes(
			attribute.String("exception.type", res.Thrown.Class),
			attribute.String("exception.message", res.Thrown.Message),
			attribute.String("exception.stacktrace", res.Thrown.Stack)))
	}
	if status >= 500 || res.Thrown != nil {
		s.span.SetStatus(codes.Error, "")
	}
	s.span.End()
}

// scheme is url.scheme: the Forwarded header's proto, else
// X-Forwarded-Proto, else the connection's.
func scheme(r Request) string {
	if v := forwardedParam(r.Header("Forwarded"), "proto"); v != "" {
		return v
	}
	if v := firstElement(r.Header("X-Forwarded-Proto")); v != "" {
		return v
	}
	return r.Scheme
}

// clientAddress is client.address: the Forwarded header's for, else the
// first X-Forwarded-For, else the peer. A port after the address, and the
// brackets of an IPv6 address, are dropped.
func clientAddress(r Request) string {
	v := forwardedParam(r.Header("Forwarded"), "for")
	if v == "" {
		v = firstElement(r.Header("X-Forwarded-For"))
	}
	if v == "" {
		return r.PeerAddr
	}
	return stripPort(v)
}

// serverAddress is server.address and server.port: the Forwarded header's
// host, else X-Forwarded-Host, else Host. The port is what follows the
// first colon when that is a number: a bracketed IPv6 host gives the
// address "[" and no port, as it does in the Java filter.
func serverAddress(r Request) (string, int) {
	h := forwardedParam(r.Header("Forwarded"), "host")
	if h == "" {
		h = firstElement(r.Header("X-Forwarded-Host"))
	}
	if h == "" {
		h = r.Header("Host")
	}
	if h == "" {
		return "", 0
	}
	i := strings.IndexByte(h, ':')
	if i < 0 {
		return h, 0
	}
	port, err := strconv.Atoi(h[i+1:])
	if err != nil {
		return h[:i], 0
	}
	return h[:i], port
}

// forwardedParam is a parameter (for, host, proto) of the first element
// of an RFC 7239 Forwarded header, unquoted.
func forwardedParam(header, name string) string {
	element, _, _ := strings.Cut(header, ",")
	for _, pair := range strings.Split(element, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return ""
}

// firstElement is the first of a comma-separated header value.
func firstElement(header string) string {
	v, _, _ := strings.Cut(header, ",")
	return strings.TrimSpace(v)
}

// stripPort drops the port of an address and the brackets of an IPv6 one.
func stripPort(v string) string {
	if strings.HasPrefix(v, "[") {
		if i := strings.IndexByte(v, ']'); i > 0 {
			return v[1:i]
		}
		return v
	}
	if strings.Count(v, ":") == 1 {
		return v[:strings.IndexByte(v, ':')]
	}
	return v
}
