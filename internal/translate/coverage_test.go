// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/packs"
)

// Default-deny by evidence (D58), at the level of the operation (D82,
// round 3's ruling: "Entry into a method containing a JDK call is too weak
// a reason to admit every use of that member").
//
// Every generator and every case is translated with Args.Cover, which
// wraps each use of a modelled member (a call, a field read, a
// constructor, a lambda the runtime calls through a JDK functional
// interface, an override the runtime calls) so that the run records the
// members it used and so that one member can be mutated (rt/java
// cover.go). A member keeps its place in the model only when a program
// that uses it agrees with the JVM unmutated and disagrees with it when
// the member is mutated: skipped (the call is not made, its zero value is
// returned) or perturbed (its result changed). Then the comparison would
// fail for this mutation. This does not certify other inputs or all
// effects of the member:
//
//   - gen: a generator's seed (the family and seed are named);
//   - case: a hand-recorded differential case;
//   - case25: a Java 22 to 25 case, run when JAGO_JAVA25_HOME is set and
//     otherwise read from testdata/gen/case25-uses.txt, which that run
//     writes.
//
// Every other member is REMOVE: it is listed in testdata/gen/prune.txt
// with JAGO_WRITE_COVERAGE=1, and the test fails while any remain.
// TestJDKCoverage writes packs/models/jdk-coverage.tsv with
// JAGO_WRITE_COVERAGE=1 and otherwise fails when it is stale.

const coverageTable = "../../packs/models/jdk-coverage.tsv"

type memberRef struct{ typ, key string }

func (m memberRef) String() string { return m.typ + "." + m.key }

