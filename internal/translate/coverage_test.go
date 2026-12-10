// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/packs"
)

// Default-deny by evidence (D58). A JDK member stays in the model files
// only when
//
//   - gen: a generator exercised it (a method whose body resolved it ran,
//     with Args.Cover) and agreed with the JVM on every seed; or
//   - case: a hand-recorded differential case uses it and either it takes
//     no arguments, or no generator family claims its type (scope.txt of
//     each family), so there is nothing a generator would add; or
//   - case25: a Java 22 to 25 case uses it (API a generator recorded on
//     JDK 21 cannot reach; testdata/gen/case25-uses.txt); or
//   - sam: a functional interface's abstract method, which is the
//     interface's representation (D75); or
//   - pack: a runtime pack's model probe or code needs it and no generator
//     covers it yet (testdata/gen/pack-uses.txt, each line with the pack
//     and the reason): kept so the pack keeps building, and named in the
//     report for the architect.
//
// Every other member is removed from the model, so that its use is an
// unmodelled-member diagnostic. TestJDKCoverage computes the table
// (packs/models/jdk-coverage.tsv) and fails when the committed one is
// stale or when a modelled member has no justification. With
// JAGO_WRITE_COVERAGE=1 it writes the table and, in
// testdata/gen/prune.txt (not committed), the members to remove from the
// model files; the test fails while any remain (D75 says how the 293
// were removed).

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

// noArgs is a member with nothing to generate: a field or constant, or
// a method with no parameters.
func noArgs(key string) bool {
	key = strings.TrimPrefix(key, "lambda:")
	i := strings.IndexByte(key, '(')
	return i < 0 || strings.HasPrefix(key[i:], "()")
}

// familyScopes reads scope.txt of each family: the model types (or
// "type.member-prefix") the family's generator answers for.
func familyScopes(t testing.TB, families []string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, f := range families {
		data, err := os.ReadFile(filepath.Join("testdata", "gen", f, "scope.txt"))
		if err != nil {
			continue
		}
		for _, l := range strings.Split(string(data), "\n") {
			l = strings.TrimSpace(l)
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			out[f] = append(out[f], l)
		}
	}
	return out
}

func inScope(scopes map[string][]string, m memberRef) bool {
	for _, lines := range scopes {
		for _, l := range lines {
			if l == m.typ || strings.HasPrefix(m.String(), l) && strings.Contains(l, ".") {
				return true
			}
		}
	}
	return false
}

// packUses reads testdata/gen/pack-uses.txt: "<member> <pack> <reason>".
func packUses(t testing.TB) map[string]string {
	t.Helper()
	out := map[string]string{}
	data, err := os.ReadFile(filepath.Join("testdata", "gen", "pack-uses.txt"))
	if err != nil {
		return out
	}
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		if len(f) >= 2 {
			out[f[0]] = f[1]
		}
	}
	return out
}

// recentCaseUses is the members the Java 22 to 25 cases use. With
// JAGO_JAVA25_HOME set it translates them (compiled by that JDK) and
// checks, or with JAGO_WRITE_COVERAGE=1 writes, the committed list
// testdata/gen/case25-uses.txt; without it, it reads the list.
func recentCaseUses(t *testing.T, work string) map[memberRef][]string {
	t.Helper()
	file := filepath.Join("testdata", "gen", "case25-uses.txt")
	out := map[memberRef][]string{}
	var lines []string
	if home, ok := jdkFor(25); ok && os.Getenv(java25EnvVar) != "" {
		pm, err := packs.LoadModel()
		if err != nil {
			t.Fatal(err)
		}
		loadTestPack(t, pm)
		groups, rels := releaseGroups("cases", caseNames(t))
		for _, rel := range rels {
			if rel <= baseRelease {
				continue
			}
			m := exportCorpusAt(t, filepath.Join(work, fmt.Sprint("recent", rel)), groups[rel], home, fmt.Sprint(rel))
			for _, name := range groups[rel] {
				res, err := Translate(&Args{Model: m, Packs: pm, Module: testModule, RuntimeOverlay: testOverlay(), Classes: classesOf(m, "cases/"+name)})
				if err != nil {
					t.Fatal(err)
				}
				for _, uses := range res.Uses {
					for _, u := range uses {
						lines = append(lines, u+" "+name)
					}
				}
			}
		}
		sort.Strings(lines)
		lines = slices.Compact(lines)
		text := "# Generated by TestJDKCoverage with JAGO_JAVA25_HOME: the JDK members the Java 22 to 25 cases use.\n" + strings.Join(lines, "\n") + "\n"
		if os.Getenv("JAGO_WRITE_COVERAGE") == "1" {
			if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		} else if old, _ := os.ReadFile(file); string(old) != text {
			t.Errorf("%s is stale: run with JAGO_JAVA25_HOME and JAGO_WRITE_COVERAGE=1", file)
		}
	} else {
		data, _ := os.ReadFile(file)
		for _, l := range strings.Split(string(data), "\n") {
			if l != "" && !strings.HasPrefix(l, "#") {
				lines = append(lines, l)
			}
		}
	}
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) != 2 {
			continue
		}
		i := strings.IndexByte(f[0], '.')
		ref := memberRef{f[0][:i], f[0][i+1:]}
		out[ref] = appendOnce(out[ref], f[1])
	}
	return out
}

