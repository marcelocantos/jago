// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// The servlet seam. Spring Security's servlet support is a set of
// servlet filters; these interfaces are the part of the servlet API it
// calls, with Java's method names. The container that runs a generated
// service (the web pack) supplies the objects; application filters,
// entry points and handlers receive the same objects. A null String is
// java.NullString, as everywhere in translated code.
//
// Integration note: when the web pack has its own Go types for
// jakarta.servlet.http.HttpServletRequest and friends, these become
// aliases of them (README, "For the generator").

// Dispatcher types (jakarta.servlet.DispatcherType names).
const (
	DispatchRequest = "REQUEST"
	DispatchError   = "ERROR"
	DispatchForward = "FORWARD"
	DispatchInclude = "INCLUDE"
	DispatchAsync   = "ASYNC"
)

// Request attributes the container sets on an error dispatch.
const (
	ErrorStatusCodeAttribute = "jakarta.servlet.error.status_code"
	ErrorRequestURIAttribute = "jakarta.servlet.error.request_uri"
	ErrorMessageAttribute    = "jakarta.servlet.error.message"
	ErrorExceptionAttribute  = "jakarta.servlet.error.exception"
)

// HttpServletRequest is the part of the servlet request this pack uses.
type HttpServletRequest interface {
	GetMethod() string
	// GetRequestURI is the path as sent: not decoded, without the query.
	GetRequestURI() string
	GetContextPath() string
	// GetServletPath and GetPathInfo are the decoded path as the
	// container splits it; for a Spring Boot application the servlet
	// path is the whole path and the path info is null.
	GetServletPath() string
	GetPathInfo() string
	GetQueryString() string
	GetHeader(name string) string
	GetParameter(name string) string
	GetScheme() string
	GetServerName() string
	GetServerPort() int32
	IsSecure() bool
	GetRemoteAddr() string
	GetAttribute(name string) any
	SetAttribute(name string, value any)
	RemoveAttribute(name string)
	// GetSession returns the session, creating one when create is set;
	// nil when there is none.
	GetSession(create bool) HttpSession
	// GetRequestedSessionId is the session id the client sent, or null.
	GetRequestedSessionId() string
	IsRequestedSessionIdValid() bool
	// ChangeSessionId gives the current session a new id.
	ChangeSessionId() string
	GetDispatcherType() string
}

// HttpServletResponse is the part of the servlet response this pack
// uses.
type HttpServletResponse interface {
	SetStatus(sc int32)
	GetStatus() int32
	// SendError is sendError(int, String); message is java.NullString
	// for sendError(int).
	SendError(sc int32, message string)
	SendRedirect(location string)
	SetHeader(name, value string)
	AddHeader(name, value string)
	GetHeader(name string) string
	// GetHeaders is getHeaders(name): every value set for the header.
	GetHeaders(name string) []string
	ContainsHeader(name string) bool
	SetContentType(contentType string)
	GetWriter() PrintWriter
	IsCommitted() bool
}

// PrintWriter is the part of java.io.PrintWriter this pack uses.
type PrintWriter interface {
	Write(s string)
	Flush()
}

// HttpSession is the part of the servlet session this pack uses.
type HttpSession interface {
	GetId() string
	GetAttribute(name string) any
	SetAttribute(name string, value any)
	RemoveAttribute(name string)
	Invalidate()
}

// Filter is jakarta.servlet.Filter.
type Filter interface {
	DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain)
}

// FilterChain is jakarta.servlet.FilterChain.
type FilterChain interface {
	DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse)
}

// FilterChainFunc adapts a function to FilterChain.
type FilterChainFunc func(th *java.Thread, request HttpServletRequest, response HttpServletResponse)

// DoFilter calls f.
func (f FilterChainFunc) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse) {
	f(th, request, response)
}

// header returns a request header and whether it is present.
func header(request HttpServletRequest, name string) (string, bool) {
	v := request.GetHeader(name)
	return v, v != java.NullString
}

// str turns a Java String that may be null into a Go string and a flag.
func str(s string) (string, bool) { return s, s != java.NullString }

// orEmpty is the Go string of a Java String, "" for null.
func orEmpty(s string) string {
	if s == java.NullString {
		return ""
	}
	return s
}

// cookieValue reads one cookie of the request, as WebUtils.getCookie
// does over request.getCookies(). The header is ISO-8859-1 to the
// container, and Tomcat keeps a value with non-ASCII bytes (recorded:
// text.txt, a cookie of raw UTF-8).
func cookieValue(request HttpServletRequest, name string) (string, bool) {
	raw, ok := header(request, "Cookie")
	if !ok {
		return "", false
	}
	for _, part := range strings.Split(raw, ";") {
		k, v, found := strings.Cut(strings.TrimSpace(part), "=")
		if found && k == name {
			if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
				v = v[1 : len(v)-1]
			}
			return v, true
		}
	}
	return "", false
}


// CookieAdder is response.addCookie(Cookie) as the container provides
// it: the container writes the Set-Cookie header with the attributes it
// configures for that cookie (Tomcat gives the session cookie the
// SameSite of server.servlet.session.cookie.same-site). A container
// without it gets the header this pack renders.
type CookieAdder interface {
	AddServletCookie(name, value string, maxAge int32, path, domain string, secure, httpOnly bool)
}

// wrappedResponse is a response wrapper of this pack.
type wrappedResponse interface {
	wrapped() HttpServletResponse
}

// addServletCookie is response.addCookie.
func addServletCookie(response HttpServletResponse, c *cookieArgs) {
	for r := response; r != nil; {
		if a, ok := r.(CookieAdder); ok {
			a.AddServletCookie(c.name, c.value, c.maxAge, c.path, c.domain, c.secure, c.httpOnly)
			return
		}
		if _, firewalled := r.(*firewalledResponse); firewalled {
			// FirewalledResponse.addCookie.
			for _, v := range []string{c.name, c.value, c.path, c.domain} {
				checkCRLF("Set-Cookie", v)
			}
		}
		w, ok := r.(wrappedResponse)
		if !ok {
			break
		}
		r = w.wrapped()
	}
	response.AddHeader("Set-Cookie", servletCookie(c))
}
