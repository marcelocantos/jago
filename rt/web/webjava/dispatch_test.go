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

// The filters of recorder.rv.DispatchFilters in Go, as a translated
// application would have them: each appends its name and the dispatcher
// type it saw to X-Dispatch. The registrations are the recorder's; what a
// registration with no dispatcher types means is Boot's default, which the
// recordings (profile dispatch, every Boot line) show.

type plainFilter struct{ name string }

func (f plainFilter) DoFilter(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	res.AddHeader("X-Dispatch", f.name+"="+req.GetDispatcherType())
	chain.DoFilter(th, req, res)
}

var onceClass = java.NewClass("recorder.rv.DispatchFilters$Once", "Once", java.KindClass)

// onceFilter is recorder.rv.DispatchFilters.Once: a OncePerRequestFilter.
type onceFilter struct {
	security.OncePerRequestFilter
	name       string
	errorAgain bool
}

func newOnce(name string, errorAgain bool) *onceFilter {
	f := &onceFilter{name: name, errorAgain: errorAgain}
	f.SetSelf(f)
	f.Init0()
	// The name the container gives the filter (GenericFilterBean.getFilterName),
	// which the already-filtered attribute is named after.
	f.SetBeanName(name)
	return f
}

func (f *onceFilter) Class_() *java.Class { return onceClass }

func (f *onceFilter) ShouldNotFilterErrorDispatch() bool { return !f.errorAgain }

func (f *onceFilter) DoFilterInternal(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	res.AddHeader("X-Dispatch", f.name+"="+req.GetDispatcherType())
	chain.DoFilter(th, req, res)
}

// lowest is Ordered.LOWEST_PRECEDENCE: Boot registers a Filter bean with
// the order of the bean itself (an @Order on its @Bean method is not
// read), so those run after every registration bean.
const lowest = 2147483647

// dispatchRegistrations are the beans of recorder.rv.DispatchFilters.
func dispatchRegistrations() []webjava.Registered {
	return []webjava.Registered{
		// A Filter bean: registered by Boot, nothing selected.
		{Filter: plainFilter{"plain-bean"}, Registration: &webjava.Registration{Order: lowest}},
		{Filter: plainFilter{"reg-no-types"}, Registration: &webjava.Registration{Order: 32}},
		{Filter: plainFilter{"reg-request-error"}, Registration: &webjava.Registration{Order: 33, DispatcherTypes: []string{"REQUEST", "ERROR"}}},
		{Filter: newOnce("once-bean", false), Registration: &webjava.Registration{Order: lowest}},
		{Filter: newOnce("once-reg", false), Registration: &webjava.Registration{Order: 35}},
		{Filter: newOnce("once-error-again", true), Registration: &webjava.Registration{Order: lowest}},
		// DelegatingFilterProxyRegistrationBean: the target, nothing selected.
		{Filter: plainFilter{"delegating-proxy"}, Registration: &webjava.Registration{Order: 37}},
		{Filter: plainFilter{"reg-patterns"}, Registration: &webjava.Registration{Order: 38,
			DispatcherTypes: []string{"REQUEST", "ERROR"}, URLPatterns: []string{"/rv/dispatch/throw", "/error"}}},
	}
}

// TestFilterDispatch: which filters run on the request dispatch and on the
// error dispatch (by sendError, by an exception, by no mapping, and the
// direct request to /error) for each way a filter is registered, as real
// Spring Boot did on every claimed line.
func TestFilterDispatch(t *testing.T) {
	wrapIncludeMessage = ""
	defer func() { wrapIncludeMessage = "always" }()
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run("boot-"+line, func(t *testing.T) {
			app := wrapApp(t, line, dispatchRegistrations()...)
			app.Handle(&web.Route{Method: "recorder.rv.DispatchFilters$Controller.ok", Methods: []string{"GET"}, Paths: []string{"/rv/dispatch/ok"},
				Handler: func(c *web.Ctx) { c.Text("ok") }})
			app.Handle(&web.Route{Method: "recorder.rv.DispatchFilters$Controller.sendError", Methods: []string{"GET"}, Paths: []string{"/rv/dispatch/send-error"},
				Handler: func(c *web.Ctx) { webjava.Response(c).SendError(418, "edition") }})
			app.Handle(&web.Route{Method: "recorder.rv.DispatchFilters$Controller.boom", Methods: []string{"GET"}, Paths: []string{"/rv/dispatch/throw"},
				Handler: func(c *web.Ctx) { panic(java.NewIllegalStateException("dispatch-boom")) }})
			server := httptest.NewServer(app)
			defer server.Close()
			f, err := fixture.Load(filepath.Join("..", "testdata", "fixtures", "boot-"+line, "dispatch", "dispatch.json"))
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
					t.Errorf("%s: %s %s\n  %s", e.Request.ID, e.Request.Method, e.Request.Path, strings.Join(diffs, "\n  "))
				}
			}
			t.Logf("boot-%s: %d exchanges, %d differ", line, len(f.Exchange), failed)
		})
	}
}
