// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/packs"
)

// The JDK generators. Each directory under testdata/gen (but common)
// is one family of the JDK library that rt/java re-implements: a Java
// program gen.<family>.Main that, from a seed and a count, performs
// that many operations on the real JDK classes and prints a trace
// (testdata/gen/common/Out.java), the seeds it runs with (seeds.txt),
// and the traces the JVM printed (trace-<seed>.txt.gz, written by
// `record -gen`, never by hand) with their digests (DIGESTS).
//
// TestGenerators translates each program, builds it, runs it with each
// seed and compares its trace with the JVM's line by line, reporting
// the first divergence and the operation that caused it. It does not
// run the JVM.
//
//	JAGO_GEN=regexp   only the matching families
//	JAGO_KEEP=dir     keep the generated module

// genSeedTimeout bounds one seed's run of a translated generator
// (JAGO_GEN_TIMEOUT, a Go duration, overrides it).
var genSeedTimeout = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("JAGO_GEN_TIMEOUT")); err == nil {
		return d
	}
	return 3 * time.Minute
}()

// appFrames keeps the frames of a goroutine dump that are in the
// translated program or the runtime.
func appFrames(dump string) string {
	var b strings.Builder
	n := 0
	for _, l := range strings.Split(dump, "\n") {
		if (strings.Contains(l, "/app.") || strings.Contains(l, "rt/java.")) && n < 30 {
			b.WriteString(l + "\n")
			n++
		}
	}
	return b.String()
}

