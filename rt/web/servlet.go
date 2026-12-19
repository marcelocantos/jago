// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The servlet container's side of a request: what Tomcat gives a
// filter. The types carry the servlet API's method names so that
// servlet filters (rt/security's chain, an application's own filters)
// run against them. rt/security declares the same methods as interfaces
// (its servlet.go); these types satisfy them except for the two methods
// whose results are interfaces of that package (GetSession, GetWriter),
// which a three-line adapter bridges; see README.md, "The filter hook".

// Dispatcher types (jakarta.servlet.DispatcherType).
const (
	DispatchRequest = "REQUEST"
	DispatchError   = "ERROR"
)

// Request attributes of an error dispatch.
const (
	ErrorStatusCodeAttribute = "jakarta.servlet.error.status_code"
	ErrorRequestURIAttribute = "jakarta.servlet.error.request_uri"
	ErrorMessageAttribute    = "jakarta.servlet.error.message"
	ErrorExceptionAttribute  = "jakarta.servlet.error.exception"
)

// Session is an HttpSession.
type Session struct {
	store  *sessions
	id     string
	values map[string]any
	valid  bool
	// accessed is the last time a request used the session
	// (thisAccessedTime), maxInactive its timeout in seconds, and fresh
	// is set until a request has presented its id (isNew).
	accessed    time.Time
	maxInactive int32
	fresh       bool
}

// IsNew is isNew(): the client has not yet joined the session.
func (s *Session) IsNew() bool { return s.fresh }

// GetMaxInactiveInterval is getMaxInactiveInterval(), in seconds.
func (s *Session) GetMaxInactiveInterval() int32 { return s.maxInactive }

// SetMaxInactiveInterval is setMaxInactiveInterval(seconds).
func (s *Session) SetMaxInactiveInterval(seconds int32) { s.maxInactive = seconds }

type sessions struct {
	mu   sync.Mutex
	byID map[string]*Session
}

func (s *Session) GetId() string { return s.id }

func (s *Session) GetAttribute(name string) any {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	return s.values[name]
}

func (s *Session) SetAttribute(name string, value any) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	s.values[name] = value
}

func (s *Session) RemoveAttribute(name string) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	delete(s.values, name)
}

func (s *Session) Invalidate() {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	s.valid = false
	delete(s.store.byID, s.id)
}

// newSessionID is a session id as Tomcat generates one: 16 random
// bytes in upper-case hexadecimal.
func newSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return strings.ToUpper(hex.EncodeToString(b[:]))
}

// ServletRequest is the container's HttpServletRequest.
type ServletRequest struct {
	c          *Ctx
	uri        string
	path       string
	query      string
	hasQuery   bool
	attributes map[string]any
	dispatch   string
	session    *Session
	requested  string
	secure     bool
}

// GetMethod is getMethod(): on the error dispatch Tomcat 10.1 keeps the
// request's method and Tomcat 11 (Servlet 6.1) makes it GET.
func (r *ServletRequest) GetMethod() string {
	if r.dispatch == DispatchError && r.c.app.boot4 {
		return http.MethodGet
	}
	return r.c.orig.Method
}
func (r *ServletRequest) GetRequestURI() string  { return r.uri }
func (r *ServletRequest) GetContextPath() string { return r.c.app.cfg.ContextPath }

// GetRequestURL is getRequestURL(): scheme, host, the port unless it
// is the scheme's default, and the request URI.
func (r *ServletRequest) GetRequestURL() string {
	return r.c.res.base + r.uri
}
func (r *ServletRequest) GetServletPath() string { return r.path }
func (r *ServletRequest) GetPathInfo() string    { return NullString }

func (r *ServletRequest) GetQueryString() string {
	if !r.hasQuery {
		return NullString
	}
	return r.query
}

func (r *ServletRequest) GetHeader(name string) string {
	vs := r.c.orig.Header.Values(name)
	if len(vs) == 0 {
		if strings.EqualFold(name, "Host") && r.c.orig.Host != "" {
			return r.c.orig.Host
		}
		return NullString
	}
	return latin1String(vs[0])
}

func (r *ServletRequest) GetParameter(name string) string {
	if r.dispatch == DispatchError {
		return NullString
	}
	vs, ok := r.c.containerParam(name)
	if !ok || len(vs) == 0 {
		return NullString
	}
	return vs[0]
}

func (r *ServletRequest) GetScheme() string {
	if r.secure {
		return "https"
	}
	return "http"
}

func hostPort(host string) (string, string) {
	if i := strings.LastIndexByte(host, ':'); i >= 0 && !strings.Contains(host[i:], "]") {
		return host[:i], host[i+1:]
	}
	return host, ""
}

