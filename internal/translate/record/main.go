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
//	GOWORK=off go run ./internal/translate/record -on25      # JDK 21 cases, run on JDK 25, compared
//
// A case is recorded on the JDK of its release. The base release is 21:
// $JAGO_JAVA_HOME if set, else `/usr/libexec/java_home -v 21`; the
// recorder refuses a JDK of another major version, because the corpus
// is the JDK 21 oracle. A case that needs a newer release has a file
// release.txt (the number, 25 for Java 22 to 25 features) and is
// recorded on $JAGO_JAVA25_HOME with --release <n>; without that
// variable those cases are skipped, with a message. Each class file is
// compiled with -g, as application builds are, so the JVM's
// NullPointerException messages name local variables.
//
// -on25 changes nothing on disk. It compiles the release-21 cases with
// JDK 21's javac, runs the classes on the JVM of $JAGO_JAVA25_HOME and
// prints each case whose standard output or exit status differs from
// the recorded one: the findings of a JDK 21 against JDK 25 comparison.
package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/child"
)

const (
	baseRelease = 21
	home25Var   = "JAGO_JAVA25_HOME"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}

// jdkHome is a JDK home with its tools.
type jdkHome struct{ dir string }

func (h jdkHome) tool(name string) string { return filepath.Join(h.dir, "bin", name) }

func (h jdkHome) major() (int, string, error) {
	out, err := child.Command(h.tool("java"), "-version").CombinedOutput()
	if err != nil {
		return 0, "", fmt.Errorf("%s -version: %w", h.tool("java"), err)
	}
	line := firstLine(string(out))
	m := regexp.MustCompile(`version "(\d+)`).FindStringSubmatch(line)
	if m == nil {
		return 0, line, fmt.Errorf("cannot read the version from %q", line)
	}
	n, _ := strconv.Atoi(m[1])
	return n, line, nil
}

// baseJDK finds the JDK 21 the base cases are recorded on.
func baseJDK() (jdkHome, error) {
	var cands []string
	if h := os.Getenv("JAGO_JAVA_HOME"); h != "" {
		cands = append(cands, h)
	}
	if out, err := child.Command("/usr/libexec/java_home", "-v", strconv.Itoa(baseRelease)).Output(); err == nil {
		cands = append(cands, strings.TrimSpace(string(out)))
	}
	if h := os.Getenv("JAVA_HOME"); h != "" {
		cands = append(cands, h)
	}
	var last error
	for _, c := range cands {
		h := jdkHome{c}
		n, line, err := h.major()
		if err != nil {
			last = err
			continue
		}
		if n == baseRelease {
			return h, nil
		}
		last = fmt.Errorf("%s is %s, not JDK %d", c, strings.TrimSpace(line), baseRelease)
	}
	if last == nil {
		last = fmt.Errorf("no JDK %d found: set JAGO_JAVA_HOME to one", baseRelease)
	}
	return jdkHome{}, last
}

func home25() (jdkHome, bool, error) {
	d := os.Getenv(home25Var)
	if d == "" {
		return jdkHome{}, false, nil
	}
	h := jdkHome{d}
	n, _, err := h.major()
	if err != nil {
		return h, true, err
	}
	if n < 25 {
		return h, true, fmt.Errorf("%s=%s is JDK %d, not 25 or later", home25Var, d, n)
	}
	return h, true, nil
}

func run(args []string) error {
	on25 := false
	gen, genCheck := false, false
	var only []string
	for _, a := range args {
		switch a {
		case "-on25":
			on25 = true
		case "-gen":
			gen = true
		case "-gen-check":
			gen, genCheck = true, true
		default:
			only = append(only, a)
		}
	}
	dir, err := testdata()
	if err != nil {
		return err
	}
	if gen {
		return recordGenerators(dir, only, genCheck)
	}
	casesDir := filepath.Join(dir, "cases")
	entries, err := os.ReadDir(casesDir)
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, n := range only {
		want[n] = true
	}
	groups := map[int][]string{}
	var rels []int
	for _, e := range entries {
		if !e.IsDir() || (len(want) > 0 && !want[e.Name()]) {
			continue
		}
		rel := caseRelease(filepath.Join(casesDir, e.Name()))
		if _, ok := groups[rel]; !ok {
			rels = append(rels, rel)
		}
		groups[rel] = append(groups[rel], e.Name())
	}
	sort.Ints(rels)
	if len(rels) == 0 {
		return fmt.Errorf("no cases under %s match %v", casesDir, only)
	}
	base, err := baseJDK()
	if err != nil && (len(groups[baseRelease]) > 0 || on25) {
		return err
	}
	if on25 {
		h25, ok, err := home25()
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("-on25 needs %s", home25Var)
		}
		return compareOn25(dir, base, h25, groups[baseRelease])
	}
	for _, rel := range rels {
		names := groups[rel]
		sort.Strings(names)
		h := base
		if rel > baseRelease {
			h25, ok, err := home25()
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintf(os.Stderr, "skipping %d case(s) that need Java %d (set %s): %s\n", len(names), rel, home25Var, strings.Join(names, " "))
				continue
			}
			h = h25
		}
		if err := recordGroup(dir, h, rel, names); err != nil {
			return err
		}
	}
	return nil
}

