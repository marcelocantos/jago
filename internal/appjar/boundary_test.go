// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package appjar_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Whether a class has one definition is appjar's answer (ClassIssue,
// OrdinaryClass). A package that rebuilds the answer from Entry.Resource,
// Entry.VersionDir or the copies of a class repeats the fault T30 fixed
// four times over: it refuses what the JVM treats as one class, or accepts
// what it does not, with no jar or digest named. Variants is not exported,
// so the compiler stops the last; this stops the rest.
func TestNoPackageRebuildsTheClassDefinitionRule(t *testing.T) {
	root := filepath.Join("..", "..")
	forbidden := []struct {
		pattern *regexp.Regexp
		allowed []string // files that may read what the pattern finds
	}{
		{regexp.MustCompile(`\.VersionDir\b`), nil},
		{regexp.MustCompile(`\.Alternates\(`), []string{"internal/spring/scan.go", "internal/sweep/sweep.go"}},
		{regexp.MustCompile(`\.Resource\b`), nil},
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "internal/appjar" || rel == ".git" || rel == "corpus" || rel == "node_modules" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		if strings.HasPrefix(rel, "rt/") || strings.HasPrefix(rel, "oracle/") {
			return nil // runtime and oracle code never sees an appjar.Entry
		}
		for _, rule := range forbidden {
			if !rule.pattern.MatchString(text) {
				continue
			}
			ok := false
			for _, allowed := range rule.allowed {
				ok = ok || allowed == rel
			}
			if !ok {
				t.Errorf("%s reads %s: ask appjar.ClassIssue or OrdinaryClass instead", rel, rule.pattern)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