func (r *ServletRequest) GetServerName() string {
	name, _ := hostPort(r.c.orig.Host)
	return name
}

func (r *ServletRequest) GetServerPort() int32 {
	if _, port := hostPort(r.c.orig.Host); port != "" {
		n, _ := strconv.Atoi(port)
		return int32(n)
	}
	if r.secure {
		return 443
	}
	return 80
}

func (r *ServletRequest) IsSecure() bool { return r.secure }

func (r *ServletRequest) GetRemoteAddr() string {
	host, _, err := net.SplitHostPort(r.c.orig.RemoteAddr)
	if err != nil {
		return r.c.orig.RemoteAddr
	}
	return host
}

// GetRemotePort is getRemotePort(): the client's port.
func (r *ServletRequest) GetRemotePort() int32 {
	_, port, err := net.SplitHostPort(r.c.orig.RemoteAddr)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(port)
	return int32(n)
}

// GetProtocol is getProtocol(): "HTTP/1.1".
func (r *ServletRequest) GetProtocol() string { return r.c.orig.Proto }

// BestMatchingPattern is the template of the mapping that took the
// request, as Spring's HandlerMapping.BEST_MATCHING_PATTERN_ATTRIBUTE
// holds it, or "" when no mapping did (no match, a method or media type
// the mapping refuses, the answer to OPTIONS).
func (r *ServletRequest) BestMatchingPattern() string { return r.c.pattern }

func (r *ServletRequest) GetAttribute(name string) any        { return r.attributes[name] }
func (r *ServletRequest) SetAttribute(name string, value any) { r.attributes[name] = value }
func (r *ServletRequest) RemoveAttribute(name string)         { delete(r.attributes, name) }
func (r *ServletRequest) GetDispatcherType() string           { return r.dispatch }

// GetSession is getSession(create); nil when there is none.
func (r *ServletRequest) GetSession(create bool) *Session {
	if r.session != nil && r.session.valid {
		return r.session
	}
	r.session = nil
	if !create {
		return nil
	}
	res := r.c.res
	if res.committed {
		panic(r.c.app.javaException("java.lang.IllegalStateException", "Cannot create a session after the response has been committed"))
	}
	store := r.c.app.sessions
	s := &Session{store: store, id: newSessionID(), values: map[string]any{}, valid: true,
		accessed: r.c.app.cfg.Now(), maxInactive: r.c.app.maxInactive(), fresh: true}
	store.mu.Lock()
	store.byID[s.id] = s
	store.mu.Unlock()
	r.session = s
	res.sessionCookie(s.id, r.secure)
	return s
}

func (r *ServletRequest) GetRequestedSessionId() string {
	if r.requested == "" {
		return NullString
	}
	return r.requested
}

func (r *ServletRequest) IsRequestedSessionIdValid() bool {
	return r.requested != "" && r.session != nil && r.session.valid && r.session.id == r.requested
}

func (r *ServletRequest) ChangeSessionId() string {
	if r.session == nil || !r.session.valid {
		panic(r.c.app.javaException("java.lang.IllegalStateException", "Cannot change session ID. There is no session associated with this request."))
	}
	store := r.c.app.sessions
	store.mu.Lock()
	delete(store.byID, r.session.id)
	r.session.id = newSessionID()
	store.byID[r.session.id] = r.session
	store.mu.Unlock()
	r.c.res.sessionCookie(r.session.id, r.secure)
	return r.session.id
}

// Ctx returns the request's handler context.
func (r *ServletRequest) Ctx() *Ctx { return r.c }

// ServletResponse is the container's HttpServletResponse. The body is
// buffered; committing follows the servlet rules filters depend on:
// sendError, sendRedirect and a flushed writer commit, and a header set
// after that is dropped.
type ServletResponse struct {
	app    *App
	status int
	header http.Header
	body   []byte
	// base is scheme://host[:port] of the request, for redirects.
	base      string
	committed bool
	// flushed is set when the body was written by the Jackson converter,
	// which flushes after writing: the response is committed before its
	// length is known.
	flushed bool
	// explicitLength is set when a converter that knows its output's length
	// (String, byte[]) wrote the body: its Content-Length is sent whatever
	// the size.
	explicitLength bool
	// aborted is set when the container drops the connection after
	// sending the body: the chunked response is left unfinished.
	aborted bool
	// error is set by sendError: Boot's error response follows.
	error      bool
	message    string
	hasMessage bool
	// handled is set when @ResponseStatus carries a reason: the return
	// value is not written.
	handled    bool
	writerUsed bool
	// req is the request the response answers.
	req *ServletRequest
}

