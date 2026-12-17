// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/marcelocantos/jago/rt/config"
)

// The root redirect, from Tomcat 11.0.27 serving the application's own
// RootRestControllerV1 logic (Record.java, section "redirect"): the
// expression the application injects, the configured context path, what
// Tomcat stored, and the redirect it sent. The Go side reads the same
// expression through ResolveSpEL, the only place an expression is
// resolved, then redirects the way the controller does.
func TestRootRedirectMatchesTomcat(t *testing.T) {
	var rec struct {
		Redirect struct {
			Expression  string `json:"expression"`
			Configured  string `json:"configured"`
			ContextPath string `json:"contextPath"`
			Status      int    `json:"status"`
			Location    string `json:"location"`
			Bound       string `json:"bound"`
		} `json:"redirect"`
	}
	data, err := os.ReadFile("../jdbc/testdata/t29record/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	r := rec.Redirect
	if r.Bound != "127.0.0.1" {
		t.Fatalf("recording was not bound to 127.0.0.1: %+v", r)
	}
	if !SpELSupported(r.Expression) {
		t.Fatalf("the application injects %q and the pack does not resolve it", r.Expression)
	}
	env, err := config.Load(&config.Args{Environ: []string{"SERVER_SERVLET_CONTEXT_PATH=" + r.Configured}})
	if err != nil {
		t.Fatal(err)
	}
	path, ok := ResolveSpEL(env, r.Expression)
	if !ok || path != r.ContextPath {
		t.Fatalf("%s with context-path %q resolved to %q (ok=%v), Tomcat stored %q", r.Expression, r.Configured, path, ok, r.ContextPath)
	}
	rel := true
	app := &App{cfg: Config{Boot: "4.2", RelativeRedirects: &rel}, boot4: true}
	c := &Ctx{orig: &http.Request{ProtoMajor: 1, ProtoMinor: 1}}
	w := &ServletResponse{app: app, header: http.Header{}, status: 200, req: &ServletRequest{c: c}}
	w.SendRedirect(path + "/swagger-ui/index.html")
	if loc := w.header.Get("Location"); w.status != r.Status || loc != r.Location {
		t.Fatalf("status %d location %q, Tomcat %d %q", w.status, loc, r.Status, r.Location)
	}
}

// The pack resolves exactly the expression the application uses and
// refuses every other, the near misses included, so widening the list
// fails here.
func TestSpELIsAnAllowlistOfOne(t *testing.T) {
	if !SpELSupported("#{servletContext.contextPath}") {
		t.Fatal("the recorded expression is not supported")
	}
	for _, expr := range []string{
		"#{servletContext.contextPath} ",
		"x#{servletContext.contextPath}",
		"#{servletContext.contextPath}/x",
		"#{servletContext.getContextPath()}",
		"#{servletContext.serverInfo}",
		"#{systemProperties['user.home']}",
		"#{1+1}",
		"#{'x'}",
		"#{@bean}",
		"#{}",
		"${server.servlet.context-path}",
		"",
	} {
		if SpELSupported(expr) {
			t.Errorf("%q is supported; only the recorded expression is", expr)
		}
	}
	if n := len(SpELExpressions()); n != 1 {
		t.Errorf("%d expressions are supported, want the one recorded: %v", n, SpELExpressions())
	}
}

// With no context path configured the application's path is the root
// context, the empty string, and a trailing slash is not part of it.
func TestServletContextPathIsTrimmedOnce(t *testing.T) {
	for configured, want := range map[string]string{"": "", "/": "", "/petclinic": "/petclinic", "/petclinic/": "/petclinic", "/a/b/": "/a/b"} {
		env, err := config.Load(&config.Args{Environ: []string{"SERVER_SERVLET_CONTEXT_PATH=" + configured}})
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := ResolveSpEL(env, "#{servletContext.contextPath}"); !ok || got != want {
			t.Errorf("context-path %q resolved to %q (ok=%v), want %q", configured, got, ok, want)
		}
	}
}