// caseRelease reads release.txt of a case directory; 21 when absent.
func caseRelease(dir string) int {
	data, err := os.ReadFile(filepath.Join(dir, "release.txt"))
	if err != nil {
		return baseRelease
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || n < baseRelease {
		return baseRelease
	}
	return n
}

func javaFiles(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".java") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// compile builds the fake framework and the named cases with the
// JDK's javac and returns the class directories.
func compile(dir string, h jdkHome, rel int, names []string, work string) (classes, lib string, err error) {
	lib = filepath.Join(work, "fakepack")
	rflag := []string{"--release", strconv.Itoa(rel)}
	if src := javaFiles(filepath.Join(dir, "fakepack", "java")); len(src) > 0 {
		argv := append(append([]string{"-g", "-parameters", "-nowarn"}, rflag...), "-d", lib)
		if out, err := child.Command(h.tool("javac"), append(argv, src...)...).CombinedOutput(); err != nil {
			return "", "", fmt.Errorf("javac (fakepack): %w\n%s", err, out)
		}
	}
	var sources []string
	for _, n := range names {
		sources = append(sources, javaFiles(filepath.Join(dir, "cases", n))...)
	}
	classes = filepath.Join(work, "classes")
	argv := append(append([]string{"-g", "-parameters", "-encoding", "UTF-8", "-nowarn"}, rflag...), "-cp", lib, "-d", classes)
	if out, err := child.Command(h.tool("javac"), append(argv, sources...)...).CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("javac: %w\n%s", err, out)
	}
	return classes, lib, nil
}

// exec runs one case's Main on a JVM and returns its output.
func execCase(dir string, h jdkHome, classes, lib, name string) (stdout []byte, exit int, err error) {
	mainClass := "cases." + name + ".Main"
	if data, err := os.ReadFile(filepath.Join(dir, "cases", name, "mainclass.txt")); err == nil {
		// A compact source file: the class of the unnamed package its
		// file names (the launcher accepts an instance main).
		mainClass = strings.TrimSpace(string(data))
	}
	cmd := child.Command(h.tool("java"), "-cp", classes+string(os.PathListSeparator)+lib, mainClass)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	// A fixed zone and locale: the defaults are the host's.
	cmd.Env = append(os.Environ(), "TZ=UTC", "JAVA_TOOL_OPTIONS=-Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dstdout.encoding=UTF-8")
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			return nil, 0, err
		}
		exit = ee.ExitCode()
	}
	return so.Bytes(), exit, nil
}

func recordGroup(dir string, h jdkHome, rel int, names []string) error {
	_, line, err := h.major()
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "recording %d case(s) for Java %d with %s", len(names), rel, line)
	work, err := os.MkdirTemp("", "jago-record-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	classes, lib, err := compile(dir, h, rel, names, work)
	if err != nil {
		return err
	}
	casesDir := filepath.Join(dir, "cases")
	changed := 0
	for _, n := range names {
		stdout, exit, err := execCase(dir, h, classes, lib, n)
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		caseDir := filepath.Join(casesDir, n)
		if update(filepath.Join(caseDir, "expected.txt"), stdout) {
			changed++
			fmt.Fprintf(os.Stderr, "  %s: expected.txt written (%d bytes)\n", n, len(stdout))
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

// compareOn25 compiles the release-21 cases with JDK 21 and runs the
// classes on the JVM of JDK 25: only the runtime differs.
func compareOn25(dir string, base, h25 jdkHome, names []string) error {
	sort.Strings(names)
	_, l21, _ := base.major()
	_, l25, _ := h25.major()
	fmt.Fprintf(os.Stderr, "compiling %d cases with %srunning on %s", len(names), l21, l25)
	work, err := os.MkdirTemp("", "jago-record25-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	classes, lib, err := compile(dir, base, baseRelease, names, work)
	if err != nil {
		return err
	}
	differ := 0
	for _, n := range names {
		stdout, exit, err := execCase(dir, h25, classes, lib, n)
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		caseDir := filepath.Join(dir, "cases", n)
		wantOut, _ := os.ReadFile(filepath.Join(caseDir, "expected.txt"))
		wantExit := 0
		if data, err := os.ReadFile(filepath.Join(caseDir, "expected.exit")); err == nil {
			wantExit, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		}
		if bytes.Equal(stdout, wantOut) && exit == wantExit {
			fmt.Printf("same    %s\n", n)
			continue
		}
		differ++
		fmt.Printf("DIFFERS %s (exit %d, recorded %d)\n", n, exit, wantExit)
		w, g := strings.Split(string(wantOut), "\n"), strings.Split(string(stdout), "\n")
		shown := 0
		for i := 0; i < len(w) || i < len(g); i++ {
			var a, b string
			if i < len(w) {
				a = w[i]
			}
			if i < len(g) {
				b = g[i]
			}
			if a != b {
				fmt.Printf("    line %d:\n      jdk21: %q\n      jdk25: %q\n", i+1, a, b)
				if shown++; shown >= 6 {
					break
				}
			}
		}
	}
	fmt.Printf("%d cases, %d differ\n", len(names), differ)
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
