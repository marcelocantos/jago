// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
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

// restGapOperations are the twelve operations of target T29.2.
var restGapOperations = []string{
	"DELETE /api/owners/{ownerId}",
	"DELETE /api/pettypes/{petTypeId}",
	"DELETE /api/specialties/{specialtyId}",
	"DELETE /api/vets/{vetId}",
	"DELETE /api/visits/{visitId}",
	"GET /api/vets",
	"GET /api/vets/{vetId}",
	"POST /api/vets",
	"PUT /api/vets/{vetId}",
	"GET /api/v2/owners",
	"GET /api/v2/pets",
	"* /",
}

// TestPetclinicRestGapsGenerate builds the pilot with the twelve
// operations converted and requires every one to reach Go. Closing is
// not enough: the plan's later-stage blockers (translate, witness,
// generate) send an operation back to Java after the closure said it
// closed, which is how GET /api/v2/owners, GET /api/v2/pets and
// DELETE /api/visits/{visitId} passed TestPetclinicRestGapsClose
// without generating.
func TestPetclinicRestGapsGenerate(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the generated program")
	}
	if os.Getenv("JAGO_INPUTS") == "" {
		root := os.Getenv("JAGO_PILOT_INPUTS")
		if root == "" {
			root = "/Volumes/Storage/worktrees/jago-census"
		}
		t.Setenv("JAGO_INPUTS", root)
	}
	pilotJar(t, "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar")
	m, err := LoadManifest(filepath.Join("..", "..", "pilots", "petclinic-rest", "jago.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(m.Path(m.Decisions))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Schema    int              `yaml:"schema"`
		Decisions []map[string]any `yaml:"decisions"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	// The pilot's decisions keep every other operation on Java; here
	// the twelve are left to convert.
	want := map[string]bool{}
	for _, name := range restGapOperations {
		want["op:"+name] = true
	}
	var kept []map[string]any
	for _, d := range doc.Decisions {
		if !want[d["id"].(string)] {
			kept = append(kept, d)
		}
	}
	doc.Decisions = kept
	decisionsPath := filepath.Join(t.TempDir(), "decisions.yaml")
	m.Decisions = decisionsPath
	m.Output = filepath.Join(t.TempDir(), "out")
	var res *Result
	for round := 0; ; round++ {
		out, err := yaml.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(decisionsPath, out, 0o644); err != nil {
			t.Fatal(err)
		}
		res, err = Build(m, &Options{Version: "0.1.0-dev", Provisional: true, Work: t.TempDir()})
		var qe *QuestionsError
		if err == nil {
			break
		}
		if !errors.As(err, &qe) || round > 2 {
			t.Fatal(err)
		}
		// Converting more operations changes the operations a
		// constraint on a configuration key covers, and so its
		// fingerprint. Restamp those; any other question is a failure.
		changed := false
		for _, q := range qe.Questions {
			if q.Voided == nil || !strings.HasPrefix(q.ID, "key:") {
				t.Fatalf("open decision point %s: %+v", q.ID, q)
			}
			for _, d := range doc.Decisions {
				if d["id"] == q.ID {
					d["fingerprint"] = q.Fingerprint
					changed = true
				}
			}
		}
		if !changed {
			t.Fatal(err)
		}
	}
	lanes := map[string]string{}
	why := map[string]string{}
	for _, op := range res.State.Plan.Operations {
		lanes[op.Name] = op.Lane
		why[op.Name] = op.Reason + " " + op.FirstBlocker
	}
	for _, name := range restGapOperations {
		if lanes[name] != "go" {
			t.Errorf("%s stays on Java (lane %q): %s", name, lanes[name], why[name])
		}
	}
}
