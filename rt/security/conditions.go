// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"fmt"

	"github.com/marcelocantos/jago/rt/wiring"
)

// The condition classes of Spring Boot's security auto-configuration,
// for the guarded wiring (packs/models/spring-security.yaml).

const securityFilterChainType = "org/springframework/security/web/SecurityFilterChain"

// DefaultWebSecurityCondition is
// org.springframework.boot.autoconfigure.security.DefaultWebSecurityCondition
// (@ConditionalOnDefaultWebSecurity): the class-path half folds at
// build time; what is left is "no SecurityFilterChain bean is
// registered yet".
func DefaultWebSecurityCondition(ctx *wiring.Context, g *wiring.Guard) (bool, error) {
	return len(ctx.OfType(securityFilterChainType)) == 0, nil
}

// MissingAlternativeOrUserPropertiesConfigured is the condition of that
// name on UserDetailsServiceAutoConfiguration: the default user exists
// when spring.security.user.name or .password is set, or when no
// alternative (OAuth2 resource server or client, SAML relying party) is
// on the class path. The class-path fact is the generator's: it gives
// it as the guard attribute "missing-alternative" ("true" or "false").
func MissingAlternativeOrUserPropertiesConfigured(ctx *wiring.Context, g *wiring.Guard) (bool, error) {
	for _, key := range []string{"spring.security.user.name", "spring.security.user.password"} {
		if _, ok := ctx.Env.Get(key); ok {
			return true, nil
		}
	}
	switch g.Attrs["missing-alternative"] {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("security: condition MissingAlternativeOrUserPropertiesConfigured needs the build-time fact " +
		"\"missing-alternative\" (are the OAuth2 and SAML classes absent from the class path?)")
}
