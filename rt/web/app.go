// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package web is jago's stand-in for Spring MVC under Spring Boot: the
// DispatcherServlet's choice of handler, argument binding, response
// writing, exception resolution and Boot's error handling. Generated
// code registers every handler mapping of the application as a Route
// whose Handler binds the arguments, calls the translated controller
// method and writes the result. A request whose mapping is not
// converted is proxied to the original Java service.
//
// The package is held to exchanges recorded from real Spring Boot
// (testdata/fixtures); README.md says what is implemented, what is
// refused by name, and what the generator and the witness must supply.
package web

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/marcelocantos/jago/rt/json"
)

// Java binds rt/web to the Java runtime (rt/java): how to look at a
// thrown value and how to make the JDK exceptions Spring itself throws.
type Java struct {
	// Throwable describes a value recovered from a panic in application
	// code. ok is false when it is not a Java throwable, in which case
	// the panic continues. message is NullString for a null message.
	Throwable func(v any) (class, message string, cause any, ok bool)
	// New makes a JDK exception (java.lang.IllegalStateException, ...).
	// Nil makes a *JavaException.
	New func(class, message string) any
	// NewThread makes the logical thread of a request (*java.Thread).
	NewThread func(ctx context.Context) any
	// WriteAndFlush writes through the servlet response passed on by
	// the filters, so their before-commit callbacks see the flush.
	WriteAndFlush func(*Ctx, string)
}

// ErrorProperties are Boot's server.error.* properties.
type ErrorProperties struct {
	// IncludeMessage, IncludeBindingErrors and IncludePath are "never",
	// "always" or "on_param".
	IncludeMessage       string
	IncludeBindingErrors string
	IncludePath          string
	IncludeException     bool
	// Path is server.error.path.
	Path string
	// Whitelabel is server.error.whitelabel.enabled.
	Whitelabel bool
}

// Config configures an App.
type Config struct {
	// Boot is the Spring Boot line reproduced: "3.5".
	Boot string
	// JSON is the application's ObjectMapper.
	JSON *json.Mapper
	Java *Java
	// Error is server.error.*; ProblemDetails is
	// spring.mvc.problemdetails.enabled.
	Error          ErrorProperties
	ProblemDetails bool
	// Upstream is the base URL of the original Java service. Requests
	// that no converted operation handles go there unchanged. Empty when
	// the whole service is converted.
	Upstream string
	// HandlerHeader makes a converted handler name itself in the
	// response (ServedByHeader). Off by default: the header is not the
	// application's and shows clients an internal method name. An oracle
	// replay turns it on to record which requests Go served.
	HandlerHeader bool
	// Filter is the servlet filter hook: it runs around the dispatcher
	// for every request this App answers itself (not for proxied ones),
	// on the request dispatch and again on the error dispatch, as Boot
	// registers springSecurityFilterChain. It calls next with the
	// request and response to pass on, which may be wrappers.
	Filter FilterHook
	// ContextPath is server.servlet.context-path, without a trailing
	// slash; "" for the root context.
	ContextPath string
	// ForwardHeaders is server.forward-headers-strategy=native: a
	// request with X-Forwarded-Proto: https is secure.
	ForwardHeaders bool
	// Advice are the @ControllerAdvice beans.
	Advice []*Advice
	// ResponseStatus reports the @ResponseStatus of an exception's class.
	ResponseStatus func(ex any) (status int, reason string, ok bool)
	// Classpath is the application's packaged resources. When set and
	// there is no Upstream, New refuses an application that has static
	// content (CheckStaticResources).
	Classpath fs.FS
	// MaxRequestHeaderSize is server.max-http-request-header-size:
	// Tomcat answers 400 when the request line, the headers and the blank
	// line that ends them total more than this many bytes. Zero is
	// Tomcat's 8192.
	MaxRequestHeaderSize int
	// Locale is the locale Spring resolves for a request without
	// Accept-Language (the JVM's default): "en-US".
	Locale string
	// Now is the clock; time.Now when nil.
	Now func() time.Time
	// ErrorLocation is the JVM default zone used by Date.toString in the HTML error view.
	ErrorLocation *time.Location
	// Converters is the application's ordered list of HttpMessageConverters
	// (MVCDump.ConverterPlan). A converter this pack does not model may be
	// selected by Spring to read a body or to write a result; a request to
	// a converted operation for which that cannot be ruled out goes to the
	// Upstream instead (without one it is refused by name, 501). Empty
	// when the application has only the modelled converters, or the list
	// was not given.
	Converters []MessageConverter
	// Session is server.servlet.session.*.
	Session SessionProperties
	// RelativeRedirects is server.tomcat.use-relative-redirects; nil
	// is Boot's default for the line (false up to Boot 4.1, true from
	// Boot 4.2).
	RelativeRedirects *bool
}

// defaultMaxRequestHeaderSize is Tomcat's maxHttpHeaderSize, and
// server.max-http-request-header-size's default (8KB).
const defaultMaxRequestHeaderSize = 8192

// DefaultErrorProperties are Boot 3's defaults.
func DefaultErrorProperties() ErrorProperties {
	return ErrorProperties{IncludeMessage: "never", IncludeBindingErrors: "never", IncludePath: "always", Path: "/error", Whitelabel: true}
}

// ConfigFromProperties reads the properties this package honours from
// the application's configuration (rt/config's Environment.Get). A
// property it knows but does not implement is an error naming it.
//
// boot is the application's Spring Boot line ("3.5", "4.0"). Boot 4
// reads the error properties under spring.web.error and ignores the
// server.error names Boot 3 used.
func ConfigFromProperties(boot string, get func(key string) (string, bool)) (*Config, error) {
	return ConfigFromSource(boot, &PropertySource{Get: get})
}

// propertyLine is the Boot line whose property table applies to a Boot
// version ("3.5.16" and "3.5" are "3.5"; "4.0.2" is "4.0").
func propertyLine(boot string) string {
	if strings.HasPrefix(boot, "4.1") {
		return "4.1"
	}
	if strings.HasPrefix(boot, "4.2") {
		return "4.2"
	}
	if strings.HasPrefix(boot, "4.") {
		return "4.0"
	}
	return "3.5"
}