func genFamilyNames(t testing.TB) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("testdata", "gen"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var filter *regexp.Regexp
	if f := os.Getenv("JAGO_GEN"); f != "" {
		filter = regexp.MustCompile(f)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "common" || (filter != nil && !filter.MatchString(e.Name())) {
			continue
		}
		if _, err := os.Stat(filepath.Join("testdata", "gen", e.Name(), "seeds.txt")); err != nil {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

// exportGen runs the front end over the generators and the corpus
// cases named (for the coverage table) in one javac run.
func exportGen(t testing.TB, work string, families, cases []string) *model.Model {
	t.Helper()
	src := filepath.Join(work, "src")
	copyTree(t, filepath.Join("testdata", "gen", "common"), filepath.Join(src, "gen", "common"), ".java")
	for _, f := range families {
		copyTree(t, filepath.Join("testdata", "gen", f), filepath.Join(src, "gen", f), ".java")
	}
	for _, n := range cases {
		copyTree(t, filepath.Join("testdata", "cases", n), filepath.Join(src, "cases", n), ".java")
	}
	var cp []string
	if len(cases) > 0 {
		if jar := fakePackJar(t, work); jar != "" {
			cp = append(cp, jar)
		}
	}
	out := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{src}, Classpath: cp, OutDir: out, WorkDir: filepath.Join(work, "javac"), Release: fmt.Sprint(baseRelease)})
	if err != nil {
		t.Fatal(err)
	}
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

// translateGen translates one family (and the common helpers) into
// root/gen/<family> with a main that passes its arguments on.
func translateGen(t testing.TB, m *model.Model, pm *packs.Model, root, family string) *Result {
	t.Helper()
	classes := append(classesOf(m, "gen/"+family), classesOf(m, "gen/common")...)
	args := &Args{Model: m, Packs: pm, Module: testModule, Classes: classes}
	res, err := Translate(args)
	if err != nil {
		t.Fatalf("%s: %v", family, err)
	}
	writeGenPackage(t, res, root, family)
	return res
}

// writeGenPackage writes a translated generator and its entry point.
func writeGenPackage(t testing.TB, res *Result, root, family string) {
	t.Helper()
	dir := filepath.Join(root, "gen", family)
	if err := os.MkdirAll(filepath.Join(dir, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, src := range res.Files {
		if err := os.WriteFile(filepath.Join(dir, "app", file), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mainCls := "gen/" + family + "/Main"
	sym, ok := res.Symbols.Methods[mainCls+".main([Ljava/lang/String;)V"]
	if !ok {
		t.Fatalf("%s: no main(String[]) among the emitted methods", family)
	}
	var callArgs []string
	if sym.Thread {
		callArgs = append(callArgs, "th")
	}
	callArgs = append(callArgs, "args")
	entry := "package app\n\nimport \"" + testModule + "/rt/java\"\n\n" +
		"// JagoMain runs the translated main method as the java launcher would.\nfunc JagoMain(args []string) {\n\tjava.RunMainThread(func(th *java.Thread) { " + sym.GoName + "(" + strings.Join(callArgs, ", ") + ") })\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "app", "zz_entry.go"), []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
	main := "package main\n\nimport (\n\t\"os\"\n\n\tapp \"" + testModule + "/gen/" + family + "/app\"\n)\n\nfunc main() { app.JagoMain(os.Args[1:]) }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
}

type genSeed struct{ seed, ops string }

// genTraceDir is where a family's seeds and traces are:
// testdata/gen/<family>, or <JAGO_GEN_TRACES>/<family> for an
// exploratory run against traces that are not committed.
func genTraceDir(family string) string {
	if alt := os.Getenv("JAGO_GEN_TRACES"); alt != "" {
		return filepath.Join(alt, family)
	}
	return filepath.Join("testdata", "gen", family)
}

func genSeeds(t testing.TB, family string) []genSeed {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(genTraceDir(family), "seeds.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var out []genSeed
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		if len(f) != 2 {
			t.Fatalf("%s/seeds.txt: %q", family, l)
		}
		out = append(out, genSeed{f[0], f[1]})
	}
	return out
}

func readTrace(t testing.TB, path string) []byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("no recorded trace (run `go run ./internal/translate/record -gen`): %v", err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// firstDivergence finds the first line where got leaves want and the
// operation line ("#n ...") that line belongs to.
func firstDivergence(want, got []byte) (line int, op, w, g string, ok bool) {
	ws := bufio.NewScanner(bytes.NewReader(want))
	ws.Buffer(make([]byte, 1<<20), 1<<26)
	gs := bufio.NewScanner(bytes.NewReader(got))
	gs.Buffer(make([]byte, 1<<20), 1<<26)
	for n := 1; ; n++ {
		wok, gok := ws.Scan(), gs.Scan()
		if !wok && !gok {
			return 0, "", "", "", false
		}
		w, g = "<end of trace>", "<end of trace>"
		if wok {
			w = ws.Text()
		}
		if gok {
			g = gs.Text()
		}
		if w != g || wok != gok {
			return n, op, w, g, true
		}
		if strings.HasPrefix(w, "#") {
			op = w
		}
	}
}

// opBlocks splits a trace into its operations: a block is an operation's
// "#n ..." line and the lines under it, keyed by the "#n" prefix.
func opBlocks(b []byte) (order []string, blocks map[string][]string) {
	blocks = map[string][]string{}
	key := ""
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			key = line
			if i := strings.IndexByte(line, ' '); i > 0 {
				key = line[:i]
			}
			order = append(order, key)
		}
		blocks[key] = append(blocks[key], line)
	}
	return order, blocks
}

// allDivergences lists every operation whose lines differ from the JVM's,
// for JAGO_GEN_ALL: the first divergence of a seed hides the ones after
// it, and a count of them is what says whether a change made matters
// better or worse.
func allDivergences(want, got []byte) (differ []string, total int) {
	order, wb := opBlocks(want)
	_, gb := opBlocks(got)
	total = len(order)
	for _, k := range order {
		w, g := wb[k], gb[k]
		bad := len(w) != len(g)
		for i := 0; !bad && i < len(w); i++ {
			bad = w[i] != g[i]
		}
		if !bad {
			continue
		}
		show := func(l []string) string {
			if len(l) == 0 {
				return "<missing>"
			}
			return strings.Join(l, " / ")
		}
		differ = append(differ, fmt.Sprintf("%s ; jvm: %s ; go: %s", w[0], trunc(show(w[1:]), 300), trunc(show(g[min(1, len(g)):]), 300)))
	}
	return differ, total
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

func TestGenerators(t *testing.T) {
	families := genFamilyNames(t)
	if len(families) == 0 {
		t.Skip("no generator families selected")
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
	writeModule(t, root)
	m := exportGen(t, work, families, nil)
	results := map[string]*Result{}
	for _, fam := range families {
		results[fam] = translateGen(t, m, pm, root, fam)
	}
	bin := filepath.Join(work, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	buildErr := map[string]string{}
	for _, fam := range families {
		if out, err := goCmd(root, "build", "-o", filepath.Join(bin, fam), "./gen/"+fam).CombinedOutput(); err != nil {
			buildErr[fam] = string(out)
		}
	}
	for _, fam := range families {
		fam := fam
		t.Run(fam, func(t *testing.T) {
			res := results[fam]
			if len(res.Diagnostics) > 0 {
				var b strings.Builder
				for _, d := range res.Diagnostics {
					b.WriteString(d.String() + "\n")
				}
				t.Fatalf("the generator does not translate cleanly: every member it exercises must be modelled and every construct encoded:\n%s", b.String())
			}
			if msg, bad := buildErr[fam]; bad {
				t.Fatalf("the generated Go does not build:\n%s", msg)
			}
			for _, s := range genSeeds(t, fam) {
				want := readTrace(t, filepath.Join(genTraceDir(fam), "trace-"+s.seed+".txt.gz"))
				cmd := exec.Command(filepath.Join(bin, fam), s.seed, s.ops)
				var stdout, stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				// A translated program that runs far longer than the JVM did
				// is stopped with SIGQUIT, whose goroutine dump names the
				// operation it was in.
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				timer := time.AfterFunc(genSeedTimeout, func() { _ = cmd.Process.Signal(syscall.SIGQUIT) })
				runErr := cmd.Wait()
				if !timer.Stop() {
					// What it printed may already have left the JVM's trace.
					out := stdout.Bytes()
					if n, op, w, g, bad := firstDivergence(want, out); bad && n <= bytes.Count(out, []byte("\n")) {
						t.Errorf("seed %s: the trace leaves the JVM's at line %d, in operation\n  %s\n  jvm: %q\n  go:  %q\n(and then ran past %v)", s.seed, n, op, w, g, genSeedTimeout)
						continue
					}
					t.Errorf("seed %s: still running after %v; where it was:\n%s", s.seed, genSeedTimeout, appFrames(stderr.String()))
					continue
				}
				if os.Getenv("JAGO_GEN_ALL") != "" {
					differ, total := allDivergences(want, stdout.Bytes())
					t.Logf("seed %s: %d of %d operations differ from the JVM's", s.seed, len(differ), total)
					for _, d := range differ {
						t.Logf("seed %s: differs: %s", s.seed, d)
					}
					continue
				}
				if n, op, w, g, bad := firstDivergence(want, stdout.Bytes()); bad {
					t.Errorf("seed %s: the trace leaves the JVM's at line %d, in operation\n  %s\n  jvm: %q\n  go:  %q\nstderr:\n%s", s.seed, n, op, w, g, tail(stderr.String()))
					continue
				}
				if runErr != nil {
					t.Errorf("seed %s: %v\nstderr:\n%s", s.seed, runErr, tail(stderr.String()))
				}
				t.Logf("seed %s: %d lines agree", s.seed, bytes.Count(want, []byte("\n")))
			}
		})
	}
}
