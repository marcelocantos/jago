// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/packs"
)

// TestRefusals checks the programs under testdata/refusals: Java whose
// main method itself uses a refused construct, so the program cannot
// run as a differential case. Each directory holds Main.java and
// diagnostics.txt, the diagnostics the translator must report for it
// (line, kind and message, as for a case). Every diagnostic must name
// a real line and the file.
func TestRefusals(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join("testdata", "refusals"))
	if err != nil {
		t.Skip("no refusals")
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	work := t.TempDir()
	m := exportCorpus(t, work, names)
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	for _, name := range names {
		name := name
		t.Run(name, func(t *testing.T) {
			res, err := Translate(&Args{Model: m, Packs: pm, Module: testModule, Classes: classesOf(m, "cases/"+name)})
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join("testdata", "refusals", name, "diagnostics.txt"))
			if err != nil {
				t.Fatal(err)
			}
			var got strings.Builder
			for _, d := range res.Diagnostics {
				fmt.Fprintf(&got, "%d: %s: %s\n", d.Line, d.Kind, d.Message)
				if d.Line <= 0 || !strings.HasSuffix(d.File, ".java") {
					t.Errorf("diagnostic without a real position: %+v", d)
				}
			}
			if got.String() != string(want) {
				t.Errorf("diagnostics differ.\ngot:\n%swant:\n%s", got.String(), want)
			}
		})
	}
}
