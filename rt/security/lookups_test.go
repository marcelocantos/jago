// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/wiring"
)

// Spring Security registers HandlerMappingIntrospectorRequestTransformer
// itself. The witness records it with source jago/witness because the
// factory was not in the bean definition. That is not an application
// bean, and startup must not refuse it. An application class of the
// same lookup type still is.
func TestWitnessSpringLookupBeanIsSpringsOwn(t *testing.T) {
	const iface = "org/springframework/security/web/access/AuthorizationManagerWebInvocationPrivilegeEvaluator$HttpServletRequestTransformer"
	const concrete = "org/springframework/security/web/access/HandlerMappingIntrospectorRequestTransformer"
	springBean := &wiring.Candidate{
		Name:     "mvcHandlerMappingIntrospectorRequestTransformer",
		Type:     concrete,
		Types:    []string{concrete, iface},
		Source:   "jago/witness#mvcHandlerMappingIntrospectorRequestTransformer",
		Presence: true,
	}
	if err := lookups(springBean); err != nil {
		t.Fatal(err)
	}
	app := &wiring.Candidate{
		Name:     "appTransformer",
		Type:     "uk/gov/hmcts/dts/fact/AppTransformer",
		Types:    []string{"uk/gov/hmcts/dts/fact/AppTransformer", iface},
		Source:   "uk/gov/hmcts/dts/fact/AppConfig#appTransformer",
		Presence: true,
	}
	err := lookups(app)
	if err == nil || !strings.Contains(err.Error(), "appTransformer") {
		t.Fatalf("an application transformer was not refused: %v", err)
	}
}

func lookups(cands ...*wiring.Candidate) error {
	ctx := &wiring.Context{}
	if _, err := ctx.Evaluate(cands); err != nil {
		return err
	}
	return refuseUnmodelledLookups(wiring.NewContainer(ctx, nil))
}