func (w *ServletResponse) sessionCookie(id string, secure bool) {
	prefix := w.app.sessionName() + "="
	var kept []string
	for _, c := range w.header.Values("Set-Cookie") {
		if !strings.HasPrefix(c, prefix) {
			kept = append(kept, c)
		}
	}
	w.header.Del("Set-Cookie")
	for _, c := range kept {
		w.header.Add("Set-Cookie", c)
	}
	w.header.Add("Set-Cookie", w.app.sessionCookieHeader(id, secure))
}

func (w *ServletResponse) SetStatus(sc int32) {
	if !w.committed {
		w.status = int(sc)
	}
}

func (w *ServletResponse) GetStatus() int32 { return int32(w.status) }

// SendError is sendError(int, String); message is NullString for
// sendError(int). As in Tomcat the response then counts as committed,
// and the error dispatch follows once the filters have returned.
func (w *ServletResponse) SendError(sc int32, message string) {
	if w.committed {
		panic(w.app.javaException("java.lang.IllegalStateException", "Cannot call sendError() after the response has been committed"))
	}
	w.status = int(sc)
	w.body = nil
	w.error = true
	w.message = ""
	if message != NullString {
		w.message = message
	}
	w.hasMessage = w.message != ""
	w.committed = true
}

// SendRedirect is sendRedirect: Tomcat makes a location absolute
// (Response.toAbsolute) unless relative redirects are on (Boot 4.2's
// default) and the client speaks HTTP/1.1; a location that climbs out
// of the host leaves the status 404 and the response finished, with no
// error page.
func (w *ServletResponse) SendRedirect(location string) {
	if w.committed {
		panic(w.app.javaException("java.lang.IllegalStateException", "Cannot call sendRedirect() after the response has been committed"))
	}
	w.body = nil
	if !w.app.relativeRedirects() || !w.req.c.orig.ProtoAtLeast(1, 1) {
		r := w.req
		abs, ok := toAbsolute(location, r.GetScheme(), r.GetServerName(), r.GetServerPort(), r.c.app.cfg.ContextPath+r.path)
		if !ok {
			w.status = http.StatusNotFound
			w.committed = true
			return
		}
		location = abs
	}
	w.status = http.StatusFound
	w.header.Set("Location", location)
	w.committed = true
}

func (w *ServletResponse) SetHeader(name, value string) {
	if !w.committed {
		w.header.Set(name, value)
	}
}

func (w *ServletResponse) AddHeader(name, value string) {
	if w.committed {
		return
	}
	if strings.EqualFold(name, "Content-Type") {
		w.header.Set(name, value)
		return
	}
	w.header.Add(name, value)
}

func (w *ServletResponse) GetHeader(name string) string {
	vs := w.header.Values(name)
	if len(vs) == 0 {
		return NullString
	}
	return vs[0]
}

func (w *ServletResponse) GetHeaders(name string) []string { return w.header.Values(name) }
func (w *ServletResponse) ContainsHeader(name string) bool { return len(w.header.Values(name)) > 0 }

func (w *ServletResponse) SetContentType(contentType string) {
	if !w.committed {
		w.header.Set("Content-Type", contentType)
	}
}

func (w *ServletResponse) IsCommitted() bool { return w.committed }

// WriteBytes appends already encoded output like ServletOutputStream.
// Unlike getWriter, it leaves the converter's content type unchanged.
func (w *ServletResponse) WriteBytes(data []byte) {
	w.body = append(w.body, data...)
}

// Writer is the response's PrintWriter.
type Writer struct{ w *ServletResponse }

func (pw *Writer) Write(s string) { pw.w.body = append(pw.w.body, s...) }
func (pw *Writer) Flush()         { pw.w.committed = true }

// GetWriter is getWriter(): as in Tomcat, a content type without a
// charset gets the servlet default, ISO-8859-1.
func (w *ServletResponse) GetWriter() *Writer {
	if !w.writerUsed {
		w.writerUsed = true
		if ct := w.header.Get("Content-Type"); ct != "" && !strings.Contains(strings.ToLower(ct), "charset=") {
			w.header.Set("Content-Type", ct+";charset=ISO-8859-1")
		}
	}
	return &Writer{w}
}

// servletPath is the path as the container hands it to servlets:
// percent-decoded, with "//" collapsed and "." and ".." resolved.
func servletPath(raw string) string {
	decoded, ok := percentDecode(raw)
	if !ok {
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
