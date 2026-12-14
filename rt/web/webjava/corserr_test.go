// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package webjava_test

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/internal/fixture"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// corsErrorFilter is recorder.rv.CorsErrorFilters' filter: it denies
// /rv/corserr/filter/** with sendError(code) before any mapping is looked
// at, as HTTP Basic's entry point does.
type corsErrorFilter struct{}

func (corsErrorFilter) DoFilter(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	uri := req.GetRequestURI()
	if strings.HasPrefix(uri, "/rv/corserr/filter/") {
		code := 0
		for _, c := range uri[strings.LastIndexByte(uri, '/')+1:] {
			code = code*10 + int(c-'0')
		}
		res.SetHeader("WWW-Authenticate", "Basic realm=\"recorder\"")
		res.SendError(int32(code), java.NullString)
		return
	}
	chain.DoFilter(th, req, res)
}

// TestCorsErrorDispatch: a preflight request denied with sendError (by a
// filter, by a handler; for a mapping with and without CORS configuration;
// 401, 403, 404, 500) meets Spring MVC again on the error dispatch, whose
// handler (the error controller) has no CORS configuration. Spring
// Framework 6 rejects the request there (403, "Invalid CORS request"),
// Framework 7 lets it through to the error page. Every exchange recorded
// from real Spring on both lines is replayed.
func TestCorsErrorDispatch(t *testing.T) {
	wrapIncludeMessage = ""
	defer func() { wrapIncludeMessage = "always" }()
	maxAge := int64(1800) // @CrossOrigin's default
	open := &web.Cors{AllowedOrigins: []string{"https://app.example"}, MaxAge: &maxAge}
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run("boot-"+line, func(t *testing.T) {
			app := wrapApp(t, line, webjava.Registered{Filter: corsErrorFilter{},
				Registration: &webjava.Registration{Order: 1, URLPatterns: []string{"/rv/corserr/filter/*"}}})
			code := &web.Param{Name: "code", Type: "int", Descriptor: "int", Required: true}
			send := func(c *web.Ctx) {
				webjava.Response(c).SendError(web.PathVariable(c, code, web.Int).(int32), java.NullString)
			}
			unreachable := func(c *web.Ctx) { c.Text("unreachable") }
			route := func(name, path string, cors *web.Cors, h func(*web.Ctx)) {
				app.Handle(&web.Route{Method: "recorder.rv.CorsErrorFilters." + name, Methods: []string{"GET"}, Paths: []string{path}, Cors: cors, Handler: h})
			}
			route("Plain.send", "/rv/corserr/plain/{code}", nil, send)
			route("Plain.filtered", "/rv/corserr/filter/plain/{code}", nil, unreachable)
			route("Open.send", "/rv/corserr/open/{code}", open, send)
			route("Open.filtered", "/rv/corserr/filter/open/{code}", open, unreachable)
			server := httptest.NewServer(app)
			defer server.Close()
			f, err := fixture.Load(filepath.Join("..", "testdata", "fixtures", "boot-"+line, "corserr", "corserr.json"))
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
				if diffs := compareExchange(e, got); len(diffs) > 0 {
					failed++
					if failed < 12 {
						t.Errorf("%s: %s %s %v\n  %s", e.Request.ID, e.Request.Method, e.Request.Path, e.Request.Headers, strings.Join(diffs, "\n  "))
					}
				}
			}
			t.Logf("boot-%s: %d exchanges, %d differ", line, len(f.Exchange), failed)
		})
	}
}

// TestPreflightCommit holds the servlet fallback to r3.txt:207 in the
// round-three Spring recordings. The basic chain also lets OPTIONS reach
// MVC with the default header writers and no CORS configuration.
func TestPreflightCommit(t *testing.T) {
	for _, tc := range []struct {
		boot, security, framework, allow string
		status                           int
	}{
		{"3.5", "6.5.11", "6.2.19", "", 403},
		{"4.0", "7.0.2", "7.0.3", "GET, HEAD, POST, PUT, DELETE, OPTIONS, TRACE, PATCH", 200},
		{"4.1", "7.1.2", "7.0.10", "GET, HEAD, POST, PUT, DELETE, OPTIONS, TRACE, PATCH", 200},
		{"4.2", "7.2.0", "7.1.0", "GET, HEAD, PATCH, POST, PUT, DELETE, OPTIONS, TRACE", 200},
	} {
		t.Run(tc.boot, func(t *testing.T) {
			if err := security.UseVersion(tc.security); err != nil {
				t.Fatal(err)
			}
			if err := security.UseFrameworkVersion(tc.framework); err != nil {
				t.Fatal(err)
			}
			u := users()
			cfg, err := security.NewConfiguration(&security.ConfigurationArgs{UserDetailsService: u, UserDetailsPasswordService: u})
			if err != nil {
				t.Fatal(err)
			}
			chains := configurations["basic"](&world{config: cfg, users: u})
			spring, err := sectest.ReadChains(filepath.Join("..", "..", "security", "testdata", "fixtures", "boot-"+tc.boot, "basic.chains.txt"))
			if err != nil {
				t.Fatal(err)
			}
			proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: chains, SpringChains: spring})
			if err != nil {
				t.Fatal(err)
			}
			app := wrapApp(t, tc.boot, webjava.Registered{Filter: proxy})
			app.Handle(&web.Route{Method: "recorder.R3Api.who", Paths: []string{"/**"}, Handler: func(*web.Ctx) {
				t.Fatal("preflight reached the controller")
			}})
			req := httptest.NewRequest("OPTIONS", "/z/other", nil)
			req.Header.Set("Origin", "http://evil.test")
			req.Header.Set("Access-Control-Request-Method", "GET")
			res := httptest.NewRecorder()
			app.ServeHTTP(res, req)
			body := ""
			if tc.status == 403 {
				body = "Invalid CORS request"
			}
			if res.Code != tc.status || res.Body.String() != body {
				t.Errorf("got %d %q, want %d %q", res.Code, res.Body, tc.status, body)
			}
			for name, want := range map[string]string{
				"Allow": tc.allow, "Cache-Control": "no-cache, no-store, max-age=0, must-revalidate",
				"Expires": "0", "Pragma": "no-cache", "X-Content-Type-Options": "nosniff",
				"X-Frame-Options": "DENY", "X-XSS-Protection": "0",
			} {
				if got := res.Header().Get(name); got != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
		})
	}
}
