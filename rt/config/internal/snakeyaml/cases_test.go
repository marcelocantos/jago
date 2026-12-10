// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// caseDir is a directory of NAME.yaml inputs with the NAME.expected dumps
// recorded from SnakeYAML 2.7 by testdata/dumper/Dump.java, and the Options
// that reproduce the dumper profile the directory was recorded with.
type caseDir struct {
	dir  string
	opts Options
}

var caseDirs = []caseDir{
	// profile "boot": what Spring Boot's OriginTrackedYamlLoader configures.
	{"testdata/cases", Options{MaxAliasesForCollections: 1<<31 - 1, CodePointLimit: 1<<31 - 1}},
	// profile "strict": LoaderOptions defaults with small limits, standard resolver.
	{"testdata/cases-strict", Options{MaxAliasesForCollections: 2, CodePointLimit: 200, ImplicitTimestamps: true}},
	// profile "defaults": LoaderOptions defaults except a nesting depth limit of 5.
	{"testdata/cases-defaults", Options{NestingDepthLimit: 5, ImplicitTimestamps: true}},
}

// TestCases replays every recorded case without Java and requires the dump
// to equal SnakeYAML's byte for byte.
func TestCases(t *testing.T) {
	for _, cd := range caseDirs {
		inputs, err := filepath.Glob(filepath.Join(cd.dir, "*.yaml"))
		if err != nil || len(inputs) == 0 {
			t.Fatalf("%s: no cases (%v)", cd.dir, err)
		}
		var mismatches []string
		for _, in := range inputs {
			name := strings.TrimSuffix(filepath.Base(in), ".yaml")
			data, err := os.ReadFile(in)
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(strings.TrimSuffix(in, ".yaml") + ".expected")
			if err != nil {
				t.Fatalf("%s: %v (record with testdata/dumper/Dump.java)", name, err)
			}
			opts := cd.opts
			docs, cerr := ComposeAll(data, &opts)
			got := Dump(docs, cerr)
			if got != string(want) {
				mismatches = append(mismatches, name)
				t.Errorf("%s/%s: dump differs from SnakeYAML\n--- want\n%s--- got\n%s", cd.dir, name, firstLines(string(want), 40), firstLines(got, 40))
			}
		}
		t.Logf("%s: %d cases, %d exact, %d mismatches %v", cd.dir, len(inputs), len(inputs)-len(mismatches), len(mismatches), mismatches)
	}
}

func firstLines(s string, n int) string {
	lines := strings.SplitAfter(s, "\n")
	if len(lines) > n {
		lines = append(lines[:n], "...\n")
	}
	return strings.Join(lines, "")
}

// TestDiffDir compares a scratch directory of inputs that Dump.java has just
// recorded (see README.md, "Random differential runs"). It is skipped unless
// SNAKEYAML_DIFF_DIR is set; SNAKEYAML_DIFF_PROFILE selects "boot" (default)
// "strict" or "defaults", and SNAKEYAML_DIFF_OUT names a file that receives the names of
// the cases that disagree, one per line.
func TestDiffDir(t *testing.T) {
	dir := os.Getenv("SNAKEYAML_DIFF_DIR")
	if dir == "" {
		t.Skip("SNAKEYAML_DIFF_DIR not set")
	}
	opts := caseDirs[0].opts
	switch os.Getenv("SNAKEYAML_DIFF_PROFILE") {
	case "strict":
		opts = caseDirs[1].opts
	case "defaults":
		opts = caseDirs[2].opts
	}
	inputs, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil || len(inputs) == 0 {
		t.Fatalf("no inputs in %s", dir)
	}
	var mismatches []string
	for _, in := range inputs {
		data, err := os.ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(strings.TrimSuffix(in, ".yaml") + ".expected")
		if err != nil {
			t.Fatal(err)
		}
		o := opts
		docs, cerr := ComposeAll(data, &o)
		if Dump(docs, cerr) != string(want) {
			mismatches = append(mismatches, strings.TrimSuffix(filepath.Base(in), ".yaml"))
		}
	}
	t.Logf("%s: %d cases, %d exact, %d mismatches", dir, len(inputs), len(inputs)-len(mismatches), len(mismatches))
	if out := os.Getenv("SNAKEYAML_DIFF_OUT"); out != "" {
		if err := os.WriteFile(out, []byte(strings.Join(mismatches, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if len(mismatches) > 0 {
		t.Errorf("%d mismatches, first: %v", len(mismatches), mismatches[:min(len(mismatches), 10)])
	}
}
