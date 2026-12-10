// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
	"gopkg.in/yaml.v3"
)

// The model probes: a Java class that uses every member of the model
// files the generator maker added (packs/models/spring-core.yaml,
// unconsumed.yaml, slf4j.yaml) is compiled against the real jars,
// translated, and the Go built against this repository's runtime. A
// model entry naming something that does not exist, or an slf4j
// template that does not compile against rt/log, fails here.

func probeClasspath(t *testing.T) []string {
	t.Helper()
	home := os.Getenv("JAGO_JAVA_HOME")
	if home == "" {
		out, err := exec.Command("/usr/libexec/java_home", "-v", "21").Output()
		if err != nil {
			t.Fatalf("the probes need a JDK 21 (set JAGO_JAVA_HOME): %v", err)
		}
		home = strings.TrimSpace(string(out))
		t.Setenv("JAGO_JAVA_HOME", home)
	}
	root := os.TempDir()
	if out, err := exec.Command("scratch-root").Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		root = strings.TrimSpace(string(out))
	}
	dir, err := os.MkdirTemp(root, "jago-gen-probetest-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	src, _ := filepath.Abs(filepath.Join("testdata", "probe"))
	cmd := exec.Command("gradle", "-q", "--no-daemon", "-p", src, "printClasspath", "-PprobeBuildDir="+filepath.Join(dir, "build"),
		"--project-cache-dir", filepath.Join(dir, "gradle-project"), "-g", filepath.Join(dir, "gradle-home"))
	cmd.Env = append(os.Environ(), "JAVA_HOME="+home)
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gradle: %v\n%s", err, data)
	}
	data, err := os.ReadFile(filepath.Join(dir, "build", "classpath.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(data))
}

type modelFile struct {
	Types map[string]any `yaml:"types"`
}

func modelTypes(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "packs", "models", name))
	if err != nil {
		t.Fatal(err)
	}
	var mf modelFile
	if err := yaml.Unmarshal(data, &mf); err != nil {
		t.Fatal(err)
	}
	var out []string
	for k := range mf.Types {
		out = append(out, strings.ReplaceAll(k, ".", "/"))
	}
	sort.Strings(out)
	return out
}

// synth writes a Java use of an annotation with every element that has
// no default given a value of its type.
type synth struct {
	app *appjar.App
	// asElement are the annotation types only usable inside another
	// annotation (an empty @Target) and the enums of the model: each is
	// given to an element of that type when one exists.
	asElement map[string]bool
	used      map[string]bool
}

func javaName(internal string) string {
	return strings.ReplaceAll(strings.ReplaceAll(internal, "/", "."), "$", ".")
}

func (s *synth) value(desc string, depth int) (string, bool) {
	return s.valueSig(desc, "", depth)
}

func (s *synth) valueSig(desc, sig string, depth int) (string, bool) {
	switch {
	case desc == "Ljava/lang/Class;" && strings.Contains(sig, "Ljava/lang/annotation/Annotation;"):
		return "Deprecated.class", true
	case strings.HasPrefix(desc, "["):
		if v, ok := s.value(desc[1:], depth); ok && s.asElement[strings.Trim(desc[1:], "L;")] {
			return "{" + v + "}", true
		}
		return "{}", true
	case desc == "Ljava/lang/String;":
		return `"x"`, true
	case desc == "Ljava/lang/Class;":
		return "Object.class", true
	case desc == "Z":
		return "false", true
	case desc == "C":
		return "'c'", true
	case desc == "I", desc == "J", desc == "S", desc == "B":
		return "0", true
	case desc == "F", desc == "D":
		return "0", true
	case strings.HasPrefix(desc, "L"):
		name := desc[1 : len(desc)-1]
		e, ok := s.app.Classes[name]
		if !ok {
			return "", false
		}
		if e.Class.Access&classfile.AccEnum != 0 {
			for _, f := range e.Class.Fields {
				if f.Access&classfile.AccEnum != 0 {
					s.used[name] = true
					return javaName(name) + "." + f.Name, true
				}
			}
			return "", false
		}
		if e.Class.Access&classfile.AccAnnotation != 0 && depth < 3 {
			s.used[name] = true
			return s.use(name, depth+1)
		}
	}
	return "", false
}

func (s *synth) use(name string, depth int) (string, bool) {
	e := s.app.Classes[name]
	var elems []string
	for _, m := range e.Class.Methods {
		if m.Access&classfile.AccStatic != 0 {
			continue
		}
		_, ret := classfile.SplitDescriptor(m.Descriptor)
		elemType := strings.TrimPrefix(ret, "[")
		wanted := m.AnnotationDefault == nil || (strings.HasPrefix(elemType, "L") && s.asElement[elemType[1:len(elemType)-1]] && !s.used[elemType[1:len(elemType)-1]])
		if !wanted {
			continue
		}
		v, ok := s.valueSig(ret, m.Signature, depth)
		if !ok {
			return "", false
		}
		elems = append(elems, m.Name+" = "+v)
	}
	return "@" + javaName(name) + "(" + strings.Join(elems, ", ") + ")", true
}

func targets(app *appjar.App, name string) []string {
	for _, a := range app.Classes[name].Class.Annotations {
		if a.TypeName() != "java/lang/annotation/Target" {
			continue
		}
		out := []string{}
		for _, el := range a.Elements {
			for _, v := range el.Value.Array {
				out = append(out, v.EnumName)
			}
		}
		return out
	}
	return nil // no @Target: every declaration context
}

