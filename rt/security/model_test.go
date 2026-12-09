// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/packs"
)

var qualified = regexp.MustCompile(`security\.([A-Z][A-Za-z0-9_]*)`)

// TestModelMatchesPack checks packs/models/spring-security.yaml against
// this package's source: every Go name a template mentions exists, and
// every bare method name is a method of the type's Go type. A model
// entry that names nothing would only fail when a service is converted.
func TestModelMatchesPack(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	top := map[string]bool{}
	methods := map[string]map[string]bool{} // type -> method names
	embeds := map[string][]string{}
	for _, f := range pkgs["security"].Files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					top[d.Name.Name] = true
					continue
				}
				recv := d.Recv.List[0].Type
				if star, ok := recv.(*ast.StarExpr); ok {
					recv = star.X
				}
				if id, ok := recv.(*ast.Ident); ok {
					if methods[id.Name] == nil {
						methods[id.Name] = map[string]bool{}
					}
					methods[id.Name][d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						top[s.Name.Name] = true
						switch typ := s.Type.(type) {
						case *ast.StructType:
							for _, field := range typ.Fields.List {
								if len(field.Names) == 0 {
									if id, ok := field.Type.(*ast.Ident); ok {
										embeds[s.Name.Name] = append(embeds[s.Name.Name], id.Name)
									}
									if sel, ok := field.Type.(*ast.SelectorExpr); ok {
										// A class of rt/java: its constructors are inherited.
										embeds[s.Name.Name] = append(embeds[s.Name.Name], "java."+sel.Sel.Name)
									}
								}
							}
						case *ast.InterfaceType:
							if methods[s.Name.Name] == nil {
								methods[s.Name.Name] = map[string]bool{}
							}
							for _, m := range typ.Methods.List {
								for _, n := range m.Names {
									methods[s.Name.Name][n.Name] = true
								}
							}
						}
					case *ast.ValueSpec:
						for _, n := range s.Names {
							top[n.Name] = true
						}
					}
				}
			}
		}
	}
	var hasMethod func(typ, name string) bool
	hasMethod = func(typ, name string) bool {
		if methods[typ][name] {
			return true
		}
		// A throwable of rt/java brings Throwable's constructors.
		if strings.HasPrefix(typ, "java.") {
			return name == "Init0" || name == "InitM" || name == "InitMC" || name == "InitC"
		}
		// Abstract in Java: the application's subclass declares it.
		if typ == "OncePerRequestFilter" && name == "DoFilterInternal" {
			return true
		}
		for _, e := range embeds[typ] {
			if hasMethod(e, name) {
				return true
			}
		}
		return false
	}

	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	types, members := 0, 0
	for name, mt := range model.Types {
		if model.Pack[name] != "spring-security" {
			continue
		}
		types++
		goType := strings.TrimPrefix(strings.TrimPrefix(mt.Go, "*"), "security.")
		for _, m := range qualified.FindAllStringSubmatch(mt.Go, -1) {
			if !top[m[1]] {
				t.Errorf("%s: Go type %s: security.%s does not exist", name, mt.Go, m[1])
			}
		}
		for member, mm := range mt.Members {
			members++
			if mm.Go == "" {
				t.Errorf("%s %s: no Go template", name, member)
				continue
			}
			if regexp.MustCompile(`^[A-Z][A-Za-z0-9_]*$`).MatchString(mm.Go) {
				// A bare name: a method of the type (or a constructor's Init).
				if !hasMethod(goType, mm.Go) {
					t.Errorf("%s %s: %s has no method %s", name, member, mt.Go, mm.Go)
				}
				continue
			}
			for _, m := range qualified.FindAllStringSubmatch(mm.Go, -1) {
				if !top[m[1]] {
					t.Errorf("%s %s: security.%s does not exist", name, member, m[1])
				}
			}
			for _, m := range regexp.MustCompile(`\$recv\.([A-Z][A-Za-z0-9_]*)`).FindAllStringSubmatch(mm.Go, -1) {
				if !hasMethod(goType, m[1]) {
					t.Errorf("%s %s: %s has no method %s", name, member, mt.Go, m[1])
				}
			}
		}
	}
	for typ, bean := range model.Beans {
		if !strings.Contains(bean.Go, "security.") && !strings.Contains(bean.GoType, "security.") {
			continue
		}
		for _, m := range qualified.FindAllStringSubmatch(bean.Go+" "+bean.GoType, -1) {
			if !top[m[1]] {
				t.Errorf("bean %s: security.%s does not exist", typ, m[1])
			}
		}
	}
	for class, expr := range model.Conditions {
		for _, m := range qualified.FindAllStringSubmatch(expr, -1) {
			if !top[m[1]] {
				t.Errorf("condition %s: security.%s does not exist", class, m[1])
			}
		}
	}
	if types == 0 {
		t.Fatal("no spring-security types in the model")
	}
	t.Logf("%d modelled types, %d members", types, members)
}
