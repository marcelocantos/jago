// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package webjava_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	jsonrecorder "github.com/marcelocantos/jago/rt/json/jsontest/recorder"
	"github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/internal/fixture"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// A servlet filter that wraps both the request and the response, on the
// request dispatch and on the error dispatch (recorder.rv.WrapFilter in
// the recorder; this is its Go counterpart, written against rt/security's
// servlet interfaces as a translated one would be). The recordings, on
// each Boot line, are what real Spring and Tomcat did with it.

type wrappedRequest struct {
	security.HttpServletRequest
	error bool
}

func (r wrappedRequest) GetHeader(name string) string {
	v := r.HttpServletRequest.GetHeader(name)
	if strings.EqualFold(name, "X-Wrap") && v != java.NullString {
		return "wrapped(" + v + ")"
	}
	return v
}

func (r wrappedRequest) GetMethod() string {
	method := r.HttpServletRequest.GetMethod()
	if override := r.HttpServletRequest.GetHeader("X-Method-Override"); method == "POST" && override != java.NullString {
		return override
	}
	return method
}

func (r wrappedRequest) GetAttribute(name string) any {
	if name == "wrapped.attr" {
		return "yes"
	}
	v := r.HttpServletRequest.GetAttribute(name)
	if s, ok := v.(string); ok && r.error && name == web.ErrorMessageAttribute {
		return "wrapped:" + s
	}
	return v
}

type wrappedResponse struct{ security.HttpServletResponse }

func (r wrappedResponse) SetHeader(name, value string) {
	if strings.EqualFold(name, "X-Out") {
		value += "|w"
	}
	r.HttpServletResponse.SetHeader(name, value)
}

func (r wrappedResponse) AddHeader(name, value string) {
	if strings.EqualFold(name, "X-Out") {
		value += "|w"
	}
	r.HttpServletResponse.AddHeader(name, value)
}

func (r wrappedResponse) SetStatus(sc int32) {
	r.HttpServletResponse.SetStatus(sc)
	r.HttpServletResponse.SetHeader("X-Wrap-Status", strconv.Itoa(int(sc)))
}

func (r wrappedResponse) SendError(sc int32, message string) {
	if sc == 404 {
		sc = 410
	}
	r.HttpServletResponse.SendError(sc, message)
}

// wrapIncludeMessage is the include-message property wrapApp sets: the wrap
// profile records the message, the dispatch profile does not.
var wrapIncludeMessage = "always"

type wrapFilter struct{}

func (wrapFilter) DoFilter(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	isError := req.GetDispatcherType() == web.DispatchError
	if isError {
		// What the container's own request says on the error dispatch.
		res.SetHeader("X-Err-Method", req.GetMethod())
		res.SetHeader("X-Err-Dispatch", req.GetDispatcherType())
		res.SetHeader("X-Err-Uri", req.GetRequestURI())
		orig := "null"
		if v, ok := req.GetAttribute(web.ErrorRequestURIAttribute).(string); ok {
			orig = v
		}
		res.SetHeader("X-Err-Orig-Uri", orig)
	}
	chain.DoFilter(th, wrappedRequest{req, isError}, wrappedResponse{res})
}

