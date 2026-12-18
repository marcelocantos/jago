// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// TestTelemetryIsEmittedOnlyForTheStarter: a service whose class path has
// the OpenTelemetry starter's WebMvc6 provider reads its otel.* properties
// through rt/config, opens the SDK and registers the server-span filter
// beside the security chain; a service without it carries none of that
// (the SDK stays out of its module).
func TestTelemetryIsEmittedOnlyForTheStarter(t *testing.T) {
	emit := func(a *EmitArgs) string {
		e := &emitter{a: a, imports: map[string]bool{}}
		src := e.main()
		if _, err := parser.ParseFile(token.NewFileSet(), "main.go", src, 0); err != nil {
			t.Fatalf("the emitted main does not parse: %v\n%s", err, src)
		}
		return src
	}
	base := func() *EmitArgs {
		return &EmitArgs{Module: "example.com/app", Wiring: &WiringPlan{Universe: &spring.Universe{}}}
	}

	a := base()
	a.Telemetry = true
	src := emit(a)
	for _, want := range []string{
		`"example.com/app/rt/telemetry"`,
		`"example.com/app/rt/web/webotel"`,
		`telemetry.FromSource(telemetry.Source{Get: env.Get, Sub: env.Sub})`,
		`webotel.Telemetry(otel)`,
		`webjava.HookRegistered(filters...)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the emitted main lacks %q", want)
		}
	}
	if strings.Contains(src, "EveryDispatch") {
		t.Errorf("a service without Spring Security registered a security filter")
	}

	a = base()
	a.Telemetry, a.SecurityChains = true, true
	if src = emit(a); !strings.Contains(src, "webjava.EveryDispatch(proxy)") {
		t.Errorf("the security chain is not registered beside the telemetry filter")
	}

	a = base()
	if src = emit(a); strings.Contains(src, "telemetry") || strings.Contains(src, "webotel") {
		t.Errorf("a service without the starter carries telemetry")
	}
}
