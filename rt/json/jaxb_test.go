// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestJAXBAnnotationsFollowTheRecordedMapper(t *testing.T) {
	var rec struct {
		Jackson struct {
			Modules []string `json:"modules"`
			JSON    string   `json:"json"`
		} `json:"jackson"`
	}
	data, err := os.ReadFile("../jdbc/testdata/t29record/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	if JAXBModuleRegistered(rec.Jackson.Modules) {
		t.Fatalf("the recorded mapper registered a JAXB module: %v", rec.Jackson.Modules)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(rec.Jackson.JSON), &doc); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(doc))
	for name := range doc {
		names = append(names, name)
	}
	got := WitnessNames(names)
	for _, name := range got {
		if name == "specialtyList" || name == "specialtyWrap" || name == "specialty" {
			t.Errorf("Jackson wrote %q; the recording has the JavaBean names", name)
		}
	}
	if _, ok := doc["specialties"]; !ok {
		t.Fatalf("recorded JSON has no specialties: %s", rec.Jackson.JSON)
	}
	if _, ok := doc["wrapped"]; !ok {
		t.Fatalf("recorded JSON has no wrapped: %s", rec.Jackson.JSON)
	}
	// A renamed XML property, and a dropped wrapper name, are not the
	// document Jackson wrote.
	if !renamedPropertyFault([]string{"specialtyList"}, []string{"specialties"}) {
		t.Fatal("a renamed XML property was not caught")
	}
	if !droppedWrapperFault([]string{"specialty"}, []string{"specialtyWrap", "specialty"}) {
		t.Fatal("a dropped XML wrapper was not caught")
	}
	if renamedPropertyFault([]string{"specialties"}, []string{"specialties"}) {
		t.Fatal("the recorded name was reported as a fault")
	}
	// A module that is registered does not change this rule: the names
	// are still the ones the witness recorded, not ones read off the
	// annotation.
	if !JAXBModuleRegistered([]string{"tools.jackson.module.jakarta.xmlbind.JakartaXmlBindAnnotationModule"}) {
		t.Fatal("a JAXB annotation module was not recognised")
	}
	kept := WitnessNames([]string{"specialtyList"})
	if len(kept) != 1 || kept[0] != "specialtyList" {
		t.Fatalf("witness name was rewritten: %v", kept)
	}
}

func renamedPropertyFault(got, recorded []string) bool {
	return strings.Join(got, "\n") != strings.Join(recorded, "\n")
}

func droppedWrapperFault(got, recorded []string) bool {
	return strings.Join(got, "\n") != strings.Join(recorded, "\n")
}
