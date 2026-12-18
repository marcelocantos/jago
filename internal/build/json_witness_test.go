// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	jsonwitness "github.com/marcelocantos/jago/rt/json/witness"
)

func TestWitnessUsesFirstMVCJacksonConverter(t *testing.T) {
	t.Parallel()
	seedApp(t)
	variant := &jacksonSeed
	variant.build(t, "jackson2")
	data, err := os.ReadFile(filepath.Join(variant.facts, "default.json"))
	if err != nil {
		t.Fatal(err)
	}
	var facts struct {
		JSON       jsonwitness.Dump  `json:"json"`
		DumpErrors map[string]string `json:"dump_errors"`
	}
	if err := json.Unmarshal(data, &facts); err != nil {
		t.Fatal(err)
	}
	if len(facts.DumpErrors) != 0 {
		t.Fatalf("witness dump errors: %v", facts.DumpErrors)
	}
	if !strings.HasPrefix(facts.JSON.Jackson, "2.") {
		t.Fatalf("witness selected Jackson %q; the first MVC JSON converter is Jackson 2", facts.JSON.Jackson)
	}
	if naming := facts.JSON.Mapper.NamingStrategy; naming == nil || !strings.HasSuffix(*naming, "$SnakeCaseStrategy") {
		t.Fatalf("witness did not record the MVC mapper's snake-case strategy: %+v", facts.JSON.Mapper)
	}
}
