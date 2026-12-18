// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
)

// TestOnePropertyReader fails when code in internal/spring or cmd/jago
// reads packaged configuration anywhere but reference.go. A Spring
// property decided from the packaged files alone, or from part of the
// sources, credits what outside configuration can replace; it failed
// review four times in four places (T32, T35, T34, T33) before this
// rule. Every property read goes through Index.Property, PropertyList
// or PropertyKeys, which decide only against a reference configuration
// that rt/config.Load resolved.
//
// Outside reference.go a file may not import rt/config or a YAML
// parser, may not call appjar.IsBootConfiguration, and may not name a
// .properties, .yml or .yaml file in a string literal. A literal that
// names such a file for another reason (a message, a presence check
// that refuses) says so with "config:ok" on its line.
func TestOnePropertyReader(t *testing.T) {
	var bad []string
	for _, dir := range []string{".", "../../cmd/jago"} {
		bad = append(bad, directPropertyReads(t, dir)...)
	}
	if len(bad) != 0 {
		t.Fatalf("packaged configuration read outside reference.go; decide properties through Index.Property, PropertyList or PropertyKeys:\n%s", strings.Join(bad, "\n"))
	}
}

// TestOnePropertyReaderCatchesADirectRead seeds the read T34's
// entryProperty made and checks the rule names each part of it.
func TestOnePropertyReaderCatchesADirectRead(t *testing.T) {
	dir := t.TempDir()
	seeded := `package spring

import (
	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/internal/appjar"
)

func (c *registrationChannels) entryProperty(family string) string {
	for name, data := range c.ix.App.Resources {
		if appjar.IsBootConfiguration(name) || name == "application.yml" {
			var v any
			_ = yaml.Unmarshal(data, &v)
		}
	}
	return ""
}
`
	if err := os.WriteFile(filepath.Join(dir, "provider_entries.go"), []byte(seeded), 0o644); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(directPropertyReads(t, dir), "\n")
	for _, want := range []string{"imports gopkg.in/yaml.v3", "calls appjar.IsBootConfiguration", `names "application.yml"`} {
		if !strings.Contains(got, want) {
			t.Errorf("seeded direct read not caught (%s); the rule reported:\n%s", want, got)
		}
	}
}

func directPropertyReads(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
			name == "reference.go" && filepath.Clean(dir) == "." {
			continue
		}
		file := filepath.Join(dir, name)
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, file, data, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(data), "\n")
		report := func(pos token.Pos, what string) {
			p := fset.Position(pos)
			if strings.Contains(lines[p.Line-1], "config:ok") {
				return
			}
			bad = append(bad, p.String()+": "+what)
		}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if path == "github.com/marcelocantos/jago/rt/config" || strings.Contains(path, "yaml") {
				report(imp.Pos(), "imports "+path)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && id.Name == "appjar" && x.Sel.Name == "IsBootConfiguration" {
					report(x.Pos(), "calls appjar.IsBootConfiguration")
				}
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					break
				}
				s, err := strconv.Unquote(x.Value)
				if err != nil {
					break
				}
				if appjar.IsBootConfiguration(s) || strings.HasSuffix(s, ".properties") ||
					strings.HasSuffix(s, ".yml") || strings.HasSuffix(s, ".yaml") {
					report(x.Pos(), "names "+strconv.Quote(s))
				}
			}
			return true
		})
	}
	return bad
}
