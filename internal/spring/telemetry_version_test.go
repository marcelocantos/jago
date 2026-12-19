// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
)

// TestTelemetryUnmodeledNamesTheVersion: the model is held to starter
// 2.33.0 only; jago try and jago build both ask this one function.
func TestTelemetryUnmodeledNamesTheVersion(t *testing.T) {
	app := func(filterJar string) *appjar.App {
		a := &appjar.App{Classes: map[string]*appjar.Entry{}}
		if filterJar != "" {
			a.Classes[TelemetryFilterClass] = &appjar.Entry{Origin: filterJar}
		}
		return a
	}
	const auto = "opentelemetry-spring-boot-autoconfigure-2.33.0.jar"
	const filter = "opentelemetry-spring-webmvc-6.0-2.33.0-alpha.jar"
	if why := TelemetryUnmodeled(app(filter), TelemetryProviderClass, auto); why != "" {
		t.Errorf("the modelled version is refused: %s", why)
	}
	for name, c := range map[string]struct {
		app  *appjar.App
		jar  string
		want string
	}{
		"older provider": {app(filter), "opentelemetry-spring-boot-autoconfigure-2.32.0.jar", "modeled only against starter 2.33.0"},
		"newer filter":   {app("opentelemetry-spring-webmvc-6.0-2.34.0-alpha.jar"), auto, "modeled only against starter 2.33.0"},
		"no filter jar":  {app(""), auto, "not on the class path"},
	} {
		if why := TelemetryUnmodeled(c.app, TelemetryProviderClass, c.jar); !strings.Contains(why, c.want) {
			t.Errorf("%s: %q lacks %q", name, why, c.want)
		}
	}
}
