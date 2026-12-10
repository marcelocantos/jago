// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sectest

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
)

// Container is a small servlet container: enough of Tomcat and of
// Spring Boot's error handling to run rt/security's filters as the
// real ones run. It gives each request a logical thread, a request
// and a response with the servlet API's commit rules, sessions behind
// a JSESSIONID cookie, and the error dispatch to /error with Boot's
// JSON error body. The web pack does this job in a generated service;
// this stands in for it in the pack's own tests.
type Container struct {
	// Filter is springSecurityFilterChain; nil for none.
	Filter security.Filter
	// Handler is the application behind the filters (the dispatcher).
	// It is given the request and response the filter chain passed on,
	// which may be wrappers, as a servlet is; Output gives it the
	// response's output stream.
	Handler func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse)
	// IncludeMessage is server.error.include-message=always.
	IncludeMessage bool
	// ForwardHeaders is server.forward-headers-strategy=native: a
	// request with X-Forwarded-Proto: https is secure.
	ForwardHeaders bool
	// Tomcat11 is the servlet container of Spring Boot 4 (Servlet 6.1):
	// the error dispatch is made as a GET, whatever the request's method.
	Tomcat11 bool
	// Boot4 writes the error body's timestamp as an Instant.
	Boot4 bool
	// RelativeRedirects leaves a relative sendRedirect location as it
	// is (what the Boot 4.2 recordings show); otherwise it is made
	// absolute, as Tomcat 10 and the Boot 4.0 recordings do.
	RelativeRedirects bool
	// ContextPath is server.servlet.context-path without its trailing
	// slash ("/petclinic"); empty for the root context.
	ContextPath string
	// SessionCookieSameSite is server.servlet.session.cookie.same-site
	// as Tomcat writes it ("Lax"); empty for none.
	SessionCookieSameSite string
	// ServletFilters are the application's Filter beans, which Spring
	// Boot registers as servlet filters of their own after the security
	// filter, for REQUEST dispatches.
	ServletFilters []security.Filter
	// Registration is the springSecurityFilterChain registration
	// (spring.security.filter.dispatcher-types): nil runs the filter
	// for every dispatch.
	Registration *security.FilterRegistration

	mu       sync.Mutex
	sessions map[string]*Session
}

// Session is an HttpSession.
type Session struct {
	container *Container
	id        string
	values    map[string]any
	valid     bool
}

func (s *Session) GetId() string { return s.id }
func (s *Session) GetAttribute(name string) any {
	s.container.mu.Lock()
	defer s.container.mu.Unlock()
	return s.values[name]
}
func (s *Session) SetAttribute(name string, value any) {
	s.container.mu.Lock()
	defer s.container.mu.Unlock()
	s.values[name] = value
}
func (s *Session) RemoveAttribute(name string) {
	s.container.mu.Lock()
	defer s.container.mu.Unlock()
	delete(s.values, name)
}
func (s *Session) Invalidate() {
	s.container.mu.Lock()
	defer s.container.mu.Unlock()
	s.valid = false
	delete(s.container.sessions, s.id)
}

// latin1 is a header value as Tomcat gives it to the application: its
// bytes decoded as ISO-8859-1, one char per byte.
func latin1(s string) string {
	u := make([]uint16, len(s))
	for i := 0; i < len(s); i++ {
		u[i] = uint16(s[i])
	}
	return java.StringValueOfChars(u)
}

func newSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return strings.ToUpper(hex.EncodeToString(b[:]))
}

// ServletRequest is the HttpServletRequest of the container.
type ServletRequest struct {
	container  *Container
	http       *http.Request
	response   *ServletResponse
	method     string
	uri        string // raw path as sent
	path       string // decoded, normalized: the servlet path
	query      string
	hasQuery   bool
	attributes map[string]any
	dispatch   string
	session    *Session
	requested  string
	secure     bool
	form       url.Values
}

func (r *ServletRequest) GetMethod() string      { return r.method }
func (r *ServletRequest) GetRequestURI() string  { return r.uri }
func (r *ServletRequest) GetContextPath() string { return r.container.ContextPath }
func (r *ServletRequest) GetServletPath() string { return r.path }
func (r *ServletRequest) GetPathInfo() string    { return java.NullString }
func (r *ServletRequest) GetQueryString() string {
	if !r.hasQuery {
		return java.NullString
	}
	return r.query
}

func (r *ServletRequest) GetHeader(name string) string {
	vs := r.http.Header.Values(name)
	if len(vs) == 0 {
		if strings.EqualFold(name, "Host") && r.http.Host != "" {
			return r.http.Host
		}
		return java.NullString
	}
	return latin1(vs[0])
}

