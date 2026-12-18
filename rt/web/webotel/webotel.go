// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package webotel registers the OpenTelemetry Spring Boot starter's
// server tracing (rt/telemetry) as a servlet filter of rt/web. It is its
// own package so that only a service that has the starter carries the
// OpenTelemetry SDK.
package webotel

import (
	"context"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/telemetry"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// Telemetry is the OpenTelemetry Spring Boot starter's WebMvc6 filter
// (WebMvcTelemetryProducingFilter) as a registered servlet filter: its
// order is HIGHEST_PRECEDENCE + 1, so it runs inside the filters at
// HIGHEST_PRECEDENCE and outside Spring Security's chain, and it is
// registered for REQUEST only because it extends OncePerRequestFilter,
// whose default is to skip the error dispatch. ok is false when the
// starter's filter is not registered (the SDK is disabled, or the
// instrumentation is switched off).
func Telemetry(t *telemetry.Telemetry) (reg webjava.Registered, ok bool) {
	if !t.Active() {
		return webjava.Registered{}, false
	}
	return webjava.Registered{
		Filter:       telemetryFilter{t},
		Registration: &webjava.Registration{Order: telemetry.FilterOrder, DispatcherTypes: []string{"REQUEST"}},
	}, true
}

type telemetryFilter struct{ t *telemetry.Telemetry }

// routed is a servlet request that knows its mapping's template.
type routed interface {
	BestMatchingPattern() string
}

type protocolled interface {
	GetProtocol() string
	GetRemotePort() int32
}

func (f telemetryFilter) DoFilter(th *java.Thread, q security.HttpServletRequest, s security.HttpServletResponse, chain security.FilterChain) {
	r := telemetry.Request{
		Method: q.GetMethod(), Scheme: q.GetScheme(), Path: q.GetRequestURI(), PeerAddr: q.GetRemoteAddr(),
		Header: func(name string) string {
			if v := q.GetHeader(name); v != java.NullString {
				return v
			}
			return ""
		},
	}
	if query := q.GetQueryString(); query != java.NullString {
		r.Query, r.HasQuery = query, true
	}
	if p, ok := q.(protocolled); ok {
		r.Protocol, r.PeerPort = p.GetProtocol(), int(p.GetRemotePort())
	}
	span := f.t.Start(context.Background(), r)
	result := func(thrown *telemetry.Thrown) telemetry.Result {
		res := telemetry.Result{Status: int(s.GetStatus()), Thrown: thrown}
		if m, ok := q.(routed); ok && m.BestMatchingPattern() != "" {
			// The convention's route includes the application root.
			res.Route = q.GetContextPath() + m.BestMatchingPattern()
		}
		return res
	}
	defer func() {
		if v := recover(); v != nil {
			span.End(result(describeThrown(v)))
			panic(v)
		}
	}()
	chain.DoFilter(th, q, s)
	span.End(result(nil))
}

// describeThrown is the exception as the servlet container sees it leave
// FrameworkServlet.processRequest: a ServletException or IOException as
// it is, any other throwable wrapped. nil for a panic that is not a Java
// throwable (the server aborting a connection).
func describeThrown(v any) *telemetry.Thrown {
	t := webjava.Throwable(v)
	if t == nil {
		t = java.Caught(v)
	}
	if t == nil {
		return nil
	}
	if passesThrough(java.GetClass(t)) {
		return &telemetry.Thrown{Class: java.GetClass(t).GetName(), Message: t.GetMessage(), Stack: stack(t)}
	}
	message := "Request processing failed: " + t.ToString()
	return &telemetry.Thrown{
		Class: "jakarta.servlet.ServletException", Message: message,
		Stack: "jakarta.servlet.ServletException: " + message + "\n" + stack(t),
	}
}

func passesThrough(c *java.Class) bool {
	for ; c != nil; c = c.GetSuperclass() {
		switch c.GetName() {
		case "jakarta.servlet.ServletException", "java.io.IOException":
			return true
		}
	}
	return false
}

// stack is the throwable's toString and its causes', one per line. The
// frames are the JVM's and have no counterpart here.
func stack(t java.Throwable) string {
	var lines []string
	for c := t; c != nil; c = c.GetCause() {
		prefix := ""
		if len(lines) > 0 {
			prefix = "Caused by: "
		}
		lines = append(lines, prefix+c.ToString())
	}
	return strings.Join(lines, "\n")
}
