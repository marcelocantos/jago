// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// TestSecurityProxyIsHeldToTheWitnessChains: the emitted
// springSecurityFilterChain is built with the chains the witness
// recorded, so that rt/security refuses to start unless every chain
// built in Go has the filters the application's has (rt/security S32).
// It is never built as unwitnessed.
func TestSecurityProxyIsHeldToTheWitnessChains(t *testing.T) {
	spring := [][]string{
		{}, // a web.ignoring() matcher's chain
		{"org.springframework.security.web.session.DisableEncodeUrlFilter", "org.springframework.web.filter.CorsFilter", `a.B$C"quoted"`},
	}
	e := &emitter{a: &EmitArgs{SecurityChains: true, SpringChains: spring}, imports: map[string]bool{}}
	var b strings.Builder
	e.securityProxy(&b)
	src := b.String()
	if _, err := parser.ParseFile(token.NewFileSet(), "proxy.go", "package p\n"+src, 0); err != nil {
		t.Fatalf("the emitted proxy does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		"SpringChains: jagoSpringChains",
		"var jagoSpringChains = [][]string{\n\t{},\n\t{\"org.springframework.security.web.session.DisableEncodeUrlFilter\", \"org.springframework.web.filter.CorsFilter\", \"a.B$C\\\"quoted\\\"\"},\n}",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the emitted proxy lacks %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "Unwitnessed") {
		t.Errorf("the emitted proxy sets Unwitnessed:\n%s", src)
	}

	// No Spring Security: nothing is emitted.
	e = &emitter{a: &EmitArgs{}, imports: map[string]bool{}}
	b.Reset()
	e.securityProxy(&b)
	if b.Len() != 0 {
		t.Errorf("emitted without Spring Security: %s", b.String())
	}
}
