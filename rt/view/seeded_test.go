// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
)

// The 24 source faults the T29.7.2 maker ran against this package
// (review notes: they were not in the tree). Each must make the
// package tests fail. The child run skips this test so it cannot
// recurse.
var seededFaults = []struct {
	name, file, old, new string
}{
	{"esc: th:text written unescaped", "render.go", "s = escapeHTML(s)\n\t\t\tel.body = &s", "el.body = &s"},
	{"esc: [[...]] written unescaped", "render.go", "r.out.WriteString(escapeHTML(s))", "r.out.WriteString(s)"},
	{"esc: th:field value unescaped", "forms.go", `tag.set("value", springEscape(b.text))`, `tag.set("value", b.text)`},
	{"esc: th:field with Thymeleaf's escaping", "forms.go", `tag.set("value", springEscape(b.text))`, `tag.set("value", escapeHTML(b.text))`},
	{"esc: th:errors unescaped", "forms.go", "msgs[i] = escapeHTML(msgs[i])", "msgs[i] = msgs[i]"},
	{"date: th:field ignores the pattern", "forms.go", "b.text, err = formatDate(v, pattern)", `b.text, err = formatDate(v, "dd/MM/yyyy")`},
	{"date: #temporals ignores the pattern", "forms.go", "return formatDate(d, pattern)", `return formatDate(d, "dd-MM-yyyy"+pattern[:0])`},
	{"paging: previous link off by one", "expr.go", "if n := a - b; n", "if n := a - b - 1; n"},
	{"paging: page list one short", "forms.go", "for i := from; i <= to; i++", "for i := from; i < to; i++"},
	{"paging: > read as >=", "expr.go", "return a > b, nil", "return a >= b, nil"},
	{"errors: lastName shows firstName's", "model.go", "if e.r.Errors[i].Field == field {", `if e.r.Errors[i].Field == field || field == "lastName" && e.r.Errors[i].Field == "firstName" {`},
	{"errors: every message under each field", "forms.go", "msgs, err := errs.Messages(field)", "msgs, err := errs.AllMessages()"},
	{"errors: #fields.hasErrors answers for any field", "forms.go", "return errs != nil && errs.HasFieldErrors(field), err", "return errs != nil && errs.HasErrors(), err"},
	{"minimized: body written, tag left closed", "render.go", "opened := n.selfClose && el.body != nil", "opened := false"},
	{"minimized: trailing space dropped", "render.go", "r.out.WriteString(n.trail)\n", "if !opened {\n\t\t\tr.out.WriteString(n.trail)\n\t\t}\n"},
	{"minimized: written ' />'", "render.go", `r.out.WriteString("/>")`, `r.out.WriteString(" />")`},
	{"each: thead spaced", "render.go", `"tfoot": true,`, `"tfoot": true, "thead": true,`},
	{"each: no whitespace between rows", "render.go", "r.out.WriteString(space)", "_ = space"},
	{"field: rejected value ignored", "forms.go", "if shown, err = value(rejected); err != nil {", "if _, err = value(rejected); err != nil {"},
	{"field: template variable allowed", "forms.go", "if sel.local {", "if false && sel.local {"},
	{"select: nothing selected", "forms.go", "selected, err := b.selects(candidate)\n", "selected, err := false, error(nil)\n\t_ = candidate\n"},
	{"select: compared with the text only", "forms.go", "return v.String() == candidate || b.printed == candidate, nil", "return false, nil"},
	{"binding failure shows the property", "forms.go", "b.text = v\n", "_ = v\n"},
	{"events: a difference is accepted", "events.go", "if a != b {", "if a != b && false {"},
}

func TestSeededFaultsCaught(t *testing.T) {
	if len(seededFaults) != 24 {
		t.Fatalf("want 24 seeded faults, got %d", len(seededFaults))
	}
	for _, f := range seededFaults {
		t.Run(f.name, func(t *testing.T) {
			src, err := os.ReadFile(f.file)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(src), f.old); n != 1 {
				t.Fatalf("lost fault location: %q appears %d times in %s", f.old, n, f.file)
			}
			dir := t.TempDir()
			if err := copyViewPackage(dir); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module m\n\ngo 1.24\n"), 0600); err != nil {
				t.Fatal(err)
			}
			mut := strings.Replace(string(src), f.old, f.new, 1)
			if err := os.WriteFile(filepath.Join(dir, f.file), []byte(mut), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := child.Command("go", "test", "-count=1", "-skip", "^TestSeededFaultsCaught$", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOWORK=off")
			out, err := cmd.CombinedOutput()
			text := string(out)
			if err == nil {
				t.Fatalf("fault survived:\n%s", out)
			}
			if strings.Contains(text, "[build failed]") || strings.Contains(text, "[setup failed]") || strings.Contains(text, "go.mod file not found") {
				t.Fatalf("fault did not compile:\n%s", out)
			}
			if !strings.Contains(text, "FAIL") {
				t.Fatalf("fault run failed without a test failure:\n%s", out)
			}
		})
	}
}

func copyViewPackage(dest string) error {
	return filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		// This file is left out: its one test is the one the copy skips,
		// and it imports internal/child, which module m cannot.
		if path == "." || path == "seeded_test.go" {
			return nil
		}
		target := filepath.Join(dest, path)
		if info.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0600)
	})
}
