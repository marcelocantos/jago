// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import "github.com/marcelocantos/jago/rt/wiring"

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
