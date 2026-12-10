// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/model"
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
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	// A program that needs a newer Java has release.txt, as a case does.
	groups, rels := releaseGroups("refusals", names)
	models := map[string]*model.Model{}
	skipped := map[string]int{}
	for _, rel := range rels {
		home, ok := jdkFor(rel)
		if !ok {
			for _, n := range groups[rel] {
				skipped[n] = rel
			}
			continue
		}
		m := exportCorpusAt(t, filepath.Join(work, fmt.Sprintf("jdk%d", rel)), groups[rel], home, fmt.Sprint(rel))
		for _, n := range groups[rel] {
			models[n] = m
		}
	}
	// The module the emitted packages are built against: the runtime and
	// the fake pack, as the differential tests lay them out.
	modRoot := filepath.Join(work, "mod")
	writeModule(t, modRoot)
	for _, name := range names {
		name := name
		t.Run(name, func(t *testing.T) {
			if rel, skip := skipped[name]; skip {
				t.Skip(skipNeedsJDK(rel))
			}
			m := models[name]
			classes := classesOf(m, "cases/"+name)
			// requested.txt, when present, lists the classes to request
			// (nested ones as Main$Inner); the others become shells.
			if data, err := os.ReadFile(filepath.Join("testdata", "refusals", name, "requested.txt")); err == nil {
				classes = nil
				for _, c := range strings.Fields(string(data)) {
					classes = append(classes, "cases/"+name+"/"+c)
				}
			}
			args := &Args{Model: m, Packs: pm, Module: testModule, RuntimeOverlay: testOverlay(), Classes: classes}
			res, err := Translate(args)
			if err != nil {
				t.Fatal(err)
			}
			// Whatever is refused, what is emitted must still build.
			if diags, err := CheckBuild(args, res, modRoot, t.TempDir()); err != nil {
				t.Fatal(err)
			} else if len(diags) > 0 {
				t.Errorf("the emitted Go does not build: %v", diags)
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
