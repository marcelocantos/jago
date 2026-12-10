// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
)

// A condition's reads are derived from all of its code, lambda bodies
// included: Boot's nested conditions evaluate their members through a
// lambda that hands the ConditionContext to each member's matches,
// which cannot be followed, so no assertion about them is possible
// (G15). The first version skipped lambda bodies and derived "no keys".
// Logging code is not followed (it records an outcome, it does not
// decide it).
func TestConditionReadsFollowLambdas(t *testing.T) {
	app, err := appjar.Load(pilotJar(t, "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ix := &spring.Index{App: app}
	for class, why := range map[string]string{
		"org/springframework/boot/security/autoconfigure/web/servlet/DefaultServletWebSecurityCondition":                 "hands org.springframework.context.annotation.ConditionContext",
		"org/springframework/boot/security/autoconfigure/MissingAlternativeUserDetailsManagerOrUserPropertiesConfigured": "hands org.springframework.context.annotation.ConditionContext",
		"org/springframework/boot/autoconfigure/condition/OnJndiCondition":                                               "consults JNDI",
	} {
		r := ConditionReads(ix, class, nil)
		if r.Derived || !strings.Contains(r.Why, why) {
			t.Errorf("%s: derived=%v %q, want underivable: %s", class, r.Derived, r.Why, why)
		}
	}
}
