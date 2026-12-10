// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package springjdbc_test holds the model files of the JDBC and
// transaction packs (packs/models/spring-jdbc.yaml, spring-tx.yaml,
// spring-data-jdbc.yaml) to what they promise the translator: every
// member they declare exists in the libraries with that descriptor,
// and Java that uses it translates without a diagnostic into Go that
// builds against the packs.
//
// The test writes a Java class per modelled type with one method per
// modelled member (a call, a construction or a field read, with
// parameters of the member's own types), compiles it against the
// libraries the fixtures were recorded from, translates it with
// internal/translate and builds the result. The hand-written sources
// under testdata/ add what a generated call cannot show: application
// classes that extend or implement modelled types, as the pilot
// service's repositories do.
//
// It needs a JDK, Gradle and (on a first run) the network, to resolve
// the libraries. JAGO_SKIP_PROBE_TESTS=1 skips it; otherwise a missing
// tool fails it. JAGO_JDBC_BOOT_LINE selects the recorded line, as for
// the fixture tests.
package springjdbc_test

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
)

const skipEnv = "JAGO_SKIP_PROBE_TESTS"

// ansiCSI matches a console escape Gradle sometimes leaves on a path.
var ansiCSI = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// modelFiles are the model files this probe covers.
var modelFiles = []string{"spring-jdbc.yaml", "spring-tx.yaml", "spring-data-jdbc.yaml"}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// bootVersion reads, from the provenance file of the fixtures of the
// line under test, the Spring Boot version they were recorded from.
func bootVersion(t *testing.T, root string) string {
	t.Helper()
	line := os.Getenv("JAGO_JDBC_BOOT_LINE")
	if line == "" {
		line = "3.5"
	}
	data, err := os.ReadFile(filepath.Join(root, "rt", "jdbc", "testdata", "fixtures", "boot-"+line, "RECORDED.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(l, "spring-boot: "); ok {
			return strings.TrimSpace(v)
		}
	}
	t.Fatalf("no spring-boot version in the provenance file of line %s", line)
	return ""
}

