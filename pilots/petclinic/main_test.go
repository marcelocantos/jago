// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefuseUnsupported(t *testing.T) {
	for _, raw := range []string{"{}", `{"batch":0}`, `{"openInView":true}`, `{}{}`} {
		if _, err := generate([]byte(raw), source); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

// Generate variants from the template before compilation. Neither the
// ordinary generator nor its output accepts a fault switch.
func TestVariants(t *testing.T) {
	run := os.Getenv("JAGO_VETS_CHECK")
	if run == "" {
		t.Skip("run the PetClinic check with the corpus JVM witness")
	}
	mapping, err := os.ReadFile(filepath.Join(run, "mapping.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := generate(mapping, source); err != nil {
		t.Fatal(err)
	}
	if _, err := generate(bytes.Replace(mapping, []byte(`"batch":16`), []byte(`"batch":1`), 1), source); err == nil {
		t.Fatal("accepted changed batch width")
	}
	for _, variant := range []struct{ name, from, to string }{
		{"order", "java.StringCompareTo(*a.Name, *b.Name)", "java.StringCompareTo(*b.Name, *a.Name)"},
		{"missing", "jpa.EagerBatches(keys,", "jpa.EagerBatches(keys[:0],"},
	} {
		if strings.Count(source, variant.from) != 1 {
			t.Fatalf("lost %s control", variant.name)
		}
		program, err := generate(mapping, strings.Replace(source, variant.from, variant.to, 1))
		if err != nil {
			t.Fatal(err)
		}
		if err := program.Write(filepath.Join(run, variant.name)); err != nil {
			t.Fatal(err)
		}
	}
}