func (r *ServletRequest) GetParameter(name string) string {
	if r.form == nil {
		r.form, _ = url.ParseQuery(r.query)
		if r.form == nil {
			r.form = url.Values{}
		}
		if r.method == "POST" && strings.HasPrefix(strings.ToLower(r.http.Header.Get("Content-Type")), "application/x-www-form-urlencoded") {
			if err := r.http.ParseForm(); err == nil {
				for k, vs := range r.http.PostForm {
					r.form[k] = append(r.form[k], vs...)
				}
			}
		}
	}
	vs, ok := r.form[name]
	if !ok || len(vs) == 0 {
		return java.NullString
	}
	return vs[0]
}

func (r *ServletRequest) GetScheme() string {
	if r.secure {
		return "https"
	}
	return "http"
}

func (r *ServletRequest) GetServerName() string {
	host := r.http.Host
	if i := strings.LastIndexByte(host, ':'); i >= 0 && !strings.Contains(host[i:], "]") {
		host = host[:i]
	}
	return host
}

func (r *ServletRequest) GetServerPort() int32 {
	host := r.http.Host
	if i := strings.LastIndexByte(host, ':'); i >= 0 && !strings.Contains(host[i:], "]") {
		var port int32
		fmt.Sscanf(host[i+1:], "%d", &port)
		return port
	}
	if r.secure {
		return 443
	}
	return 80
}

func (r *ServletRequest) IsSecure() bool        { return r.secure }
func (r *ServletRequest) GetRemoteAddr() string { return "127.0.0.1" }
func (r *ServletRequest) GetAttribute(name string) any {
	return r.attributes[name]
}
func (r *ServletRequest) SetAttribute(name string, value any) { r.attributes[name] = value }
func (r *ServletRequest) RemoveAttribute(name string)         { delete(r.attributes, name) }
func (r *ServletRequest) GetDispatcherType() string           { return r.dispatch }

func (r *ServletRequest) GetSession(create bool) security.HttpSession {
	if r.session != nil && r.session.valid {
		return r.session
	}
	r.session = nil
	if !create {
		return nil
	}
	if r.response.committed {
		panic(java.NewIllegalStateException("Cannot create a session after the response has been committed"))
	}
	s := &Session{container: r.container, id: newSessionID(), values: map[string]any{}, valid: true}
	r.container.mu.Lock()
	r.container.sessions[s.id] = s
	r.container.mu.Unlock()
	r.session = s
	r.response.sessionCookie(s.id)
	return s
}

func (r *ServletRequest) GetRequestedSessionId() string {
	if r.requested == "" {
		return java.NullString
	}
	return r.requested
}

func (r *ServletRequest) IsRequestedSessionIdValid() bool {
	return r.requested != "" && r.session != nil && r.session.valid && r.session.id == r.requested
}

func (r *ServletRequest) ChangeSessionId() string {
	if r.session == nil || !r.session.valid {
		panic(java.NewIllegalStateException("Cannot change session ID. There is no session associated with this request."))
	}
	r.container.mu.Lock()
	delete(r.container.sessions, r.session.id)
	r.session.id = newSessionID()
	r.container.sessions[r.session.id] = r.session
	r.container.mu.Unlock()
	r.response.sessionCookie(r.session.id)
	return r.session.id
}

// ServletResponse is the HttpServletResponse of the container: the body is
// buffered, and committing follows the servlet rules the security
// filters depend on.
type ServletResponse struct {
	// base is scheme://host[:port] of the request, for redirects.
	base              string
	relativeRedirects bool
	contextPath       string
	status            int32
	headers           http.Header
	body              []byte
	committed         bool
	errorPending      bool
	errorMessage      string
	contentType       string
	charsetSet        bool
	writerUsed        bool
	// secure: the request is secure, so the session cookie is too.
	secure bool
	// sessionCookieSameSite is the container's SameSite for JSESSIONID.
	sessionCookieSameSite string
	tomcat11              bool
}

func (w *ServletResponse) sessionCookie(id string) {
	var kept []string
	for _, c := range w.headers.Values("Set-Cookie") {
		if !strings.HasPrefix(c, "JSESSIONID=") {
			kept = append(kept, c)
		}
	}
	w.headers.Del("Set-Cookie")
	for _, c := range kept {
		w.headers.Add("Set-Cookie", c)
	}
	path := w.contextPath
	if path == "" {
		path = "/"
	}
	// Tomcat's session cookie: Secure when the request is,
	// server.servlet.session.cookie.same-site when set.
	cookie := "JSESSIONID=" + id + "; Path=" + path
	if w.secure {
		cookie += "; Secure"
	}
	cookie += "; HttpOnly"
	if w.sessionCookieSameSite != "" {
		cookie += "; SameSite=" + w.sessionCookieSameSite
	}
	w.headers.Add("Set-Cookie", cookie)
}

