// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/internal/fixture"
)

// seen is what the stand-in Java service received.
type seen struct {
	method, target, host, body string
	header                     http.Header
}

// TestProxy: with an upstream configured, a request whose mapping is
// converted is answered here, and every other request reaches the Java
// service as the client sent it: method, request target (path and
// query, byte for byte), headers and body.
func TestProxy(t *testing.T) {
	var got []seen
	java := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, seen{r.Method, r.RequestURI, r.Host, string(body), r.Header.Clone()})
		w.Header().Set("X-From", "java")
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		w.WriteHeader(http.StatusTeapot)
		fmt.Fprint(w, "java:"+r.Method+" "+r.RequestURI)
	}))
	defer java.Close()

	mapper, err := json.NewMapper(json.BootDefaults(jsontest.JDK()))
	if err != nil {
		t.Fatal(err)
	}
	filtered := 0
	app, err := web.New(&web.Config{
		Boot: "3.5", JSON: mapper, Upstream: java.URL,
		Filter: func(_ any, _ *web.ServletRequest, _ *web.ServletResponse, next func(request, response any)) {
			filtered++
			next(nil, nil)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// One converted operation and one left on Java, on the same path.
	app.Handle(&web.Route{Method: "String Api.get()", Methods: []string{"GET"}, Paths: []string{"/api/things/{id}"},
		Handler: func(c *web.Ctx) { c.Text("go") }})
	app.Handle(&web.Route{Method: "String Api.put()", Methods: []string{"PUT"}, Paths: []string{"/api/things/{id}"}})
	server := httptest.NewServer(app)
	defer server.Close()
	addr := strings.TrimPrefix(server.URL, "http://")

	send := func(method, target, body string, headers ...[2]string) *fixture.Response {
		t.Helper()
		req := &fixture.Request{ID: target, Method: method, Path: target, Headers: headers, Body: []byte(body), HasBody: body != ""}
		resp, err := fixture.Send(addr, req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Converted: answered here, through the filter hook.
	if resp := send("GET", "/api/things/1", ""); resp.Status != 200 || string(resp.Body) != "go" {
		t.Errorf("the converted operation answered %d %q", resp.Status, resp.Body)
	}
	if len(got) != 0 || filtered != 1 {
		t.Fatalf("a converted operation reached Java %d times and the filters %d times", len(got), filtered)
	}

	cases := []struct {
		method, target, body string
		headers              [][2]string
	}{
		// The mapping Spring would choose is not converted.
		{"PUT", "/api/things/1?a=1&b=%20x&a=2", `{"name":"x"}`, [][2]string{{"Content-Type", "application/json"}, {"X-Custom", "v1"}, {"X-Custom", "v2"}, {"Authorization", "Basic dTpw"}}},
		// No mapping here at all: the Java service's to answer.
		{"GET", "/other/path;m=1/a%2Fb?q=%zz&plain", "", [][2]string{{"Accept", "text/html"}, {"Cookie", "JSESSIONID=ABC"}}},
		// A method the path does not have here.
		{"DELETE", "/api/things/1", "", nil},
		{"POST", "/api/things", "a=1&b=2", [][2]string{{"Content-Type", "application/x-www-form-urlencoded"}, {"X-Forwarded-For", "203.0.113.9"}}},
	}
	for i, c := range cases {
		resp := send(c.method, c.target, c.body, c.headers...)
		if len(got) != i+1 {
			t.Fatalf("%s %s did not reach the Java service", c.method, c.target)
		}
		g := got[i]
		if g.method != c.method || g.target != c.target || g.body != c.body {
			t.Errorf("Java received %s %s %q, the client sent %s %s %q", g.method, g.target, g.body, c.method, c.target, c.body)
		}
		if g.host != fixture.Host {
			t.Errorf("%s: Java saw Host %q, the client sent %q", c.target, g.host, fixture.Host)
		}
		want := map[string][]string{}
		for _, h := range c.headers {
			want[http.CanonicalHeaderKey(h[0])] = append(want[http.CanonicalHeaderKey(h[0])], h[1])
		}
		for name, values := range want {
			if name == "X-Forwarded-For" {
				// The proxy appends its own hop.
				if have := strings.Join(g.header[name], ", "); !strings.HasPrefix(have, values[0]) {
					t.Errorf("%s: %s is %q, want it to start with %q", c.target, name, have, values[0])
				}
				continue
			}
			if strings.Join(g.header[name], "|") != strings.Join(values, "|") {
				t.Errorf("%s: Java received %s %q, the client sent %q", c.target, name, g.header[name], values)
			}
		}
		// And the answer comes back whole.
		if resp.Status != http.StatusTeapot || string(resp.Body) != "java:"+c.method+" "+c.target ||
			resp.Headers["X-From"][0] != "java" || len(resp.Headers["Set-Cookie"]) != 2 {
			t.Errorf("%s %s: the client received %d %q %v", c.method, c.target, resp.Status, resp.Body, resp.Headers)
		}
	}
	if filtered != 1 {
		t.Errorf("the filters ran for %d requests; proxied requests are the Java service's to filter", filtered)
	}
}
