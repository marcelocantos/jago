// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/packs"
)

// The differential corpus. Each directory under testdata/cases holds
// a plain Java program in package <directory name> whose Main.main
// prints its results, and expected.txt: what the real JVM printed
// (written by ./record, never by hand). The test translates every
// case, builds the Go, runs it and compares standard output byte for
// byte and the exit status.
//
// The test needs a JDK for javac, which the front end runs to get
// attributed trees; it does not run the cases on the JVM.
//
//	JAGO_CASE=regex   run only the matching cases
//	JAGO_KEEP=dir     write the generated module to dir and keep it

const testModule = "jagotest"

type corpus struct {
	model *model.Model
	packs *packs.Model
	cases []string
	root  string // the generated module
}

func repoRoot(t testing.TB) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(wd, "..", "..")
}

// loadTestPack merges the fake pack used to test the generic pack
// mechanism into the model.
func loadTestPack(t testing.TB, m *packs.Model) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "fakepack", "model.yaml"))
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	var mf struct {
		Imports map[string]string          `yaml:"imports"`
		Types   map[string]packs.ModelType `yaml:"types"`
	}
	if err := yaml.Unmarshal(data, &mf); err != nil {
		t.Fatalf("testdata/fakepack/model.yaml: %v", err)
	}
	for q, p := range mf.Imports {
		m.Imports[q] = p
	}
	for name, mt := range mf.Types {
		m.Types[name] = mt
		m.Pack[name] = "fakepack"
	}
}

// testOverlay tells the translator's type check where the fake pack's
// Go side is: the differential tests copy it into the generated module
// as rt/fakepack.
func testOverlay() map[string]string {
	dir, err := filepath.Abs(filepath.Join("testdata", "fakepack", "go"))
	if err != nil {
		return nil
	}
	return map[string]string{"rt/fakepack": dir}
}

func caseNames(t testing.TB) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("testdata", "cases"))
	if err != nil {
		t.Fatal(err)
	}
	var filter *regexp.Regexp
	if f := os.Getenv("JAGO_CASE"); f != "" {
		filter = regexp.MustCompile(f)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() || (filter != nil && !filter.MatchString(e.Name())) {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

// fakePackJar compiles the fake framework and packs it as a jar: the
// cases see it as a dependency, as an application sees Spring.
func fakePackJar(t testing.TB, work string) string {
	t.Helper()
	srcDir := filepath.Join("testdata", "fakepack", "java")
	if _, err := os.Stat(srcDir); err != nil {
		return ""
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	_ = filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".java") {
			sources = append(sources, p)
		}
		return nil
	})
	classes := filepath.Join(work, "fakepack-classes")
	argv := append([]string{"-g", "-parameters", "-nowarn", "-d", classes}, sources...)
	if out, err := child.Command(javac, argv...).CombinedOutput(); err != nil {
		t.Fatalf("javac (fakepack): %v\n%s", err, out)
	}
	jar := filepath.Join(work, "fakepack.jar")
	f, err := os.Create(jar)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(classes, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(classes, p)
		w, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return jar
}

// exportCorpus runs javac with the export plugin over the cases and
// builds the model.
func exportCorpus(t testing.TB, work string, names []string) *model.Model {
	return exportCorpusAt(t, work, names, "", "")
}

// exportCorpusAt is exportCorpus with the JDK home javac comes from
// ("" keeps the one internal/jdk finds) and the --release it compiles
// for ("" lets javac choose).
func exportCorpusAt(t testing.TB, work string, names []string, home, release string) *model.Model {
	t.Helper()
	if home != "" {
		old, had := os.LookupEnv("JAGO_JAVA_HOME")
		os.Setenv("JAGO_JAVA_HOME", home)
		defer func() {
			if had {
				os.Setenv("JAGO_JAVA_HOME", old)
			} else {
				os.Unsetenv("JAGO_JAVA_HOME")
			}
		}()
	}
	if _, err := jdk.Home(); err != nil {
		t.Skipf("the translator's front end needs a JDK for javac: %v", err)
	}
	// Only the selected cases are compiled.
	src := filepath.Join(work, "src")
	for _, n := range names {
		dir := filepath.Join("testdata", "cases", n)
		if _, err := os.Stat(dir); err != nil {
			dir = filepath.Join("testdata", "refusals", n)
		}
		if _, err := os.Stat(dir); err != nil {
			// Sources that translate but whose runtime pack the
			// differential module does not carry (rt/jdbc).
			dir = filepath.Join("testdata", "modelled", n)
		}
		copyTree(t, dir, filepath.Join(src, "cases", n), ".java")
	}
	var cp []string
	if jar := fakePackJar(t, work); jar != "" {
		cp = append(cp, jar)
	}
	out := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{src}, Classpath: cp, OutDir: out, WorkDir: filepath.Join(work, "javac"), Release: release})
	if err != nil {
		t.Fatal(err)
	}
	// javac 21 leaves the (absent) type tree of `var` in a nested record
	// pattern erroneous, at line 0; the pattern variable itself is typed,
	// and that is what the translator reads. Anything else unresolved is
	// a front-end failure.
	var unresolved []string
	for _, u := range sum.Unresolved {
		if !strings.HasSuffix(u, ".java:0: no type for ERRONEOUS") {
			unresolved = append(unresolved, u)
		}
	}
	if len(unresolved) > 0 {
		t.Fatalf("javac left %d expressions unresolved: %v", len(unresolved), unresolved)
	}
	units, err := frontend.Load(out)
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(filepath.Join(work, "javac", "classes"), cp)
	if err != nil {
		t.Fatal(err)
	}
	return model.Build(app, units)
}

