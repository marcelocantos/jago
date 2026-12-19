// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package frontend

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSourcesBehindDirectoryLinksAreCompiled: the build identity hashes
// what is behind a linked source directory, so javac must be given it
// too (🎯T25 review): one traversal for both. A source root that is
// itself a link is the same case.
func TestSourcesBehindDirectoryLinksAreCompiled(t *testing.T) {
	dir := t.TempDir()
	write := func(p, body string) {
		p = filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, name string) {
		if err := os.Symlink(filepath.Join(dir, target), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	write("src/shop/Order.java", "package shop; public class Order {}")
	write("shared/Money.java", "package money; public class Money {}")
	write("rooted/shop/Line.java", "package shop; public class Line {}")
	link("shared", "src/money")
	link("rooted", "linkedroot")

	out := filepath.Join(dir, "trees")
	_, err := Export(&Args{SourceRoots: []string{filepath.Join(dir, "src"), filepath.Join(dir, "linkedroot")}, OutDir: out, WorkDir: filepath.Join(dir, "work")})
	if err != nil {
		t.Fatal(err)
	}
	units, err := Load(out)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, u := range units {
		got[u.Class] = true
	}
	for _, want := range []string{"shop/Order", "money/Money", "shop/Line"} {
		if !got[want] {
			t.Errorf("%s was not compiled and exported: %v", want, got)
		}
	}
}
