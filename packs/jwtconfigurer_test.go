// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package packs

import "testing"

// FACT's SecurityConfiguration calls Customizer.withDefaults() where
// the target type is Customizer<OAuth2ResourceServerConfigurer.JwtConfigurer>.
// The type argument is erased to the pack spelling. Without a spelling,
// the translator emits WithDefaults[any](), and Jwt rejects func(any).
func TestJwtConfigurerSpellingFeedsWithDefaults(t *testing.T) {
	m, err := LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	const name = "org/springframework/security/config/annotation/web/configurers/oauth2/server/resource/OAuth2ResourceServerConfigurer$JwtConfigurer"
	if got := m.Types[name].Go; got != "*security.JwtConfigurer" {
		t.Fatalf("JwtConfigurer is spelled %q; withDefaults then emits func(any), which OAuth2ResourceServerConfigurer.Jwt does not accept", got)
	}
}
