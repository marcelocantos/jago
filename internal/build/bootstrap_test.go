// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/spring"
)

// spring.factories entries that take part in the environment's
// preparation or the refresh are questions unless they are Spring
// Boot's own (G28): the application's, a project module's and a third
// party's alike; other keys are not.
func TestFactoriesEntriesAreParticipants(t *testing.T) {
	t.Parallel()
	app := &appjar.App{
		Classes:      map[string]*appjar.Entry{},
		Resources:    map[string][]byte{"META-INF/spring.factories": []byte("org.springframework.boot.EnvironmentPostProcessor=app.Epp\norg.springframework.boot.diagnostics.FailureAnalyzer=app.Fa\n")},
		LibResources: map[string]bool{},
		LibMeta: map[string][]appjar.LibFile{"META-INF/spring.factories": {
			{Jar: "spring-boot-autoconfigure-4.2.0.jar", Data: []byte("org.springframework.context.ApplicationListener=org.springframework.boot.autoconfigure.BackgroundPreinitializer\n")},
			{Jar: "some-library-1.0.jar", Data: []byte("org.springframework.context.ApplicationContextInitializer=\\\n  lib.Init1,\\\n  lib.Init2\n")},
		}},
	}
	st := &State{App: app, Analysis: &closure.Analysis{Ix: &spring.Index{App: app}}}
	got := map[string]bool{}
	for _, p := range bootstrapParticipants(st, &spring.Universe{}, nil) {
		got[p.Class] = true
	}
	for _, want := range []string{
		"factories:org.springframework.boot.EnvironmentPostProcessor=app.Epp",
		"factories:org.springframework.context.ApplicationContextInitializer=lib.Init1",
		"factories:org.springframework.context.ApplicationContextInitializer=lib.Init2",
	} {
		if !got[want] {
			t.Errorf("no participant %s in %v", want, got)
		}
	}
	for _, not := range []string{
		"factories:org.springframework.boot.diagnostics.FailureAnalyzer=app.Fa",
		"factories:org.springframework.context.ApplicationListener=org.springframework.boot.autoconfigure.BackgroundPreinitializer",
	} {
		if got[not] {
			t.Errorf("%s is a participant", not)
		}
	}
}