// AddServletCookie is addCookie(Cookie) as Tomcat's RFC 6265 processor
// writes it: Max-Age (with Expires for zero), Domain, Path, Secure,
// HttpOnly, and the session cookie's SameSite for a cookie of its name.
func (w *ServletResponse) AddServletCookie(name, value string, maxAge int32, path, domain string, secure, httpOnly bool) {
	var b strings.Builder
	b.WriteString(name + "=" + value)
	if maxAge > 0 {
		panic("sectest: a cookie with a positive Max-Age")
	}
	if maxAge == 0 {
		// Tomcat 11 writes no Max-Age for an expired cookie.
		if !w.tomcat11 {
			b.WriteString("; Max-Age=0")
		}
		b.WriteString("; Expires=Thu, 01 Jan 1970 00:00:10 GMT")
	}
	if domain != "" {
		b.WriteString("; Domain=" + domain)
	}
	if path != "" {
		b.WriteString("; Path=" + path)
	}
	if secure {
		b.WriteString("; Secure")
	}
	if httpOnly {
		b.WriteString("; HttpOnly")
	}
	if name == "JSESSIONID" && w.sessionCookieSameSite != "" {
		b.WriteString("; SameSite=" + w.sessionCookieSameSite)
	}
	w.headers.Add("Set-Cookie", b.String())
}

func (w *ServletResponse) SetStatus(sc int32) {
	if w.committed {
		return
	}
	w.status = sc
}
func (w *ServletResponse) GetStatus() int32 { return w.status }

func (w *ServletResponse) SendError(sc int32, message string) {
	if w.committed {
		panic(java.NewIllegalStateException("Cannot call sendError() after the response has been committed"))
	}
	w.status = sc
	w.errorMessage = ""
	if message != java.NullString {
		w.errorMessage = message
	}
	w.errorPending = true
	w.body = nil
	w.committed = true
}

func (w *ServletResponse) SendRedirect(location string) {
	if w.committed {
		panic(java.NewIllegalStateException("Cannot call sendRedirect() after the response has been committed"))
	}
	w.body = nil
	w.status = 302
	// Tomcat 10 makes a relative location absolute (useRelativeRedirects
	// is off); the security filters pass a relative one, as Spring's do.
	if strings.HasPrefix(location, "/") && w.base != "" && !w.relativeRedirects {
		location = w.base + location
	}
	w.headers.Set("Location", location)
	w.committed = true
}

func (w *ServletResponse) SetHeader(name, value string) {
	if w.committed {
		return
	}
	if strings.EqualFold(name, "Content-Type") {
		w.SetContentType(value)
		return
	}
	w.headers.Set(name, value)
}

func (w *ServletResponse) AddHeader(name, value string) {
	if w.committed {
		return
	}
	if strings.EqualFold(name, "Content-Type") {
		w.SetContentType(value)
		return
	}
	w.headers.Add(name, value)
}

func (w *ServletResponse) GetHeader(name string) string {
	if strings.EqualFold(name, "Content-Type") {
		if w.contentType == "" {
			return java.NullString
		}
		return w.contentType
	}
	vs := w.headers.Values(name)
	if len(vs) == 0 {
		return java.NullString
	}
	return vs[0]
}

func (w *ServletResponse) GetHeaders(name string) []string { return w.headers.Values(name) }

func (w *ServletResponse) ContainsHeader(name string) bool {
	if strings.EqualFold(name, "Content-Type") {
		return w.contentType != ""
	}
	return len(w.headers.Values(name)) > 0
}

func (w *ServletResponse) SetContentType(contentType string) {
	if w.committed {
		return
	}
	w.contentType = contentType
	w.charsetSet = strings.Contains(strings.ToLower(contentType), "charset=")
}

func (w *ServletResponse) IsCommitted() bool { return w.committed }

type writer struct{ w *ServletResponse }

func (pw writer) Write(s string) { pw.w.body = append(pw.w.body, s...) }
func (pw writer) Flush()         { pw.w.committed = true }

// GetWriter is getWriter(): as in Tomcat, a content type with no
// charset gets the servlet default, ISO-8859-1.
func (w *ServletResponse) GetWriter() security.PrintWriter {
	if !w.writerUsed {
		w.writerUsed = true
		if w.contentType != "" && !w.charsetSet {
			w.contentType += ";charset=ISO-8859-1"
			w.charsetSet = true
		}
	}
	return writer{w}
}

