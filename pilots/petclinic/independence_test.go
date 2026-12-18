// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package petclinic_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A second application alone would miss a special case that still runs
// for the first. Also guard the implementation boundaries against fixture
// names, physical schema literals and a surviving pilot template.
func TestNoFixtureInGenerator(t *testing.T) {
	for _, root := range []string{"../../cmd/jago/jpa.go", "../../internal/gen/jpa.go", "../../internal/build/jpa.go", "../../internal/jparead", "../../internal/jpawrite", "../../rt/jpa", "."} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if root == "." && d.IsDir() && (path == "catalog" || path == "orders" || path == "stock") {
				return filepath.SkipDir
			}
			if d.IsDir() || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			ext := filepath.Ext(path)
			if ext != ".go" && ext != ".java" && ext != ".sh" && ext != ".tmpl" {
				return nil
			}
			if root == "." {
				t.Errorf("pilot still contains generator source: %s", path)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, name := range []string{"petclinic", "vetrepository", "specialties", "vetlist", "/vets", "first_name", "sample.library", "album", "musicians", "catalog_no", "stage_name", "sample.orders", "ticketservice", "ticket_id", "/counts", "/owners", "/oups", "ownercontroller", "vetcontroller", "findowners", "ticketcontroller", "sample.stock", "stockservice", "stockcontroller", "/items", "absorb"} {
				if strings.Contains(strings.ToLower(string(data)), name) {
					t.Errorf("%s depends on %q", path, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