func copyTree(t testing.TB, from, to, suffix string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, suffix) || strings.HasSuffix(p, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// classesOf lists the model classes of one case's package.
func classesOf(m *model.Model, pkg string) []string {
	var out []string
	if main := mainClassOf(strings.TrimPrefix(pkg, "cases/")); main != "" {
		// A compact source file (Java 25) is a class of the unnamed
		// package named by its file.
		for _, n := range m.Names {
			if (n == main || strings.HasPrefix(n, main+"$")) && m.Classes[n].Tree != nil {
				out = append(out, n)
			}
		}
		return out
	}
	for _, n := range m.Names {
		if strings.HasPrefix(n, pkg+"/") && m.Classes[n].Tree != nil {
			out = append(out, n)
		}
	}
	return out
}

// mainClassOf is the internal name of the class a case or refusal
// program starts, when it is not cases/<name>/Main: mainclass.txt holds
// it. A compact source file has no package, so its class is named by
// its file in the unnamed package.
func mainClassOf(name string) string {
	for _, kind := range []string{"cases", "refusals"} {
		if data, err := os.ReadFile(filepath.Join("testdata", kind, name, "mainclass.txt")); err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

func writeModule(t testing.TB, root string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module "+testModule+"\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := repoRoot(t)
	copyTree(t, filepath.Join(repo, "rt", "java"), filepath.Join(root, "rt", "java"), ".go")
	if _, err := os.Stat(filepath.Join("testdata", "fakepack", "go")); err == nil {
		copyTree(t, filepath.Join("testdata", "fakepack", "go"), filepath.Join(root, "rt", "fakepack"), ".go")
		// The fake pack imports the runtime by this repository's module
		// path; the generated module has its own.
		rewriteImports(t, filepath.Join(root, "rt", "fakepack"))
	}
}

func rewriteImports(t testing.TB, dir string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		data = bytes.ReplaceAll(data, []byte("github.com/marcelocantos/jago/rt/"), []byte(testModule+"/rt/"))
		_ = os.WriteFile(p, data, 0o644)
	}
}

// emitCase translates one case into the module and returns the
// diagnostics.
func emitCase(t testing.TB, m *model.Model, pm *packs.Model, root, name string) *Result {
	return emitCaseCover(t, m, pm, root, name, false)
}

// emitCaseCover is emitCase with Args.Cover (TestJDKCoverage's programs).
func emitCaseCover(t testing.TB, m *model.Model, pm *packs.Model, root, name string, cover bool) *Result {
	t.Helper()
	pkg := "cases/" + name
	args := &Args{Model: m, Packs: pm, Module: testModule, RuntimeOverlay: testOverlay(), Classes: classesOf(m, pkg), Cover: cover}
	caseDir := filepath.Join("testdata", "cases", name)
	// advised.txt lists the methods a case treats as advised, one per
	// line; the proxies the generators would write are in *.go.txt
	// files next to it, copied into the app package.
	if data, err := os.ReadFile(filepath.Join(caseDir, "advised.txt")); err == nil {
		args.Advised = strings.Fields(string(data))
	}
	res, err := Translate(args)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	dir := filepath.Join(root, "cases", name)
	if err := os.MkdirAll(filepath.Join(dir, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if extras, _ := filepath.Glob(filepath.Join(caseDir, "*.go.txt")); len(extras) > 0 {
		for _, e := range extras {
			data, err := os.ReadFile(e)
			if err != nil {
				t.Fatal(err)
			}
			data = bytes.ReplaceAll(data, []byte("github.com/marcelocantos/jago/rt/"), []byte(testModule+"/rt/"))
			dst := filepath.Join(dir, "app", "zz_"+strings.TrimSuffix(filepath.Base(e), ".txt"))
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for file, src := range res.Files {
		if err := os.WriteFile(filepath.Join(dir, "app", file), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The entry point, found as the java launcher finds it (JEP 512):
	// a static main(String[]), a static main(), an instance
	// main(String[]), an instance main().
	mainCls := pkg + "/Main"
	if mc := mainClassOf(name); mc != "" {
		mainCls = mc
	}
	var sym MethodSymbol
	found := false
	var withArgs bool
	for _, cand := range []struct {
		desc     string
		static   bool
		withArgs bool
	}{{"([Ljava/lang/String;)V", true, true}, {"()V", true, false}, {"([Ljava/lang/String;)V", false, true}, {"()V", false, false}} {
		if s, ok := res.Symbols.Methods[mainCls+".main"+cand.desc]; ok && s.Static == cand.static {
			sym, found, withArgs = s, true, cand.withArgs
			break
		}
	}
	if !found {
		t.Fatalf("%s: no main method among the emitted methods of %s", name, mainCls)
	}
	// Java names are kept, so the translated main is not exported from
	// the app package: the entry point is a file in that package, as
	// the generators' glue is. The main thread's token is bound to the
	// goroutine whether or not main takes it.
	var callArgs []string
	if sym.Thread {
		callArgs = append(callArgs, "th")
	}
	if withArgs {
		callArgs = append(callArgs, "[]string{}")
	}
	call := sym.GoName + "(" + strings.Join(callArgs, ", ") + ")"
	if !sym.Static {
		ctor, ok := res.Symbols.Methods[mainCls+".<init>()V"]
		if !ok {
			t.Fatalf("%s: an instance main needs a no-argument constructor", name)
		}
		var ctorArgs string
		if ctor.Thread {
			ctorArgs = "th"
		}
		call = ctor.GoName + "(" + ctorArgs + ")." + call
	}
	entry := "package app\n\nimport \"" + testModule + "/rt/java\"\n\n" +
		"// JagoMain runs the translated main method as the java launcher would.\nfunc JagoMain() {\n\tjava.RunMainThread(func(th *java.Thread) { " + call + " })\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "app", "zz_entry.go"), []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
	main := "package main\n\nimport app \"" + testModule + "/cases/" + name + "/app\"\n\nfunc main() { app.JagoMain() }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	return res
}

// goCmd runs the go tool in a generated module under a test's temporary
// directory. -trimpath keeps that directory out of what the compiler
// records, so the runtime package, which every generated module carries a
// copy of, compiles to the same cache entry on every run; without it each
// run left about 1.6 GB of entries nothing could reuse.
func goCmd(dir string, args ...string) *child.Cmd {
	cmd := child.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod -trimpath")
	return cmd
}

// baseRelease is the Java release the corpus was recorded for. A case
// that needs a newer one has a file release.txt holding the number
// (testdata/cases/<name>/release.txt): it is recorded on that JDK and
// compiled with --release.
const baseRelease = 21

// java25EnvVar names the JDK home the cases that need Java 22 to 25 run
// on. The tests skip those cases, with a message, when it is not set.
const java25EnvVar = "JAGO_JAVA25_HOME"

// caseRelease is the Java release a case or refusal program needs.
func caseRelease(kind, name string) int {
	data, err := os.ReadFile(filepath.Join("testdata", kind, name, "release.txt"))
	if err != nil {
		return baseRelease
	}
	var n int
	if _, err := fmt.Sscan(string(data), &n); err != nil || n < baseRelease {
		return baseRelease
	}
	return n
}

// releaseGroups splits case names by the release they need.
func releaseGroups(kind string, names []string) (map[int][]string, []int) {
	groups := map[int][]string{}
	var rels []int
	for _, n := range names {
		r := caseRelease(kind, n)
		if _, ok := groups[r]; !ok {
			rels = append(rels, r)
		}
		groups[r] = append(groups[r], n)
	}
	sort.Ints(rels)
	return groups, rels
}

// Each test needs a private module directory and a stable environment.
// JAGO_KEEP reuses one directory, and exportCorpusAt changes the JDK
// environment when JAGO_JAVA25_HOME is set. Serialize in either case.
func overlap(t *testing.T) {
	t.Helper()
	if os.Getenv(java25EnvVar) == "" && os.Getenv("JAGO_KEEP") == "" {
		t.Parallel()
	}
}

// jdkFor is the JDK home the group of a release compiles with, and
// whether it is available. The base release uses the JDK internal/jdk
// finds; a newer one needs JAGO_JAVA25_HOME.
func jdkFor(release int) (home string, ok bool) {
	if release <= baseRelease {
		return "", true
	}
	home = os.Getenv(java25EnvVar)
	if home == "" {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(home, "bin", "javac")); err != nil {
		return "", false
	}
	return home, true
}

func skipNeedsJDK(release int) string {
	return fmt.Sprintf("needs Java %d: set %s to a JDK 25 home to run it (see README, \"Recording and running the Java 22 to 25 cases\")", release, java25EnvVar)
}

func TestDifferential(t *testing.T) {
	overlap(t)
	names := caseNames(t)
	if len(names) == 0 {
		t.Skip("no cases selected")
	}
	work := t.TempDir()
	root := filepath.Join(work, "mod")
	if keep := os.Getenv("JAGO_KEEP"); keep != "" {
		root = keep
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
	}
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	writeModule(t, root)

	groups, rels := releaseGroups("cases", names)
	results := map[string]*Result{}
	var runnable []string
	skipped := map[string]int{}
	for _, rel := range rels {
		home, ok := jdkFor(rel)
		if !ok {
			for _, n := range groups[rel] {
				skipped[n] = rel
			}
			continue
		}
		m := exportCorpusAt(t, filepath.Join(work, fmt.Sprintf("jdk%d", rel)), groups[rel], home, fmt.Sprint(rel))
		for _, name := range groups[rel] {
			results[name] = emitCase(t, m, pm, root, name)
			runnable = append(runnable, name)
		}
	}
	sort.Strings(runnable)
	// One build for every case; on failure, build case by case to say
	// which ones do not compile.
	bin := filepath.Join(work, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	buildErr := map[string]string{}
	if len(runnable) > 0 {
		if out, err := goCmd(root, "build", "-o", bin+string(os.PathSeparator), "./cases/...").CombinedOutput(); err != nil {
			for _, name := range runnable {
				if out2, err2 := goCmd(root, "build", "-o", filepath.Join(bin, name), "./cases/"+name).CombinedOutput(); err2 != nil {
					buildErr[name] = string(out2)
				}
			}
			if len(buildErr) == 0 {
				t.Fatalf("go build failed for the corpus but for no single case: %v\n%s", err, out)
			}
		}
	}
	for _, name := range names {
		name := name
		t.Run(name, func(t *testing.T) {
			overlap(t) // each case is its own binary
			if rel, skip := skipped[name]; skip {
				t.Skip(skipNeedsJDK(rel))
			}
			res := results[name]
			wantDiags, _ := os.ReadFile(filepath.Join("testdata", "cases", name, "diagnostics.txt"))
			var got strings.Builder
			for _, d := range res.Diagnostics {
				fmt.Fprintf(&got, "%d: %s: %s\n", d.Line, d.Kind, d.Message)
			}
			if got.String() != string(wantDiags) {
				t.Fatalf("diagnostics differ.\ngot:\n%swant:\n%s", got.String(), wantDiags)
			}
			if msg, bad := buildErr[name]; bad {
				t.Fatalf("the generated Go does not build:\n%s", msg)
			}
			want, err := os.ReadFile(filepath.Join("testdata", "cases", name, "expected.txt"))
			if err != nil {
				t.Fatalf("no recorded JVM output (run `go run ./internal/translate/record`): %v", err)
			}
			wantExit := 0
			if data, err := os.ReadFile(filepath.Join("testdata", "cases", name, "expected.exit")); err == nil {
				fmt.Sscan(string(data), &wantExit)
			}
			// A case that translates wrongly can run for ever: fib with a
			// broken map takes longer than anyone will wait.
			ctx, cancel := context.WithTimeout(t.Context(), genSeedTimeout)
			defer cancel()
			cmd := child.CommandContext(ctx, filepath.Join(bin, name))
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			runErr := cmd.Run()
			if ctx.Err() != nil {
				t.Fatalf("still running after %v (JAGO_GEN_TIMEOUT)\nstandard output:\n%s\nstderr:\n%s", genSeedTimeout, tail(stdout.String()), tail(stderr.String()))
			}
			exit := 0
			if ee, ok := runErr.(*exec.ExitError); ok {
				exit = ee.ExitCode()
			} else if runErr != nil {
				t.Fatal(runErr)
			}
			if !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("standard output differs from the JVM's.\n%s\nstderr:\n%s", diffText(string(want), stdout.String()), tail(stderr.String()))
			}
			// go.stderr, when present, is what the Go program must write
			// to standard error: it is how a case with hand-written
			// proxies shows which calls went through them.
			if wantErr, err := os.ReadFile(filepath.Join("testdata", "cases", name, "go.stderr")); err == nil && stderr.String() != string(wantErr) {
				t.Errorf("standard error differs.\ngot:\n%swant:\n%s", stderr.String(), wantErr)
			}
			if exit != wantExit {
				t.Errorf("exit status %d, the JVM's was %d\nstderr:\n%s", exit, wantExit, tail(stderr.String()))
			}
		})
	}
}

func tail(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) > 30 {
		lines = lines[:30]
	}
	return strings.Join(lines, "\n")
}

// diffText shows the first lines where two outputs differ.
func diffText(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	shown := 0
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, c string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			c = g[i]
		}
		if a == c {
			continue
		}
		fmt.Fprintf(&b, "line %d:\n  jvm: %q\n  go:  %q\n", i+1, a, c)
		if shown++; shown >= 8 {
			b.WriteString("  ...\n")
			break
		}
	}
	return b.String()
}

// TestDeterministic translates the corpus twice and requires the same
// bytes.
func TestDeterministic(t *testing.T) {
	names := caseNames(t)
	if len(names) > 12 {
		names = names[:12]
	}
	if len(names) == 0 {
		t.Skip("no cases selected")
	}
	work := t.TempDir()
	m := exportCorpus(t, work, names)
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	for _, name := range names {
		args := &Args{Model: m, Packs: pm, Module: testModule, RuntimeOverlay: testOverlay(), Classes: classesOf(m, "cases/"+name)}
		a, err := Translate(args)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ {
			b, err := Translate(args)
			if err != nil {
				t.Fatal(err)
			}
			for file, src := range a.Files {
				if !bytes.Equal(src, b.Files[file]) {
					t.Fatalf("%s: %s differs between runs", name, file)
				}
			}
			if fmt.Sprint(a.Diagnostics) != fmt.Sprint(b.Diagnostics) {
				t.Fatalf("%s: diagnostics differ between runs", name)
			}
		}
	}
}