// classpath resolves the recorder's compile class path for a Boot
// version, with a Gradle cache under the scratch root.
func classpath(t *testing.T, root, boot string) []string {
	t.Helper()
	out, err := exec.Command("scratch-root").Output()
	if err != nil {
		t.Fatalf("scratch-root: %v", err)
	}
	scratch := filepath.Join(strings.TrimSpace(string(out)), "jago-jdbc-build")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("gradle", "-q", "--console=plain", "--no-daemon", "-p", filepath.Join(root, "rt", "jdbc", "testdata", "recorder"),
		"-PrecorderBuildDir="+filepath.Join(scratch, "probe-"+boot), "--project-cache-dir", filepath.Join(scratch, "gradle-cache-probe-"+boot),
		"-PspringBootVersion="+boot, "probeClasspath")
	cmd.Env = append(os.Environ(), "GRADLE_USER_HOME="+filepath.Join(scratch, "gradle-home"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		t.Fatalf("gradle probeClasspath: %v\n%s", err, stderr.String())
	}
	var cp []string
	for _, l := range strings.Split(string(stdout), "\n") {
		if p, ok := strings.CutPrefix(l, "@@classpath "); ok {
			// Gradle's progress line can leave a CSI erase on a path.
			p = ansiCSI.ReplaceAllString(strings.TrimSpace(p), "")
			if p != "" {
				cp = append(cp, p)
			}
		}
	}
	if len(cp) == 0 {
		t.Fatal("gradle printed no class path")
	}
	return cp
}

// member is one member of a class file, as javap prints it.
type member struct {
	name       string // "<init>" for a constructor
	descriptor string
	static     bool
	public     bool
	abstract   bool
}

// classInfo is what javap says of one class.
type classInfo struct {
	name      string // internal name
	instance  bool   // a class that can be constructed (not abstract, not an interface)
	iface     bool
	supers    []string
	members   []member
	annotated bool // an annotation type
}

var (
	javapHeader = regexp.MustCompile(`^(?:public |protected |private |abstract |final |static |sealed |non-sealed |strictfp )*(class|interface|enum|@interface) ([\w.$]+)(?:<.*?>)?(?: extends ([^{]+?))?(?: implements ([^{]+?))? \{$`)
	javapMember = regexp.MustCompile(`^  ((?:[\w.$<>\[\],? @&]+ )*?)([\w.$<>]+)\((.*)\)(?: throws .*)?;$`)
	javapField  = regexp.MustCompile(`^  ((?:[\w.$<>\[\],? @&]+ )+)([\w$]+);$`)
)

func stripGenerics(s string) string {
	depth := 0
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '<':
			depth++
		case r == '>':
			depth--
		case depth == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// javap describes classes by internal name. Classes javap does not
// find are absent from the result.
func javap(t *testing.T, cp []string, classes []string) map[string]*classInfo {
	t.Helper()
	out := map[string]*classInfo{}
	if len(classes) == 0 {
		return out
	}
	args := []string{"-cp", strings.Join(cp, string(os.PathListSeparator)), "-p", "-s"}
	for _, c := range classes {
		args = append(args, strings.ReplaceAll(c, "/", "."))
	}
	cmd := exec.Command("javap", args...)
	// javap exits non-zero when one class is missing and still prints
	// the others.
	data, _ := cmd.Output()
	var cur *classInfo
	var pending *member
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if m := javapHeader.FindStringSubmatch(stripGenericsHeader(line)); m != nil {
			cur = &classInfo{name: strings.ReplaceAll(m[2], ".", "/"), iface: m[1] == "interface" || m[1] == "@interface",
				annotated: m[1] == "@interface"}
			cur.instance = !cur.iface && !strings.Contains(" "+line, " abstract ")
			for _, list := range []string{m[3], m[4]} {
				for _, s := range strings.Split(list, ",") {
					if s = strings.TrimSpace(s); s != "" {
						cur.supers = append(cur.supers, strings.ReplaceAll(s, ".", "/"))
					}
				}
			}
			out[cur.name] = cur
			continue
		}
		if cur == nil {
			continue
		}
		if d, ok := strings.CutPrefix(strings.TrimSpace(line), "descriptor: "); ok && pending != nil {
			pending.descriptor = d
			cur.members = append(cur.members, *pending)
			pending = nil
			continue
		}
		flat := stripGenerics(line)
		if m := javapMember.FindStringSubmatch(flat); m != nil {
			mods := " " + m[1]
			name := m[2]
			if strings.ReplaceAll(name, ".", "/") == cur.name {
				name = "<init>"
			}
			pending = &member{name: name, static: strings.Contains(mods, " static "), public: strings.Contains(mods, " public ") || cur.iface,
				abstract: strings.Contains(mods, " abstract ")}
			continue
		}
		if m := javapField.FindStringSubmatch(flat); m != nil {
			mods := " " + m[1]
			pending = &member{name: m[2], static: strings.Contains(mods, " static "), public: strings.Contains(mods, " public ") || cur.iface}
		}
	}
	return out
}

// stripGenericsHeader removes type parameters and arguments from a
// class header line.
func stripGenericsHeader(line string) string { return stripGenerics(line) }

// library answers questions about classes, asking javap as needed.
type library struct {
	t     *testing.T
	cp    []string
	known map[string]*classInfo
}

func (l *library) class(name string) *classInfo {
	if c, ok := l.known[name]; ok {
		return c
	}
	found := javap(l.t, l.cp, []string{name})
	l.known[name] = found[name]
	return found[name]
}

// lookup finds a member on a class or its supertypes.
func (l *library) lookup(class, name, descriptor string) (*member, string) {
	seen := map[string]bool{}
	queue := []string{class}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if seen[c] {
			continue
		}
		seen[c] = true
		info := l.class(c)
		if info == nil {
			continue
		}
		for i := range info.members {
			m := &info.members[i]
			if m.name == name && (descriptor == "" || m.descriptor == descriptor) {
				return m, c
			}
		}
		if name != "<init>" {
			queue = append(queue, info.supers...)
		}
	}
	return nil, ""
}

// overloads lists every member of a name on a class (not its
// supertypes).
func (l *library) overloads(class, name string) []member {
	info := l.class(class)
	if info == nil {
		return nil
	}
	var out []member
	for _, m := range info.members {
		if m.name == name {
			out = append(out, m)
		}
	}
	return out
}

