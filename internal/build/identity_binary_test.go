// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
)

// TestEditedConverterHasAnotherBuildIdentity is the check on the real
// binary: copy the converter's sources, make one edit, go build jago,
// run jago build on the seeded application and read the identity it
// prints. An edit to anything the binary is compiled from, Go or
// embedded file, gives another identity; a rebuild of unchanged sources,
// and an edit to a test, do not. The log is the table.
//
// The builds use -trimpath: the binary then carries no source path, so
// nothing but what it embeds can tell the copies apart, and the copies
// share Go's build cache.
func TestEditedConverterHasAnotherBuildIdentity(t *testing.T) {
	t.Parallel()
	seedApp(t)
	_, dir := manifest(t, seed.jar, "")
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cmd := child.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--",
		"go.mod", "go.sum", "*.go", "cmd", "internal", "packs", "rt")
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	var files []string
	for _, f := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		top, _, nested := strings.Cut(f, "/")
		if strings.Contains(f, "/testdata/") || nested && !slices.Contains([]string{"cmd", "internal", "packs", "rt"}, top) {
			continue
		}
		files = append(files, f)
	}
	var identityOf func(t *testing.T, src, bin string) string
	identityOfBuild := func(t *testing.T, src, edited string) string {
		t.Helper()
		for _, f := range files {
			data, err := os.ReadFile(filepath.Join(repo, f))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			if f == edited {
				comment := "//"
				if strings.HasSuffix(f, ".yaml") {
					comment = "#"
				}
				data = append(data, "\n"+comment+" an edit\n"...)
			}
			put(t, filepath.Join(src, f), string(data))
		}
		if edited != "" && !slices.Contains(files, edited) {
			t.Fatalf("%s is not among the converter's files", edited)
		}
		bin := filepath.Join(src, "jago.bin")
		build := child.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", bin, "./cmd/jago")
		build.Dir = src
		build.Env = append(os.Environ(), "GOWORK=off")
		if data, err := build.CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, data)
		}
		// No decisions yet: jago build names the build and stops with its
		// open questions (exit 3).
		return identityOf(t, src, bin)
	}
	identityOf = func(t *testing.T, src, bin string) string {
		t.Helper()
		run := child.Command(bin, "build", "-work", filepath.Join(src, "work"), "-o", filepath.Join(src, "out"), filepath.Join(dir, "jago.yaml"))
		data, _ := run.CombinedOutput()
		id := regexp.MustCompile(`jago: build identity ([0-9a-f]{64})`).FindSubmatch(data)
		if id == nil || run.ProcessState.ExitCode() != 3 {
			t.Fatalf("jago build: exit %d\n%.4000s", run.ProcessState.ExitCode(), data)
		}
		return string(id[1])
	}

	pristine := t.TempDir()
	base := identityOfBuild(t, pristine, "")
	t.Logf("| %-52s | %s | %s |", "unchanged sources", base[:16], "")
	// The identity is the running binary's: sources edited beside it
	// after it was built are not in it.
	put(t, filepath.Join(pristine, "internal", "gen", "emit.go"), "package gen\n")
	after := identityOf(t, pristine, filepath.Join(pristine, "jago.bin"))
	t.Logf("| %-52s | %s | %v |", "sources on disk replaced after the build", after[:16], map[bool]string{true: "same identity", false: "another identity"}[after == base])
	if after != base {
		t.Errorf("an edit on disk changed what a built binary says: %s, was %s", after, base)
	}
	for _, c := range []struct {
		edit    string
		another bool
	}{
		{"", false},
		{"internal/build/identity_test.go", false},
		{"internal/model/model.go", true},
		{"internal/frontend/frontend.go", true},
		{"internal/frontend/java/jago/frontend/ExportPlugin.java", true},
		{"internal/spring/scan.go", true},
		{"internal/closure/closure.go", true},
		{"internal/gen/support/web.go.tmpl", true},
		{"internal/gen/emit.go", true},
		{"internal/translate/translate.go", true},
		{"internal/witness/java/jago/witness/Witness.java", true},
		{"internal/cut/java/jago/cut/KafkaCut.java", true},
		{"cmd/jago/buildcmd.go", true},
		{"rt/web/app.go", true},
		{"packs/participants.yaml", true},
	} {
		name := c.edit
		if name == "" {
			name = "unchanged sources, built again"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			id := identityOfBuild(t, t.TempDir(), c.edit)
			verdict := "same identity"
			if id != base {
				verdict = "another identity"
			}
			t.Logf("| %-52s | %s | %-16s |", name, id[:16], verdict)
			if (id != base) != c.another {
				t.Errorf("edit to %s: identity %s, unchanged sources %s", name, id, base)
			}
		})
	}
}
