// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/packs"
)

// TestNameCollisions holds the translator to never emitting Go that does
// not compile because a name it generates meets a Java name (round 3: an
// application interface whose method is named f met the lambda adapter's
// field f). The identifiers are not a list somebody thought of: they are
// every identifier-shaped word in the string literals of this package's
// emitters, which is where every generated name is spelt, with the
// suffixes the encoding appends. A Java program uses each of them as a
// static field, a static method, an instance field, an instance method
// (overridden), the method of a functional interface with a lambda, a
// local variable, a captured local, an enum constant and a nested class;
// the program is translated, built and run, and its output compared with
// the JVM's.
func TestNameCollisions(t *testing.T) {
	overlap(t)
	if _, err := jdk.Home(); err != nil {
		t.Skipf("needs a JDK: %v", err)
	}
	names, bases := collisionNames(t)
	t.Logf("%d identifiers from the emitters' literals, %d with the suffixes", len(bases), len(names))
	work := t.TempDir()
	src := filepath.Join(work, "src")
	pkgDir := filepath.Join(src, "cases", "namegen")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, body := range collisionProgram(names, bases) {
		if err := os.WriteFile(filepath.Join(pkgDir, file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	trees := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{src}, OutDir: trees, WorkDir: filepath.Join(work, "javac"), Release: fmt.Sprint(baseRelease)})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Unresolved) > 0 {
		t.Fatalf("javac left expressions unresolved: %v", sum.Unresolved)
	}
	java, err := jdk.Tool("java")
	if err != nil {
		t.Fatal(err)
	}
	jvm, err := child.Command(java, "-cp", filepath.Join(work, "javac", "classes"), "cases.namegen.Main").CombinedOutput()
	if err != nil {
		t.Fatalf("the JVM run failed: %v\n%s", err, jvm)
	}
	units, err := frontend.Load(trees)
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(filepath.Join(work, "javac", "classes"), nil)
	if err != nil {
		t.Fatal(err)
	}
	m := model.Build(app, units)
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(work, "mod")
	if keep := os.Getenv("JAGO_KEEP"); keep != "" {
		root = keep
		os.RemoveAll(root)
	}
	writeModule(t, root)
	res := emitCase(t, m, pm, root, "namegen")
	if len(res.Diagnostics) > 0 {
		var b strings.Builder
		for i, d := range res.Diagnostics {
			if i == 20 {
				fmt.Fprintf(&b, "... and %d more\n", len(res.Diagnostics)-20)
				break
			}
			b.WriteString(d.String() + "\n")
		}
		t.Fatalf("the program does not translate cleanly:\n%s", b.String())
	}
	bin := filepath.Join(work, "namegen")
	if out, err := goCmd(root, "build", "-o", bin, "./cases/namegen").CombinedOutput(); err != nil {
		t.Fatalf("the generated Go does not build:\n%s", tail(string(out)))
	}
	var stdout, stderr bytes.Buffer
	cmd := child.Command(bin)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("the Go run failed: %v\n%s", err, tail(stderr.String()))
	}
	if stdout.String() != string(jvm) {
		t.Fatalf("output differs from the JVM's:\n%s", diffText(string(jvm), stdout.String()))
	}
}

// javaReserved are the words a Java identifier cannot be, and the
// contextual ones that cannot name some of the declarations below.
var javaReserved = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`abstract assert boolean break byte case catch char class const continue
		default do double else enum extends final finally float for goto if implements import instanceof int
		interface long native new package private protected public return short static strictfp super switch
		synchronized this throw throws transient try void volatile while true false null _ var yield record
		sealed permits when non exports module open opens provides requires to transitive uses with
		Main System String Object Integer Math Zq1 Zq2 Zq3 Zq4 Zq5 Zq6 Zq7 New Op ZqLocal zqS zqT zqR zqF Fn at y o x a v f cast ref get all sum rec sum2 params Zq8 Zq9 RuntimeException`) {
		javaReserved[w] = true
	}
}