// ConfigFromSource is ConfigFromProperties for a source that can list
// its keys (rt/config's Environment can): it also sees a property the
// Boot jars do not declare by name, such as an entry of a map
// (spring.mvc.contentnegotiation.media-types.xml), and a property
// spelled in any of the binder's relaxed forms.
func ConfigFromSource(boot string, src *PropertySource) (*Config, error) {
	get := src.Get
	cfg := &Config{Boot: boot, Error: DefaultErrorProperties()}
	errorPrefix := "server.error."
	if strings.HasPrefix(boot, "4.") {
		errorPrefix = "spring.web.error."
	}
	include := func(key string, dst *string) error {
		v, ok := get(key)
		if !ok {
			return nil
		}
		switch v = strings.ToLower(strings.ReplaceAll(v, "-", "_")); v {
		case "never", "always", "on_param":
			*dst = v
			return nil
		}
		return fmt.Errorf("web: %s=%s is not a valid value", key, v)
	}
	if err := include(errorPrefix+"include-message", &cfg.Error.IncludeMessage); err != nil {
		return nil, err
	}
	if err := include(errorPrefix+"include-binding-errors", &cfg.Error.IncludeBindingErrors); err != nil {
		return nil, err
	}
	if err := include(errorPrefix+"include-path", &cfg.Error.IncludePath); err != nil {
		return nil, err
	}
	flag := func(key string, dst *bool) {
		if v, ok := get(key); ok {
			*dst = strings.EqualFold(v, "true")
		}
	}
	flag(errorPrefix+"include-exception", &cfg.Error.IncludeException)
	flag(errorPrefix+"whitelabel.enabled", &cfg.Error.Whitelabel)
	flag("spring.mvc.problemdetails.enabled", &cfg.ProblemDetails)
	if v, ok := get(errorPrefix + "path"); ok {
		cfg.Error.Path = v
	}
	if v, ok := get("server.max-http-request-header-size"); ok {
		n, err := parseDataSize(v)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("web: server.max-http-request-header-size=%s is not a size (a number of bytes, or with B, KB, MB, GB, TB)", v)
		}
		cfg.MaxRequestHeaderSize = int(n)
	}
	if v, ok := get("server.servlet.context-path"); ok {
		// Tomcat drops a trailing slash; "/" is the root context.
		cfg.ContextPath = strings.TrimRight(v, "/")
		if cfg.ContextPath != "" && !strings.HasPrefix(cfg.ContextPath, "/") {
			return nil, fmt.Errorf("web: server.servlet.context-path=%s must start with '/'", v)
		}
	}
	if err := sessionConfig(cfg, get, boot); err != nil {
		return nil, err
	}
	if v, ok := get("server.tomcat.use-relative-redirects"); ok {
		b := strings.EqualFold(strings.TrimSpace(v), "true")
		cfg.RelativeRedirects = &b
	}
	if err := checkProperties(propertyLine(boot), src); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Advice is a @ControllerAdvice bean as exception resolution sees it.
type Advice struct {
	Class string
	// Order is the bean's order (@Order or Ordered); Spring's default
	// is the lowest precedence, 2147483647.
	Order int
	// The selectors of the annotation, resolved to names. An advice
	// without selectors applies to every controller, and to exceptions
	// raised before a handler was chosen.
	BasePackages    []string
	AssignableTypes []string
	Annotations     []string
	// Handlers are the @ExceptionHandler methods, most specific
	// exception type first.
	Handlers []*ExceptionHandler
}

// ExceptionHandler is one @ExceptionHandler method.
type ExceptionHandler struct {
	// Matches reports whether a throwable is an instance of one of the
	// method's exception types.
	Matches func(ex any) bool
	// Handle calls the translated method and writes its result.
	Handle func(c *Ctx, x *Raised)
}

// Raised is what an exception handler is given.
type Raised struct {
	// Exception is the exception resolution started from; Matched is it
	// or the cause that the handler's declared type matched.
	Exception any
	Matched   any
}

// threadSlots is the part of *java.Thread this package uses: the
// logical thread's slots for thread-bound state.
type threadSlots interface {
	Get(key any) any
	Set(key, value any)
}

// requestKey is the slot of RequestContextHolder: the request the
// thread is handling.
type requestKey struct{}

// Current is RequestContextHolder's request for a logical thread
// (*java.Thread): the request it is handling, or nil.
func Current(th any) *Ctx {
	slots, ok := th.(threadSlots)
	if !ok {
		return nil
	}
	c, _ := slots.Get(requestKey{}).(*Ctx)
	return c
}

// FilterHook is the chain of servlet filters in front of the
// dispatcher. th is the request's logical thread (*java.Thread).
type FilterHook func(th any, request *ServletRequest, response *ServletResponse, next func(request, response any))

// App is the converted application's web layer.
type App struct {
	cfg    Config
	routes []*Route
	direct map[string][]*Route
	advice []*Advice
	proxy  *proxy
	// foreign are the media types of the converters this pack does not
	// model, and foreignNames their classes.
	converters   []MessageConverter
	foreign      []MessageConverter
	foreignNames []string
	sessions     *sessions
	// conditionHeaders are the header names the mappings' headers
	// conditions read.
	conditionHeaders map[string]bool
	// boot4 selects what Boot 4 (Spring Framework 7, Tomcat 11) does
	// differently from Boot 3.
	boot4 bool
}

// New checks the configuration and returns an App without routes.
func New(cfg *Config) (*App, error) {
	a := &App{cfg: *cfg, direct: map[string][]*Route{}, conditionHeaders: map[string]bool{}, sessions: &sessions{byID: map[string]*Session{}}}
	if a.cfg.JSON == nil {
		return nil, fmt.Errorf("web: Config.JSON is required")
	}
	if a.cfg.Boot == "" {
		a.cfg.Boot = "3.5"
	}
	switch {
	case strings.HasPrefix(a.cfg.Boot, "3."):
	case strings.HasPrefix(a.cfg.Boot, "4."):
		a.boot4 = true
	default:
		return nil, fmt.Errorf("web: not implemented: Spring Boot %s (fixtures are recorded for Boot 3.5, 4.0, 4.1 and 4.2)", a.cfg.Boot)
	}
	UseBoot(a.cfg.Boot)
	e := &a.cfg.Error
	if e.Path == "" {
		*e = DefaultErrorProperties()
	}
	if a.cfg.Locale == "" {
		a.cfg.Locale = "en-US"
	}
	if a.cfg.MaxRequestHeaderSize == 0 {
		a.cfg.MaxRequestHeaderSize = defaultMaxRequestHeaderSize
	}
	if a.cfg.Now == nil {
		a.cfg.Now = time.Now
	}
	if a.cfg.ErrorLocation == nil {
		a.cfg.ErrorLocation = time.UTC
	}
	if a.cfg.Java == nil {
		a.cfg.Java = &Java{}
	}
	a.advice = append(a.advice, cfg.Advice...)
	if cfg.ProblemDetails {
		a.advice = append(a.advice, problemDetailsAdvice())
	}
	sort.SliceStable(a.advice, func(i, j int) bool { return a.advice[i].Order < a.advice[j].Order })
	a.converters = cfg.Converters
	a.foreign, a.foreignNames = foreignOf(cfg.Converters)
	if cfg.Classpath != nil && cfg.Upstream == "" {
		if err := CheckStaticResources(cfg.Classpath); err != nil {
			return nil, err
		}
	}
	if cfg.Upstream != "" {
		p, err := newProxy(cfg.Upstream)
		if err != nil {
			return nil, err
		}
		a.proxy = p
	}
	return a, nil
}

