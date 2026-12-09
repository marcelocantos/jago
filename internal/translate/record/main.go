// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command record runs the differential cases of internal/translate on
// the real JVM and writes what each printed: testdata/cases/<name>/
// expected.txt (standard output) and, when the program did not exit
// with status 0, expected.exit. These files are the oracle the
// translator is held to; they are never written by hand.
//
//	GOWORK=off go run ./internal/translate/record            # every case
//	GOWORK=off go run ./internal/translate/record name ...   # these cases
//
// The JDK is the one internal/jdk finds (JAGO_JAVA_HOME, JAVA_HOME,
// then macOS's java_home); the corpus is recorded on Temurin 21. The
// cases are compiled with -g, as application builds are, so the JVM's
// NullPointerException messages name local variables.
package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/jdk"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}

func run(only []string) error {
	dir, err := testdata()
	if err != nil {
		return err
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		return err
	}
	java, err := jdk.Tool("java")
	if err != nil {
		return err
	}
	version, err := exec.Command(java, "-version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("java -version: %w", err)
	}
	fmt.Fprintf(os.Stderr, "recording with %s", firstLine(string(version)))

	casesDir := filepath.Join(dir, "cases")
	entries, err := os.ReadDir(casesDir)
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, n := range only {
		want[n] = true
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && (len(want) == 0 || want[e.Name()]) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return fmt.Errorf("no cases under %s match %v", casesDir, only)
	}

	work, err := os.MkdirTemp("", "jago-record-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	// The fake framework is compiled first and put on the class path,
	// as a dependency jar would be.
	javaFiles := func(root string) []string {
		var out []string
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".java") {
				out = append(out, p)
			}
			return nil
		})
		return out
	}
	lib := filepath.Join(work, "fakepack")
	if src := javaFiles(filepath.Join(dir, "fakepack", "java")); len(src) > 0 {
		argv := append([]string{"-g", "-parameters", "-nowarn", "-d", lib}, src...)
		if out, err := exec.Command(javac, argv...).CombinedOutput(); err != nil {
			return fmt.Errorf("javac (fakepack): %w\n%s", err, out)
		}
	}
	var sources []string
	for _, n := range names {
		sources = append(sources, javaFiles(filepath.Join(casesDir, n))...)
	}
	classes := filepath.Join(work, "classes")
	argv := append([]string{"-g", "-parameters", "-encoding", "UTF-8", "-nowarn", "-cp", lib, "-d", classes}, sources...)
	if out, err := exec.Command(javac, argv...).CombinedOutput(); err != nil {
		return fmt.Errorf("javac: %w\n%s", err, out)
	}
	changed := 0
	for _, n := range names {
		cmd := exec.Command(java, "-cp", classes+string(os.PathListSeparator)+lib, "cases."+n+".Main")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		// A fixed zone and locale: the defaults are the host's.
		cmd.Env = append(os.Environ(), "TZ=UTC", "JAVA_TOOL_OPTIONS=-Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dstdout.encoding=UTF-8")
		exit := 0
		if err := cmd.Run(); err != nil {
			ee, ok := err.(*exec.ExitError)
			if !ok {
				return fmt.Errorf("%s: %w", n, err)
			}
			exit = ee.ExitCode()
		}
		caseDir := filepath.Join(casesDir, n)
		if update(filepath.Join(caseDir, "expected.txt"), stdout.Bytes()) {
			changed++
			fmt.Fprintf(os.Stderr, "  %s: expected.txt written (%d bytes)\n", n, stdout.Len())
		}
		exitFile := filepath.Join(caseDir, "expected.exit")
		if exit != 0 {
			update(exitFile, []byte(strconv.Itoa(exit)+"\n"))
		} else {
			_ = os.Remove(exitFile)
		}
	}
	fmt.Fprintf(os.Stderr, "%d cases recorded, %d changed\n", len(names), changed)
	return nil
}

// update writes the file when its content differs.
func update(path string, data []byte) bool {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return false
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
	return true
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i+1]
	}
	return s + "\n"
}

// testdata finds internal/translate/testdata from the repository root
// or from the package directory.
func testdata() (string, error) {
	for _, c := range []string{"internal/translate/testdata", "testdata", "../testdata"} {
		if st, err := os.Stat(filepath.Join(c, "cases")); err == nil && st.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("run from the repository root: internal/translate/testdata/cases not found")
}