func TestJDKCoverage(t *testing.T) {
	if os.Getenv("JAGO_GEN") != "" || os.Getenv("JAGO_CASE") != "" {
		t.Skip("the coverage table needs every generator and every case")
	}
	families := genFamilyNames(t)
	var cases []string
	for _, n := range caseNames(t) {
		if caseRelease("cases", n) == baseRelease {
			cases = append(cases, n)
		}
	}
	work := t.TempDir()
	root := filepath.Join(work, "mod")
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	writeModule(t, root)
	m := exportGen(t, work, families, cases)

	// What each generator exercised and whether it agreed.
	byGen := map[memberRef][]string{}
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
		bin := filepath.Join(work, "bin-"+fam)
		if out, err := goCmd(root, "build", "-o", bin, "./gen/"+fam).CombinedOutput(); err != nil {
			t.Errorf("%s: build: %v\n%s", fam, err, out)
			continue
		}
		ran := map[string]bool{}
		agreed := true
		for _, s := range genSeeds(t, fam) {
			want := readTrace(t, filepath.Join("testdata", "gen", fam, "trace-"+s.seed+".txt.gz"))
			cov := filepath.Join(work, "cover-"+fam+"-"+s.seed)
			cmd := exec.Command(bin, s.seed, s.ops)
			cmd.Env = append(os.Environ(), "JAGO_COVER_OUT="+cov)
			var stdout bytes.Buffer
			cmd.Stdout = &stdout
			_ = cmd.Run()
			if _, _, _, _, bad := firstDivergence(want, stdout.Bytes()); bad {
				agreed = false
			}
			if f, err := os.Open(cov); err == nil {
				sc := bufio.NewScanner(f)
				for sc.Scan() {
					ran[sc.Text()] = true
				}
				f.Close()
			}
		}
		if !agreed {
			t.Errorf("%s: the generator disagrees with the JVM (TestGenerators says where); it covers nothing", fam)
			continue
		}
		for meth, uses := range res.Uses {
			if !ran[meth] {
				continue
			}
			for _, u := range uses {
				i := strings.IndexByte(u, '.')
				ref := memberRef{u[:i], u[i+1:]}
				byGen[ref] = appendOnce(byGen[ref], fam)
			}
		}
	}
	// What each case uses.
	byCase := map[memberRef][]string{}
	for _, name := range cases {
		res, err := Translate(&Args{Model: m, Packs: pm, Module: testModule, RuntimeOverlay: testOverlay(), Classes: classesOf(m, "cases/"+name)})
		if err != nil {
			t.Fatal(err)
		}
		for _, uses := range res.Uses {
			for _, u := range uses {
				i := strings.IndexByte(u, '.')
				ref := memberRef{u[:i], u[i+1:]}
				byCase[ref] = appendOnce(byCase[ref], name)
			}
		}
	}
	scopes := familyScopes(t, families)
	packed := packUses(t)
	recent := recentCaseUses(t, work)

	var table strings.Builder
	table.WriteString("# Generated by TestJDKCoverage (internal/translate/coverage_test.go); do not edit.\n")
	table.WriteString("# member\tkept by\tevidence\n")
	var prune []string
	counts := map[string]int{}
	for _, ref := range modelMembers(pm) {
		var by, ev string
		switch {
		case len(byGen[ref]) > 0:
			by, ev = "gen", strings.Join(byGen[ref], ",")
		case len(byCase[ref]) > 0 && noArgs(ref.key):
			by, ev = "case-noargs", first3(byCase[ref])
		case len(byCase[ref]) > 0 && !inScope(scopes, ref):
			by, ev = "case", first3(byCase[ref])
		case len(recent[ref]) > 0:
			// The Java 22 to 25 API: a generator recorded on JDK 21 cannot
			// exercise it, so its case is the evidence.
			by, ev = "case25", first3(recent[ref])
		case packed[ref.String()] != "":
			by, ev = "pack", packed[ref.String()]
		case strings.HasPrefix(pm.Types[ref.typ].Members[ref.key].Go, "$recv("):
			// A functional interface's abstract method is the interface's
			// Go representation (a func value): it goes with the type, not
			// on its own (D75).
			by, ev = "sam", "the interface's representation"
		default:
			by = "REMOVE"
			prune = append(prune, ref.String())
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
	old, _ := os.ReadFile(coverageTable)
	if string(old) != table.String() {
		t.Errorf("%s is not what the generators and cases show now: run with JAGO_WRITE_COVERAGE=1", coverageTable)
	}
	if len(prune) > 0 {
		show := prune
		if len(show) > 40 {
			show = show[:40]
		}
		t.Errorf("%d modelled JDK members have no evidence (default-deny, D58); remove them or cover them:\n%s", len(prune), strings.Join(show, "\n"))
	}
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