// collisionNames are the identifiers of the emitters' string literals,
// with the suffixes the encoding appends to Java names.
func collisionNames(t *testing.T) (names, bases []string) {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	word := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	kind := regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)+$`) // tree kinds: compared, never emitted
	seen := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			if bl, ok := n.(*ast.BasicLit); ok && bl.Kind == token.STRING {
				s, err := strconv.Unquote(bl.Value)
				if err != nil {
					return true
				}
				for _, w := range word.FindAllString(s, -1) {
					if !kind.MatchString(w) {
						seen[w] = true
					}
				}
			}
			return true
		})
	}
	for w := range seen {
		if !javaReserved[w] && strings.Trim(w, "_") != "" {
			bases = append(bases, w)
		}
		for _, v := range []string{w, w + "_", w + "_f", w + "_ref", w + "_2", "cap_" + w} {
			if javaReserved[v] || strings.Trim(v, "_") == "" {
				continue
			}
			names = append(names, v)
		}
	}
	sort.Strings(names)
	sort.Strings(bases)
	return dedupStrings(names), dedupStrings(bases)
}

func dedupStrings(s []string) []string {
	var out []string
	for i, x := range s {
		if i == 0 || s[i-1] != x {
			out = append(out, x)
		}
	}
	return out
}

// collisionProgram is the Java program (file name to source) that uses
// each name in every role. It prints sums the JVM and the Go must agree
// on. Bodies are cut into chunks: a JVM method holds 64 KiB of code and
// 255 parameter slots (a lambda's captures).
func collisionProgram(names, bases []string) map[string]string {
	files := map[string]string{}
	head := "package cases.namegen;\n\n"
	const chunk = 150
	var b strings.Builder
	// sums writes static methods sum0, sum1, ... each over a chunk of the
	// names, and sum() adding them.
	sums := func(kw, name string, line func(i int, n string) string) {
		k := 0
		for lo := 0; lo < len(names); lo += chunk {
			fmt.Fprintf(&b, "    %slong %s%d() {\n        long zqS = 0;\n", kw, name, k)
			for i := lo; i < lo+chunk && i < len(names); i++ {
				b.WriteString("        " + line(i, names[i]) + "\n")
			}
			b.WriteString("        return zqS;\n    }\n")
			k++
		}
		fmt.Fprintf(&b, "    %slong %s() {\n        return 0", kw, name)
		for i := 0; i < k; i++ {
			fmt.Fprintf(&b, " + %s%d()", name, i)
		}
		b.WriteString(";\n    }\n")
	}

	// Static fields and static methods of one class; nested classes of
	// another (a nested class and a field of one name would make the name
	// ambiguous to javac), each with static members whose composite Go
	// names meet the first class's.
	b.WriteString(head + "class Zq1 {\n")
	for i, n := range names {
		fmt.Fprintf(&b, "    static int %s = %d;\n    static int %s(int a) { return a + %d; }\n", n, i+1, n, i)
	}
	sums("static ", "sum", func(i int, n string) string { return fmt.Sprintf("zqS += %s + %s(%d);", n, n, i%7) })
	b.WriteString("}\n")
	files["Zq1.java"] = b.String()

	// Class files are named by the class: on a file system that ignores
	// case, two nested classes whose names differ only in case collide.
	var nested []string
	folded := map[string]bool{}
	for _, n := range bases {
		if !folded[strings.ToLower(n)] {
			folded[strings.ToLower(n)] = true
			nested = append(nested, n)
		}
	}
	b.Reset()
	b.WriteString(head + "class Zq6 {\n")
	for i, n := range nested {
		fmt.Fprintf(&b, "    static class %s { static int cast = %d; static int ref() { return %d; } int v = %d; int f(int a) { return a + v; } }\n", n, i, i*2, i)
	}
	saved := names
	names = nested
	sums("static ", "sum", func(i int, n string) string {
		return fmt.Sprintf("zqS += %s.cast + %s.ref() + new %s().f(%d);", n, n, n, i%5)
	})
	names = saved
	b.WriteString("}\n")
	files["Zq6.java"] = b.String()

	// Instance fields and methods, overridden in a subclass.
	b.Reset()
	b.WriteString(head + "class Zq2 {\n")
	for i, n := range names {
		fmt.Fprintf(&b, "    int %s = %d;\n    int %s(int a) { return a * 2 + %s; }\n", n, i, n, n)
	}
	sums("", "sum", func(i int, n string) string { return fmt.Sprintf("zqS += this.%s + %s(%d);", n, n, i%3) })
	b.WriteString("}\n")
	files["Zq2.java"] = b.String()

	b.Reset()
	b.WriteString(head + "class Zq3 extends Zq2 {\n")
	for _, n := range names {
		fmt.Fprintf(&b, "    @Override int %s(int a) { return super.%s(a) + 1; }\n", n, n)
	}
	b.WriteString("}\n")
	files["Zq3.java"] = b.String()

	// A functional interface per name, used through a lambda; a class
	// per thousand names keeps each constant pool under 65,536 entries.
	b.Reset()
	b.WriteString(head + "class Zq4 {\n    static long sum() {\n        return 0")
	for lo := 0; lo < len(bases); lo += 1000 {
		fmt.Fprintf(&b, " + Zq4p%d.sum()", lo/1000)
	}
	b.WriteString(";\n    }\n}\n")
	files["Zq4.java"] = b.String()
	for lo := 0; lo < len(bases); lo += 1000 {
		saved := names
		names = bases[lo:min(lo+1000, len(bases))]
		b.Reset()
		fmt.Fprintf(&b, "%sclass Zq4p%d {\n", head, lo/1000)
		for i, n := range names {
			fmt.Fprintf(&b, "    interface I%d { int %s(int x); default int d%d() { return %s(%d); } }\n", i, n, i, n, i)
		}
		sums("static ", "sum", func(i int, n string) string {
			return fmt.Sprintf("{ I%d o = %s -> %s + %d; zqS += o.%s(%d) + o.d%d(); }", i, n, n, i%11, n, i%13, i)
		})
		b.WriteString("}\n")
		files[fmt.Sprintf("Zq4p%d.java", lo/1000)] = b.String()
		names = saved
	}

	// Locals, captured by a lambda and a local class whose fields are
	// named as the encoding names captures.
	b.Reset()
	b.WriteString(head + "class Zq5 {\n    interface Op { long get(); }\n")
	k := 0
	for lo := 0; lo < len(names); lo += chunk {
		part := names[lo:min(lo+chunk, len(names))]
		fmt.Fprintf(&b, "    static long sum%d() {\n        long zqS = 0;\n", k)
		for i, n := range part {
			fmt.Fprintf(&b, "        int %s = %d;\n", n, lo+i+3)
		}
		b.WriteString("        class ZqLocal {\n")
		for i, n := range part {
			fmt.Fprintf(&b, "            int cap_%s = %d;\n", n, i)
		}
		b.WriteString("            long all() {\n                long zqT = 0;\n")
		for _, n := range part {
			fmt.Fprintf(&b, "                zqT += %s + cap_%s;\n", n, n)
		}
		b.WriteString("                return zqT;\n            }\n        }\n")
		b.WriteString("        Op op = () -> {\n            long zqT = 0;\n")
		for _, n := range part {
			fmt.Fprintf(&b, "            zqT += %s;\n", n)
		}
		b.WriteString("            return zqT;\n        };\n        zqS += new ZqLocal().all() + op.get();\n        return zqS;\n    }\n")
		k++
	}
	b.WriteString("    static long sum() {\n        return 0")
	for i := 0; i < k; i++ {
		fmt.Fprintf(&b, " + sum%d()", i)
	}
	b.WriteString(";\n    }\n}\n")
	files["Zq5.java"] = b.String()

	// Enum constants (an enum's initialiser is one method: at most about
	// 1,500 constants fit).
	consts := names
	if len(consts) > 1200 {
		consts = consts[:1200]
	}
	b.Reset()
	b.WriteString(head + "enum Zq7 {\n    ")
	b.WriteString(strings.Join(consts, ", "))
	b.WriteString(";\n    static long sum() {\n        long zqS = 0;\n        for (Zq7 e : values()) zqS += e.ordinal() * 31L + e.name().length();\n        return zqS + valueOf(\"" + consts[len(consts)/2] + "\").ordinal();\n    }\n}\n")
	files["Zq7.java"] = b.String()

	// A class named New whose static methods meet the constructors'
	// New_X names.
	b.Reset()
	b.WriteString(head + "class New {\n")
	for _, c := range []string{"Zq1", "Zq2", "Zq3", "Main"} {
		fmt.Fprintf(&b, "    static int %s() { return %d; }\n", c, len(c))
	}
	b.WriteString("}\n")
	files["New.java"] = b.String()

	// Parameters, loop variables, labels, catch parameters, lambda
	// parameters and record components.
	b.Reset()
	b.WriteString(head + "class Zq8 {\n    interface Fn { int at(int y); }\n")
	k = 0
	for lo := 0; lo < len(names); lo += 100 {
		part := names[lo:min(lo+100, len(names))]
		var ps []string
		for _, n := range part {
			ps = append(ps, "int "+n)
		}
		fmt.Fprintf(&b, "    static long p%d(%s) {\n        long zqS = 0;\n", k, strings.Join(ps, ", "))
		for _, n := range part {
			fmt.Fprintf(&b, "        zqS += %s;\n", n)
		}
		b.WriteString("        return zqS;\n    }\n")
		k++
	}
	sums("static ", "sum2", func(i int, n string) string {
		return fmt.Sprintf("{ long zqR = 0; %s: for (int %s = 0; %s < 3; %s++) { if (%s == 2) break %s; zqR += %s + %d; } "+
			"try { throw new RuntimeException(\"%s\"); } catch (RuntimeException %s) { zqR += %s.getMessage().length(); } "+
			"Fn zqF = %s -> %s * 2; zqS += zqR + zqF.at(%d); }", n, n, n, n, n, n, n, i%9, n, n, n, n, n, i%4)
	})
	b.WriteString("    static long params() {\n        return 0")
	for i := 0; i < k; i++ {
		lo := i * 100
		cnt := min(100, len(names)-lo)
		var as []string
		for j := 0; j < cnt; j++ {
			as = append(as, strconv.Itoa((lo+j)%17))
		}
		fmt.Fprintf(&b, " + p%d(%s)", i, strings.Join(as, ", "))
	}
	b.WriteString(";\n    }\n")
	var comps []string
	for _, n := range bases {
		switch n {
		case "clone", "finalize", "getClass", "hashCode", "notify", "notifyAll", "toString", "wait":
			continue
		}
		comps = append(comps, n)
	}
	for i, n := range comps {
		fmt.Fprintf(&b, "    record R%d(int %s) {}\n", i, n)
	}
	saved = names
	names = comps
	sums("static ", "rec", func(i int, n string) string { return fmt.Sprintf("zqS += new R%d(%d).%s();", i, i%23, n) })
	names = saved
	b.WriteString("}\n")
	files["Zq8.java"] = b.String()

	// Top-level classes named by the identifiers (those that would not
	// hide a java.lang type the program names, and one per name that
	// differs only in case).
	var tops []string
	for _, f := range []string{"main", "new", "zq1", "zq2", "zq3", "zq4", "zq5", "zq6", "zq7", "zq8", "zq9", "zq4p0", "zq4p1", "zq4p2", "zq4p3", "zq4p4", "zq4p5"} {
		folded[f+"#top"] = true
	}
	for _, n := range nested {
		switch n {
		case "RuntimeException", "Override", "Record", "Enum", "Comparable", "Long", "StringBuilder":
			continue
		}
		if !folded[strings.ToLower(n)+"#top"] {
			folded[strings.ToLower(n)+"#top"] = true
			tops = append(tops, n)
		}
	}
	for i, n := range tops {
		files[n+".java"] = fmt.Sprintf("%sclass %s {\n    static int cast = %d;\n    static int ref() { return %d; }\n    int f(int a) { return a + cast; }\n}\n", head, n, i, i*3)
	}
	b.Reset()
	b.WriteString(head + "class Zq9 {\n")
	saved = names
	names = tops
	sums("static ", "sum", func(i int, n string) string {
		return fmt.Sprintf("zqS += %s.cast + %s.ref() + new %s().f(%d);", n, n, n, i%6)
	})
	names = saved
	b.WriteString("}\n")
	files["Zq9.java"] = b.String()

	files["Main.java"] = head + `public class Main {
    public static void main(String[] args) {
        System.out.println("static " + Zq1.sum());
        System.out.println("nested " + Zq6.sum());
        System.out.println("instance " + new Zq2().sum() + " " + new Zq3().sum());
        System.out.println("lambda " + Zq4.sum());
        System.out.println("local " + Zq5.sum());
        System.out.println("enum " + Zq7.sum());
        System.out.println("new " + (New.Zq1() + New.Zq2() + New.Zq3() + New.Main()));
        System.out.println("params " + Zq8.params() + " " + Zq8.sum2() + " " + Zq8.rec());
        System.out.println("top " + Zq9.sum());
    }
}
`
	return files
}