// Handle registers a mapping. It panics on a mapping this package
// cannot express, naming it: registration happens at startup. Register
// is the same with the refusal as an error.
func (a *App) Handle(r *Route) {
	if err := a.Register(r); err != nil {
		panic(err)
	}
}

// Register registers a mapping, or refuses it by name: a mapping this
// package cannot express (nothing is registered), or a converted one
// (with a Handler) that produces or consumes XML, which no converter
// here reads or writes. The XML mapping is still registered, without
// its Handler, and returned as the refusal: Spring's choice among
// mappings, its 405, 406 and 415 answers and their Allow and Accept
// headers depend on every mapping, so the one left on Java must take
// part (README.md, "For the generator").
func (a *App) Register(r *Route) error {
	if err := r.compile(); err != nil {
		return err
	}
	var refusal error
	if r.Handler != nil {
		for _, m := range append(append([]mediaExpr{}, r.consumes...), r.produces...) {
			if m.media.Subtype == "xml" || strings.HasSuffix(m.media.Subtype, "+xml") {
				refusal = fmt.Errorf("web: not implemented: XML (%s %s): no XML message converter is implemented", m.media.String(), r.Method)
				r.Handler = nil
				break
			}
		}
	}
	a.routes = append(a.routes, r)
	for _, h := range r.headers {
		a.conditionHeaders[h.name] = true
	}
	for _, p := range r.patterns {
		if lit, ok := p.literal(); ok {
			a.direct[lit] = append(a.direct[lit], r)
		}
	}
	return refusal
}

func (a *App) javaException(class, message string) any {
	if a.cfg.Java.New != nil {
		if ex := a.cfg.Java.New(class, message); ex != nil {
			return ex
		}
	}
	return newJava(class, message)
}

// MessageOf is Throwable.getMessage() of a thrown value as the
// application's Spring line words it; NullString for a null message.
func (a *App) MessageOf(ex any) string {
	if _, message, _, ok := a.describe(ex); ok {
		return message
	}
	return NullString
}

// describe returns the class, message and cause of a thrown value.
func (a *App) describe(v any) (class, message string, cause any, ok bool) {
	switch x := v.(type) {
	case *ErrorResponseException:
		return x.JavaClass(), x.message(a.boot4), x.GetCause(), true
	case Exception:
		return x.JavaClass(), x.GetMessage(), x.GetCause(), true
	}
	if a.cfg.Java.Throwable != nil {
		return a.cfg.Java.Throwable(v)
	}
	return "", "", nil, false
}

// Ctx is one request being handled.
type Ctx struct {
	// ErrorHTML resolves a witnessed error view on the error dispatch.
	// Boot still negotiates the response and generates the JSON branch.
	ErrorHTML func(status int) (body, language string, handled bool)
	app       *App
	Request   *http.Request
	// Thread is the request's logical thread.
	Thread any

	q *request
	// foreignWhy says why a converted operation is not answered here: an
	// unmodelled message converter may be selected (converters.go).
	foreignWhy string
	// entityBody is set while a ResponseEntity or a ProblemDetail is written.
	entityBody bool
	route      *Route
	vars       map[string]string
	pattern    string

	paramNames []string
	params     map[string][]string
	formRead   bool
	body       []byte
	bodyRead   bool

	// uri is the request URI as sent (context path included); q.rawPath
	// is the path inside the application.
	uri       string
	req       *ServletRequest
	res       *ServletResponse
	exception any
	// badParam is Tomcat 11's exception for a parameter that does not
	// decode, raised when a handler reads the parameters.
	badParam any
	// resolving is set once exception resolution has begun.
	resolving bool
	// out is the response the filter chain passed on, when it is a
	// wrapper: what Spring does through the response (sendError,
	// setStatus, addHeader, setContentType) goes through it, as a
	// servlet's would.
	out any
	// in is the request the filter chain passed on, when it is a
	// wrapper: the controller is handed it, and Request is derived from
	// what it answers (README.md, "The filter hook"). orig is the
	// container's own request, which the base servlet request reports.
	in   any
	orig *http.Request
	// lk is what Spring's handler mapping chose, looked up again after
	// the filters when a wrapper changed what the mapping reads.
	lk *lookup
	// refused is set when the request was answered by a refusal of
	// what a filter's wrapper did (wrapped).
	refused bool
}

// Servlet returns the container's request and response objects.
func (c *Ctx) Servlet() (*ServletRequest, *ServletResponse) { return c.req, c.res }

// App returns the application handling the request.
func (c *Ctx) App() *App { return c.app }

// Context returns the request's context.
func (c *Ctx) Context() context.Context { return c.Request.Context() }

// Route returns the mapping selected for the request, or nil.
func (c *Ctx) Route() *Route { return c.route }

// Header returns the response headers.
func (c *Ctx) Header() http.Header { return c.res.header }

// SendError is HttpServletResponse.sendError: Boot's error response
// with the status and, when configured to show it, the message.
func (c *Ctx) SendError(status int, message string) {
	if message == "" {
		message = NullString
	}
	if out, ok := c.out.(interface {
		SendError(sc int32, message string)
	}); ok {
		out.SendError(int32(status), message)
		return
	}
	c.res.SendError(int32(status), message)
}

func splitTarget(target string) (path, query string) {
	if i := strings.IndexByte(target, '?'); i >= 0 {
		return target[:i], target[i+1:]
	}
	return target, ""
}

// parseQuery decodes a query string or form body as Tomcat does: a
// pair that does not decode is dropped.
func parseQuery(raw string, add func(name, value string)) (badName, badValue string, bad bool) {
	for raw != "" {
		var pair string
		pair, raw, _ = strings.Cut(raw, "&")
		if pair == "" {
			continue
		}
		k, v, hasValue := strings.Cut(pair, "=")
		name, err1 := url.QueryUnescape(k)
		value, err2 := url.QueryUnescape(v)
		if k == "" && hasValue {
			// Tomcat's Parameters: a pair with a value and no name fails the
			// parse (FailReason.NO_NAME); Tomcat 10 drops it, Tomcat 11 raises
			// an InvalidParameterException when a parameter is read.
			err1 = errNoName
		}
		if err1 != nil || err2 != nil {
			if !bad {
				badName, badValue, bad = k, v, true
			}
			continue
		}
		add(name, value)
	}
	return badName, badValue, bad
}

