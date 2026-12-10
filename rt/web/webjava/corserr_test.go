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
