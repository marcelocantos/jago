// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/rt/wiring"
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

// Boot's nested conditions are read from their members (an
// AllNestedConditions is the conjunction of its members' guards; an
// AnyNestedCondition with a member the class path makes true folds to
// true), and @ConditionalOnJndi folds to false with no JNDI provider on
// the class path (DECISIONS.md G27): on spring-petclinic-rest none of
// the three is left opaque.
func TestNestedAndJndiConditionsAreRead(t *testing.T) {
	app, err := appjar.Load(pilotJar(t, "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ix := &spring.Index{App: app}
	u := ix.Candidates()
	opaque := map[string]bool{}
	visit := func(gs []wiring.Guard) {
		for _, g := range gs {
			if g.Kind == wiring.Custom {
				opaque[g.Class] = true
			}
		}
	}
	for _, c := range u.Candidates {
		visit(c.Guards)
	}
	for _, g := range u.Gates {
		visit(g.Guards)
	}
	for _, c := range []string{
		"org/springframework/boot/security/autoconfigure/web/servlet/DefaultServletWebSecurityCondition",
		"org/springframework/boot/security/autoconfigure/MissingAlternativeUserDetailsManagerOrUserPropertiesConfigured",
		"org/springframework/boot/autoconfigure/condition/OnJndiCondition",
	} {
		if opaque[c] {
			t.Errorf("%s is still an opaque guard", c)
		}
	}
	jta := u.Gates["org/springframework/boot/transaction/jta/autoconfigure/JndiJtaConfiguration"]
	if jta == nil {
		t.Fatal("no gate for JndiJtaConfiguration")
	}
	folded := false
	for _, g := range jta.Guards {
		folded = folded || (g.Kind == wiring.Folded && !g.Value && strings.Contains(g.Why, "no JNDI provider"))
	}
	if !folded {
		t.Errorf("JndiJtaConfiguration's @ConditionalOnJndi did not fold: %+v", jta.Guards)
	}
}