var errNoName = fmt.Errorf("a parameter with no name")

func (c *Ctx) addParam(name, value string) {
	if _, ok := c.params[name]; !ok {
		c.paramNames = append(c.paramNames, name)
	}
	c.params[name] = append(c.params[name], value)
}

// loadForm adds the parameters of a form body, as getParameter does.
func (c *Ctx) loadForm() {
	if c.formRead {
		return
	}
	c.formRead = true
	r := c.Request
	if r.Method != http.MethodPost || c.q.contentType == nil || !c.q.contentType.EqualsTypeAndSubtype(MediaForm) {
		return
	}
	body := c.readBody()
	if len(body) > maxFormPostSize {
		// Tomcat's maxPostSize (server.tomcat.max-http-form-post-size,
		// 2MB, refused when changed). Tomcat 10 parses none of the body
		// and logs a warning, so the parameters are those of the query;
		// Tomcat 11 answers 413 when a parameter is read.
		if c.app.boot4 {
			c.badParam = c.app.javaException(postTooLarge, "The request body is larger than the maximum form post size ("+strconv.Itoa(maxFormPostSize)+" bytes)")
		}
		return
	}
	_, _, _ = parseQuery(string(body), c.addParam)
}

// maxFormPostSize is Tomcat's default maxPostSize.
const maxFormPostSize = 2 * 1024 * 1024

// postTooLarge names, as this pack's stand-in, what Tomcat 11 raises for a
// form body past the limit when a parameter is read: the recordings
// show its 413 and not the class that carries it.
const postTooLarge = "org.apache.tomcat.util.http.PostTooLargeException"

func (c *Ctx) readBody() []byte {
	if !c.bodyRead {
		c.bodyRead = true
		if c.Request.Body != nil {
			c.body, _ = io.ReadAll(c.Request.Body)
		}
	}
	return c.body
}

// param is a request parameter as the dispatcher reads it: through the
// wrapper a filter passed on, which may answer differently (refused).
func (c *Ctx) param(name string) ([]string, bool) {
	v, ok := c.containerParam(name)
	c.checkParameter(name, v, ok)
	return v, ok
}

// containerParam is a request parameter as the container's own request
// answers it. It never asks a wrapper: the wrapper may delegate to the
// container's request (getParameter of ServletRequest), and the dispatcher's
// read through the wrapper is the one checkParameter compares with this.
func (c *Ctx) containerParam(name string) ([]string, bool) {
	if c.badParam != nil && c.route != nil {
		// Read by a handler's argument: the container's exception.
		panic(c.badParam)
	}
	c.loadForm()
	if c.badParam != nil && c.route != nil {
		panic(c.badParam)
	}
	v, ok := c.params[name]
	return v, ok
}

// rejectedByTomcat reports a request target Tomcat answers itself with
// 400 before Spring sees it: an encoded slash, backslash or NUL, a
// fragment, or an escape that is malformed or not UTF-8, in the path.
func rejectedByTomcat(path string) bool {
	lower := strings.ToLower(path)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(path, "\\") ||
		strings.Contains(lower, "%00") || strings.Contains(path, "#") {
		return true
	}
	// A malformed escape, or one that does not decode to UTF-8.
	decoded, ok := percentDecode(path)
	return !ok || !utf8.ValidString(decoded)
}

// invalidTarget reports a request target Tomcat refuses with 400 before
// Spring sees it: a character that may not appear in one (HttpParser's
// IS_NOT_REQUEST_TARGET: controls, space, non-ASCII bytes, and
// " < > \\ ^ ` { | } [ ]), in the path or the query; found by the generated
// requests. Brackets are allowed in an absolute-form target's host, which
// this does not look at.
func invalidTarget(target string) bool {
	if !strings.HasPrefix(target, "/") {
		return false
	}
	for i := 0; i < len(target); i++ {
		switch c := target[i]; {
		case c <= ' ', c >= 0x7f:
			return true
		case strings.IndexByte("\"<>\\^`{|}[]", c) >= 0:
			return true
		}
	}
	return false
}

// isMultipart is Spring's StandardServletMultipartResolver.isMultipart:
// a content type that starts with multipart/.
func isMultipart(r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	return len(ct) >= len("multipart/") && strings.EqualFold(ct[:len("multipart/")], "multipart/")
}

// headSize is the size of the request head Tomcat measures against its
// limit: the bytes that arrived when the server was given web.Listen,
// else what is rebuilt from what Go parsed.
func (a *App) headSize(r *http.Request, raw *rawHead) int {
	if raw != nil {
		return len(raw.raw)
	}
	return requestHeadSize(r)
}

// requestHeadSize is the size Tomcat measures against its header limit:
// the request line, every header line and the blank line that ends the
// head, as the client sent them. Go's server has parsed the head by the
// time a handler runs, so this is rebuilt from what it kept (a header
// line is "Name: value" with CRLF; names keep their length when Go
// canonicalises them; whitespace around a value, which Go trims, is not
// counted; Transfer-Encoding and Trailer, which Go moves out of the
// header map, are put back).
func requestHeadSize(r *http.Request) int {
	n := len(r.Method) + 1 + len(r.RequestURI) + 1 + len(r.Proto) + 2
	if r.Host != "" {
		n += len("Host: ") + len(r.Host) + 2
	}
	for k, vs := range r.Header {
		for _, v := range vs {
			n += len(k) + 2 + len(v) + 2
		}
	}
	if len(r.TransferEncoding) > 0 {
		n += len("Transfer-Encoding: ") + len(strings.Join(r.TransferEncoding, ", ")) + 2
	}
	if len(r.Trailer) > 0 {
		keys := make([]string, 0, len(r.Trailer))
		for k := range r.Trailer {
			keys = append(keys, k)
		}
		n += len("Trailer: ") + len(strings.Join(keys, ", ")) + 2
	}
	return n + 2
}

// NotConvertedHeader marks the 501 this package answers when the
// mapping Spring would choose is not converted and no upstream is
// configured; its value is the handler method.
const NotConvertedHeader = "X-Jago-Not-Converted"

// ServedByHeader is the response header a converted Go handler sets to
// its method key before it runs, when the application was started with
// Config.HandlerHeader (the generated binary's
// jago.served-by-header=true). The oracle records it. A response proxied
// from Java does not have it, so a recording shows which requests the Go
// handler served. A suite that replays with it on names it in
// ignoreResponseHeaders.
const ServedByHeader = "X-Jago-Handler"

// ServedBy is what generated handlers call before they run.
func (c *Ctx) ServedBy(method string) {
	if c.app.cfg.HandlerHeader {
		c.res.header.Set(ServedByHeader, method)
	}
}

