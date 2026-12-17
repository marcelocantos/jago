// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"path/filepath"
	"testing"
)

// TestPetclinicRestGapsClose is the closure of the twelve PetClinic
// REST operations under the reference region (postgres,jdbc): the JPA
// repositories are not registered, and the four gaps that kept the
// operations on Java are modelled.
func TestPetclinicRestGapsClose(t *testing.T) {
	jar := pilotJar(t, "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar")
	// .../jago-census/spring-petclinic-rest/src/target/<jar>
	inputs := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(jar))))
	t.Setenv("JAGO_INPUTS", inputs)

	m, err := LoadManifest(filepath.Join("..", "..", "pilots", "petclinic-rest", "jago.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := newState(m, "test")
	if err != nil {
		t.Fatal(err)
	}
	refs, err := loadReferences(st, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	inactive, _, _, err := inactiveSources(st, st.Analysis.Ix.Candidates(), refs)
	if err != nil {
		t.Fatal(err)
	}
	st.Analysis.SetInactive(inactive)
	want := map[string]bool{
		"DELETE /api/owners/{ownerId}":          true,
		"DELETE /api/pettypes/{petTypeId}":      true,
		"DELETE /api/specialties/{specialtyId}": true,
		"DELETE /api/vets/{vetId}":              true,
		"DELETE /api/visits/{visitId}":          true,
		"GET /api/vets":                         true,
		"GET /api/vets/{vetId}":                 true,
		"POST /api/vets":                        true,
		"PUT /api/vets/{vetId}":                 true,
		"GET /api/v2/owners":                    true,
		"GET /api/v2/pets":                      true,
		"* /":                                   true,
		"GET /api/owners":                       true,
	}
	seen := map[string]bool{}
	for _, op := range st.Analysis.Ix.Operations() {
		if !want[op.Name] {
			continue
		}
		seen[op.Name] = true
		res := st.Analysis.Analyze(op)
		if res.Closes {
			continue
		}
		first := ""
		if res.First != nil {
			first = res.First.Kind + " " + res.First.Name
		}
		t.Errorf("%s does not close: %s (%d blockers)", op.Name, first, len(res.Blockers))
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("operation %s was not found", name)
		}
	}
}
