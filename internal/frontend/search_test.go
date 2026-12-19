// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExportHoldsJavacToTheSearchPath: javac reports the class path it
// searched, and a conversion over any other one stops (🎯T25).
func TestExportHoldsJavacToTheSearchPath(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	source := write("src/shop/Order.java", "package shop; public class Order {}")
	first, second := filepath.Join(dir, "first"), filepath.Join(dir, "second")
	write("first/note.txt", "1")
	write("second/note.txt", "2")
	export := func(searched []string) error {
		// Relative output and work directories are as good as absolute.
		t.Chdir(dir)
		_, err := Export(&Args{SourceRoots: []string{filepath.Join(dir, "src")}, Sources: []string{source},
			Classpath: []string{first + "/", second}, Searched: searched, OutDir: "trees", WorkDir: "work", Release: "17"})
		return err
	}
	if err := export([]string{first, second}); err != nil {
		t.Fatal(err)
	}
	for name, searched := range map[string][]string{
		"another order":  {second, first},
		"an entry more":  {first},
		"an entry fewer": {first, second, filepath.Join(dir, "third")},
	} {
		if err := export(searched); err == nil || !strings.Contains(err.Error(), "another class path") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := func() error {
		_, err := Export(&Args{SourceRoots: []string{filepath.Join(dir, "src")}, Sources: []string{}, OutDir: "trees", WorkDir: "work"})
		return err
	}(); err == nil || !strings.Contains(err.Error(), "no Java sources") {
		t.Errorf("an empty source list: %v", err)
	}
}