// modelMembers lists every member of every jdk-*.yaml type.
func modelMembers(pm *packs.Model) []memberRef {
	var out []memberRef
	for name, mt := range pm.Types {
		if !strings.HasPrefix(pm.Pack[name], "jdk-") {
			continue
		}
		for key := range mt.Members {
			out = append(out, memberRef{name, key})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

// covRun is one run of a translated program and the output the JVM gave.
type covRun struct {
	source string // "gen lists seed 3", "case boxing"
	kind   string // gen, case, case25
	bin    string
	args   []string
	want   []byte
	exit   int
	used   map[string]bool
	dur    time.Duration
}

// run runs the program, with a mutation when ref is set, and reports
// whether its output and exit status are the JVM's. It stops the program
// at the first byte that leaves the JVM's output.
func (r *covRun) run(cover, ref, mode string, limit time.Duration) (agrees bool, err error) {
	cmd := child.Command(r.bin, r.args...)
	cmd.Env = append(os.Environ(), "JAGO_COVER_OUT="+cover, "JAGO_MUTATE="+ref, "JAGO_MUTATE_MODE="+mode)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return false, err
	}
	timer := time.AfterFunc(limit, func() { _ = cmd.Kill() })
	defer timer.Stop()
	br := bufio.NewReaderSize(out, 1<<16)
	pos := 0
	same := true
	buf := make([]byte, 1<<16)
	for {
		n, rerr := br.Read(buf)
		if n > 0 {
			if pos+n > len(r.want) || !bytes.Equal(buf[:n], r.want[pos:pos+n]) {
				same = false
				_ = cmd.Kill()
				break
			}
			pos += n
		}
		if rerr != nil {
			break
		}
	}
	waitErr := cmd.Wait()
	if !same || pos != len(r.want) {
		return false, nil
	}
	exit := 0
	if ee, ok := waitErr.(*exec.ExitError); ok {
		exit = ee.ExitCode()
		if !ee.Exited() {
			return false, nil // killed: ran past the limit
		}
	} else if waitErr != nil {
		return false, waitErr
	}
	return exit == r.exit, nil
}

func readCover(path string) map[string]bool {
	out := map[string]bool{}
	data, _ := os.ReadFile(path)
	for _, l := range strings.Split(string(data), "\n") {
		if ref, ok := strings.CutPrefix(l, "use "); ok {
			out[ref] = true
		}
	}
	return out
}

func TestJDKCoverage(t *testing.T) {
	overlap(t)
	if os.Getenv("JAGO_GEN") != "" || os.Getenv("JAGO_CASE") != "" {
		t.Skip("the coverage table needs every generator and every case")
	}
	families := genFamilyNames(t)
	work := t.TempDir()
	root := filepath.Join(work, "mod")
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	writeModule(t, root)
	var runs []*covRun

	// The generators, every committed seed.
	m := exportGen(t, work, families, nil)
	// Each family is translated here and built together with the others:
	// the builds are separate go commands that share nothing.
	type genBuild struct {
		fam, bin string
		out      []byte
		err      error
	}
	var builds []*genBuild
	for _, fam := range families {
		classes := append(classesOf(m, "gen/"+fam), classesOf(m, "gen/common")...)
		res, err := Translate(&Args{Model: m, Packs: pm, Module: testModule, Classes: classes, Cover: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Diagnostics) > 0 {
			t.Errorf("%s: the generator does not translate cleanly (%d diagnostics); it covers nothing", fam, len(res.Diagnostics))
			continue
		}
		writeGenPackage(t, res, root, fam)
		builds = append(builds, &genBuild{fam: fam, bin: filepath.Join(work, "bin-"+fam)})
	}
	var built sync.WaitGroup
	for _, b := range builds {
		built.Add(1)
		go func() {
			defer built.Done()
			b.out, b.err = goCmd(root, "build", "-o", b.bin, "./gen/"+b.fam).CombinedOutput()
		}()
	}
	built.Wait()
	for _, b := range builds {
		fam, bin := b.fam, b.bin
		if b.err != nil {
			t.Errorf("%s: build: %v\n%s", fam, b.err, b.out)
			continue
		}
		for _, s := range genSeeds(t, fam) {
			runs = append(runs, &covRun{source: "gen " + fam + " seed " + s.seed, kind: "gen", bin: bin, args: []string{s.seed, s.ops},
				want: readTrace(t, filepath.Join("testdata", "gen", fam, "trace-"+s.seed+".txt.gz"))})
		}
	}

	// The cases, of every release whose JDK is at hand.
	groups, rels := releaseGroups("cases", caseNames(t))
	var caseNamesRun []string
	have25 := false
	for _, rel := range rels {
		home, ok := jdkFor(rel)
		if !ok {
			continue
		}
		if rel > baseRelease {
			have25 = true
		}
		cm := exportCorpusAt(t, filepath.Join(work, fmt.Sprintf("jdk%d", rel)), groups[rel], home, fmt.Sprint(rel))
		for _, name := range groups[rel] {
			emitCaseCover(t, cm, pm, root, name, true)
			caseNamesRun = append(caseNamesRun, name)
		}
	}
	bin := filepath.Join(work, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := goCmd(root, "build", "-o", bin+string(os.PathSeparator), "./cases/...").CombinedOutput(); err != nil {
		t.Fatalf("the cases translated with Cover do not build: %v\n%s", err, out)
	}
	for _, name := range caseNamesRun {
		want, err := os.ReadFile(filepath.Join("testdata", "cases", name, "expected.txt"))
		if err != nil {
			t.Fatal(err)
		}
		exit := 0
		if data, err := os.ReadFile(filepath.Join("testdata", "cases", name, "expected.exit")); err == nil {
			fmt.Sscan(string(data), &exit)
		}
		kind := "case"
		if caseRelease("cases", name) > baseRelease {
			kind = "case25"
		}
		runs = append(runs, &covRun{source: kind + " " + name, kind: kind, bin: filepath.Join(bin, name), want: want, exit: exit})
	}

	// Unmutated: each program agrees with the JVM, and records what it uses.
	type job struct {
		r    *covRun
		ref  string
		mode string
	}
	parallel := func(jobs []job, do func(job)) {
		ch := make(chan job)
		var wg sync.WaitGroup
		for w := 0; w < runtime.GOMAXPROCS(0); w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range ch {
					do(j)
				}
			}()
		}
		for _, j := range jobs {
			ch <- j
		}
		close(ch)
		wg.Wait()
	}
	var mu sync.Mutex
	var jobs []job
	for _, r := range runs {
		jobs = append(jobs, job{r: r})
	}
	parallel(jobs, func(j job) {
		cover := filepath.Join(work, fmt.Sprintf("cover-%p", j.r))
		start := time.Now()
		ok, err := j.r.run(cover, "", "", 10*time.Minute)
		mu.Lock()
		defer mu.Unlock()
		j.r.dur = time.Since(start)
		if err != nil || !ok {
			t.Errorf("%s: the program does not agree with the JVM unmutated (TestGenerators and TestDifferential say where); it is no evidence: %v", j.r.source, err)
			return
		}
		j.r.used = readCover(cover)
	})

	if t.Failed() {
		t.Fatal("unmutated programs failed, refusing to generate or check evidence")
	}
	users := map[string][]*covRun{}
	for _, r := range runs {
		for ref := range r.used {
			users[ref] = append(users[ref], r)
		}
	}
	if os.Getenv("JAGO_WRITE_COVERAGE") == "" {
		checkCoverageTable(t, pm, runs, work, have25, parallelRuns(func(n int, do func(int)) {
			jobs := make([]job, n)
			for i := range jobs {
				jobs[i].mode = strconv.Itoa(i)
			}
			parallel(jobs, func(j job) { i, _ := strconv.Atoi(j.mode); do(i) })
		}))
		return
	}

	// Mutated: for each member, the cheapest programs that use it, until
	// one disagrees.
	evidence := map[string]string{}
	kindOf := map[string]string{}
	var refs []string
	// Candidates in a fixed order, so that the table is the same on every
	// run: the cases (cheapest) by name, then the generators' seeds.
	rank := map[string]int{"case": 0, "case25": 1, "gen": 2}
	for ref, rs := range users {
		sort.SliceStable(rs, func(i, j int) bool {
			if rank[rs[i].kind] != rank[rs[j].kind] {
				return rank[rs[i].kind] < rank[rs[j].kind]
			}
			return rs[i].source < rs[j].source
		})
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	jobs = jobs[:0]
	for _, ref := range refs {
		jobs = append(jobs, job{ref: ref})
	}
	parallel(jobs, func(j job) {
		rs := users[j.ref]
		for i, r := range rs {
			if i >= 12 {
				break
			}
			for _, mode := range []string{"skip", "perturb"} {
				limit := max(20*time.Second, 10*r.dur)
				ok, err := r.run(filepath.Join(work, "cover-mut-"+strconv.Itoa(i)+"-"+mode+"-"+sanitize(j.ref)), j.ref, mode, limit)
				if err != nil {
					continue
				}
				if !ok {
					mu.Lock()
					evidence[j.ref] = r.source + " " + mode
					kindOf[j.ref] = r.kind
					mu.Unlock()
					return
				}
			}
		}
	})

	// The Java 22 to 25 cases: without their JDK, the evidence the last run
	// with it wrote.
	recentFile := filepath.Join("testdata", "gen", "case25-uses.txt")
	if have25 {
		var lines []string
		for ref, ev := range evidence {
			if kindOf[ref] == "case25" {
				lines = append(lines, ref+"\t"+ev)
			}
		}
		sort.Strings(lines)
		text := "# Generated by TestJDKCoverage with JAGO_JAVA25_HOME: members whose only evidence is a Java 22 to 25 case (D82).\n" + strings.Join(lines, "\n") + "\n"
		if os.Getenv("JAGO_WRITE_COVERAGE") == "1" {
			if err := os.WriteFile(recentFile, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		} else if old, _ := os.ReadFile(recentFile); string(old) != text {
			t.Errorf("%s is stale: run with JAGO_JAVA25_HOME and JAGO_WRITE_COVERAGE=1", recentFile)
		}
	} else {
		data, _ := os.ReadFile(recentFile)
		for _, l := range strings.Split(string(data), "\n") {
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			if ref, ev, ok := strings.Cut(l, "\t"); ok && evidence[ref] == "" {
				evidence[ref], kindOf[ref] = ev, "case25"
			}
		}
	}

	var table strings.Builder
	table.WriteString("# Generated by TestJDKCoverage (internal/translate/coverage_test.go); do not edit.\n")
	table.WriteString("# member\tkept by\tevidence: the program whose output changes when the member is skipped or perturbed (D82)\n")
	var prune []string
	counts := map[string]int{}
	for _, ref := range modelMembers(pm) {
		by, ev := "REMOVE", ""
		if e := evidence[ref.String()]; e != "" {
			by, ev = kindOf[ref.String()], e
		} else {
			prune = append(prune, ref.String())
			if len(users[ref.String()]) > 0 {
				ev = "used by " + users[ref.String()][0].source + ", unchanged when mutated"
			}
		}
		counts[pm.Pack[ref.typ]+" "+by]++
		fmt.Fprintf(&table, "%s\t%s\t%s\n", ref, by, ev)
	}
	var keys []string
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("%-28s %5d", k, counts[k])
	}
	if os.Getenv("JAGO_WRITE_COVERAGE") != "" {
		if err := os.WriteFile(coverageTable, []byte(table.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("testdata", "gen", "prune.txt"), []byte(strings.Join(prune, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s; %d members to remove listed in testdata/gen/prune.txt", coverageTable, len(prune))
		return
	}
}

// parallelRuns runs do(0) to do(n-1) on the test's worker pool.
type parallelRuns func(n int, do func(int))

// checkCoverageTable is TestJDKCoverage without JAGO_WRITE_COVERAGE: the
// search for evidence (up to twelve programs per member, each skipped
// and perturbed) takes most of an hour, so the check runs, for every
// member, only the program and mutation the committed table names, and
// fails unless that program uses the member, agreed unmutated (above),
// and disagrees mutated. A member without a row, or a row naming a
// member the model no longer has, fails too.
func checkCoverageTable(t *testing.T, pm *packs.Model, runs []*covRun, work string, have25 bool, par parallelRuns) {
	data, err := os.ReadFile(coverageTable)
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ ref, kind, source, mode string }
	rows := map[string]row{}
	for _, l := range strings.Split(string(data), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) != 3 {
			t.Fatalf("%s: bad row %q", coverageTable, l)
		}
		i := strings.LastIndexByte(f[2], ' ')
		if i < 0 {
			t.Errorf("%s: %s has no evidence (%s): run with JAGO_WRITE_COVERAGE=1", coverageTable, f[0], f[1])
			continue
		}
		if _, duplicate := rows[f[0]]; duplicate {
			t.Fatalf("%s: duplicate member %s", coverageTable, f[0])
		}
		source, mode := f[2][:i], f[2][i+1:]
		if mode != "skip" && mode != "perturb" {
			t.Fatalf("%s: %s has unknown mutation %q", coverageTable, f[0], mode)
		}
		if (f[1] != "case" && f[1] != "case25" && f[1] != "gen") || !strings.HasPrefix(source, f[1]+" ") {
			t.Fatalf("%s: inconsistent evidence %q", coverageTable, l)
		}
		rows[f[0]] = row{f[0], f[1], source, mode}
	}
	bySource := map[string]*covRun{}
	for _, r := range runs {
		bySource[r.source] = r
	}
	members := modelMembers(pm)
	inModel := map[string]bool{}
	var check []row
	for _, m := range members {
		inModel[m.String()] = true
		r, ok := rows[m.String()]
		switch {
		case !ok:
			t.Errorf("%s has no row in %s (D82): run with JAGO_WRITE_COVERAGE=1", m, coverageTable)
		case r.kind == "case25" && !have25:
			// Its program needs JDK 25: the last run with it vouched.
		default:
			check = append(check, r)
		}
	}
	for ref := range rows {
		if !inModel[ref] {
			t.Errorf("%s names %s, which the model no longer has: run with JAGO_WRITE_COVERAGE=1", coverageTable, ref)
		}
	}
	var mu sync.Mutex
	var bad []string
	par(len(check), func(i int) {
		r := check[i]
		prog := bySource[r.source]
		why := ""
		switch {
		case prog == nil:
			why = "its program " + r.source + " did not run"
		case !prog.used[r.ref]:
			why = r.source + " no longer uses it"
		default:
			limit := max(20*time.Second, 10*prog.dur)
			ok, err := prog.run(filepath.Join(work, "cover-check-"+strconv.Itoa(i)), r.ref, r.mode, limit)
			if err != nil {
				why = err.Error()
			} else if ok {
				why = r.source + " still agrees with the JVM when it is " + map[string]string{"skip": "skipped", "perturb": "perturbed"}[r.mode]
			}
		}
		if why != "" {
			mu.Lock()
			bad = append(bad, r.ref+": "+why)
			mu.Unlock()
		}
	})
	sort.Strings(bad)
	if len(bad) > 0 {
		show := bad
		if len(show) > 40 {
			show = show[:40]
		}
		t.Errorf("%d rows of %s are no longer evidence (D82); run with JAGO_WRITE_COVERAGE=1:\n%s", len(bad), coverageTable, strings.Join(show, "\n"))
	}
	t.Logf("%d members' evidence checked (one mutated run each), %d vouched for by the last JDK 25 run", len(check), len(members)-len(check))
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '(' || r == ')' || r == ';' || r == '[' || r == '<' || r == '>' || r == '$' {
			return '_'
		}
		return r
	}, s)
}

func appendOnce(l []string, s string) []string {
	for _, x := range l {
		if x == s {
			return l
		}
	}
	return append(l, s)
}

func first3(l []string) string {
	sort.Strings(l)
	if len(l) > 3 {
		return strings.Join(l[:3], ",") + fmt.Sprintf(",+%d", len(l)-3)
	}
	return strings.Join(l, ",")
}
