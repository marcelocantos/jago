// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// The replay on the shipping container: the same chains as TestReplay
// (buildChains), installed as a generated service installs them, in
// rt/web's filter hook through webjava.HookRegistered with the security
// filter's registration, in front of the recorder's controllers as
// rt/web routes. rt/web's own sessions, sendError, error dispatch, error
// body, cookies and content negotiation answer, not sectest.Container's.
//
// webConfigurations are the configurations replayed here: those whose
// controller is the reviewer's application (adv.AdvApi, ported below)
// or the recorder's Api endpoints their requests reach. README.md says
// which configurations stay on the test container and why (adv-headers,
// for one: rt/web refuses server.forward-headers-strategy=native).

// webController is the application behind a configuration's chains.
type webController func(app *web.App, jdk *json.JDK)

var webConfigurations = map[string]webController{
	"adv-basic":        advRoutes,
	"adv-chains":       advRoutes,
	"adv-context":      advRoutes,
	"adv-cors":         advRoutes,
	"adv-csrf-cookie":  advRoutes,
	"adv-csrf-session": advRoutes,
	"adv-logout":       advRoutes,
	"adv-rules":        advRoutes,
	"adv-sessions":     advRoutes,
}

// webWaiting are differences the shipping container still has, each
// named by what rt/web's owner is fixing (round 2, section 3); a
// difference in status, or one no predicate names, fails the test.
var webWaiting = []struct {
	name  string
	match func(line bootLine, header string, spring, got []string) bool
}{
	{"rt/web: Boot 4's error-body timestamp is an instant, not an offset date-time", func(line bootLine, header string, spring, got []string) bool {
		return header == "body" && line.major == "4" && strings.Contains(strings.Join(spring, ""), "<instant>")
	}},
	{"rt/web: Spring Framework 7.1 (Boot 4.2) leaves a redirect's Location relative", func(line bootLine, header string, spring, got []string) bool {
		return header == "Location" && line.boot == "4.2" && len(spring) == 1 && len(got) == 1 && strings.HasPrefix(spring[0], "/") && strings.HasSuffix(got[0], spring[0])
	}},
	{"rt/web: the session cookie's Path under an application context path", func(line bootLine, header string, spring, got []string) bool {
		if header != "Set-Cookie" || len(spring) != len(got) {
			return false
		}
		for i := range spring {
			if spring[i] != got[i] && strings.Replace(got[i], "Path=/;", "", 1) == strings.Replace(spring[i], "Path=/"+strings.Split(strings.SplitN(spring[i], "Path=/", 2)[1], ";")[0]+";", "", 1) {
				continue
			}
			if spring[i] != got[i] {
				return false
			}
		}
		return true
	}},
}

// webWaitingExchanges are whole exchanges the shipping container still
// answers differently, named like webWaiting's; each predicate holds
// the difference to its exact shape, so that nothing else passes
// under its name.
var webWaitingExchanges = []struct {
	name  string
	match func(line bootLine, request *sectest.Request, spring, got *sectest.Response) bool
}{
	// The chain denies the request with sendError (here 401 from HTTP
	// Basic's entry point); on the error dispatch Spring MVC's handler
	// mapping sees a preflight request with no CORS configuration, and
	// Spring Framework 6 rejects it there: 403, "Invalid CORS request",
	// the Vary headers, with the chain's WWW-Authenticate still on the
	// response. Framework 7 lets such a request through to the error
	// page. rt/web handles a preflight request on the request dispatch
	// only. Both answers deny.
	{"rt/web: on Spring Framework 6, Spring MVC rejects on the error dispatch a CORS preflight request the chain denied", func(line bootLine, request *sectest.Request, spring, got *sectest.Response) bool {
		headers := map[string]bool{}
		for _, h := range request.Headers {
			headers[h[0]] = true
		}
		return line.major == "3" && request.Method == "OPTIONS" && headers["Origin"] && headers["Access-Control-Request-Method"] &&
			spring.Status == 403 && string(spring.Body) == "Invalid CORS request" && len(spring.Headers["Www-Authenticate"]) == 1 &&
			got.Status == 401 && reflect.DeepEqual(got.Headers["Www-Authenticate"], spring.Headers["Www-Authenticate"])
	}},
}

// TestReplayOnWeb replays each webConfigurations entry on every line it
// was recorded on, through rt/web.
func TestReplayOnWeb(t *testing.T) {
	names := sortedKeys(webConfigurations)
	only := os.Getenv("JAGO_SECURITY_CONFIG")
	waiting := map[string]int{}
	for _, line := range bootLines {
		total := 0
		for _, name := range names {
			if only != "" && only != name {
				continue
			}
			fixture := filepath.Join("testdata", "fixtures", "boot-"+line.boot, name+".json")
			if _, err := os.Stat(fixture); err != nil {
				continue
			}
			t.Run(line.boot+"/"+name, func(t *testing.T) {
				n, w := replayOnWeb(t, line, name)
				total += n
				for k, v := range w {
					waiting[line.boot+": "+k] += v
				}
			})
		}
		t.Logf("boot-%s: %d exchanges compared on rt/web", line.boot, total)
	}
	keys := sortedKeys(waiting)
	for _, k := range keys {
		t.Logf("waiting on rt/web, %s: %d exchanges", k, waiting[k])
	}
}

