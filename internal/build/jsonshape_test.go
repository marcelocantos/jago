// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import "testing"

// TestUnmodelledJSONShapesAreRefused: rt/jdbc models the getters of
// Spring Data's Page, not the document Jackson writes for one (a
// PageImpl serialises its pageable, sort, totals and flags). A handler
// that returns or reads a Page as JSON must stay on Java by name.
func TestUnmodelledJSONShapesAreRefused(t *testing.T) {
	t.Parallel()
	refused := []string{
		"org.springframework.data.domain.Page<org.springframework.samples.petclinic.model.Owner>",
		"org.springframework.data.domain.PageImpl<java.lang.String>",
		"org.springframework.data.domain.Slice<java.lang.String>",
		"java.util.List<org.springframework.data.domain.Page<java.lang.String>>",
		"java.util.Map<java.lang.String,org.springframework.data.domain.Page<java.lang.String>>",
	}
	for _, typ := range refused {
		b := unmodelledJSONShape(typ)
		if b == nil || b.Stage != "generate" {
			t.Errorf("%s was accepted as a JSON body", typ)
		}
	}
	accepted := []string{
		"org.springframework.samples.petclinic.rest.dto.OwnerDto",
		"java.util.List<org.springframework.samples.petclinic.rest.dto.OwnerDto>",
		"java.lang.Void",
		"",
	}
	for _, typ := range accepted {
		if b := unmodelledJSONShape(typ); b != nil {
			t.Errorf("%s was refused: %s", typ, b.What)
		}
	}
}