// tomcatErrorPage is the page Tomcat's error report valve writes, as
// Boot configures it (no report, no server information).
func tomcatErrorPage(status int) string {
	title := fmt.Sprintf("HTTP Status %d \u2013 %s", status, http.StatusText(status))
	return `<!doctype html><html lang="en"><head><title>` + title + `</title><style type="text/css">` +
		`body {font-family:Tahoma,Arial,sans-serif;} h1, h2, h3, b {color:white;background-color:#525D76;} ` +
		`h1 {font-size:22px;} h2 {font-size:16px;} h3 {font-size:14px;} p {font-size:12px;} a {color:black;} ` +
		`.line {height:1px;background-color:#525D76;border:none;}</style></head><body><h1>` + title + `</h1></body></html>`
}

// readConditions reads what the request conditions of a mapping look at
// from the request: its content type, whether it has a body, what it
// accepts.
func readConditions(q *request, r *http.Request) {
	q.contentType, q.badContent, q.badAccept = nil, false, false
	if ct := r.Header.Get("Content-Type"); ct != "" {
		if m, err := ParseMediaType(ct); err == nil {
			q.contentType = &m
		} else {
			q.badContent = true
		}
	}
	q.hasBody = r.Header.Get("Transfer-Encoding") != "" || r.ContentLength > 0 || len(r.TransferEncoding) > 0
	q.accept = []MediaType{MediaAll}
	if values := r.Header.Values("Accept"); len(values) > 0 {
		types, err := ParseMediaTypes(strings.Join(values, ", "))
		switch {
		case err != nil || len(types) > 50:
			q.badAccept = true
		case len(types) > 0:
			sortBySpecificity(types)
			q.accept = types
		}
	}
}

// ServeHTTP answers a request, or proxies it to the Java service.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The head of the request as it arrived, when the server was given
	// web.Listen: every request takes its own, in order.
	rc := rawConnOf(r)
	var raw *rawHead
	var rawErr error
	if rc != nil {
		raw, rawErr = rc.next(r)
	}
	path, query := splitTarget(r.RequestURI)
	if r.RequestURI == "" {
		path, query = r.URL.EscapedPath(), r.URL.RawQuery
	}
	c := &Ctx{app: a, Request: r, orig: r, params: map[string][]string{}, uri: path}
	c.res = &ServletResponse{app: a, status: http.StatusOK, header: http.Header{}}
	// The context: Tomcat redirects its bare root, and answers a request
	// outside every context itself.
	ctxp := a.cfg.ContextPath
	outside, bare := false, false
	if ctxp != "" {
		switch {
		case path == ctxp:
			bare = true
		case !strings.HasPrefix(path, ctxp+"/"):
			outside = true
		default:
			path = path[len(ctxp):]
		}
	}
	q := &request{method: r.Method, rawPath: path, header: r.Header, params: c.param}
	c.q = q
	if name, value, bad := parseQuery(query, c.addParam); bad && a.boot4 {
		// Tomcat 10 ignores a parameter it cannot decode; Tomcat 11
		// refuses the request when its parameters are first read.
		c.badParam = a.javaException(invalidParameter, "Character decoding failed. Parameter ["+name+"] with value ["+value+
			"] has been ignored. Note that the name and value quoted here may be corrupted due to the failed decoding. "+
			"Use debug level logging to see the original, non-corrupted values.")
	}
	q.badParam = c.badParam
	readConditions(q, r)

	var lk *lookup
	connect := r.Method == http.MethodConnect
	container := outside || bare || connect || r.Method == http.MethodTrace || rejectedByTomcat(path) || strings.Contains(r.RequestURI, "#") ||
		invalidTarget(r.RequestURI) ||
		a.headSize(r, raw) > a.cfg.MaxRequestHeaderSize
	q.preflight = isPreFlight(r)
	if !container {
		q.path, _ = parsePath(path)
		lk = a.find(q)
	}
	// converted is false only when Spring would choose a mapping that
	// stays on Java; without an upstream, everything else is answered
	// here. A multipart request to a converted mapping goes to the
	// upstream too (Spring parses its parts into parameters before the
	// handler, and this pack does not); without one, dispatch refuses it
	// after the filters have run.
	c.lk = lk
	multipart := isMultipart(r)
	converted := lk == nil || lk.match == nil || lk.match.route.Handler != nil
	if converted && lk != nil && lk.match != nil && len(a.foreign) > 0 {
		if why := a.foreignConverter(q, lk.match.route); why != "" {
			converted = false
			c.foreignWhy = why
		}
	}
	if a.proxy != nil && (!converted || !(lk != nil && lk.match != nil && lk.match.route.Handler != nil && !multipart)) {
		switch {
		case rc == nil:
			refuse(w, "the server was not given the listener web.Listen(l) returns, which keeps the request as it arrived")
		case rawErr != nil:
			refuse(w, rawErr.Error())
		default:
			a.proxy.serve(w, r, rc, raw)
		}
		return
	}
	if a.cfg.Java.NewThread != nil {
		c.Thread = a.cfg.Java.NewThread(r.Context())
	}
	c.req = &ServletRequest{c: c, uri: c.uri, path: servletPath(path), query: query, hasQuery: strings.Contains(r.RequestURI, "?"),
		attributes: map[string]any{}, dispatch: DispatchRequest}
	c.req.secure = r.TLS != nil || (a.cfg.ForwardHeaders && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
	c.res.base = c.req.GetScheme() + "://" + r.Host
	c.res.req = c.req
	if ck, ok := c.cookie(a.sessionName()); ok {
		c.req.requested = ck
		c.req.session = a.sessionAccess(ck)
	}

	if slots, ok := c.Thread.(threadSlots); ok {
		slots.Set(requestKey{}, c)
	}
	switch {
	case invalidTarget(r.RequestURI):
		// Tomcat refuses a target that has a character no target may have
		// before it looks at the method, the context or the path.
		c.res.status = http.StatusBadRequest
		c.res.header.Set("Content-Type", "text/html;charset=utf-8")
		c.res.header.Set("Content-Language", "en")
		c.res.body = []byte(tomcatErrorPage(http.StatusBadRequest))
	case bare:
		// Tomcat redirects the context root to its directory form.
		location := ctxp + "/"
		if c.req.hasQuery {
			location += "?" + query
		}
		c.res.SendRedirect(location)
		c.res.flushed = true // CoyoteAdapter commits it before the length is known
	case outside:
		// No context serves the path: Tomcat's own 404.
		c.res.status = http.StatusNotFound
		c.res.header.Set("Content-Type", "text/html;charset=utf-8")
		c.res.header.Set("Content-Language", "en")
		c.res.body = []byte(tomcatErrorPage(http.StatusNotFound))
	case connect:
		// Tomcat does not implement CONNECT: its own 501 page.
		c.res.status = http.StatusNotImplemented
		c.res.header.Set("Content-Type", "text/html;charset=utf-8")
		c.res.header.Set("Content-Language", "en")
		c.res.body = []byte(tomcatErrorPage(http.StatusNotImplemented))
	case r.Method == http.MethodTrace:
		// Tomcat refuses TRACE itself, before any filter runs; the error
		// dispatch follows as for any sendError.
		c.res.header.Set("Allow", "HEAD, DELETE, POST, GET, OPTIONS, PUT")
		c.res.SendError(http.StatusMethodNotAllowed, "TRACE method is not allowed")
	case container:
		// Tomcat refuses the request target itself, with its own page.
		c.res.status = http.StatusBadRequest
		c.res.header.Set("Content-Type", "text/html;charset=utf-8")
		c.res.header.Set("Content-Language", "en")
		c.res.body = []byte(tomcatErrorPage(http.StatusBadRequest))
	case !converted:
		// The mapping Spring would choose stays on Java and there is no
		// Java service to hand the request to.
		c.res.status = http.StatusNotImplemented
		c.res.header.Set(NotConvertedHeader, lk.match.route.Method)
		c.res.header.Set("Content-Type", "text/plain;charset=UTF-8")
		if c.foreignWhy != "" {
			c.res.body = []byte("jago: " + lk.match.route.Method + " is converted, but " + c.foreignWhy + " and no upstream is configured")
			break
		}
		c.res.body = []byte("jago: " + lk.match.route.Method + " is not converted and no upstream is configured")
	default:
		thrown := a.filtered(c, func() {
			if !c.refused {
				a.dispatch(c, c.lk)
			}
		})
		if thrown != nil && !c.res.committed {
			c.exception = thrown
			status := http.StatusInternalServerError
			switch class, _, _, _ := a.describe(thrown); class {
			case invalidParameter:
				// The exception carries its own status.
				status = http.StatusBadRequest
			case postTooLarge:
				status = http.StatusRequestEntityTooLarge
			}
			c.res.SendError(int32(status), NullString)
		}
	}
	if c.res.error {
		// The error dispatch: through the filters again, to Boot's
		// error controller.
		attrs := c.req.attributes
		attrs[ErrorStatusCodeAttribute] = int32(c.res.status)
		attrs[ErrorRequestURIAttribute] = c.uri
		attrs[ErrorMessageAttribute] = c.res.message
		if c.exception != nil {
			attrs[ErrorExceptionAttribute] = c.exception
		}
		c.req.dispatch = DispatchError
		c.req.uri, c.req.path = ctxp+a.cfg.Error.Path, a.cfg.Error.Path
		c.req.query, c.req.hasQuery = "", false
		c.res.error, c.res.committed, c.res.body = false, false, nil
		c.out = nil
		if again := a.filtered(c, func() { a.renderError(c) }); again != nil || c.res.error {
			// A second failure in the error dispatch leaves the bare status.
			c.res.body = nil
			c.res.header.Del("Content-Type")
		}
	}
	c.flush(w)
}

