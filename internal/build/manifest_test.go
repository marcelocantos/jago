// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/witness"
)

// A manifest names its inputs under ${VARIABLES}; an unset one is an
// error naming it (item 9 of the repair: no machine's scratch path).
func TestManifestRoots(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "jago.yaml")
	os.WriteFile(p, []byte("name: x\njar: ${JAGO_TEST_INPUTS}/a.jar\nsource_roots:\n  - ${JAGO_TEST_INPUTS}/src\nexternal_code: [none]\nreference_configs: [{name: default}]\noutput: ${JAGO_TEST_INPUTS}/out\ngo_module: example.com/x\nfacts: facts\n"), 0o644)
	t.Setenv("JAGO_TEST_INPUTS", "")
	os.Unsetenv("JAGO_TEST_INPUTS")
	if _, err := LoadManifest(p); err == nil || !strings.Contains(err.Error(), "JAGO_TEST_INPUTS") {
		t.Fatalf("an unset root was accepted: %v", err)
	}
	t.Setenv("JAGO_TEST_INPUTS", "/inputs")
	m, err := LoadManifest(p)
	if err != nil {
		t.Fatal(err)
	}
	if m.Jar != "/inputs/a.jar" || m.SourceRoots[0] != "/inputs/src" || m.Output != "/inputs/out" {
		t.Errorf("expanded to %q %q %q", m.Jar, m.SourceRoots, m.Output)
	}
}

// The committed pilot manifests name no machine's path.
func TestPilotManifestsAreRooted(t *testing.T) {
	t.Parallel()
	for _, p := range []string{"../../pilots/petclinic-rest/jago.yaml", "../../pilots/reitti/jago.yaml"} {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if strings.Contains(line, "/Volumes/") || strings.Contains(line, "/Users/") || strings.Contains(line, "/tmp/") {
				t.Errorf("%s names a machine's path: %s", p, line)
			}
		}
	}
}

// spring-petclinic-rest's jdbc profile registers a JPA provider bean;
// the operation questions then say what the binary refuses (G4).
func TestJPAProviderIsNamed(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../pilots/petclinic-rest/facts/reference.json")
	if err != nil {
		t.Fatal(err)
	}
	f := &witness.Facts{}
	if err := json.Unmarshal(data, f); err != nil {
		t.Fatal(err)
	}
	got := jpaProvider([]*referenceEnv{{facts: f}})
	if got != "entityManagerFactory" {
		t.Fatalf("JPA provider %q", got)
	}
	for _, want := range []string{"spring.jpa.hibernate.ddl-auto", "spring.jpa.generate-ddl", "spring.jpa.open-in-view", "rt/tx"} {
		if !strings.Contains(jpaRefusals(got), want) {
			t.Errorf("the refusal does not name %s", want)
		}
	}
}

// A manifest's describe list (G32) is what the witness was told to
// describe: every type a pilot's manifest lists is in its committed
// facts, and a type that is not there is seen to be missing (stage 5
// then stops the build, naming the witness option).
func TestDescribedTypesAreWitnessed(t *testing.T) {
	t.Setenv("JAGO_INPUTS", "/inputs")
	m, err := LoadManifest("../../pilots/petclinic-rest/jago.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Describe) == 0 {
		t.Fatal("petclinic's manifest describes nothing: its advice writes ValidationMessageDto where Object is declared")
	}
	data, err := os.ReadFile("../../pilots/petclinic-rest/facts/reference.json")
	if err != nil {
		t.Fatal(err)
	}
	f := &witness.Facts{}
	if err := json.Unmarshal(data, f); err != nil {
		t.Fatal(err)
	}
	dump, err := loadJSONDump(f.JSON, t.TempDir())
	if err != nil || dump == nil {
		t.Fatalf("the JSON dump: %v", err)
	}
	for _, d := range m.Describe {
		if !dumpDescribes(dump, jsonNorm(d)) {
			t.Errorf("%s is in the manifest's describe list and not in the facts: witness again with -describe", d)
		}
		keep := pruneDump(dump, []string{jsonNorm(d)})
		if len(keep) == 0 {
			t.Errorf("%s is described and pruned away", d)
		}
	}
	if dumpDescribes(dump, "org.example.NotThere") {
		t.Error("a type the facts do not describe was found")
	}
}