// wrapApp is the recorder's WrapController registered as rt/web routes,
// behind the filter, for one recorded Boot line.
func wrapApp(t *testing.T, line string, filters ...webjava.Registered) *web.App {
	t.Helper()
	jdk := jsontest.JDK()
	dir := filepath.Join("..", "testdata", "fixtures", "boot-"+line, "wrap")
	dump, err := witness.Load(filepath.Join(dir, "witness-json.json"))
	if err != nil {
		t.Fatal(err)
	}
	built, err := witness.Build(dump, jdk, jsonrecorder.Accessors())
	if err != nil {
		t.Fatal(err)
	}
	mapper, err := json.NewMapper(built.Config)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := web.ConfigFromProperties(line, func(key string) (string, bool) {
		if wrapIncludeMessage != "" && (key == "server.error.include-message" || key == "spring.web.error.include-message") {
			return wrapIncludeMessage, true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.JSON, cfg.Java = mapper, webjava.Java()
	if len(filters) == 0 {
		// recorder.rv.WrapFilter: order 1, "/*", REQUEST and ERROR selected.
		filters = []webjava.Registered{{Filter: wrapFilter{}, Registration: &webjava.Registration{
			Order: 1, DispatcherTypes: []string{"REQUEST", "ERROR"}, URLPatterns: []string{"/*"}}}}
	}
	cfg.Filter, err = webjava.HookRegistered(filters...)
	if err != nil {
		t.Fatal(err)
	}
	app, err := web.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	route := func(method string, path string, h func(c *web.Ctx)) {
		app.Handle(&web.Route{Method: "recorder.rv.WrapController." + path, Methods: []string{method}, Paths: []string{"/rv/wrap/" + path}, Handler: h})
	}
	route("GET", "echo", func(c *web.Ctx) {
		req, res := webjava.Request(c), webjava.Response(c)
		res.SetHeader("X-Out", "set")
		bound := web.RequestHeader(c, &web.Param{Name: "X-Wrap", Type: "java.lang.String", Descriptor: "java.lang.String"}, web.String)
		attr := "null"
		if v, ok := req.GetAttribute("wrapped.attr").(string); ok {
			attr = v
		}
		bs := "null"
		if s, ok := bound.(string); ok && s != java.NullString {
			bs = s
		}
		hv := req.GetHeader("X-Wrap")
		if hv == java.NullString {
			hv = "null"
		}
		_, isReq := req.(wrappedRequest)
		_, isRes := res.(wrappedResponse)
		kind := "request=Other response=Other"
		if isReq && isRes {
			kind = "request=Request response=LifecycleHttpServletResponse"
		}
		c.Text(fmt.Sprintf("%s header=%s bound=%s attr=%s method=%s", kind, hv, bs, attr, req.GetMethod()))
	})
	route("GET", "param", func(c *web.Ctx) {
		// The argument is bound by the dispatcher (through the wrapper a
		// filter passed on); getParameter is the controller's own read.
		bound := web.RequestParam(c, &web.Param{Name: "x", Type: "java.lang.String", Descriptor: "java.lang.String"}, web.String)
		req := webjava.Request(c)
		got := req.GetParameter("x")
		// The other reads through a delegating wrapper: none re-enters the
		// dispatcher's read through the wrapper.
		_ = req.GetHeader("X-Wrap")
		_ = req.GetMethod()
		_ = req.GetRequestURI()
		_ = req.GetQueryString()
		_ = req.GetAttribute("no.such")
		_ = req.GetSession(false)
		c.Text(fmt.Sprintf("bound=%v got=%s", bound, got))
	})
	route("GET", "entity", func(c *web.Ctx) {
		c.Entity(web.EntityStatus(200).Header("X-Out", "entity").Body("e"), nil)
	})
	route("GET", "created", func(c *web.Ctx) { c.Entity(web.EntityStatus(201).Body("c"), nil) })
	route("POST", "m", func(c *web.Ctx) { c.Text("post") })
	route("PUT", "m", func(c *web.Ctx) { c.Text("put") })
	route("GET", "missing", func(c *web.Ctx) { panic(web.NewResponseStatusException(404, "wrap-missing", nil)) })
	route("GET", "teapot", func(c *web.Ctx) { panic(web.NewResponseStatusException(418, "wrap-teapot", nil)) })
	route("POST", "post-fail", func(c *web.Ctx) { panic(web.NewResponseStatusException(409, "wrap-post-fail", nil)) })
	return app
}

var (
	wrapClock   = regexp.MustCompile(`"timestamp":"[^"]*"`)
	wrapCreated = regexp.MustCompile(`<div id='created'>[^<]*</div>`)
)

// compareExchange compares a replayed exchange with the recorded one:
// the status, every header (the transfer headers and the connection's
// excepted; Allow is a set Spring builds from a hash set), the body
// without the clock.
func compareExchange(want *fixture.Exchange, got *fixture.Response) []string {
	var diffs []string
	if got.Status != want.Response.Status {
		diffs = append(diffs, fmt.Sprintf("status: want %d, got %d", want.Response.Status, got.Status))
	}
	names := map[string]bool{}
	for k := range want.Response.Headers {
		names[k] = true
	}
	for k := range got.Headers {
		names[k] = true
	}
	var keys []string
	for k := range names {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k == "Content-Length" || k == "Transfer-Encoding" || k == "Date" {
			continue
		}
		w, g := strings.Join(want.Response.Headers[k], "|"), strings.Join(got.Headers[k], "|")
		if k == "Allow" {
			w, g = sortedTokens(w), sortedTokens(g)
		}
		if w != g {
			diffs = append(diffs, fmt.Sprintf("header %s: want %q, got %q", k, w, g))
		}
	}
	if f := want.Response.Framing; f != "" && (got.Framing != f || f == "length" && got.ContentLength != want.Response.ContentLength) {
		diffs = append(diffs, fmt.Sprintf("framing: want %s %d, got %s %d", f, want.Response.ContentLength, got.Framing, got.ContentLength))
	}
	mask := func(b []byte) string {
		// The clock goes; the form of the timestamp (Jackson 2's +00:00,
		// Jackson 3's Z) stays.
		s := wrapClock.ReplaceAllStringFunc(string(b), func(m string) string {
			if strings.HasSuffix(m, `Z"`) {
				return `"timestamp":"<t Z>"`
			}
			return `"timestamp":"<t +00:00>"`
		})
		return wrapCreated.ReplaceAllString(s, "<created>")
	}
	if w, g := mask(want.Response.Body), mask(got.Body); w != g {
		diffs = append(diffs, fmt.Sprintf("body: want %q, got %q", w, g))
	}
	return diffs
}

func sortedTokens(s string) string {
	parts := strings.Split(strings.ReplaceAll(s, " ", ""), ",")
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

// TestFilterWrappers: a filter hands the next one wrappers of the
// request and the response. The controller is handed them, what
// binding and mapping read comes through the request wrapper, what
// Spring does to the response (setStatus, addHeader, sendError) goes
// through the response wrapper, and the same holds on the error
// dispatch, whose getMethod is the request's on Tomcat 10.1 and GET on
// Tomcat 11. Every exchange recorded from real Spring and Tomcat, on
// each Boot line, is replayed.
func TestFilterWrappers(t *testing.T) {
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run("boot-"+line, func(t *testing.T) {
			app := wrapApp(t, line)
			server := httptest.NewServer(app)
			defer server.Close()
			f, err := fixture.Load(filepath.Join("..", "testdata", "fixtures", "boot-"+line, "wrap", "wrap.json"))
			if err != nil {
				t.Fatal(err)
			}
			if len(f.Exchange) == 0 {
				t.Fatal("no exchanges recorded")
			}
			failed := 0
			for i := range f.Exchange {
				e := &f.Exchange[i]
				got, err := fixture.Send(strings.TrimPrefix(server.URL, "http://"), &e.Request)
				if err != nil {
					t.Fatal(err)
				}
				// The class names of the servlet objects are Java's own; that the
				// controller was handed the wrappers is the "request=Request" text.
				if diffs := compareExchange(e, got); len(diffs) > 0 {
					failed++
					t.Errorf("%s: %s %s %v\n  %s", e.Request.ID, e.Request.Method, e.Request.Path, e.Request.Headers, strings.Join(diffs, "\n  "))
				}
			}
			t.Logf("boot-%s: %d exchanges, %d differ", line, len(f.Exchange), failed)
		})
	}
}

// TestFilterRegistration: a registration's order, dispatcher types and
// URL patterns decide which filters run, in which order, for which
// request; a registration that cannot be represented is refused by name.
func TestFilterRegistration(t *testing.T) {
	var log []string
	mark := func(name string) security.Filter {
		return filterFunc(func(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
			log = append(log, name+":"+req.GetDispatcherType())
			chain.DoFilter(th, req, res)
		})
	}
	regs := []webjava.Registered{
		{Filter: mark("late"), Registration: &webjava.Registration{Order: 10}},
		{Filter: mark("error-only"), Registration: &webjava.Registration{Order: -5, DispatcherTypes: []string{"ERROR"}}},
		{Filter: mark("first"), Registration: &webjava.Registration{Order: -100}},
		{Filter: mark("api"), Registration: &webjava.Registration{Order: 0, URLPatterns: []string{"/rv/wrap/*"}}},
		{Filter: mark("ext"), Registration: &webjava.Registration{Order: 1, URLPatterns: []string{"*.nothing"}}},
		{Filter: mark("exact"), Registration: &webjava.Registration{Order: 2, URLPatterns: []string{"/rv/wrap/m"}}},
		{Filter: mark("request-only"), Registration: &webjava.Registration{Order: 3, DispatcherTypes: []string{"REQUEST"}}},
	}
	app := wrapApp(t, "3.5", regs...)
	server := httptest.NewServer(app)
	defer server.Close()
	send := func(method, path string) string {
		log = nil
		if _, err := fixture.Send(strings.TrimPrefix(server.URL, "http://"), &fixture.Request{ID: "t", Method: method, Path: path}); err != nil {
			t.Fatal(err)
		}
		return strings.Join(log, " ")
	}
	// Lower orders run first, equal ones in registration order; "ext"'s
	// extension pattern maps no path here and "error-only" skips the request.
	if got := send("GET", "/rv/wrap/created"); got != "first:REQUEST api:REQUEST request-only:REQUEST late:REQUEST" {
		t.Errorf("a request ran %s", got)
	}
	if got := send("POST", "/rv/wrap/m"); got != "first:REQUEST api:REQUEST exact:REQUEST request-only:REQUEST late:REQUEST" {
		t.Errorf("an exact URL pattern ran %s", got)
	}
	// An error: the error dispatch runs the filters mapped to it. A
	// registration with no dispatcher types runs for REQUEST only (Boot's
	// default), so "first" and "late" do not run again; "error-only" selected
	// ERROR. The path of the error dispatch is /error, which "api"'s pattern
	// does not map.
	if got := send("GET", "/rv/wrap/missing"); got != "first:REQUEST api:REQUEST request-only:REQUEST late:REQUEST error-only:ERROR" {
		t.Errorf("an error ran %s", got)
	}
	// An extension pattern.
	if got := send("GET", "/rv/wrap/x.nothing"); !strings.Contains(got, "ext:REQUEST") {
		t.Errorf("an extension pattern did not map /rv/wrap/x.nothing: %s", got)
	}
	// The error dispatch's path is /error: api's pattern does not map it.
	for _, bad := range []webjava.Registration{
		{URLPatterns: []string{"api/*"}},
		{URLPatterns: []string{"/a*b"}},
		{DispatcherTypes: []string{"SIDEWAYS"}},
	} {
		bad := bad
		if _, err := webjava.HookRegistered(webjava.Registered{Filter: mark("x"), Registration: &bad}); err == nil || !strings.Contains(err.Error(), "not implemented") {
			t.Errorf("registration %+v should be refused by name: %v", bad, err)
		}
	}
}

type filterFunc func(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain)

func (f filterFunc) DoFilter(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	f(th, req, res, chain)
}

// paramFilter hands the next filter a wrapper whose getParameter is the
// wrapped request's (delegating, as rt/security's firewalled request is)
// or, with change set, another answer for "x".
type paramFilter struct{ change bool }

type paramRequest struct {
	security.HttpServletRequest
	change bool
}

func (r paramRequest) GetParameter(name string) string {
	v := r.HttpServletRequest.GetParameter(name)
	if r.change && name == "x" && v != java.NullString {
		return v + "-changed"
	}
	return v
}

func (f paramFilter) DoFilter(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	chain.DoFilter(th, paramRequest{req, f.change}, res)
}

// TestWrapperDelegatesGetParameter: the container's request answers
// getParameter from its own parameters, so a wrapper that delegates to it
// (rt/security's firewall wrapper does) does not re-enter the dispatcher's
// read through the wrapper; a wrapper that changes the answer is still
// refused by name.
func TestWrapperDelegatesGetParameter(t *testing.T) {
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run("boot-"+line, func(t *testing.T) {
			for _, tc := range []struct {
				change bool
				status int
				body   string
			}{
				{false, 200, "bound=1 got=1"},
				{true, 501, "getParameter"},
			} {
				app := wrapApp(t, line, webjava.Registered{Filter: paramFilter{tc.change}, Registration: &webjava.Registration{
					Order: 1, DispatcherTypes: []string{"REQUEST"}, URLPatterns: []string{"/*"}}})
				server := httptest.NewServer(app)
				resp, err := http.Get(server.URL + "/rv/wrap/param?x=1")
				if err != nil {
					t.Fatal(err)
				}
				b, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				server.Close()
				if resp.StatusCode != tc.status || !strings.Contains(string(b), tc.body) {
					t.Errorf("change=%v: got %d %q, want %d containing %q", tc.change, resp.StatusCode, b, tc.status, tc.body)
				}
				if tc.change && resp.Header.Get(web.NotConvertedHeader) == "" {
					t.Errorf("change=%v: not refused by name: %v", tc.change, resp.Header)
				}
			}
		})
	}
}
