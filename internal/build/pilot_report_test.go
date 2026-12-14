// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The committed wiring report of spring-petclinic-rest is this test's
// output (second review, finding 8): the build of
// pilots/petclinic-rest/jago.yaml (-provisional, as the pilot's README
// states) checked over the five committed witness boots. Run with
// JAGO_UPDATE_REPORTS=1 to write it. This must start the generated
// program. The in-process comparison can borrow the JVM's answers.
func TestPetclinicWiringReportIsCurrent(t *testing.T) {
	if os.Getenv("JAGO_INPUTS") == "" {
		root := os.Getenv("JAGO_PILOT_INPUTS")
		if root == "" {
			root = "/Volumes/Storage/worktrees/jago-census"
		}
		t.Setenv("JAGO_INPUTS", root)
	}
	pilotJar(t, "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar")
	m, err := LoadManifest("../../pilots/petclinic-rest/jago.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m.Output = filepath.Join(t.TempDir(), "out")
	res, err := Build(m, &Options{Version: "0.1.0-dev", Provisional: true, Work: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if res.Binary == "" {
		t.Fatal("no PetClinic binary to check")
	}
	var facts []string
	for _, c := range []string{"reference", "open-in-view-true", "virtual-threads", "management-port", "security-off"} {
		facts = append(facts, "../../pilots/petclinic-rest/facts/variants/"+c+".json")
	}
	cases, _, err := CheckWiring(&CheckWiringArgs{Result: res, Manifest: m, Facts: facts, Bin: res.Binary})
	if err != nil {
		t.Fatal(err)
	}
	for i := range cases {
		cases[i].Facts = filepath.Base(cases[i].Facts)
	}
	got, err := json.MarshalIndent(cases, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := "../../pilots/petclinic-rest/reports/t8-wiring.json"
	if os.Getenv("JAGO_UPDATE_REPORTS") != "" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is stale: run this test with JAGO_UPDATE_REPORTS=1 and commit it", path)
	}
}