// javaType turns one descriptor type into Java source, returning the
// rest of the descriptor.
func javaType(d string) (string, string) {
	switch d[0] {
	case 'Z':
		return "boolean", d[1:]
	case 'B':
		return "byte", d[1:]
	case 'C':
		return "char", d[1:]
	case 'S':
		return "short", d[1:]
	case 'I':
		return "int", d[1:]
	case 'J':
		return "long", d[1:]
	case 'F':
		return "float", d[1:]
	case 'D':
		return "double", d[1:]
	case 'V':
		return "void", d[1:]
	case '[':
		elem, rest := javaType(d[1:])
		return elem + "[]", rest
	case 'L':
		end := strings.IndexByte(d, ';')
		return strings.NewReplacer("/", ".", "$", ".").Replace(d[1:end]), d[end+1:]
	}
	panic("descriptor " + d)
}

func source(internal string) string { return strings.NewReplacer("/", ".", "$", ".").Replace(internal) }

// signature splits a method descriptor into Java parameter types and
// the return type.
func signature(descriptor string) (params []string, result string) {
	rest := descriptor[1:]
	for rest[0] != ')' {
		var p string
		p, rest = javaType(rest)
		params = append(params, p)
	}
	result, _ = javaType(rest[1:])
	return params, result
}

type modelType struct {
	Go         string                    `yaml:"go"`
	Embed      string                    `yaml:"embed"`
	AllMembers bool                      `yaml:"all_members"`
	Members    map[string]map[string]any `yaml:"members"`
}

var memberKey = regexp.MustCompile(`^(<init>|[\w$]+)(\(.*\).*)?$`)

