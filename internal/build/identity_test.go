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
	t.Parallel()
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
