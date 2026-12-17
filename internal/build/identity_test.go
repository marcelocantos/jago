// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marcelocantos/jago/internal/decisions"
)

// TestIdentityCoversEveryOutputInput: every manifest field that changes
// the generated program changes the build identity (second review,
// finding 6). The review changed go_module; this test changes the
// binary's name and the version of one compile class-path jar, and
// checks that moving the jars to another directory (a machine's paths)
// does not.
func TestIdentityCoversEveryOutputInput(t *testing.T) {
	dir := t.TempDir()
	cp := filepath.Join(dir, "classpath.txt")
	write := func(lines string) {
		if err := os.WriteFile(cp, []byte(lines), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := func() *Manifest {
		return &Manifest{Name: "seed", GoModule: "example.com/seed", ClasspathFile: cp, Release: "17", dir: dir}
	}
	dec := &decisions.File{}
	write("/a/lib/spring-web-7.0.3.jar\n/a/lib/jackson-core-3.0.1.jar\n")
	id := Identity(base(), "test", dec)

	renamed := base()
	renamed.Name = "seed2"
	if Identity(renamed, "test", dec) == id {
		t.Error("renaming the binary left the identity unchanged")
	}

	write("/b/elsewhere/spring-web-7.0.3.jar\n/b/elsewhere/jackson-core-3.0.1.jar\n")
	if Identity(base(), "test", dec) != id {
		t.Error("the same jars at another machine's paths changed the identity")
	}

	write("/a/lib/spring-web-7.0.4.jar\n/a/lib/jackson-core-3.0.1.jar\n")
	if Identity(base(), "test", dec) == id {
		t.Error("another version of a class-path jar left the identity unchanged")
	}
}

// TestChangedDependencyChangesIdentity: two jars with the same file
// name and different bytes are different builds. The same bytes at
// another path are not. The converter digest is part of the identity
// and changes when converter source changes.
func TestChangedDependencyChangesIdentity(t *testing.T) {
	dir := t.TempDir()
	cp := filepath.Join(dir, "classpath.txt")
	lib := filepath.Join(dir, "lib")
	other := filepath.Join(dir, "elsewhere")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(lib, "spring-web-7.0.3.jar")
	if err := os.WriteFile(jar, []byte("bytes-a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cp, []byte(jar+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &Manifest{Name: "seed", GoModule: "example.com/seed", ClasspathFile: cp, Release: "17", dir: dir}
	dec := &decisions.File{}
	id := Identity(m, "test", dec)
	if ConverterDigest() == "" || len(ConverterDigest()) != 64 {
		t.Fatalf("converter digest %q", ConverterDigest())
	}

	moved := filepath.Join(other, "spring-web-7.0.3.jar")
	if err := os.WriteFile(moved, []byte("bytes-a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cp, []byte(moved+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Identity(m, "test", dec) != id {
		t.Error("the same jar bytes at another path changed the identity")
	}

	if err := os.WriteFile(jar, []byte("bytes-b"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cp, []byte(jar+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Identity(m, "test", dec) == id {
		t.Error("a dependency with the same name and different bytes left the identity unchanged")
	}

	a := t.TempDir()
	b := t.TempDir()
	writeTree := func(root, body string) {
		p := filepath.Join(root, "internal", "gen")
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "emit.go"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeTree(a, "package gen\nconst X = 1\n")
	writeTree(b, "package gen\nconst X = 2\n")
	if converterDigestAt(a) == converterDigestAt(b) {
		t.Error("a changed converter source left the converter digest unchanged")
	}
	if converterDigestAt("") == "" {
		t.Error("a binary without converter sources has no revision stand-in")
	}
}