// annotationProbe writes probe/AnnotationProbe.java using every
// annotation (and, as element values, every enum) of the given model
// types, and returns the types it could not use.
func annotationProbe(t *testing.T, app *appjar.App, types []string, dir string) (unused []string) {
	t.Helper()
	s := &synth{app: app, asElement: map[string]bool{}, used: map[string]bool{}}
	for _, n := range types {
		e, ok := app.Classes[n]
		if !ok {
			t.Errorf("model type %s is not on the probe class path", n)
			continue
		}
		tg := targets(app, n)
		if e.Class.Access&classfile.AccEnum != 0 || (e.Class.Access&classfile.AccAnnotation != 0 && tg != nil && len(tg) == 0) {
			s.asElement[n] = true
		}
	}
	var b strings.Builder
	b.WriteString("// Generated by internal/gen's TestUnconsumedAndSpringCoreModelProbe.\npackage probe;\n\npublic class AnnotationProbe {\n")
	for i, n := range types {
		e, ok := app.Classes[n]
		if !ok || e.Class.Access&classfile.AccAnnotation == 0 || s.asElement[n] {
			continue
		}
		if n == "lombok/var" || n == "lombok/experimental/var" || n == "lombok/val" {
			// Lombok's local-variable type names: javac 10 and later
			// cannot name a type called var, and Lombok rewrites them
			// away before any class file is written.
			continue
		}
		use, ok := s.use(n, 0)
		if !ok {
			unused = append(unused, n)
			continue
		}
		s.used[n] = true
		tg := map[string]bool{}
		for _, x := range targets(app, n) {
			tg[x] = true
		}
		all := len(tg) == 0
		switch {
		case all || tg["TYPE"]:
			fmt.Fprintf(&b, "    %s\n    static class T%d {}\n", use, i)
		case tg["METHOD"]:
			fmt.Fprintf(&b, "    %s\n    void m%d() {}\n", use, i)
		case tg["FIELD"]:
			fmt.Fprintf(&b, "    %s\n    Object f%d;\n", use, i)
		case tg["PARAMETER"]:
			fmt.Fprintf(&b, "    void p%d(%s Object x) {}\n", i, use)
		case tg["CONSTRUCTOR"]:
			fmt.Fprintf(&b, "    static class C%d { %s C%d() {} }\n", i, use, i)
		case tg["ANNOTATION_TYPE"]:
			fmt.Fprintf(&b, "    %s\n    @interface A%d {}\n", use, i)
		case tg["TYPE_USE"]:
			fmt.Fprintf(&b, "    %s Object u%d;\n", use, i)
		case tg["LOCAL_VARIABLE"]:
			fmt.Fprintf(&b, "    void l%d() { %s AutoCloseable x = null; }\n", i, use)
		default:
			unused = append(unused, n)
		}
	}
	b.WriteString("}\n")
	for n := range s.asElement {
		if !s.used[n] {
			unused = append(unused, n+" (only as an element value, and no probed annotation takes it)")
		}
	}
	sort.Strings(unused)
	if err := os.WriteFile(filepath.Join(dir, "AnnotationProbe.java"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return unused
}

func TestModelProbesTranslateAndBuild(t *testing.T) {
	cp := probeClasspath(t)
	app, err := appjar.Load(t.TempDir(), cp)
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	srcRoot := filepath.Join(work, "src")
	pkg := filepath.Join(srcRoot, "probe")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	slf4j, err := os.ReadFile(filepath.Join("testdata", "probe", "src", "main", "java", "probe", "Slf4jProbe.java"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "Slf4jProbe.java"), slf4j, 0o644); err != nil {
		t.Fatal(err)
	}
	types := append(modelTypes(t, "spring-core.yaml"), modelTypes(t, "unconsumed.yaml")...)
	unused := annotationProbe(t, app, types, pkg)
	// Every model type is used, or is an enum no annotation takes as a
	// value: such an enum's constants have no Go side, which is right.
	for _, u := range unused {
		if !strings.Contains(u, "only as an element value") {
			t.Errorf("the probe could not use %s", u)
		}
	}
	t.Logf("%d model types probed; enums no probed annotation takes: %d", len(types), len(unused))

	trees := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{srcRoot}, Classpath: cp, OutDir: trees, WorkDir: filepath.Join(work, "javac"), Release: "17", JavacArgs: []string{"-proc:none"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Unresolved) > 0 {
		t.Fatalf("javac left %d unresolved", len(sum.Unresolved))
	}
	units, err := frontend.Load(trees)
	if err != nil {
		t.Fatal(err)
	}
	probeApp, err := appjar.Load(filepath.Join(work, "javac", "classes"), cp)
	if err != nil {
		t.Fatal(err)
	}
	m := model.Build(probeApp, units)
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	var classes []string
	for _, n := range m.Names {
		if strings.HasPrefix(n, "probe/") && m.Classes[n].Tree != nil {
			classes = append(classes, n)
		}
	}
	sort.Strings(classes)
	args := &translate.Args{Model: m, Packs: pm, Module: "github.com/marcelocantos/jago", Classes: classes}
	res, err := translate.Translate(args)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("translator: %s", d)
	}
	repo, _ := filepath.Abs(filepath.Join("..", ".."))
	if err := os.MkdirAll(filepath.Join(work, "gobuild"), 0o755); err != nil {
		t.Fatal(err)
	}
	diags, err := translate.CheckBuild(args, res, repo, filepath.Join(work, "gobuild"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diags {
		t.Errorf("go build: %s", d)
	}
}
