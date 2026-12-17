// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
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

func TestDPoPClassOnTheClasspathIsRecorded(t *testing.T) {
	name := "org/springframework/security/oauth2/jwt/DPoPProofJwtDecoderFactory"
	present := &EmitArgs{Ix: &spring.Index{App: &appjar.App{Classes: map[string]*appjar.Entry{
		name: {},
	}}}}
	if !dpopAuthenticationAvailable(present) {
		t.Fatal("the decoder factory is on the class path and was reported absent")
	}
	absent := &EmitArgs{Ix: &spring.Index{App: &appjar.App{Classes: map[string]*appjar.Entry{}}}}
	if dpopAuthenticationAvailable(absent) || dpopAuthenticationAvailable(&EmitArgs{}) || dpopAuthenticationAvailable(nil) {
		t.Fatal("an empty class path was reported to contain the decoder factory")
	}
}

// TestPackFactoryPlaceholders: a pack bean's constructor names the
// environment and the bean container by placeholder, not by the emitted
// factory's parameter names (the model line for Spring Security's
// AuthenticationConfiguration uses both).
func TestPackFactoryPlaceholders(t *testing.T) {
	e := &emitter{a: &EmitArgs{Model: &packs.Model{}}, imports: map[string]bool{}}
	var b strings.Builder
	e.packFactory(&b, &BeanImpl{Pack: &packs.ModelBean{Go: "security.NewConfigurationFromContext($env, $container)"}})
	if want := "return security.NewConfigurationFromContext(env, k), nil"; !strings.Contains(b.String(), want) {
		t.Errorf("got %q, want %q", b.String(), want)
	}
}