// filtered runs rest behind the filter hook and returns a Java
// throwable that escaped the filters.
func (a *App) filtered(c *Ctx, rest func()) (thrown any) {
	defer func() {
		if r := recover(); r != nil {
			if w, ok := r.(wrapperRefusal); ok {
				c.refuseWrapped(w.what)
				return
			}
			if f, ok := r.(foreignRefusal); ok {
				c.refuseForeign(f.why)
				return
			}
			if p, ok := r.(packRefusal); ok {
				c.refusePack(p.what)
				return
			}
			if _, _, _, ok := a.describe(r); !ok {
				panic(r)
			}
			thrown = r
		}
	}()
	if a.cfg.Filter == nil {
		rest()
		return nil
	}
	a.cfg.Filter(c.Thread, c.req, c.res, func(request, response any) {
		c.out = nil
		if response != nil && response != any(c.res) {
			c.out = response
		}
		c.in = nil
		c.Request = c.orig
		if request != nil && request != any(c.req) {
			c.in = request
			c.wrapped(request)
		}
		rest()
	})
	return nil
}

func (c *Ctx) flush(w http.ResponseWriter) {
	h := w.Header()
	for k, v := range c.res.header {
		h[k] = v
	}
	if _, ok := h["Content-Type"]; !ok {
		// The servlet container sends none; neither may Go's server guess one.
		h["Content-Type"] = nil
	}
	body := c.res.body
	if !statusAllowsBody(c.res.status) {
		body = nil
	}
	// How Tomcat delimits the body (README, "Response framing"): a body
	// the Jackson converter wrote was flushed before its length was known,
	// so the response was committed without a Content-Length (chunked on
	// HTTP/1.1, and none at all for HEAD); any other body is complete
	// when the handler returns and has its Content-Length.
	chunked := c.res.flushed && statusAllowsBody(c.res.status)
	if c.res.flushed && c.orig.Method == http.MethodHead {
		body = nil
	} else if c.res.explicitLength && body != nil && c.orig.Method != http.MethodHead {
		// A converter that knows the length (String, byte[]) sets it, and
		// it holds past the response buffer.
		h.Set("Content-Length", fmt.Sprint(len(body)))
	} else if c.orig.Method == http.MethodHead {
		// A HEAD answer with no body written carries no length at all.
		if len(body) > 0 || c.res.explicitLength {
			h.Set("Content-Length", fmt.Sprint(len(body)))
		}
		body = nil
	} else if !chunked && body != nil && len(body) <= tomcatOutputBuffer {
		h.Set("Content-Length", fmt.Sprint(len(body)))
	} else if body != nil {
		chunked = true
	}
	w.WriteHeader(c.res.status)
	if chunked {
		// Commit before the body, as Tomcat did: Go then sends it chunked.
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	_, _ = w.Write(body)
	if c.res.aborted {
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		panic(http.ErrAbortHandler)
	}
}

// dispatch is the DispatcherServlet's service of a request this App answers.
func (a *App) dispatch(c *Ctx, lk *lookup) {
	a.doDispatch(c, lk)
	if c.q.method == http.MethodOptions && !c.res.committed && c.res.body == nil && c.res.header.Get("Allow") == "" {
		// HttpServlet.doOptions answers what Spring left unanswered: a
		// response that is still open gets the servlet's Allow header
		// (FrameworkServlet adds PATCH). HttpServlet.TomcatHack reads
		// allowTrace only from a RequestFacade. On a wrapped request
		// the lookup falls back to true. The connector still rejects TRACE.
		trace := ""
		if c.in != nil {
			trace = ", TRACE"
		}
		allow := "GET, HEAD, POST, PUT, DELETE, OPTIONS" + trace + ", PATCH"
		if a.boot42() {
			allow = "GET, HEAD, PATCH, POST, PUT, DELETE, OPTIONS" + trace
		}
		c.res.header.Set("Allow", allow)
	}
}

// doDispatch is DispatcherServlet.doDispatch.
func (a *App) doDispatch(c *Ctx, lk *lookup) {
	defer func() {
		if r := recover(); r != nil {
			if _, _, _, ok := a.describe(r); !ok {
				panic(r)
			}
			a.resolve(c, r)
		}
	}()
	q := c.q
	if lk.paramFailure != nil {
		// Evaluating a params condition read a parameter that does not decode.
		panic(lk.paramFailure)
	}
	switch {
	case lk.ambiguous != nil:
		panic(a.javaException("java.lang.IllegalStateException",
			"Ambiguous handler methods mapped for '"+q.rawPath+"': {"+lk.ambiguous[0].Method+", "+lk.ambiguous[1].Method+"}"))
	case lk.match != nil:
		c.route = lk.match.route
		c.vars = lk.match.vars
		c.pattern = lk.match.pattern.text
		if isMultipart(c.Request) && c.route.Handler != nil {
			// DispatcherServlet.checkMultipart: the parts become request
			// parameters before the handler is chosen. Not implemented.
			c.res.status = http.StatusNotImplemented
			c.res.header.Set(NotConvertedHeader, c.route.Method)
			c.res.header.Set("Content-Type", "text/plain;charset=UTF-8")
			c.res.body = []byte("jago: " + c.route.Method + " is converted, but a multipart request is not implemented and no upstream is configured")
			return
		}
		if c.route.Cors != nil || q.preflight {
			if q.preflight && c.route.Cors == nil && a.boot4 {
				// Spring 7 leaves a preflight request for a mapping
				// without CORS configuration to the servlet's OPTIONS.
				return
			}
			// The CORS interceptor runs before the handler; a preflight
			// request is answered by it alone.
			if !c.processCors(c.route.Cors) || q.preflight {
				return
			}
		}
		c.route.Handler(c)
	case lk.options:
		if q.preflight {
			// Spring's own OPTIONS handler has no CORS configuration:
			// Spring 6 rejects the preflight request, Spring 7 leaves it
			// to the servlet's OPTIONS.
			if !a.boot4 {
				c.processCors(nil)
			}
			return
		}
		query := a.boot4 && a.bootMinor() >= 2
		c.res.header.Set("Allow", strings.Join(allowHeader(lk.allowed, query), ","))
		c.res.header.Set("Accept-Patch", joinMedia(lk.patch))
		if query {
			c.res.header.Set("Accept-Query", joinMedia(lk.query))
		}
	case lk.allowed != nil || (lk.pathMatch && lk.consumed == nil && lk.producible == nil && lk.params == nil && q.method == http.MethodOptions):
		panic(newMethodNotSupported(q.method, lk.allowed))
	case lk.consumed != nil:
		ct := c.Request.Header.Get("Content-Type")
		if q.badContent {
			_, err := ParseMediaType(ct)
			panic(newMediaTypeNotSupported(err.Error(), true, lk.consumed, q.method))
		}
		panic(newMediaTypeNotSupported(ct, false, lk.consumed, q.method))
	case lk.producible != nil:
		panic(newNotAcceptable(lk.producible, ""))
	case lk.params != nil:
		panic(newUnsatisfiedParams(lk.params, c.paramsDesc()))
	case q.rawPath == a.cfg.Error.Path:
		// The error page requested directly: no error to describe.
		c.res.status = http.StatusInternalServerError
		a.renderError(c)
	default:
		// No handler: the static resource handler answers, and finds
		// nothing. It takes part in CORS without a configuration.
		if a.boot4 {
			// Spring 7's resource handler takes no part in CORS.
			if q.preflight {
				return
			}
		} else if !c.processCors(nil) {
			return
		}
		panic(newNoResource(q.method, resourcePath(q.rawPath), q.rawPath, a.boot4))
	}
}

// resourcePath is the path the resource handler looks up, as
// PathPattern.extractPathWithinPattern gives it for "/**": without
// leading and trailing slashes, and with runs of slashes collapsed.
func resourcePath(rawPath string) string {
	path := strings.Trim(rawPath, "/")
	for strings.Contains(path, "//") {
		path = strings.ReplaceAll(path, "//", "/")
	}
	return path
}

func (c *Ctx) paramsDesc() string {
	c.loadForm()
	var parts []string
	for _, n := range c.paramNames {
		parts = append(parts, n+"={"+strings.Join(c.params[n], ", ")+"}")
	}
	return strings.Join(parts, ", ")
}

// ---- exception resolution

func (a *App) applies(adv *Advice, ctl *Controller) bool {
	if len(adv.BasePackages) == 0 && len(adv.AssignableTypes) == 0 && len(adv.Annotations) == 0 {
		return true
	}
	if ctl == nil {
		return false
	}
	pkg := ""
	if i := strings.LastIndexByte(ctl.Class, '.'); i >= 0 {
		pkg = ctl.Class[:i]
	}
	for _, p := range adv.BasePackages {
		p = strings.TrimSuffix(p, ".")
		if pkg == p || strings.HasPrefix(pkg, p+".") {
			return true
		}
	}
	for _, t := range adv.AssignableTypes {
		if t == ctl.Class {
			return true
		}
		for _, s := range ctl.Assignable {
			if s == t {
				return true
			}
		}
	}
	for _, t := range adv.Annotations {
		for _, s := range ctl.Annotations {
			if s == t {
				return true
			}
		}
	}
	return false
}

// chain is the exception and its causes, outermost first.
func (a *App) chain(ex any) []any {
	var out []any
	for e := ex; e != nil && len(out) < 50; {
		out = append(out, e)
		_, _, cause, ok := a.describe(e)
		if !ok || cause == nil || cause == e {
			break
		}
		e = cause
	}
	return out
}

func findIn(handlers []*ExceptionHandler, chain []any) (*ExceptionHandler, any) {
	for _, e := range chain {
		for _, h := range handlers {
			if h.Matches(e) {
				return h, e
			}
		}
	}
	return nil, nil
}

// resolve is the HandlerExceptionResolver chain Spring Boot configures:
// @ExceptionHandler methods, then @ResponseStatus and
// ResponseStatusException, then Spring's own exceptions; what none
// resolves becomes a 500 through Boot's error handling.
func (a *App) resolve(c *Ctx, ex any) {
	c.exception = ex
	c.resolving = true
	chain := a.chain(ex)
	var ctl *Controller
	if c.route != nil {
		ctl = c.route.Controller
	}
	var handler *ExceptionHandler
	var matched any
	if ctl != nil {
		handler, matched = findIn(ctl.Handlers, chain)
	}
	if handler == nil {
		for _, adv := range a.advice {
			if !a.applies(adv, ctl) {
				continue
			}
			if handler, matched = findIn(adv.Handlers, chain); handler != nil {
				break
			}
		}
	}
	if handler != nil && a.invoke(c, handler, &Raised{Exception: ex, Matched: matched}) {
		return
	}
	// ResponseStatusExceptionResolver.
	if rse, ok := ex.(*ResponseStatusException); ok {
		c.addHeaders(rse.Headers)
		reason := ""
		if rse.Reason != NullString {
			reason = rse.Reason
		}
		c.SendError(rse.Status, reason)
		return
	}
	if a.cfg.ResponseStatus != nil {
		for _, e := range chain {
			if status, reason, ok := a.cfg.ResponseStatus(e); ok {
				c.SendError(status, reason)
				return
			}
		}
	}
	// DefaultHandlerExceptionResolver.
	if er, ok := ex.(ErrorResponse); ok {
		c.addHeaders(er.ResponseHeaders())
		message := ""
		if se, plain := ex.(interface{ isPlain() bool }); !plain || !se.isPlain() {
			if d, has := er.Detail(); has {
				message = d
			}
		}
		c.SendError(er.StatusCode(), message)
		return
	}
	// No resolver took it: the exception leaves the servlet, through
	// the filters (which may handle it, as Spring Security's
	// ExceptionTranslationFilter does) to the container, which answers
	// 500 through the error dispatch.
	panic(ex)
}

func (e *springError) isPlain() bool { return e.plain }

func (c *Ctx) addHeaders(h *HttpHeaders) {
	h.Each(func(name string, values []string) {
		for _, v := range values {
			c.res.header.Add(name, v)
		}
	})
}

// invoke runs an exception handler. A Java throwable it raises is
// dropped, as Spring does, and resolution continues with the original.
func (a *App) invoke(c *Ctx, h *ExceptionHandler, x *Raised) (ok bool) {
	saved := *c.res
	c.res.body = nil
	c.res.status = http.StatusOK
	c.res.handled = false
	c.res.header = saved.header.Clone()
	c.res.header.Del("Content-Type")
	defer func() {
		if r := recover(); r != nil {
			if _, _, _, java := a.describe(r); !java {
				panic(r)
			}
			*c.res = saved
			ok = false
		}
	}()
	h.Handle(c, x)
	return true
}

// problemDetailsAdvice is the ProblemDetailsExceptionHandler Boot
// registers under spring.mvc.problemdetails.enabled: a
// ResponseEntityExceptionHandler, at order 0.
func problemDetailsAdvice() *Advice {
	return &Advice{
		Class: "org.springframework.boot.autoconfigure.web.servlet.ProblemDetailsExceptionHandler",
		Order: 0,
		Handlers: []*ExceptionHandler{{
			Matches: func(ex any) bool {
				_, ok := ex.(ErrorResponse)
				return ok
			},
			Handle: func(c *Ctx, x *Raised) {
				er := x.Matched.(ErrorResponse)
				c.addHeaders(er.ResponseHeaders())
				c.res.status = er.StatusCode()
				c.writeProblem(problem(er))
			},
		}},
	}
}

// bootMinor is the minor version of the Boot line ("4.2.0" is 2).
func (a *App) bootMinor() int {
	parts := strings.Split(a.cfg.Boot, ".")
	if len(parts) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(parts[1])
	return n
}

// relativeRedirects reports whether sendRedirect leaves its location as
// given: server.tomcat.use-relative-redirects, which Boot 4.2 no longer
// turns off by default.
func (a *App) relativeRedirects() bool {
	if a.cfg.RelativeRedirects != nil {
		return *a.cfg.RelativeRedirects
	}
	return a.boot4 && a.bootMinor() >= 2
}

// sessionConfig reads server.servlet.session.*; what it does not
// implement is refused by name.
func sessionConfig(cfg *Config, get func(string) (string, bool), boot string) error {
	const p = "server.servlet.session."
	s := &cfg.Session
	boolean := func(key string) (*bool, error) {
		v, ok := get(key)
		if !ok {
			return nil, nil
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true":
			t := true
			return &t, nil
		case "false":
			f := false
			return &f, nil
		}
		return nil, fmt.Errorf("web: %s=%s is not a boolean", key, v)
	}
	var err error
	if v, ok := get(p + "timeout"); ok {
		d, err := parseDuration(v, time.Second)
		if err != nil {
			return fmt.Errorf("web: %stimeout: %v", p, err)
		}
		if d <= 0 {
			return fmt.Errorf("web: not implemented: %stimeout=%s: a session that never expires or expires at once is not implemented", p, v)
		}
		s.Timeout = d
	}
	if v, ok := get(p + "cookie.name"); ok {
		s.Cookie.Name = strings.TrimSpace(v)
	}
	if v, ok := get(p + "cookie.domain"); ok {
		s.Cookie.Domain = strings.TrimSpace(v)
	}
	if v, ok := get(p + "cookie.path"); ok {
		s.Cookie.Path = strings.TrimSpace(v)
	}
	if s.Cookie.Secure, err = boolean(p + "cookie.secure"); err != nil {
		return err
	}
	if s.Cookie.HTTPOnly, err = boolean(p + "cookie.http-only"); err != nil {
		return err
	}
	if s.Cookie.Partitioned, err = boolean(p + "cookie.partitioned"); err != nil && !strings.HasPrefix(boot, "4.0") {
		// Boot 4.0's Tomcat writes no Partitioned: the property is harmless
		// there, and not read.
		return err
	}
	if v, ok := get(p + "cookie.max-age"); ok {
		d, err := parseDuration(v, time.Second)
		if err != nil {
			return fmt.Errorf("web: %scookie.max-age: %v", p, err)
		}
		if d <= 0 {
			return fmt.Errorf("web: not implemented: %scookie.max-age=%s: a cookie that expires at once is not implemented", p, v)
		}
		s.Cookie.MaxAge = &d
	}
	return nil
}

// spring71 is what Boot 4.1 and 4.2 share: a JSON body the handler returned is
// complete before it is sent, and an entity's headers are set before its body
// is written.
func (a *App) spring71() bool { return a.boot4 && a.bootMinor() >= 1 }

// boot42 is what only Boot 4.2 has: an unset ProblemDetail instance left out of
// the body, a wildcard Content-Type no longer an error, a form read into a Map,
// "+0x10" read as 16.
func (a *App) boot42() bool { return a.boot4 && a.bootMinor() >= 2 }