// TestModelProbe is the test described at the top of the file.
func TestModelProbe(t *testing.T) {
	if os.Getenv(skipEnv) != "" {
		t.Skipf("%s is set: skipping the model probe", skipEnv)
	}
	root := repoRoot(t)
	boot := bootVersion(t, root)
	cp := classpath(t, root, boot)
	lib := &library{t: t, cp: cp, known: map[string]*classInfo{}}

	work := t.TempDir()
	src := filepath.Join(work, "src")
	probeDir := filepath.Join(src, "probe")
	if err := os.MkdirAll(probeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var classes []string
	members := 0
	for _, file := range modelFiles {
		data, err := os.ReadFile(filepath.Join(root, "packs", "models", file))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Types map[string]modelType `yaml:"types"`
		}
		if err := yaml.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		names := make([]string, 0, len(doc.Types))
		for name := range doc.Types {
			names = append(names, name)
		}
		sort.Strings(names)
		// Ask javap for every modelled class at once.
		for name, info := range javap(t, cp, names) {
			lib.known[name] = info
		}
		for _, name := range names {
			typ := doc.Types[name]
			info := lib.class(name)
			if info == nil {
				t.Errorf("%s: %s is not a class of Spring Boot %s's libraries", file, name, boot)
				continue
			}
			keys := make([]string, 0, len(typ.Members))
			for key := range typ.Members {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			var methods []string
			add := func(format string, args ...any) { methods = append(methods, fmt.Sprintf(format, args...)) }
			recv := source(name)
			for _, key := range keys {
				if strings.HasPrefix(key, "lambda:") {
					continue
				}
				m := memberKey.FindStringSubmatch(key)
				if m == nil {
					t.Errorf("%s: %s: cannot read the member key %q", file, name, key)
					continue
				}
				memberName, descriptor := m[1], m[2]
				var found []member
				switch {
				case descriptor != "":
					if hit, _ := lib.lookup(name, memberName, descriptor); hit != nil {
						found = []member{*hit}
					}
				default:
					// A bare name: the field, or every overload.
					if hit, _ := lib.lookup(name, memberName, ""); hit != nil && !strings.HasPrefix(hit.descriptor, "(") {
						found = []member{*hit}
					} else {
						found = lib.overloads(name, memberName)
						if len(found) == 0 && hit != nil {
							found = []member{*hit}
						}
					}
				}
				if len(found) == 0 {
					t.Errorf("%s: %s has no member %s in Spring Boot %s's libraries", file, name, key, boot)
					continue
				}
				for _, f := range found {
					members++
					id := len(methods)
					if !strings.HasPrefix(f.descriptor, "(") {
						fieldType, _ := javaType(f.descriptor)
						if f.static {
							add("    public %s f%d() { return %s.%s; }", fieldType, id, recv, f.name)
						} else if f.public {
							add("    public %s f%d(%s r) { return r.%s; }", fieldType, id, recv, f.name)
						}
						continue
					}
					if !f.public {
						// A protected member is for subclasses: the
						// hand-written sources cover it.
						continue
					}
					params, result := signature(f.descriptor)
					var decl, call []string
					for i, p := range params {
						decl = append(decl, fmt.Sprintf("%s a%d", p, i))
						call = append(call, fmt.Sprintf("a%d", i))
					}
					ret := "return "
					if result == "void" {
						ret = ""
					}
					switch {
					case f.name == "<init>":
						if !info.instance {
							continue
						}
						add("    public %s c%d(%s) throws Throwable { return new %s(%s); }", recv, id, strings.Join(decl, ", "),
							recv, strings.Join(call, ", "))
					case f.static:
						add("    public %s s%d(%s) throws Throwable { %s%s.%s(%s); }", result, id, strings.Join(decl, ", "),
							ret, recv, f.name, strings.Join(call, ", "))
					default:
						decl = append([]string{recv + " r"}, decl...)
						add("    public %s m%d(%s) throws Throwable { %sr.%s(%s); }", result, id, strings.Join(decl, ", "),
							ret, f.name, strings.Join(call, ", "))
					}
				}
			}
			if len(methods) == 0 {
				continue
			}
			class := "P" + strings.NewReplacer("/", "_", "$", "_").Replace(name)
			java := "package probe;\n\n@SuppressWarnings({\"rawtypes\", \"unchecked\", \"deprecation\", \"removal\"})\npublic class " +
				class + " {\n" + strings.Join(methods, "\n") + "\n}\n"
			if err := os.WriteFile(filepath.Join(probeDir, class+".java"), []byte(java), 0o644); err != nil {
				t.Fatal(err)
			}
			classes = append(classes, "probe/"+class)
		}
	}
	if members < 400 {
		t.Errorf("only %d modelled members were probed; the model files did not load as expected", members)
	}

	// The hand-written sources: application classes shaped like the
	// pilot service's.
	hand := filepath.Join("testdata", "java")
	err := filepath.WalkDir(hand, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".java") {
			return err
		}
		rel, _ := filepath.Rel(hand, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dst := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		classes = append(classes, strings.TrimSuffix(filepath.ToSlash(rel), ".java"))
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if t.Failed() {
		return
	}

	trees := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{src}, Classpath: cp, OutDir: trees,
		WorkDir: filepath.Join(work, "javac")})
	if err != nil {
		t.Fatalf("javac: %v", err)
	}
	if len(sum.Unresolved) > 0 {
		t.Fatalf("javac left references unresolved: %v", sum.Unresolved)
	}
	units, err := frontend.Load(trees)
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(filepath.Join(work, "javac", "classes"), cp)
	if err != nil {
		t.Fatal(err)
	}
	packModel, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	// Nested classes of the hand-written sources are emitted too.
	compiled := filepath.Join(work, "javac", "classes")
	err = filepath.WalkDir(compiled, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".class") || !strings.Contains(d.Name(), "$") {
			return err
		}
		rel, _ := filepath.Rel(compiled, path)
		classes = append(classes, strings.TrimSuffix(filepath.ToSlash(rel), ".class"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := translate.Translate(&translate.Args{Model: model.Build(app, units), Packs: packModel,
		Module: "github.com/marcelocantos/jago", Package: "probe", Classes: classes})
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("translator diagnostic: %s: %s (%s %s)", d.Kind, d.Message, d.Class, d.Method)
	}
	if len(res.NotEmitted) > 0 {
		t.Errorf("%d methods were not emitted, the first: %s", len(res.NotEmitted), res.NotEmitted[0])
	}

	// CheckBuild is the gate that compiles the emitted Go against the
	// packs. A template that calls a method the Go type does not have
	// is accepted by Translate and rejected here.
	if keep := os.Getenv("JAGO_PROBE_KEEP"); keep != "" {
		os.RemoveAll(keep)
		if err := os.MkdirAll(keep, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, data := range res.Files {
			if err := os.WriteFile(filepath.Join(keep, name), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	buildDiags, err := translate.CheckBuild(&translate.Args{
		Module: "github.com/marcelocantos/jago", Package: "probe",
	}, res, root, work)
	if err != nil {
		t.Fatalf("check build: %v", err)
	}
	for _, d := range buildDiags {
		t.Errorf("go build %s:%d: %s (%s %s)", d.File, d.Line, d.Message, d.Class, d.Method)
	}
	t.Logf("probed %d modelled members of %d classes on Spring Boot %s", members, len(classes), boot)
}
