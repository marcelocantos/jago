// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package witness

import (
	"slices"
	"testing"
)

// TestSourceSetsMVCWithoutValidation: the MVC dump needs Spring MVC
// only. An application without Jakarta Validation still has its routes
// dumped, so its HTTP operations can convert; the validation half is
// compiled only beside a Validator. (The end-to-end proof is the
// Temporal fixture, which has no validation: internal/build's
// TestGeneratedTemporalServiceMatchesJVM.)
func TestSourceSetsMVCWithoutValidation(t *testing.T) {
	const (
		mvc  = "org/springframework/web/servlet/mvc/method/annotation/RequestMappingHandlerMapping.class"
		val  = "jakarta/validation/Validator.class"
		jack = "com/fasterxml/jackson/databind/ObjectMapper.class"
	)
	cases := []struct {
		name    string
		present []string
		want    []string
	}{
		{"nothing", nil, []string{"java"}},
		{"validation alone", []string{val}, []string{"java"}},
		{"mvc", []string{mvc}, []string{"java", "mvc"}},
		{"mvc and jackson", []string{mvc, jack}, []string{"java", "mvc", "jackson2"}},
		{"mvc and validation", []string{mvc, val, jack}, []string{"java", "mvc", "jackson2", "validation"}},
	}
	for _, c := range cases {
		present := map[string]bool{}
		for _, p := range c.present {
			present[p] = true
		}
		if got := sourceSets(present); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