// WriteBody writes a body in the given content type, as a message
// converter does through the output stream.
func (w *ServletResponse) WriteBody(contentType, body string) {
	if w.committed {
		return
	}
	w.contentType, w.charsetSet = contentType, true
	w.body = append(w.body, body...)
}

const outputAttribute = "sectest.output"

// Output returns the container's response behind whatever wrappers the
// filters put around it: where a message converter writes the body
// (response.getOutputStream()).
func Output(request security.HttpServletRequest) *ServletResponse {
	return request.GetAttribute(outputAttribute).(*ServletResponse)
}

// ServeHTTP runs one request: the request dispatch, and the error
// dispatch if the response asked for one or the request threw.
func (c *Container) ServeHTTP(out http.ResponseWriter, in *http.Request) {
	c.mu.Lock()
	if c.sessions == nil {
		c.sessions = map[string]*Session{}
	}
	c.mu.Unlock()

	// What Tomcat refuses before any filter runs and the Go server
	// lets through: a fragment in the request target, and an escape
	// sequence that is not UTF-8. (It also refuses encoded slashes and
	// backslashes, NUL and malformed escapes; the firewall or the Go
	// server refuse those here.)
	if raw, _, _ := strings.Cut(in.RequestURI, "?"); strings.Contains(in.RequestURI, "#") || !validEscapes(raw) {
		out.Header()["Content-Type"] = nil
		out.WriteHeader(400)
		return
	}

	th := java.NewThread(in.Context(), "http-nio-exec")
	response := &ServletResponse{status: 200, headers: http.Header{}, contextPath: c.ContextPath, sessionCookieSameSite: c.SessionCookieSameSite, tomcat11: c.Tomcat11}
	uri, query, hasQuery := strings.Cut(in.RequestURI, "?")
	if c.ContextPath != "" {
		// Tomcat: the context's own path redirects to its root, and
		// nothing outside the context exists.
		if uri == c.ContextPath {
			out.Header()["Content-Type"] = nil
			location := c.ContextPath + "/"
			if !c.RelativeRedirects {
				location = "http://" + in.Host + location
			}
			out.Header().Set("Location", location)
			out.WriteHeader(302)
			return
		}
		if !strings.HasPrefix(uri, c.ContextPath+"/") {
			out.Header()["Content-Type"] = nil
			out.WriteHeader(404)
			return
		}
	}
	request := &ServletRequest{
		container: c, http: in, response: response, method: in.Method, uri: uri, path: servletPath(strings.TrimPrefix(uri, c.ContextPath)),
		query: query, hasQuery: hasQuery, attributes: map[string]any{}, dispatch: security.DispatchRequest,
	}
	request.attributes[outputAttribute] = response
	response.base = request.GetScheme() + "://" + in.Host
	response.relativeRedirects = c.RelativeRedirects
	if c.ForwardHeaders && strings.EqualFold(in.Header.Get("X-Forwarded-Proto"), "https") {
		request.secure = true
	}
	response.secure = request.secure
	if ck, err := in.Cookie("JSESSIONID"); err == nil {
		request.requested = ck.Value
		c.mu.Lock()
		if s := c.sessions[ck.Value]; s != nil && s.valid {
			request.session = s
		}
		c.mu.Unlock()
	}

	var thrown java.Throwable
	if in.Method == "TRACE" {
		// Tomcat refuses TRACE itself (allowTrace is off): 405 with the
		// methods the servlet has, before any filter runs.
		response.headers.Set("Allow", "HEAD, DELETE, POST, GET, OPTIONS, PUT")
		response.SendError(405, "TRACE method is not allowed")
	} else {
		thrown = c.dispatch(th, request, response)
	}
	if thrown != nil && !response.committed {
		response.status = 500
		response.errorPending = true
		response.errorMessage = ""
		response.body = nil
	}
	if response.errorPending {
		request.attributes[security.ErrorStatusCodeAttribute] = response.status
		request.attributes[security.ErrorRequestURIAttribute] = request.uri
		request.attributes[security.ErrorMessageAttribute] = response.errorMessage
		if thrown != nil {
			request.attributes[security.ErrorExceptionAttribute] = thrown
		}
		request.dispatch = security.DispatchError
		if c.Tomcat11 {
			request.method = "GET"
		}
		request.uri, request.path = c.ContextPath+"/error", "/error"
		request.query, request.hasQuery, request.form = "", false, nil
		response.errorPending, response.committed, response.body = false, false, nil
		// A second failure in the error dispatch leaves the bare status.
		if again := c.dispatch(th, request, response); again != nil || response.errorPending {
			response.body = nil
			response.contentType = ""
		}
	}

	header := out.Header()
	for k, vs := range response.headers {
		header[k] = vs
	}
	if response.contentType != "" {
		header.Set("Content-Type", response.contentType)
	} else {
		// No sniffing: the servlet container sends no Content-Type here.
		header["Content-Type"] = nil
	}
	out.WriteHeader(int(response.status))
	if in.Method != "HEAD" {
		_, _ = out.Write(response.body)
	}
}

