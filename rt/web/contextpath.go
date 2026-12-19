// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"sort"
	"strings"

	"github.com/marcelocantos/jago/rt/config"
)

// The SpEL expressions a @Value may hold. spring-petclinic-rest's
// RootRestControllerV1 injects exactly one, "#{servletContext.
// contextPath}", and that is the whole list: the generator refuses any
// other expression by name, and the generated code resolves through
// ResolveSpEL, so there is one list and one place a value is computed.
// Each entry is held to a recording from Tomcat 11.0.27
// (rt/jdbc/testdata/t29record/recorded.json, section "redirect").
var spelExpressions = map[string]func(env *config.Environment) string{
	"#{servletContext.contextPath}": func(env *config.Environment) string {
		raw, _ := env.Get("server.servlet.context-path")
		return servletContextPath(raw)
	},
}

// SpELSupported reports whether the pack resolves the expression.
func SpELSupported(expr string) bool {
	_, ok := spelExpressions[expr]
	return ok
}

// SpELExpressions lists the supported expressions, sorted.
func SpELExpressions() []string {
	out := make([]string, 0, len(spelExpressions))
	for e := range spelExpressions {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// ResolveSpEL evaluates a supported expression against the environment.
// The second result is false for any other expression.
func ResolveSpEL(env *config.Environment, expr string) (string, bool) {
	f, ok := spelExpressions[expr]
	if !ok {
		return "", false
	}
	return f(env), true
}

// servletContextPath is ServletContext.getContextPath() for the value
// of server.servlet.context-path. Tomcat 11.0.27, asked for the path
// "/petclinic/", stores "/petclinic" (the recorded context path, and the
// Location of sendRedirect of that path plus "/swagger-ui/index.html").
// The root context is the empty string. This is the only trim.
func servletContextPath(configured string) string {
	return strings.TrimRight(configured, "/")
}