func replayOnWeb(t *testing.T, line bootLine, name string) (compared int, waiting map[string]int) {
	t.Helper()
	f, err := sectest.Load(filepath.Join("testdata", "fixtures", "boot-"+line.boot, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	list, err := sectest.ReadList(filepath.Join("testdata", "requests", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	requests := list.For(line.major)
	if len(requests) != len(f.Exchange) {
		t.Fatalf("the request list has %d requests and the fixture %d exchanges", len(requests), len(f.Exchange))
	}
	container, _, err := buildChains(name, line, nil)
	if want := corsRefused[name]; want != "" {
		// Refused by name (S32), and so not replayed.
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected the refusal %q, got %v", want, err)
		}
		t.Logf("refused as expected: %v", err)
		return 0, nil
	}
	if err != nil {
		t.Fatal(err)
	}
	c := configurations[name]
	props := map[string]string{}
	if !c.noMessage {
		props["server.error.include-message"] = "always"
		props["spring.web.error.include-message"] = "always"
	}
	if c.contextPath != "" {
		props["server.servlet.context-path"] = c.contextPath
	}
	if c.sameSite != "" {
		props["server.servlet.session.cookie.same-site"] = strings.ToLower(c.sameSite)
	}
	if c.forwardHeaders {
		props["server.forward-headers-strategy"] = "native"
	}
	cfg, err := web.ConfigFromProperties(line.boot, func(k string) (string, bool) { v, ok := props[k]; return v, ok })
	if err != nil {
		t.Skipf("rt/web refuses the configuration's properties %v: %v (it stays on the test container)", props, err)
	}
	jdk := jsontest.JDK()
	if cfg.JSON, err = json.NewMapper(json.BootDefaults(jdk)); err != nil {
		t.Fatal(err)
	}
	hook, err := webjava.HookRegistered(webjava.Registered{
		Filter:       container.Filter,
		Registration: webjava.RegistrationOf(container.Registration, "/*"),
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Filter, cfg.Java, cfg.Locale = hook, webjava.Java(), "en-AU"
	app, err := web.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	webConfigurations[name](app, jdk)
	server := httptest.NewServer(app)
	defer server.Close()
	got, err := sectest.Run(server.Listener.Addr().String(), requests)
	if err != nil {
		t.Fatal(err)
	}
	return compareOnWeb(t, line, requests, f.Exchange, got)
}

// compareOnWeb compares what rt/web answered with what Spring answered:
// status, every header but the framing ones, and the body. A difference
// a webWaiting predicate names is counted under that name; any other
// fails the test.
func compareOnWeb(t *testing.T, line bootLine, requests []sectest.Request, spring, got []sectest.Exchange) (compared int, waiting map[string]int) {
	t.Helper()
	waiting = map[string]int{}
	f := struct{ Exchange []sectest.Exchange }{spring}
	failures := 0
	for i, want := range f.Exchange {
		if containerPage(want.Response.Body) {
			// Tomcat refused the request before any filter: the web
			// pack's own residue; it must not be served.
			if got[i].Response.Status < 400 {
				t.Errorf("%s: Tomcat refused this (%d); rt/web served it (%d)", describeRequest(&requests[i]), want.Response.Status, got[i].Response.Status)
			}
			continue
		}
		compared++
		whole := ""
		for _, w := range webWaitingExchanges {
			if w.match(line, &requests[i], &want.Response, &got[i].Response) {
				whole = w.name
				break
			}
		}
		if whole != "" {
			waiting[whole]++
			continue
		}
		var diffs []string
		var named []string
		if got[i].Response.Status != want.Response.Status {
			diffs = append(diffs, fmt.Sprintf("status: spring %d, go %d", want.Response.Status, got[i].Response.Status))
		}
		wh, gh := comparableHeaders(want.Response.Headers), comparableHeaders(got[i].Response.Headers)
		keys := map[string]bool{}
		for k := range wh {
			keys[k] = true
		}
		for k := range gh {
			keys[k] = true
		}
		check := func(header string, spring, goes []string) {
			if reflect.DeepEqual(spring, goes) {
				return
			}
			for _, w := range webWaiting {
				if w.match(line, header, spring, goes) {
					named = append(named, w.name)
					return
				}
			}
			diffs = append(diffs, fmt.Sprintf("%s: spring %q, go %q", header, spring, goes))
		}
		for _, k := range sortedKeys(keys) {
			check(k, wh[k], gh[k])
		}
		if !bytes.Equal(got[i].Response.Body, want.Response.Body) {
			check("body", []string{string(want.Response.Body)}, []string{string(got[i].Response.Body)})
		}
		if len(diffs) > 0 {
			failures++
			if failures <= limit {
				t.Errorf("%s\n  %s", describeRequest(&requests[i]), strings.Join(diffs, "\n  "))
			}
		} else {
			for _, n := range uniq(named) {
				waiting[n]++
			}
		}
	}
	if failures > limit {
		t.Errorf("%d more differences", failures-limit)
	}
	return compared, waiting
}

func uniq(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

func webThread(c *web.Ctx) *java.Thread { return c.Thread.(*java.Thread) }

// advDescribe is AdvApi.describe.
func advDescribe(a security.Authentication) string {
	if a == nil {
		return "auth=none"
	}
	var names []string
	for it := a.GetAuthorities().Iterator(); it.HasNext(); {
		names = append(names, it.Next().(security.GrantedAuthority).GetAuthority())
	}
	sort.Strings(names)
	return "name=" + a.GetName() + " type=" + simpleName(a) + " authenticated=" + java.BooleanToString(a.IsAuthenticated()) +
		" principal=" + simpleName(a.GetPrincipal()) + " authorities=[" + strings.Join(names, ", ") + "]"
}

var advController = &web.Controller{Class: "adv.AdvApi", Assignable: []string{"adv.AdvApi", "java.lang.Object"}}

// csrfBody is the csrf endpoint both applications have: the token as a
// LinkedHashMap.
func csrfBody(c *web.Ctx, jdk *json.JDK) {
	token := webjava.Request(c).GetAttribute("org.springframework.security.web.csrf.CsrfToken").(security.CsrfToken)
	out := jdk.NewMap("java.util.LinkedHashMap")
	jdk.Put(out, "headerName", token.GetHeaderName())
	jdk.Put(out, "parameterName", token.GetParameterName())
	jdk.Put(out, "token", token.GetToken())
	c.Body(json.ObjectType, out)
}

// advRoutes is adv.AdvApi (testdata/recorder/src/adv) as rt/web routes,
// but for its method-security endpoint (adv-method stays on the test
// container).
func advRoutes(app *web.App, jdk *json.JDK) {
	route := func(sig string, paths, methods []string, handler func(c *web.Ctx)) {
		app.Handle(&web.Route{Method: sig, Controller: advController, Methods: methods, Paths: paths, Handler: handler})
	}
	get := []string{"GET"}
	route("public java.util.Map adv.AdvApi.csrf(org.springframework.security.web.csrf.CsrfToken)", []string{"/csrf", "/{p}/csrf"}, get,
		func(c *web.Ctx) { csrfBody(c, jdk) })
	route("public java.lang.String adv.AdvApi.makeSession(org.springframework.web.context.request.ServletWebRequest)", []string{"/mk", "/{p}/mk"}, get,
		func(c *web.Ctx) {
			webjava.Request(c).GetSession(true)
			c.Text("session " + advDescribe(security.GetContext(webThread(c)).GetAuthentication()))
		})
	route("public org.springframework.http.ResponseEntity adv.AdvApi.cached()", []string{"/hdr/cached"}, get,
		func(c *web.Ctx) {
			c.Entity(web.EntityStatus(200).CacheControl("max-age=60").Header("X-Frame-Options", "CUSTOM").Body("cached"), nil)
		})
	route("public org.springframework.http.ResponseEntity adv.AdvApi.notMod()", []string{"/hdr/notmod"}, get,
		func(c *web.Ctx) { c.Entity(web.EntityStatus(304).Build(), nil) })
	route("public java.lang.String adv.AdvApi.catchAll(org.springframework.web.context.request.ServletWebRequest)", []string{"/**"}, nil,
		func(c *web.Ctx) {
			r := webjava.Request(c)
			c.Text(r.GetMethod() + " " + r.GetRequestURI() + " " + advDescribe(security.GetContext(webThread(c)).GetAuthentication()))
		})
}

var apiController = &web.Controller{Class: "recorder.Api", Assignable: []string{"recorder.Api", "java.lang.Object"}}

// reviewLoginRoutes are the recorder Api endpoints the review-login
// requests reach: who and csrf.
func reviewLoginRoutes(app *web.App, jdk *json.JDK) {
	app.Handle(&web.Route{Method: "public java.lang.String recorder.Api.who(org.springframework.web.context.request.ServletWebRequest)",
		Controller: apiController, Paths: []string{"/a/**"}, Handler: func(c *web.Ctx) {
			r := webjava.Request(c)
			c.Text(r.GetMethod() + " " + r.GetRequestURI() + " " + describe(security.GetContext(webThread(c)).GetAuthentication()))
		}})
	app.Handle(&web.Route{Method: "public java.util.Map recorder.Api.csrf(org.springframework.security.web.csrf.CsrfToken)",
		Controller: apiController, Methods: []string{"GET"}, Paths: []string{"/csrf", "/{p}/csrf"}, Handler: func(c *web.Ctx) { csrfBody(c, jdk) }})
}
