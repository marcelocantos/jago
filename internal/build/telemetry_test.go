// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
)

// TestBuildRefusesAnUnmodelledStarter: jago build turns server tracing on
// only for the starter version jago try admits, and otherwise refuses by
// name rather than emitting a model that was never held to that version.
func TestBuildRefusesAnUnmodelledStarter(t *testing.T) {
	t.Parallel()
	app := func(filterJar, providerJar string) *appjar.App {
		a := &appjar.App{Classes: map[string]*appjar.Entry{}}
		if filterJar != "" {
			a.Classes[spring.TelemetryFilterClass] = &appjar.Entry{Origin: filterJar}
		}
		if providerJar != "" {
			a.Classes[spring.TelemetryProviderClass] = &appjar.Entry{Origin: providerJar}
		}
		return a
	}
	const filter, auto = "opentelemetry-spring-webmvc-6.0-2.33.0-alpha.jar", "opentelemetry-spring-boot-autoconfigure-2.33.0.jar"
	if on, err := telemetryOf(app("", "")); on || err != nil {
		t.Errorf("no starter: on=%v err=%v", on, err)
	}
	if on, err := telemetryOf(app(filter, auto)); !on || err != nil {
		t.Errorf("modelled starter: on=%v err=%v", on, err)
	}
	on, err := telemetryOf(app("opentelemetry-spring-webmvc-6.0-2.34.0-alpha.jar", "opentelemetry-spring-boot-autoconfigure-2.34.0.jar"))
	if on || err == nil || !strings.Contains(err.Error(), "modeled only against starter 2.33.0") {
		t.Errorf("another version: on=%v err=%v", on, err)
	}
}