// dispatch runs the filter and the handler once, returning the Java
// throwable that escaped, if any.
func (c *Container) dispatch(th *java.Thread, request *ServletRequest, response *ServletResponse) (thrown java.Throwable) {
	defer func() {
		if r := recover(); r != nil {
			t := java.Caught(r)
			if t == nil {
				panic(r)
			}
			thrown = t
		}
	}()
	handler := security.FilterChainFunc(func(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse) {
		if request.dispatch == security.DispatchError {
			c.errorController(request, response)
			return
		}
		if request.path == "/error" {
			c.errorController(request, response)
			return
		}
		c.Handler(th, req, res)
	})
	// The application's servlet filters, then the dispatcher.
	var servlet func(i int) security.FilterChain
	servlet = func(i int) security.FilterChain {
		if i == len(c.ServletFilters) || request.dispatch != security.DispatchRequest {
			return handler
		}
		return security.FilterChainFunc(func(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse) {
			c.ServletFilters[i].DoFilter(th, req, res, servlet(i+1))
		})
	}
	rest := servlet(0)
	if c.Filter == nil || (c.Registration != nil && !c.Registration.Includes(request.dispatch)) {
		rest.DoFilter(th, request, response)
		return nil
	}
	c.Filter.DoFilter(th, request, response, rest)
	return nil
}

var reasons = map[int32]string{
	400: "Bad Request", 401: "Unauthorized", 403: "Forbidden", 404: "Not Found", 405: "Method Not Allowed",
	500: "Internal Server Error",
}

// errorController is Spring Boot's BasicErrorController for a client
// that does not ask for HTML.
func (c *Container) errorController(request *ServletRequest, response *ServletResponse) {
	status, has := request.attributes[security.ErrorStatusCodeAttribute].(int32)
	body := map[string]any{}
	order := []string{"timestamp", "status", "error"}
	body["timestamp"] = time.Now().UTC().Format("2006-01-02T15:04:05.000+00:00")
	if c.Boot4 {
		body["timestamp"] = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}
	if !has {
		// /error requested directly: no error attributes.
		body["status"], body["error"] = 999, "None"
		response.status = 500
		if c.IncludeMessage {
			body["message"] = "No message available"
			order = append(order, "message")
		}
	} else {
		body["status"], body["error"] = status, reasons[status]
		response.status = status
		if c.IncludeMessage {
			message, _ := request.attributes[security.ErrorMessageAttribute].(string)
			if message == "" {
				if t, ok := request.attributes[security.ErrorExceptionAttribute].(java.Throwable); ok && t.GetMessage() != java.NullString {
					message = t.GetMessage()
				}
			}
			if message == "" {
				message = "No message available"
			}
			body["message"] = message
			order = append(order, "message")
		}
		body["path"] = request.attributes[security.ErrorRequestURIAttribute]
		order = append(order, "path")
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range order {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(k)
		value, _ := json.Marshal(body[k])
		b.Write(key)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	response.WriteBody("application/json", b.String())
}

// servletPath is the path as the container hands it to servlets:
// percent-decoded, with "//" collapsed and "." and ".." resolved.
func servletPath(raw string) string {
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		decoded = raw
	}
	for strings.Contains(decoded, "//") {
		decoded = strings.ReplaceAll(decoded, "//", "/")
	}
	var out []string
	parts := strings.Split(decoded, "/")
	for i, p := range parts {
		switch p {
		case ".":
			if i == len(parts)-1 {
				out = append(out, "")
			}
		case "..":
			if len(out) > 1 {
				out = out[:len(out)-1]
			}
			if i == len(parts)-1 {
				out = append(out, "")
			}
		default:
			out = append(out, p)
		}
	}
	return strings.Join(out, "/")
}

func validEscapes(raw string) bool {
	decoded, err := url.PathUnescape(raw)
	return err == nil && utf8.ValidString(decoded)
}
